package main

// Fuentes: varias caras (la principal y las de respaldo) a un tamaño dado.
// raylib arma un atlas fijo por fuente; acá se lleva la cuenta de qué letras
// pidió la pantalla y se rearma el atlas cuando aparece una nueva.

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"sort"

	rl "github.com/gen2brain/raylib-go/raylib"
	"golang.org/x/image/font/sfnt"
)

type cara struct {
	ruta string
	sf   *sfnt.Font
	buf  sfnt.Buffer
}

func abrirCara(ruta string) *cara {
	b, err := os.ReadFile(ruta)
	if err != nil {
		return nil
	}
	f, err := sfnt.Parse(b)
	if err != nil { // colección (.ttc): la primera cara, la misma que carga raylib
		col, err2 := sfnt.ParseCollection(b)
		if err2 != nil {
			return nil
		}
		if f, err = col.Font(0); err != nil {
			return nil
		}
	}
	return &cara{ruta: ruta, sf: f}
}

func (c *cara) cubre(r rune) bool {
	i, err := c.sf.GlyphIndex(&c.buf, r)
	return err == nil && i != 0
}

// Fuente: una familia (regular o negrita) a un tamaño, con respaldos.
type Fuente struct {
	Tam        int32
	suave      bool // filtro bilineal (si no, píxel exacto)
	caras      []*cara
	rl         []rl.Font
	cubiertas  []map[rune]bool
	pedidas    map[rune]bool
	quien      map[rune]int // rune -> índice de cara (-1: ninguna)
	pendiente  bool
	AnchoCelda float32
}

var rangosBase = [][2]rune{
	{0x20, 0x7e}, {0xa0, 0x17f}, {0x2000, 0x206f}, {0x2190, 0x21ff}, {0x2200, 0x22ff},
	{0x2300, 0x23ff}, {0x2460, 0x24ff}, {0x25a0, 0x25ff}, {0x2600, 0x26ff}, {0x2700, 0x27bf},
	{0x2800, 0x28ff}, {0x2b00, 0x2bff},
}

func NuevaFuente(tam int32, rutas ...string) *Fuente {
	return NuevaFuenteFiltro(tam, true, rutas...)
}

func NuevaFuenteFiltro(tam int32, suave bool, rutas ...string) *Fuente {
	f := &Fuente{Tam: tam, suave: suave, pedidas: map[rune]bool{}, quien: map[rune]int{}}
	for _, r := range rutas {
		if c := abrirCara(r); c != nil {
			f.caras = append(f.caras, c)
		}
	}
	for _, rg := range rangosBase {
		for r := rg[0]; r <= rg[1]; r++ {
			f.pedidas[r] = true
		}
	}
	f.rearmar()
	return f
}

func (f *Fuente) rearmar() {
	for _, v := range f.rl {
		if v.Texture.ID != 0 {
			rl.UnloadFont(v)
		}
	}
	f.rl = f.rl[:0]
	f.cubiertas = f.cubiertas[:0]
	f.quien = map[rune]int{}
	porCara := make([][]rune, len(f.caras))
	todas := make([]rune, 0, len(f.pedidas))
	for r := range f.pedidas {
		todas = append(todas, r)
	}
	sort.Slice(todas, func(i, j int) bool { return todas[i] < todas[j] })
	for _, r := range todas {
		f.quien[r] = -1
		for i, c := range f.caras {
			if c.cubre(r) {
				porCara[i] = append(porCara[i], r)
				f.quien[r] = i
				break
			}
		}
	}
	for i, c := range f.caras {
		rs := porCara[i]
		if len(rs) == 0 && i > 0 { // respaldo que no hace falta: no se carga
			f.rl = append(f.rl, rl.Font{})
			f.cubiertas = append(f.cubiertas, map[rune]bool{})
			continue
		}
		if len(rs) == 0 {
			rs = []rune{'?'}
		}
		fo := rl.LoadFontEx(c.ruta, f.Tam, rs)
		if f.suave {
			rl.SetTextureFilter(fo.Texture, rl.FilterBilinear)
		} else {
			rl.SetTextureFilter(fo.Texture, rl.FilterPoint)
		}
		f.rl = append(f.rl, fo)
		m := map[rune]bool{}
		for _, r := range rs {
			m[r] = true
		}
		f.cubiertas = append(f.cubiertas, m)
	}
	if len(f.rl) > 0 {
		f.AnchoCelda = rl.MeasureTextEx(f.rl[0], "M", float32(f.Tam), 0).X
	}
	f.pendiente = false
}

