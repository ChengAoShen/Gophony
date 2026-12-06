package app

import (
	"gophony/internal/config"
	"gophony/internal/ytm"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// neonAvenueCover renders an original synthwave-inspired album cover for the
// sample track "Neon Avenue" by "The Night Gophers", giving dynamic color
// extraction and blurred Now Playing backdrops rich hue depth.
func neonAvenueCover() image.Image {
	const coverSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 480 480" width="480" height="480">
  <defs>
    <linearGradient id="sky" x1="0" y1="0" x2="0.15" y2="1">
      <stop offset="0" stop-color="#1E103C"/>
      <stop offset="0.48" stop-color="#6B2172"/>
      <stop offset="0.76" stop-color="#D9386A"/>
      <stop offset="1" stop-color="#FF8E53"/>
    </linearGradient>
    <linearGradient id="sun" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#FFE27A"/>
      <stop offset="0.52" stop-color="#FF6A65"/>
      <stop offset="1" stop-color="#D4226E"/>
    </linearGradient>
    <linearGradient id="sea" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#2D124B"/>
      <stop offset="0.45" stop-color="#1A0B33"/>
      <stop offset="1" stop-color="#0D061E"/>
    </linearGradient>
    <clipPath id="sunClip"><circle cx="240" cy="242" r="108"/></clipPath>
  </defs>
  <rect width="480" height="480" fill="url(#sky)"/>
  <!-- soft horizon glow -->
  <ellipse cx="240" cy="288" rx="230" ry="90" fill="#FF6E7F" opacity="0.32"/>
  <!-- stars -->
  <circle cx="68" cy="64" r="2.2" fill="#FFF3FA" opacity="0.85"/>
  <circle cx="132" cy="96" r="1.5" fill="#FFF3FA" opacity="0.65"/>
  <circle cx="192" cy="48" r="1.8" fill="#FFE8B5" opacity="0.75"/>
  <circle cx="318" cy="58" r="2.4" fill="#FFF3FA" opacity="0.85"/>
  <circle cx="386" cy="92" r="1.6" fill="#FFD6E8" opacity="0.7"/>
  <circle cx="424" cy="54" r="1.4" fill="#FFF3FA" opacity="0.6"/>
  <circle cx="94" cy="144" r="1.4" fill="#FFD6E8" opacity="0.55"/>
  <circle cx="364" cy="142" r="1.8" fill="#FFE8B5" opacity="0.65"/>
  <!-- retro sunset disc with horizon scanlines -->
  <circle cx="240" cy="242" r="108" fill="url(#sun)"/>
  <g clip-path="url(#sunClip)" fill="#8E226B" opacity="0.55">
    <rect x="120" y="246" width="240" height="6"/>
    <rect x="120" y="264" width="240" height="9"/>
    <rect x="120" y="286" width="240" height="12"/>
    <rect x="120" y="311" width="240" height="16"/>
  </g>
  <!-- distant mountain silhouettes -->
  <path d="M0 302 L72 246 L146 286 L204 258 L268 294 L344 242 L416 278 L480 250 L480 318 L0 318 Z" fill="#2A0F45" opacity="0.9"/>
  <path d="M0 314 L56 280 L124 304 L218 274 L302 308 L392 268 L480 298 L480 326 L0 326 Z" fill="#1A0930"/>
  <!-- dark avenue / water reflection -->
  <rect x="0" y="310" width="480" height="170" fill="url(#sea)"/>
  <!-- shimmering neon reflection bars -->
  <rect x="166" y="320" width="148" height="6" rx="3" fill="#FF7C6B" opacity="0.75"/>
  <rect x="184" y="336" width="112" height="5" rx="2.5" fill="#FF5D8F" opacity="0.65"/>
  <rect x="196" y="352" width="88" height="4.5" rx="2.2" fill="#FF8E6E" opacity="0.55"/>
  <rect x="208" y="368" width="64" height="4" rx="2" fill="#E84A9F" opacity="0.48"/>
  <rect x="216" y="384" width="48" height="3.5" rx="1.8" fill="#B84AF0" opacity="0.42"/>
  <!-- subtle perspective avenue lines -->
  <path d="M240 310 L24 480 M240 310 L134 480 M240 310 L346 480 M240 310 L456 480" stroke="#D946EF" stroke-width="1.5" opacity="0.22"/>
  <line x1="0" y1="311" x2="480" y2="311" stroke="#FF9B73" stroke-width="2" opacity="0.65"/>
  <!-- subtle vinyl sleeve edge sheen -->
  <rect x="0" y="0" width="480" height="480" fill="none" stroke="#FFFFFF" stroke-width="4" opacity="0.10"/>
</svg>`
	art := ui.MustParseSVG([]byte(coverSVG))
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Image(c, art).Size(480, 480)
	}, 480, 480)
	tt.Frame()
	return tt.Image()
}

// snapshotScale is the device pixels per DIP the screenshots are drawn at:
// 2, so they stay sharp on a Retina display.
const snapshotScale = 2

// frameScreenshot composites a rendered UI screenshot into a crisp macOS-style
// rounded window with optional traffic lights, subtle border and soft shadow.
// src is drawn at snapshotScale; radius and pad are in DIPs.
func frameScreenshot(src *image.RGBA, radius float64, pad int, trafficLights, dark bool) *image.NRGBA {
	const scale = float64(snapshotScale)
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	padPx := pad * snapshotScale
	ow, oh := w+padPx*2, h+padPx*2
	out := image.NewNRGBA(image.Rect(0, 0, ow, oh))
	// The distances below are in DIPs; only the edges' coverage is in pixels.
	x0, y0 := float64(pad), float64(pad)
	fw, fh := float64(w)/scale, float64(h)/scale

	roundedDist := func(px, py, ox, oy float64) float64 {
		cx, cy := px-ox, py-oy
		dx := math.Max(math.Max(x0+radius-cx, cx-(x0+fw-radius)), 0)
		dy := math.Max(math.Max(y0+radius-cy, cy-(y0+fh-radius)), 0)
		outside := math.Hypot(dx, dy) - radius
		if cx >= x0 && cx <= x0+fw && cy >= y0 && cy <= y0+fh && dx == 0 && dy == 0 {
			inside := math.Min(math.Min(cx-x0, x0+fw-cx), math.Min(cy-y0, y0+fh-cy))
			return -inside
		}
		if cx < x0 || cx > x0+fw || cy < y0 || cy > y0+fh {
			if outside < 0 {
				return 1
			}
		}
		return outside
	}

	// Optional macOS traffic lights matching TrafficLightPosition{18, 20}.
	type dot struct {
		cx, cy  float64
		r, g, b float64
	}
	var dots []dot
	if trafficLights {
		dots = []dot{
			{x0 + 24, y0 + 24, 255, 95, 86},
			{x0 + 44, y0 + 24, 255, 189, 46},
			{x0 + 64, y0 + 24, 39, 201, 63},
		}
	}

	for y := range oh {
		for x := range ow {
			px, py := (float64(x)+0.5)/scale, (float64(y)+0.5)/scale
			d := roundedDist(px, py, 0, 0)
			cov := math.Max(0, math.Min(1, 0.5-d*scale))

			// Soft multi-layer macOS window shadow.
			dsKey := roundedDist(px, py, 0, 14)
			dsAmb := roundedDist(px, py, 0, 4)
			shA := 0.0
			if dsKey > -36 {
				shA += 0.24 * math.Exp(-math.Pow(math.Max(0, dsKey+6)/24.0, 2))
			}
			if dsAmb > -16 {
				shA += 0.12 * math.Exp(-math.Pow(math.Max(0, dsAmb+2)/10.0, 2))
			}
			if shA > 0.34 {
				shA = 0.34
			}

			var sr, sg, sb float64
			if cov > 0 {
				sx := max(0, min(w-1, x-padPx))
				sy := max(0, min(h-1, y-padPx))
				i := src.PixOffset(sx, sy)
				sr, sg, sb = float64(src.Pix[i]), float64(src.Pix[i+1]), float64(src.Pix[i+2])
				// Subtle 1px inner hairline border for crisp definition on any background.
				if d > -1.35 {
					bd := math.Max(0, math.Min(1, (d+1.35)/1.0))
					if dark {
						sr += (255 - sr) * 0.14 * bd
						sg += (255 - sg) * 0.14 * bd
						sb += (255 - sb) * 0.14 * bd
					} else {
						sr *= 1 - 0.11*bd
						sg *= 1 - 0.11*bd
						sb *= 1 - 0.11*bd
					}
				}
				// Crisp antialiased macOS traffic lights.
				for _, dt := range dots {
					dd := math.Hypot(px-dt.cx, py-dt.cy)
					if dd < 7.2 {
						dcov := math.Max(0, math.Min(1, (6.2-dd)*scale))
						sr = sr*(1-dcov) + dt.r*dcov
						sg = sg*(1-dcov) + dt.g*dcov
						sb = sb*(1-dcov) + dt.b*dcov
					}
				}
			}

			outA := cov + shA*(1-cov)
			if outA > 1e-4 {
				oi := out.PixOffset(x, y)
				// Shadow color: neutral deep slate (14, 12, 20)
				out.Pix[oi+0] = uint8(math.Round((sr*cov + 14*shA*(1-cov)) / outA))
				out.Pix[oi+1] = uint8(math.Round((sg*cov + 12*shA*(1-cov)) / outA))
				out.Pix[oi+2] = uint8(math.Round((sb*cov + 20*shA*(1-cov)) / outA))
				out.Pix[oi+3] = uint8(math.Round(outA * 255))
			}
		}
	}
	return out
}

func testPlayer() *Player {
	p := newPlayer()
	cover := neonAvenueCover()
	p.snap = Snapshot{
		TrackState: TrackState{
			VideoID: "abc", Title: "Neon Avenue", Artist: "The Night Gophers", Album: "Afterglow",
			Artwork: "https://example.com/cover.jpg", Playing: true, Position: 74, Duration: 244,
			Volume: 80, Like: "INDIFFERENT", HasNext: true, HasPrevious: true,
		},
		At:       time.Now(),
		ArtImage: cover,
		ArtColor: dominantColor(cover),
		ArtSeed:  seedColor(cover),
		HasSeed:  true,
	}
	return p
}

func TestMiniPlayerControls(t *testing.T) {
	settings = config.New(englishSettings())
	p := testPlayer()
	m := &miniPlayer{p: p, st: config.New(config.Default())}
	tt := ui.NewTester(m.view, 440, 152)
	if !tt.HasText("Neon Avenue") || !tt.HasText("The Night Gophers") {
		t.Fatalf("texts %q", tt.Texts())
	}
	if err := tt.Click("Pause"); err != nil {
		t.Fatal(err)
	}
	if p.Snapshot().Playing {
		t.Error("still playing after Pause")
	}
	if err := tt.Click("Like"); err != nil {
		t.Fatal(err)
	}
	if !p.Snapshot().Liked() {
		t.Error("not liked after Like")
	}
}

// TestMiniPlayerSnapshot writes what the mini player draws, to look at:
// GOPHONY_SNAPSHOT=<dir> go test -run Snapshot
func TestMiniPlayerSnapshot(t *testing.T) {
	dir := os.Getenv("GOPHONY_SNAPSHOT")
	if dir == "" {
		t.Skip("set GOPHONY_SNAPSHOT to a directory")
	}
	m := &miniPlayer{p: testPlayer(), st: config.New(config.Default())}
	tt := ui.NewTester(m.view, 440, 152)
	tt.SetScale(snapshotScale)
	tt.Move(200, 60)
	tt.Advance(time.Second)
	tt.Frame()
	f, err := os.Create(filepath.Join(dir, "mini.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, frameScreenshot(tt.Image(), shapeXL, 24, false, true)); err != nil {
		t.Fatal(err)
	}
}

// The desktop lyrics' plate offers colors under the pointer; a click
// colors the line and is kept.
func TestDesktopLyricsColor(t *testing.T) {
	settings = config.New(englishSettings())
	p := testPlayer()
	player = p
	d := &desktopLyrics{app: newNativeApp(p, &ytm.API{}), p: p}
	tt := ui.NewTester(d.view, desktopLyricsW, desktopLyricsH)
	tt.Move(450, 40)
	for range 20 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if err := tt.Click("Pink"); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	tt.Frame()
	if got := settings.Get().LyricsColor; got != "pink" {
		t.Fatalf("color %q", got)
	}
	// A color from before, which is gone (as "song"), shows white.
	if lyricsColor("pink") != ui.Hex("#FF8FA3") || lyricsColor("song") != ui.RGB(255, 255, 255) {
		t.Fatal("colors")
	}
}
