// phash.go
package main

import (
	"image"
	"math/bits"

	"github.com/disintegration/imaging"
)

// dHash (difference hash) 64-bit:
// 1) grayscale, 2) resize to 9x8, 3) for each row compare adjacent pixels.
func DHash(img image.Image) uint64 {
	// grayscale and resize
	g := imaging.Grayscale(img)
	s := imaging.Resize(g, 9, 8, imaging.Box) // 9x8 => 8 comparisons per row * 8 rows = 64 bits

	var h uint64
	var bit uint64 = 1

	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			c1 := grayAt(s, x, y)
			c2 := grayAt(s, x+1, y)
			if c1 > c2 {
				h |= bit
			}
			bit <<= 1
		}
	}
	return h
}

func grayAt(img image.Image, x, y int) uint8 {
	r, g, b, _ := img.At(x, y).RGBA()
	// convert 16-bit per channel to 8-bit, then luma
	r8 := uint8(r >> 8)
	g8 := uint8(g >> 8)
	b8 := uint8(b >> 8)
	// simple luma
	y8 := uint8((299*uint32(r8) + 587*uint32(g8) + 114*uint32(b8)) / 1000)
	return y8
}

func Hamming64(a, b uint64) int {
	return bits.OnesCount64(a ^ b)
}
