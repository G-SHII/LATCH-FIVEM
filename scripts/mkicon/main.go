// mkicon zeichnet das Latch-Icon (Schild mit Schloss) und schreibt es als .ico mit
// mehreren Größen. Jede Größe wird einzeln gerastert, damit auch 16 px scharf bleibt.
// Nur Standardbibliothek.
//
//	go run ./scripts/mkicon cmd/latch/winres/icon.ico
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

type pt struct{ x, y float64 }

// Schild aus dem Logo im HTML-Bericht (48er-Koordinaten).
func shield() []pt {
	var p []pt
	p = append(p, pt{24, 3}, pt{6, 10}, pt{6, 22})
	p = append(p, cubic(pt{6, 22}, pt{6, 33.5}, pt{13.7, 42.6}, pt{24, 45})...)
	p = append(p, cubic(pt{24, 45}, pt{34.3, 42.6}, pt{42, 33.5}, pt{42, 22})...)
	p = append(p, pt{42, 10})
	return p
}

func cubic(a, b, c, d pt) []pt {
	var out []pt
	for i := 1; i <= 32; i++ {
		t := float64(i) / 32
		u := 1 - t
		out = append(out, pt{
			u*u*u*a.x + 3*u*u*t*b.x + 3*u*t*t*c.x + t*t*t*d.x,
			u*u*u*a.y + 3*u*u*t*b.y + 3*u*t*t*c.y + t*t*t*d.y,
		})
	}
	return out
}

func inPoly(poly []pt, x, y float64) bool {
	in := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		a, b := poly[i], poly[j]
		if (a.y > y) != (b.y > y) && x < (b.x-a.x)*(y-a.y)/(b.y-a.y)+a.x {
			in = !in
		}
	}
	return in
}

func inRoundRect(x, y, x0, y0, x1, y1, r float64) bool {
	if x < x0 || x > x1 || y < y0 || y > y1 {
		return false
	}
	cx := math.Max(x0+r, math.Min(x, x1-r))
	cy := math.Max(y0+r, math.Min(y, y1-r))
	return (x-cx)*(x-cx)+(y-cy)*(y-cy) <= r*r
}

// Bügel des Schlosses: oberer Halbkreis plus zwei kurze Beine, als Linie mit Breite w.
func inShackle(x, y float64) bool {
	const cx, cy, r, w = 24.0, 17.5, 5.5, 3.2
	if y <= cy {
		d := math.Hypot(x-cx, y-cy)
		return math.Abs(d-r) <= w/2
	}
	if y <= 22 {
		return math.Abs(x-(cx-r)) <= w/2 || math.Abs(x-(cx+r)) <= w/2
	}
	return false
}

type rgba struct{ r, g, b, a float64 }

// sample liefert die Farbe an einem Punkt in 48er-Koordinaten.
func sample(sh []pt, x, y float64) rgba {
	if !inPoly(sh, x, y) {
		return rgba{}
	}
	// Verlauf Türkis oben links nach Blau unten rechts
	t := math.Max(0, math.Min(1, (x+y-9)/(42+45-9)))
	c := rgba{lerp(20, 2, t), lerp(184, 132, t), lerp(166, 199, t), 1}
	light := rgba{240, 253, 250, 1}
	dark := rgba{8, 47, 60, 1}
	if inShackle(x, y) {
		return light
	}
	if inRoundRect(x, y, 15, 21, 33, 35, 3) {
		if math.Hypot(x-24, y-27) <= 2.2 || (math.Abs(x-24) <= 0.9 && y >= 27 && y <= 31.5) {
			return dark
		}
		return light
	}
	return c
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

func render(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	sh := shield()
	const ss = 6 // Unterabtastung je Achse
	// das Schild füllt y 3..45; leicht vergrößert, damit es den Platz nutzt
	scale := 48.0 / float64(size) * 0.94
	off := 24 - 24*0.94
	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var acc rgba
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					x := (float64(px)+(float64(sx)+0.5)/ss)*scale + off
					y := (float64(py)+(float64(sy)+0.5)/ss)*scale + off
					c := sample(sh, x, y)
					acc.r += c.r * c.a
					acc.g += c.g * c.a
					acc.b += c.b * c.a
					acc.a += c.a
				}
			}
			if acc.a == 0 {
				continue
			}
			img.SetNRGBA(px, py, color.NRGBA{
				uint8(acc.r/acc.a + 0.5), uint8(acc.g/acc.a + 0.5), uint8(acc.b/acc.a + 0.5),
				uint8(acc.a/(ss*ss)*255 + 0.5),
			})
		}
	}
	return img
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: mkicon <out.ico>")
		os.Exit(2)
	}
	sizes := []int{16, 20, 24, 32, 40, 48, 64, 128, 256}
	var pngs [][]byte
	for _, s := range sizes {
		var b bytes.Buffer
		if err := png.Encode(&b, render(s)); err != nil {
			panic(err)
		}
		pngs = append(pngs, b.Bytes())
	}
	// ICO mit PNG-Einträgen (Windows Vista und neuer)
	var out bytes.Buffer
	binary.Write(&out, binary.LittleEndian, [3]uint16{0, 1, uint16(len(sizes))})
	offset := 6 + 16*len(sizes)
	for i, s := range sizes {
		d := uint8(s)
		if s >= 256 {
			d = 0
		}
		out.Write([]byte{d, d, 0, 0})
		binary.Write(&out, binary.LittleEndian, [2]uint16{1, 32})
		binary.Write(&out, binary.LittleEndian, [2]uint32{uint32(len(pngs[i])), uint32(offset)})
		offset += len(pngs[i])
	}
	for _, p := range pngs {
		out.Write(p)
	}
	if err := os.WriteFile(os.Args[1], out.Bytes(), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	// Vorschau als PNG daneben, zum Anschauen
	if f, err := os.Create(os.Args[1] + ".preview.png"); err == nil {
		png.Encode(f, render(256))
		f.Close()
	}
}
