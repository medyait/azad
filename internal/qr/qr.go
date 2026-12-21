// Azad — medyait · designed by Saeed

// Package qr renders text (subscription links, configs) as QR-code PNG images.
package qr

import (
	"errors"

	qrcode "github.com/skip2/go-qrcode"
)

// PNG returns a size×size PNG QR code (error-correction level Medium).
func PNG(text string, size int) ([]byte, error) {
	if text == "" {
		return nil, errors.New("empty QR content")
	}
	if len(text) > 1800 {
		return nil, errors.New("content too long for a QR code")
	}
	if size < 128 {
		size = 128
	}
	if size > 1024 {
		size = 1024
	}
	return qrcode.Encode(text, qrcode.Medium, size)
}
