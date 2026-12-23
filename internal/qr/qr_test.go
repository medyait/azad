// Azad — MedyaIT · designed by Saeed

package qr

import (
	"bytes"
	"image/png"
	"os"
	"testing"
)

func TestPNG(t *testing.T) {
	long := "vless://11111111-2222-4333-8444-555555555555@panel.example.com:443?type=tcp&security=reality&pbk=ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopq&fp=chrome&sni=www.microsoft.com&sid=0123456789abcdef&flow=xtls-rprx-vision&encryption=none#remark-user"
	for name, txt := range map[string]string{"sub": "https://panel.example.com:2053/sub/AbCdEfGh12345678", "link": long} {
		b, err := PNG(txt, 512)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil || img.Bounds().Dx() != 512 {
			t.Fatalf("%s: bad PNG: %v", name, err)
		}
		if d := os.Getenv("QR_OUT"); d != "" { // used by the external decode check
			_ = os.WriteFile(d+"/"+name+".png", b, 0o644)
			_ = os.WriteFile(d+"/"+name+".txt", []byte(txt), 0o644)
		}
	}
	if _, err := PNG("", 256); err == nil {
		t.Error("empty content must fail")
	}
}
