package cover

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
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

// The covers of Spotify are JPEGs. The test doesn't import image/jpeg, which
// would hide that the package doesn't.
func TestDecodeTakesJPEGs(t *testing.T) {
	const green = "/9j/4AAQSkZJRgABAQAAAAAAAAD/2wBDABALDA4MChAODQ4SERATGCgaGBYWGDEjJR0oOjM9PDkzODdASFxOQERXRTc4UG1RV19iZ2hnPk1xeXBkeFxlZ2P/2wBDARESEhgVGC8aGi9jQjhCY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2P/wAARCAAIAAgDASIAAhEBAxEB/8QAFQABAQAAAAAAAAAAAAAAAAAAAAH/xAAUEAEAAAAAAAAAAAAAAAAAAAAA/8QAFQEBAQAAAAAAAAAAAAAAAAAABAb/xAAUEQEAAAAAAAAAAAAAAAAAAAAA/9oADAMBAAIRAxEAPwCACJ5//9k="
	data, err := base64.StdEncoding.DecodeString(green)
	if err != nil {
		t.Fatal(err)
	}
	img, err := Decode(data, 4)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := img.Bounds(), image.Rect(0, 0, 8, 8); got != want {
		t.Fatalf("Decode is %v, want %v", got, want)
	}
}

func TestSequences(t *testing.T) {
	// Noise, so its PNG takes more than one chunk.
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	rand.NewChaCha8([32]byte{}).Read(img.Pix)
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	const forget = "\x1b_Gq=2,i=16777216,d=I,a=d\x1b\\"
	send, ok := strings.CutPrefix(Send(1<<24, img, 4), forget)
	if !ok {
		t.Errorf("Send doesn't start with %q", forget)
	}
	for _, tt := range []struct{ name, sequence, want string }{
		{"Send", send, "f=100,q=2,i=16777216,U=1,c=8,r=4,a=T"},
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

func TestDrawITerm(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	img.Set(2, 1, color.RGBA{R: 200, A: 255})
	for _, rows := range []int{7, 1} {
		sequence := regexp.MustCompile("^\x1b7\x1b]1337;File=inline=1;size=(\\d+);width=(\\d+);height=(\\d+);preserveAspectRatio=0:([^\a]*)\a\x1b8$").FindStringSubmatch(DrawITerm(img, rows))
		if sequence == nil {
			t.Fatalf("DrawITerm is %q", DrawITerm(img, rows))
		}
		data, err := base64.StdEncoding.DecodeString(sequence[4])
		if err != nil {
			t.Fatal(err)
		}
		got, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if got.Bounds() != img.Bounds() || color.RGBAModel.Convert(got.At(2, 1)) != img.At(2, 1) {
			t.Error("DrawITerm is another image")
		}
		if size := fmt.Sprint(len(data)); sequence[1] != size || sequence[2] != fmt.Sprint(2*rows) || sequence[3] != fmt.Sprint(rows) {
			t.Errorf("DrawITerm in %d rows is %q bytes, %q by %q, want %s, %d by %d", rows, sequence[1], sequence[2], sequence[3], size, 2*rows, rows)
		}
	}
}
