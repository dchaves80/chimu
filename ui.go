package main

// Piezas de interfaz: paneles con chaflán, títulos, texto que se acomoda en
// varias líneas (nunca se corta) y el fondo con scanlines.

import (
	"math"
	"strings"
	"unicode"

	rl "github.com/gen2brain/raylib-go/raylib"
)

var (
	rojoNeon = rl.Color{0xff, 0x00, 0x40, 255}
	cianNeon = rl.Color{0x00, 0xf0, 0xff, 255}
	tenue    = rl.Color{0x7a, 0x70, 0x8c, 255}
	textoUI  = rl.Color{0xd8, 0xd4, 0xe8, 255}
	fondoUI  = rl.Color{0x05, 0x00, 0x03, 255}
	panelUI  = rl.Color{0x0a, 0x04, 0x10, 235}
)

func mayus(s string) string { return strings.ToUpper(s) }

// chaflan: rectángulo con dos esquinas cortadas (arriba-izq, abajo-der).
func chaflan(x, y, w, h, c float32, fondo, borde rl.Color) {
	pts := []rl.Vector2{
		{X: x + c, Y: y}, {X: x + w, Y: y}, {X: x + w, Y: y + h - c}, {X: x + w - c, Y: y + h}, {X: x, Y: y + h}, {X: x, Y: y + c},
	}
	if fondo.A > 0 {
		cx, cy := x+w/2, y+h/2
		for i := range pts {
			j := (i + 1) % len(pts)
			rl.DrawTriangle(rl.Vector2{X: cx, Y: cy}, pts[j], pts[i], fondo)
		}
	}
	for i := range pts {
		j := (i + 1) % len(pts)
		rl.DrawLineEx(pts[i], pts[j], 1, borde)
	}
}

// panel con título y esquineros brillantes; devuelve el área interior.
func panel(f *Fuente, x, y, w, h float32, titulo string, acento rl.Color, t float32) rl.Rectangle {
	chaflan(x, y, w, h, 14, panelUI, rl.Color{acento.R, acento.G, acento.B, 90})
	// esquineros
	l := float32(22)
	g := float32(2)
	rl.DrawRectangleRec(rl.Rectangle{X: x + w - l, Y: y - 1, Width: l, Height: g}, acento)
	rl.DrawRectangleRec(rl.Rectangle{X: x + w - g + 1, Y: y - 1, Width: g, Height: l}, acento)
	rl.DrawRectangleRec(rl.Rectangle{X: x - 1, Y: y + h - g + 1, Width: l, Height: g}, acento)
	rl.DrawRectangleRec(rl.Rectangle{X: x - 1, Y: y + h - l, Width: g, Height: l}, acento)
	if titulo != "" {
		tw := f.Medir(titulo) + 26
		chaflan(x+18, y-1, tw, 25, 7, rl.Color{acento.R / 4, acento.G / 4, acento.B / 4, 255}, acento)
		f.Texto(titulo, x+31, y+2, acento)
		// marcas de "señal" a la derecha del título
		for i := 0; i < 5; i++ {
			a := uint8(60 + 40*math.Sin(float64(t*3+float32(i))))
			rl.DrawRectangle(int32(x+18+tw+10+float32(i)*7), int32(y+7), 4, 10, rl.Color{acento.R, acento.G, acento.B, a})
		}
	}
	return rl.Rectangle{X: x + 12, Y: y + 32, Width: w - 24, Height: h - 42}
}

// acomodar parte un texto en líneas que entren en el ancho; nunca corta palabras salvo que no entren solas.
func acomodar(f *Fuente, s string, ancho float32) []string {
	var out []string
	for _, parr := range strings.Split(s, "\n") {
		palabras := strings.FieldsFunc(parr, unicode.IsSpace)
		linea := ""
		for _, p := range palabras {
			prueba := p
			if linea != "" {
				prueba = linea + " " + p
			}
			if f.Medir(prueba) <= ancho {
				linea = prueba
				continue
			}
			if linea != "" {
				out = append(out, linea)
			}
			// palabra más larga que la línea: se parte
			for f.Medir(p) > ancho {
				r := []rune(p)
				n := len(r)
				for n > 1 && f.Medir(string(r[:n])) > ancho {
					n--
				}
				out = append(out, string(r[:n]))
				p = string(r[n:])
			}
			linea = p
		}
		if linea != "" {
			out = append(out, linea)
		}
	}
	return out
}

// fondo con scanlines y viñeta
func fondo(w, h int32, t float32) {
	rl.ClearBackground(fondoUI)
	rl.DrawRectangleGradientV(0, 0, w, h/2, rl.Color{20, 0, 14, 255}, fondoUI)
	for y := int32(0); y < h; y += 3 {
		rl.DrawRectangle(0, y, w, 1, rl.Color{0, 0, 0, 70})
	}
	// barrido lento
	by := int32(math.Mod(float64(t*60), float64(h+200))) - 100
	rl.DrawRectangleGradientV(0, by, w, 100, rl.Color{255, 0, 64, 0}, rl.Color{255, 0, 64, 10})
}

func iconoHerr(n string) string {
	m := map[string]string{"Bash": "⚙", "Read": "◉", "Edit": "✎", "Write": "✎", "SendMessage": "✉", "Agent": "◆",
		"Grep": "⌕", "Glob": "⌕", "ToolSearch": "⌕", "WebSearch": "⌕", "WebFetch": "⇣", "AskUserQuestion": "?"}
	if s, ok := m[n]; ok {
		return s
	}
	return "▸"
}

func colorEstadoPedido(e string) (rl.Color, string) {
	l := strings.ToLower(e)
	switch {
	case strings.HasPrefix(l, "hecho") || strings.Contains(l, "**hecho"):
		return rl.Color{0x83, 0x95, 0xa7, 255}, "✓"
	case strings.Contains(l, "verificado"):
		return rl.Color{0x1d, 0xd1, 0xa1, 255}, "●"
	case strings.Contains(l, "para verificar"):
		return rl.Color{0xfe, 0xca, 0x57, 255}, "◑"
	case strings.Contains(l, "en curso"):
		return rl.Color{0x48, 0xdb, 0xfb, 255}, "◐"
	case strings.Contains(l, "error") || strings.Contains(l, "trabado"):
		return rl.Color{0xff, 0x6b, 0x6b, 255}, "✕"
	}
	return rl.Color{0xdf, 0xe6, 0xe9, 255}, "○"
}
