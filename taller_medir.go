package main

// Medir sobre las fotos del taller (etapa 2): no necesita a Chimu abierto.
//   chimu taller measure FOTO.png [X Y W H]
//   chimu taller compare A.png B.png [X Y W H]
// La zona va en fracciones (0–1) o en píxeles. El color medio se promedia en luz
// lineal y se dice en sRGB (#rrggbb, como los escribe el diseñador). ΔE es la
// distancia CIE76 en Lab: menos de 1 no se nota, unos 2,3 es lo mínimo que se
// nota, más de 10 es otro color.

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"strconv"
)

type zona struct{ x0, y0, x1, y1 int }

func leerImagen(p string) (image.Image, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	return img, err
}

// zonaDe: X Y W H en fracciones si todos son ≤ 1, si no en píxeles; sin nada, la imagen entera.
func zonaDe(b image.Rectangle, args []string) (zona, error) {
	z := zona{b.Min.X, b.Min.Y, b.Max.X, b.Max.Y}
	if len(args) == 0 {
		return z, nil
	}
	if len(args) != 4 {
		return z, fmt.Errorf("the zone is X Y W H (fractions 0–1 or pixels)")
	}
	var f [4]float64
	frac := true
	for i, a := range args {
		v, err := strconv.ParseFloat(a, 64)
		if err != nil || v < 0 {
			return z, fmt.Errorf("the zone is X Y W H (fractions 0–1 or pixels): «%s»", a)
		}
		f[i] = v
		frac = frac && v <= 1
	}
	if frac {
		w, h := float64(b.Dx()), float64(b.Dy())
		f = [4]float64{f[0] * w, f[1] * h, f[2] * w, f[3] * h}
	}
	z = zona{b.Min.X + int(f[0]), b.Min.Y + int(f[1]), b.Min.X + int(f[0]+f[2]), b.Min.Y + int(f[1]+f[3])}
	z.x1, z.y1 = min(z.x1, b.Max.X), min(z.y1, b.Max.Y)
	if z.x1 <= z.x0 || z.y1 <= z.y0 {
		return z, fmt.Errorf("the zone is empty or outside the image (%d×%d)", b.Dx(), b.Dy())
	}
	return z, nil
}

func aLineal(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func aSRGB(c float64) float64 {
	if c <= 0.0031308 {
		return c * 12.92
	}
	return 1.055*math.Pow(c, 1/2.4) - 0.055
}

// lab: de RGB lineal a CIE Lab (D65).
func lab(r, g, b float64) [3]float64 {
	x := (0.4124*r + 0.3576*g + 0.1805*b) / 0.95047
	y := 0.2126*r + 0.7152*g + 0.0722*b
	z := (0.0193*r + 0.1192*g + 0.9505*b) / 1.08883
	f := func(t float64) float64 {
		if t > 216.0/24389 {
			return math.Cbrt(t)
		}
		return (24389.0/27*t + 16) / 116
	}
	fx, fy, fz := f(x), f(y), f(z)
	return [3]float64{116*fy - 16, 500 * (fx - fy), 200 * (fy - fz)}
}

func deltaE(a, b [3]float64) float64 {
	return math.Sqrt((a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2]))
}

func linealEn(img image.Image, x, y int) (float64, float64, float64) {
	r, g, b, _ := img.At(x, y).RGBA()
	return aLineal(float64(r) / 65535), aLineal(float64(g) / 65535), aLineal(float64(b) / 65535)
}

type medida struct {
	r, g, b  float64 // medio, lineal
	lab      [3]float64
	pix      int
	luzMax   float64 // el píxel más brillante (luminancia lineal)
	quemados int     // píxeles con algún canal al máximo
}

func medir(img image.Image, z zona) medida {
	var m medida
	for y := z.y0; y < z.y1; y++ {
		for x := z.x0; x < z.x1; x++ {
			r, g, b := linealEn(img, x, y)
			m.r, m.g, m.b = m.r+r, m.g+g, m.b+b
			if l := 0.2126*r + 0.7152*g + 0.0722*b; l > m.luzMax {
				m.luzMax = l
			}
			if r >= 0.999 || g >= 0.999 || b >= 0.999 {
				m.quemados++
			}
			m.pix++
		}
	}
	n := float64(m.pix)
	m.r, m.g, m.b = m.r/n, m.g/n, m.b/n
	m.lab = lab(m.r, m.g, m.b)
	return m
}

func (m medida) hex() string {
	c := func(v float64) int { return int(math.Round(math.Max(0, math.Min(1, aSRGB(v))) * 255)) }
	return fmt.Sprintf("#%02x%02x%02x", c(m.r), c(m.g), c(m.b))
}

func (m medida) texto(z zona) string {
	return fmt.Sprintf("zone %d,%d %d×%d (%d px) · mean %s · L* %.1f · brightest pixel %.0f%% · clipped %.1f%%",
		z.x0, z.y0, z.x1-z.x0, z.y1-z.y0, m.pix, m.hex(), m.lab[0], m.luzMax*100, 100*float64(m.quemados)/float64(m.pix))
}

func medirCLI(args []string) int {
	falla := func(s string) int { fmt.Fprintln(os.Stderr, "error: "+s); return 1 }
	switch args[0] {
	case "measure", "medir":
		if len(args) < 2 {
			return falla("measure FILE.png [X Y W H]")
		}
		img, err := leerImagen(args[1])
		if err != nil {
			return falla(err.Error())
		}
		z, err := zonaDe(img.Bounds(), args[2:])
		if err != nil {
			return falla(err.Error())
		}
		fmt.Println(medir(img, z).texto(z))
	case "compare", "comparar":
		if len(args) < 3 {
			return falla("compare A.png B.png [X Y W H]")
		}
		a, err := leerImagen(args[1])
		if err != nil {
			return falla(err.Error())
		}
		b, err := leerImagen(args[2])
		if err != nil {
			return falla(err.Error())
		}
		if a.Bounds().Size() != b.Bounds().Size() {
			return falla(fmt.Sprintf("the photos have different sizes (%v and %v)", a.Bounds().Size(), b.Bounds().Size()))
		}
		z, err := zonaDe(a.Bounds(), args[3:])
		if err != nil {
			return falla(err.Error())
		}
		ma, mb := medir(a, z), medir(b, z)
		// píxel a píxel: cuántos cambian de forma visible (ΔE > 2,3) y cuánto, el que más
		dif, peor := 0, 0.0
		for y := z.y0; y < z.y1; y++ {
			for x := z.x0; x < z.x1; x++ {
				ra, ga, ba := linealEn(a, x, y)
				rb, gb, bb := linealEn(b, x-a.Bounds().Min.X+b.Bounds().Min.X, y-a.Bounds().Min.Y+b.Bounds().Min.Y)
				d := deltaE(lab(ra, ga, ba), lab(rb, gb, bb))
				if d > 2.3 {
					dif++
				}
				peor = math.Max(peor, d)
			}
		}
		d := deltaE(ma.lab, mb.lab)
		fmt.Printf("A: %s\nB: %s\nΔE of the means: %.2f (%s) · pixels that visibly change: %.1f%% · largest ΔE: %.1f\n",
			ma.texto(z), mb.texto(z), d, juicioDE(d), 100*float64(dif)/float64(ma.pix), peor)
	}
	return 0
}

func juicioDE(d float64) string {
	switch {
	case d < 1:
		return "not noticeable"
	case d < 2.3:
		return "barely noticeable"
	case d < 5:
		return "noticeable side by side"
	case d < 10:
		return "clearly different"
	}
	return "another color"
}
