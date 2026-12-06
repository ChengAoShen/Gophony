// Icon builds resources/icon.png (1024x1024 macOS-ready pure white rounded
// squircle with crisp rim and soft Dock drop shadow) from
// resources/icon-source.jpg:
//
//	go run ./tools/icon
package main

import (
	"image"
	_ "image/jpeg"
	"image/png"
	"log"
	"math"
	"os"

	"golang.org/x/image/draw"
)

func main() {
	in, err := os.Open("resources/icon-source.jpg")
	if err != nil {
		log.Fatal(err)
	}
	defer in.Close()
	raw, _, err := image.Decode(in)
	if err != nil {
		log.Fatal(err)
	}

	// Slightly zoom in (~10% crop of outer white margin) so the cute mascot
	// fills the 824x824 macOS squircle boldly and reads crisply in the Dock.
	const x0, y0, size, r = 100, 100, 824, 186.0
	rb := raw.Bounds()
	crop := rb.Dx() / 11
	srcRect := image.Rect(rb.Min.X+crop, rb.Min.Y+crop, rb.Max.X-crop, rb.Max.Y-crop)
	tile := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(tile, tile.Bounds(), raw, srcRect, draw.Over, nil)

	roundedDist := func(px, py, ox, oy float64) float64 {
		cx, cy := px-ox, py-oy
		dx := math.Max(math.Max(float64(x0)+r-cx, cx-(float64(x0+size)-r)), 0)
		dy := math.Max(math.Max(float64(y0)+r-cy, cy-(float64(y0+size)-r)), 0)
		outside := math.Hypot(dx, dy) - r
		if cx >= float64(x0) && cx <= float64(x0+size) && cy >= float64(y0) && cy <= float64(y0+size) && dx == 0 && dy == 0 {
			inside := math.Min(math.Min(cx-float64(x0), float64(x0+size)-cx), math.Min(cy-float64(y0), float64(y0+size)-cy))
			return -inside
		}
		if cx < float64(x0) || cx > float64(x0+size) || cy < float64(y0) || cy > float64(y0+size) {
			if outside < 0 {
				return 1
			}
		}
		return outside
	}

	out := image.NewNRGBA(image.Rect(0, 0, 1024, 1024))
	for y := range 1024 {
		for x := range 1024 {
			px, py := float64(x)+0.5, float64(y)+0.5
			d := roundedDist(px, py, 0, 0)
			cov := math.Max(0, math.Min(1, 0.5-d))

			// Soft neutral macOS Dock drop shadow in the 100px safe margin.
			dsKey := roundedDist(px, py, 0, 18)
			dsAmb := roundedDist(px, py, 0, 6)
			shA := 0.0
			if dsKey > -40 {
				shA += 0.22 * math.Exp(-math.Pow(math.Max(0, dsKey+8)/34.0, 2))
			}
			if dsAmb > -20 {
				shA += 0.10 * math.Exp(-math.Pow(math.Max(0, dsAmb+4)/16.0, 2))
			}
			if shA > 0.30 {
				shA = 0.30
			}

			var sr, sg, sb float64
			if cov > 0 {
				sx := max(0, min(size-1, x-x0))
				sy := max(0, min(size-1, y-y0))
				i := tile.PixOffset(sx, sy)
				sr, sg, sb = float64(tile.Pix[i]), float64(tile.Pix[i+1]), float64(tile.Pix[i+2])
				// Subtle neutral hairline rim so the pure white tile stays crisp on white surfaces.
				if d > -2.5 {
					rim := math.Max(0, math.Min(1, (d+2.5)/2.0))
					sr *= 1 - 0.08*rim
					sg *= 1 - 0.08*rim
					sb *= 1 - 0.08*rim
				}
			}

			outA := cov + shA*(1-cov)
			if outA > 1e-4 {
				oi := out.PixOffset(x, y)
				out.Pix[oi+0] = uint8(math.Round((sr*cov + 16*shA*(1-cov)) / outA))
				out.Pix[oi+1] = uint8(math.Round((sg*cov + 16*shA*(1-cov)) / outA))
				out.Pix[oi+2] = uint8(math.Round((sb*cov + 20*shA*(1-cov)) / outA))
				out.Pix[oi+3] = uint8(math.Round(outA * 255))
			}
		}
	}

	f, err := os.Create("resources/icon.png")
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, out); err != nil {
		log.Fatal(err)
	}
}