// Descargar libera los atlas de la fuente.
func (f *Fuente) Descargar() {
	for _, v := range f.rl {
		if v.Texture.ID != 0 {
			rl.UnloadFont(v)
		}
	}
	f.rl = nil
}

// Actualizar rearma el atlas si en el cuadro anterior apareció una letra nueva.
func (f *Fuente) Actualizar() {
	if f.pendiente {
		f.rearmar()
	}
}

// Letra dibuja una sola letra; devuelve false si ninguna cara la tiene.
func (f *Fuente) Letra(r rune, x, y float32, c rl.Color) bool {
	i, ok := f.quien[r]
	if !ok {
		f.pedidas[r] = true
		f.pendiente = true
		return false
	}
	if i < 0 {
		return false
	}
	rl.DrawTextCodepoint(f.rl[i], r, rl.Vector2{X: x, Y: y}, float32(f.Tam), c)
	return true
}

// Texto dibuja una cadena con el ancho de la primera cara; devuelve el ancho.
func (f *Fuente) Texto(s string, x, y float32, c rl.Color) float32 {
	x0 := x
	for _, r := range s {
		f.Letra(r, x, y, c)
		x += f.Ancho(r)
	}
	return x - x0
}

func (f *Fuente) Ancho(r rune) float32 {
	i, ok := f.quien[r]
	if !ok || i < 0 {
		return f.AnchoCelda
	}
	fo := f.rl[i]
	g := rl.GetGlyphInfo(fo, r)
	if g.AdvanceX > 0 {
		return float32(g.AdvanceX)
	}
	return f.AnchoCelda
}

func (f *Fuente) Medir(s string) float32 {
	w := float32(0)
	for _, r := range s {
		w += f.Ancho(r)
	}
	return w
}

const (
	rutaMono      = "/usr/share/fonts/TTF/JetBrainsMonoNerdFont-Regular.ttf"
	rutaMonoBold  = "/usr/share/fonts/TTF/JetBrainsMonoNerdFont-Bold.ttf"
	rutaNotoMono  = "/usr/share/fonts/noto/NotoSansMono-Regular.ttf"
	rutaSimbolos  = "/usr/share/fonts/noto/NotoSansSymbols-Regular.ttf"
	rutaSimbolos2 = "/usr/share/fonts/noto/NotoSansSymbols2-Regular.ttf"
	rutaMath      = "/usr/share/fonts/noto/NotoSansMath-Regular.ttf"
	coleccionCJK  = "/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc"
)

// rutaCJK: raylib no abre colecciones (.ttc), así que se arma una vez una
// copia con la primera fuente: su tabla de contenidos se pone al principio
// del archivo (las posiciones de las tablas son absolutas y siguen valiendo).
var rutaCJK = func() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return coleccionCJK
	}
	dst := filepath.Join(dir, "chimu", "cjk-0.otf")
	if _, err := os.Stat(dst); err == nil {
		return dst
	}
	b, err := os.ReadFile(coleccionCJK)
	if err != nil || len(b) < 16 || string(b[:4]) != "ttcf" {
		return coleccionCJK
	}
	off := int(binary.BigEndian.Uint32(b[12:16]))
	if off+12 > len(b) {
		return coleccionCJK
	}
	n := int(binary.BigEndian.Uint16(b[off+4 : off+6]))
	largo := 12 + 16*n
	if off+largo > len(b) {
		return coleccionCJK
	}
	out := append([]byte(nil), b...)
	copy(out[0:largo], b[off:off+largo])
	os.MkdirAll(filepath.Dir(dst), 0o755)
	if os.WriteFile(dst, out, 0o644) != nil {
		return coleccionCJK
	}
	return dst
}()

func fuenteMono(tam int32, negrita bool) *Fuente {
	p := rutaMono
	if negrita {
		p = rutaMonoBold
	}
	return NuevaFuente(tam, p, rutaNotoMono, rutaSimbolos, rutaSimbolos2, rutaMath, rutaCJK)
}
