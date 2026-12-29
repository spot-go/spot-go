package cover

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"
)

func TestScaledKeepsTheShapeOfTheImage(t *testing.T) {
	tests := []struct{ width, height, wantWidth, wantHeight int }{
		{64, 64, 64, 64},
		{100, 100, 100, 100},
		{640, 640, 100, 100},
		{400, 200, 100, 50},
		{200, 400, 50, 100},
		{1000, 1, 100, 1},
	}
	for _, tt := range tests {
		got := scaled(image.NewRGBA(image.Rect(0, 0, tt.width, tt.height)), 100).Bounds()
		if want := image.Rect(0, 0, tt.wantWidth, tt.wantHeight); got != want {
			t.Errorf("scaled %dx%d is %v, want %v", tt.width, tt.height, got, want)
		}
	}
}

func TestDecode(t *testing.T) {
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 640, 640))); err != nil {
		t.Fatal(err)
	}
	img, err := Decode(data.Bytes(), 4)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := img.Bounds(), image.Rect(0, 0, 192, 192); got != want {
		t.Fatalf("Decode is %v, want %v", got, want)
	}
	if _, err := Decode([]byte("not an image"), 4); err == nil {
		t.Fatal("Decode took something that is no image")
	}
}

func TestSequences(t *testing.T) {
	// Noise, so its PNG takes more than one chunk.
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	rand.NewChaCha8([32]byte{}).Read(img.Pix)
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	for _, tt := range []struct{ name, sequence, want string }{
		{"Send", Send(1<<24, img, 4), "f=100,q=2,i=16777216,U=1,c=8,r=4,a=T"},
		{"Draw", Draw(img, 7), "f=100,q=2,C=1,c=14,r=7,a=T"},
	} {
		chunks := regexp.MustCompile("\x1b_G([^;]*);([^\x1b]*)\x1b\\\\").FindAllStringSubmatch(tt.sequence, -1)
		var all, encoded strings.Builder
		for i, c := range chunks {
			all.WriteString(c[0])
			encoded.WriteString(c[2])
			if i > 0 && !strings.Contains(","+c[1]+",", ",q=2,") {
				t.Errorf("%s: chunk %d is %q, which the terminal may answer", tt.name, i, c[1])
			}
		}
		if len(chunks) < 2 || all.String() != tt.sequence {
			t.Fatalf("%s is %d chunks, and more than them: %q", tt.name, len(chunks), tt.sequence)
		}
		if got := strings.TrimSuffix(chunks[0][1], ",m=1"); got != tt.want {
			t.Errorf("%s starts with %q, want %q", tt.name, got, tt.want)
		}
		data, err := base64.StdEncoding.DecodeString(encoded.String())
		if err != nil {
			t.Fatal(err)
		}
		got, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if got.Bounds() != img.Bounds() || got.At(5, 9) != img.At(5, 9) {
			t.Errorf("%s is another image", tt.name)
		}
	}
}
