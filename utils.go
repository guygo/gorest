package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"golang.org/x/crypto/bcrypt"
)

const bcryptCost = 12 // 10-14 typical. 12 is a good default for many servers.
// HashPassword hashes a plain password using bcrypt
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	return string(hash), err
}

// CheckPasswordHash compares a plain password with a bcrypt hash
func CheckPasswordHash(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	if err != nil {

		Logger.Errorf("Checking password hash: %v", err)
	}
	return err == nil
}

var minioClient *minio.Client
var bucketName = "dish-images"

// InitMinio initializes MinIO client
func InitMinio(endpoint, accessKey, secretKey string, useSSL bool) {
	var err error
	minioClient, err = minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: useSSL,
	})
	if err != nil {
		log.Fatalf("❌ Failed to initialize MinIO: %v", err)
	}

	// Create bucket if not exists
	ctx := context.Background()
	exists, err := minioClient.BucketExists(ctx, bucketName)
	if err != nil {
		log.Fatalf("❌ Failed to check bucket: %v", err)
	}
	if !exists {
		err = minioClient.MakeBucket(ctx, bucketName, minio.MakeBucketOptions{})
		if err != nil {
			log.Fatalf("❌ Failed to create bucket: %v", err)
		}
		log.Println("✅ Created bucket:", bucketName)
	} else {
		log.Println("ℹ️ Bucket already exists:", bucketName)
	}

}

// ---- Geocoding cache ----
var (
	geoCache = make(map[string]Geo)
	cacheMu  sync.RWMutex
)

type Geo struct {
	Lat float64
	Lng float64
}

// ---- Helpers ----
func GeocodeNominatim(address string) (Geo, error) {
	cacheMu.RLock()
	if g, ok := geoCache[address]; ok {
		cacheMu.RUnlock()
		return g, nil
	}
	cacheMu.RUnlock()
	Logger.Infof("Geocoding address: %s", address)
	q := url.QueryEscape(address)
	u := fmt.Sprintf("https://nominatim.openstreetmap.org/search?q=%s&format=json&limit=1", q)
	req, _ := http.NewRequest("GET", u, nil)
	req.Header.Set("User-Agent", "my-delivery-sim/1.0")
	client := http.Client{Timeout: 8 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return Geo{}, err
	}
	defer resp.Body.Close()

	var results []struct {
		Lat string `json:"lat"`
		Lon string `json:"lon"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&results); err != nil {
		return Geo{}, err
	}
	if len(results) == 0 {
		return Geo{}, fmt.Errorf("no results")
	}

	lat, _ := strconv.ParseFloat(results[0].Lat, 64)
	lng, _ := strconv.ParseFloat(results[0].Lon, 64)
	g := Geo{Lat: lat, Lng: lng}

	cacheMu.Lock()
	geoCache[address] = g
	cacheMu.Unlock()

	return g, nil
}
