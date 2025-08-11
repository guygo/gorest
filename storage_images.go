// storage_images.go
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/disintegration/imaging"
	"github.com/minio/minio-go/v7"
	"gorm.io/gorm"
)

const (
	maxUploadBytes = 12 << 20 // 12MB cap
	maxImageDim    = 1600
	jpegQuality    = 82
	nearDupThresh  = 6 // Hamming distance threshold (0..64). Tune 5–10.
)

func UploadImageDedupSmart(db *gorm.DB, file multipart.File, fh *multipart.FileHeader) (bucket, object string, reused bool, err error) {
	ctx := context.Background()

	// read in-memory (bounded)
	var buf bytes.Buffer
	lr := io.LimitedReader{R: file, N: maxUploadBytes + 1}
	if _, err = io.Copy(&buf, &lr); err != nil {
		return "", "", false, fmt.Errorf("read: %w", err)
	}
	if lr.N <= 0 {
		return "", "", false, fmt.Errorf("file too large (> %d bytes)", maxUploadBytes)
	}
	orig := buf.Bytes()

	// SHA-256 (exact dedup)
	sum := sha256.Sum256(orig)
	shaHex := hex.EncodeToString(sum[:])

	// DB exact check
	var existing ImageAsset
	if err := db.Where("sha256_hex = ?", shaHex).First(&existing).Error; err == nil {
		// object already stored — ensure it exists on MinIO (optional)
		return existing.Bucket, existing.ObjectKey, true, nil
	}

	// decode for p-hash + resize
	img, format, err := image.Decode(bytes.NewReader(orig))
	if err != nil {
		return "", "", false, fmt.Errorf("decode: %w", err)
	}

	// compute perceptual hash
	dh := DHash(img)

	// near-dup search (simple scan; good enough for small N)
	var candidates []ImageAsset
	if err := db.Find(&candidates).Error; err == nil {
		best := -1
		var bestImg *ImageAsset
		for i := range candidates {
			ex, err := strconv.ParseUint(candidates[i].DHash, 16, 64)
			if err != nil {
				Logger.Warn("invalid DHash in DB", "id", candidates[i].ID, "error", err)
				continue
			}
			dist := Hamming64(dh, ex)
			if dist <= nearDupThresh && (best == -1 || dist < best) {
				best = dist
				bestImg = &candidates[i]
			}
		}
		if bestImg != nil {
			return bestImg.Bucket, bestImg.ObjectKey, true, nil
		}
	}

	// resize (downscale only)
	resized := imaging.Fit(img, maxImageDim, maxImageDim, imaging.Lanczos)
	w, h := resized.Bounds().Dx(), resized.Bounds().Dy()

	// choose ext + content-type
	ext := strings.ToLower(filepath.Ext(fh.Filename))
	switch ext {
	case ".jpg", ".jpeg", ".png":
	default:
		ext = ".jpg"
	}
	var out bytes.Buffer
	var contentType string
	switch {
	case format == "png" || ext == ".png":
		if err := png.Encode(&out, resized); err != nil {
			return "", "", false, fmt.Errorf("encode png: %w", err)
		}
		contentType = "image/png"
	default:
		if err := jpeg.Encode(&out, resized, &jpeg.Options{Quality: jpegQuality}); err != nil {
			return "", "", false, fmt.Errorf("encode jpeg: %w", err)
		}
		contentType = "image/jpeg"
		ext = ".jpg" // normalize
	}

	// name by SHA (stable key); keeps bucket tidy
	objectName := fmt.Sprintf("%s%s", shaHex, ext)

	// minio: check exists (race-safe if multiple servers try to upload same key)
	if _, statErr := minioClient.StatObject(ctx, bucketName, objectName, minio.StatObjectOptions{}); statErr == nil {
		// someone already uploaded it after our DB check — reuse it and upsert DB row
		_ = upsertImageAsset(db, bucketName, objectName, shaHex, dh, contentType, w, h)
		return bucketName, objectName, true, nil
	}

	// upload
	reader := bytes.NewReader(out.Bytes())
	_, err = minioClient.PutObject(ctx, bucketName, objectName, reader, int64(reader.Len()), minio.PutObjectOptions{
		ContentType: contentType,
		UserMetadata: map[string]string{
			"original-name": fh.Filename,
			"uploaded-at":   time.Now().Format(time.RFC3339),
		},
	})
	if err != nil {
		return "", "", false, fmt.Errorf("put: %w", err)
	}

	// insert DB record
	if err := upsertImageAsset(db, bucketName, objectName, shaHex, dh, contentType, w, h); err != nil {
		// non-fatal; we already uploaded
		Logger.Warn("image upsert failed", "error", err)
	}
	return bucketName, objectName, false, nil
}

