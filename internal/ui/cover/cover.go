// Package cover shows the cover of a song or an episode in the terminals that
// draw images with the Kitty graphics protocol.
package cover

import (
	"bytes"
	"image"
	_ "image/jpeg" // Spotify's covers are JPEGs.
	_ "image/png"
	"strings"

	"github.com/charmbracelet/x/ansi/kitty"
	"golang.org/x/image/draw"
)

// rowPixels is how many pixels of a cover a row of the terminal shows, enough
// for a high-density screen.
const rowPixels = 48

// Columns is how many columns wide a cover of rows rows is. Terminal cells are
// about twice as tall as they are wide, so it shows as a square.
func Columns(rows int) int { return 2 * rows }

// Decode is the image in data, in at most the pixels rows rows of the terminal
// show.
func Decode(data []byte, rows int) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return scaled(img, rows*rowPixels), nil
}

// scaled is img in at most size by size pixels. A terminal that draws a
// bigger image in a few cells may skip most of its pixels.
func scaled(img image.Image, size int) image.Image {
	width, height := img.Bounds().Dx(), img.Bounds().Dy()
	longest := max(width, height)
	if longest <= size {
		return img
	}
	small := image.NewRGBA(image.Rect(0, 0, max(1, width*size/longest), max(1, height*size/longest)))
	draw.CatmullRom.Scale(small, small.Bounds(), img, img.Bounds(), draw.Src, nil)
	return small
}

// Send is the sequence that gives the terminal img, with id, to draw rows rows
// tall over the placeholders of that id. Until they show, it draws nothing.
func Send(id int, img image.Image, rows int) string {
	return encode(img, rows, kitty.Options{ID: id, VirtualPlacement: true})
}

// Draw is the sequence that draws img rows rows tall, with its top left corner
// at the cursor, which stays there. The image has no id, so it stays in what
// the terminal scrolled up when another one is drawn.
func Draw(img image.Image, rows int) string {
	return encode(img, rows, kitty.Options{DoNotMoveCursor: true})
}

func encode(img image.Image, rows int, options kitty.Options) string {
	options.Action = kitty.TransmitAndPut
	// The terminal answers nothing, not even an error: the answer would show
	// up as typed text.
	options.Quiet = 2
	options.Format = kitty.PNG
	options.Transmission = kitty.Direct
	options.Chunk = true
	options.Columns = Columns(rows)
	options.Rows = rows
	var sequence strings.Builder
	// Encoding a PNG in memory doesn't fail.
	_ = kitty.EncodeGraphics(&sequence, img, &options)
	return sequence.String()
}
