package main

// Medir sobre las fotos del taller (etapa 2): no necesita a Chimu abierto.
//   chimu taller measure FOTO.png [X Y W H]
//   chimu taller compare A.png B.png [X Y W H]
// La zona va en fracciones (0–1) o en píxeles. El color medio se promedia en luz
// lineal y se dice en sRGB (#rrggbb, como los escribe el diseñador). ΔE es la
// distancia CIE76 en Lab: menos de 1 no se nota, unos 2,3 es lo mínimo que se
// nota, más de 10 es otro color.

import (
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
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
			return falla(fmt.Sprintf("the photos have different sizes (A %d×%d, B %d×%d): a lab photo takes the size of the view, "+
				"which changes with the window and the tab. Take both with the same size: chimu taller photo FILE.png --size 1280x720",
				a.Bounds().Dx(), a.Bounds().Dy(), b.Bounds().Dx(), b.Bounds().Dy()))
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
		// con qué se sacó cada una (las fotos y hojas del taller lo llevan adentro)
		na, nb := notaDePNG(args[1]), notaDePNG(args[2])
		for _, k := range []string{"env", "light"} {
			if va, vb := campoNota(na, k), campoNota(nb, k); va != "" && vb != "" && va != vb {
				fmt.Printf("WARNING the photos were taken with a different %s: A %s · B %s\n", map[string]string{"env": "environment", "light": "light"}[k], va, vb)
			}
		}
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

// ---------- variantes para la bandeja ----------

// llamarChimu: una orden al Chimu abierto, como `chimu <cmd> <args…>`, y su respuesta.
func llamarChimu(cmd string, args ...string) (string, error) {
	c, err := net.DialTimeout("unix", rutaSocket(), 2*time.Second)
	if err != nil {
		return "", fmt.Errorf("Chimu is not open")
	}
	defer c.Close()
	cwd, _ := os.Getwd()
	json.NewEncoder(c).Encode(orden{Cmd: cmd, Args: args, Quien: os.Getenv("CHIMU_ROL"), Cwd: cwd})
	c.(*net.UnixConn).CloseWrite()
	b, _ := io.ReadAll(c)
	r := strings.TrimRight(string(b), "\n")
	if strings.HasPrefix(r, "error") {
		return r, fmt.Errorf("%s", r)
	}
	return r, nil
}

// variantesCLI: `chimu taller variants K V1 V2 … [--dir DIR]`: una foto por valor (con
// todo lo demás como está), la perilla vuelve a su valor, y queda un opciones.json para
// `chimu elegir` (el valor de ahora va marcado como el que está en uso).
func variantesCLI(args []string) int {
	falla := func(s string) int { fmt.Fprintln(os.Stderr, "error: "+s); return 1 }
	dir := ""
	var pos []string
	for i := 0; i < len(args); i++ {
		if args[i] == "--dir" && i+1 < len(args) {
			dir = args[i+1]
			i++
			continue
		}
		pos = append(pos, args[i])
	}
	if len(pos) < 3 {
		return falla("variants KNOB VALUE1 VALUE2 [VALUE3…] [--dir DIR]")
	}
	k, vals := pos[0], pos[1:]
	if len(vals) > 26 {
		return falla("at most 26 values")
	}
	est, err := llamarChimu("taller", "state", "--json")
	if err != nil {
		return falla(err.Error())
	}
	var e struct {
		Abierto  bool   `json:"abierto"`
		Material string `json:"material"`
		Modelo   string `json:"modelo"`
		Luz      string `json:"luz"`
		Girar    bool   `json:"girar"`
		Perillas []struct {
			K, V string
		} `json:"perillas"`
	}
	json.Unmarshal([]byte(est), &e)
	if !e.Abierto {
		if _, err := llamarChimu("taller", "open"); err != nil {
			return falla(err.Error())
		}
		est, _ = llamarChimu("taller", "state", "--json")
		json.Unmarshal([]byte(est), &e)
	}
	antes, esta := "", false
	for _, p := range e.Perillas {
		if p.K == k {
			antes, esta = p.V, true
		}
	}
	if !esta {
		return falla("the material has no knob «" + k + "»")
	}
	if e.Girar { // la misma cámara en todas las fotos
		llamarChimu("taller", "rotate", "off")
		defer llamarChimu("taller", "rotate", "on")
	}
	if dir == "" {
		dir = filepath.Join("taller-variantes", time.Now().Format("20060102-150405")+"_"+k)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return falla(err.Error())
	}
	abs, _ := filepath.Abs(dir)
	var ops []map[string]any
	for i, v := range vals {
		letra := string(rune('A' + i))
		foto := filepath.Join(abs, strings.ToLower(letra)+".png")
		if _, err := llamarChimu("taller", "knob", k, v, "--try"); err != nil {
			llamarChimu("taller", "knob", k, antes, "--try")
			return falla(fmt.Sprintf("%s = %s: %v", k, v, err))
		}
		if _, err := llamarChimu("taller", "photo", foto); err != nil {
			llamarChimu("taller", "knob", k, antes, "--try")
			return falla(err.Error())
		}
		op := map[string]any{"letra": letra, "nombre": k + " = " + v, "imagenes": []string{filepath.Base(foto)}}
		if strings.EqualFold(strings.TrimSuffix(v, "ff"), strings.TrimSuffix(antes, "ff")) || v == antes {
			op["provisoria"] = true
		}
		ops = append(ops, op)
		fmt.Printf("%s  %s = %s  → %s\n", letra, k, v, foto)
	}
	if _, err := llamarChimu("taller", "knob", k, antes, "--try"); err != nil {
		fmt.Fprintln(os.Stderr, "warning: could not put "+k+" back to "+antes+": "+err.Error())
	}
	man := map[string]any{"titulo": fmt.Sprintf("%s · %s", nombreMaterial(e.Material), k),
		"grupos": []map[string]any{{"clave": strings.ToLower(k), "titulo": "Which " + k + "?",
			"que":      fmt.Sprintf("%s on %s, light %s. Same camera in every photo.", nombreMaterial(e.Material), nombreModelo(e.Modelo), talNombreLuz[e.Luz]),
			"opciones": ops}}}
	bs, _ := json.MarshalIndent(man, "", "  ")
	mp := filepath.Join(abs, "opciones.json")
	if err := os.WriteFile(mp, bs, 0o644); err != nil {
		return falla(err.Error())
	}
	fmt.Printf("%s is back to %s.\nTo send them to the inbox (in the background, it waits for the answer):\n  chimu elegir %s\n", k, antes, mp)
	return 0
}