func upsertImageAsset(db *gorm.DB, bucket, key, sha string, dh uint64, ctype string, w, h int) error {
	img := ImageAsset{
		Bucket:      bucket,
		ObjectKey:   key,
		SHA256Hex:   sha,
		DHash:       fmt.Sprintf("%016x", dh),
		ContentType: ctype,
		Width:       w,
		Height:      h,
	}
	// try create; if conflict on sha/object, update fields
	if err := db.Create(&img).Error; err != nil {
		// fallback: update existing
		return db.Model(&ImageAsset{}).
			Where("sha256_hex = ? OR object_key = ?", sha, key).
			Updates(map[string]any{
				"bucket":       bucket,
				"content_type": ctype,
				"width":        w,
				"height":       h,
				"d_hash":       dh,
			}).Error
	}
	return nil
}

func DeleteImageByKey(db *gorm.DB, objectKey string, force bool) error {
	// 1) Find image asset
	var img ImageAsset
	if err := db.Where("object_key = ?", objectKey).First(&img).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("image not found: %s", objectKey)
		}
		return err
	}

	// 2) Count menu items that reference this key
	var refCount int64
	if err := db.Model(&Dish{}).Where("image_key = ?", objectKey).Count(&refCount).Error; err != nil {
		return err
	}

	// 3) If referenced and not forced — block
	if refCount > 0 && !force {
		return fmt.Errorf("image is referenced by %d menu item(s); use force to delete", refCount)
	}

	// 4) If forced — clear references
	if refCount > 0 && force {
		if err := db.Model(&Dish{}).
			Where("image_key = ?", objectKey).
			Update("image_key", nil).Error; err != nil {
			return fmt.Errorf("failed clearing references: %w", err)
		}
	}

	// 5) Delete object from MinIO (ignore NotFound)
	ctx := context.Background()
	err := minioClient.RemoveObject(ctx, bucketName, objectKey, minio.RemoveObjectOptions{})
	if err != nil {
		// MinIO may return error for non-existent objects; log and continue if forced
		Logger.Warn("minio remove failed", "object", objectKey, "error", err)
	}

	// 6) Delete DB row
	if err := db.Delete(&ImageAsset{}, "object_key = ?", objectKey).Error; err != nil {
		return err
	}

	Logger.Info("image deleted", "object", objectKey, "forced", force)
	return nil
}

// file: storage_images.go (add)
func CleanupOrphanImages(db *gorm.DB) (removed int64, err error) {
	// Find all images not referenced by any MenuItem
	var images []ImageAsset
	if err := db.Find(&images).Error; err != nil {
		return 0, err
	}

	var total int64
	for _, img := range images {
		var cnt int64
		if err := db.Model(&Dish{}).Where("image_key = ?", img.ObjectKey).Count(&cnt).Error; err != nil {
			return total, err
		}
		if cnt == 0 {
			if err := DeleteImageByKey(db, img.ObjectKey, true); err == nil {
				total++
			} else {
				Logger.Warn("cleanup delete failed", "object", img.ObjectKey, "error", err)
			}
		}
	}
	return total, nil
}
