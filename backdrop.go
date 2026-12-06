package main

import (
	"image"
	"image/color"
)

// blurredThumb shrinks a cover to 48px and blurs it, once per cover, for
// Now Playing's backdrop. Blurring the full cover on the GPU every frame
// (Blur(72) over the whole window, while it drifts) was the view's main
// cost; scaled up, a small blurred image looks the same.
func blurredThumb(src image.Image) image.Image {
	const n = 48
	b := src.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	// Area-average down to n×n.
	var px [n * n][3]float64
	var cnt [n * n]float64
	step := max(1, min(b.Dx(), b.Dy())/(n*4))
	for y := b.Min.Y; y < b.Max.Y; y += step {
		ty := (y - b.Min.Y) * n / b.Dy()
		for x := b.Min.X; x < b.Max.X; x += step {
			tx := (x - b.Min.X) * n / b.Dx()
			r, g, bl, _ := src.At(x, y).RGBA()
			i := ty*n + tx
			px[i][0] += float64(r >> 8)
			px[i][1] += float64(g >> 8)
			px[i][2] += float64(bl >> 8)
			cnt[i]++
		}
	}
	for i := range px {
		if cnt[i] > 0 {
			for k := range 3 {
				px[i][k] /= cnt[i]
			}
		}
	}
	// Three box blurs make a Gaussian, edges clamped.
	const r = 4
	var tmp [n * n][3]float64
	for range 3 {
		for y := range n {
			for x := range n {
				var s [3]float64
				for d := -r; d <= r; d++ {
					p := px[y*n+min(n-1, max(0, x+d))]
					s[0], s[1], s[2] = s[0]+p[0], s[1]+p[1], s[2]+p[2]
				}
				for k := range 3 {
					tmp[y*n+x][k] = s[k] / (2*r + 1)
				}
			}
		}
		for y := range n {
			for x := range n {
				var s [3]float64
				for d := -r; d <= r; d++ {
					p := tmp[min(n-1, max(0, y+d))*n+x]
					s[0], s[1], s[2] = s[0]+p[0], s[1]+p[1], s[2]+p[2]
				}
				for k := range 3 {
					px[y*n+x][k] = s[k] / (2*r + 1)
				}
			}
		}
	}
	out := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			p := px[y*n+x]
			out.SetRGBA(x, y, color.RGBA{uint8(p[0]), uint8(p[1]), uint8(p[2]), 255})
		}
	}
	return out
}
