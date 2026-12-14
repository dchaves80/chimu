package main

// El editor del código de un nodo (doble clic en el nodo): su GLSL, editable.
// APPLY lo deja como código propio de ese nodo (y se recompila); SAVE AS NODE lo
// guarda como un nodo nuevo del proyecto, que queda en la paleta para todos.

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type editorCodigo struct {
	nodo      string
	lineas    []string
	fila, col int
	desp      int
	nombre    *string // el nombre del nodo nuevo, mientras se escribe
	r         rl.Rectangle
	cambiado  bool
}

func (a *App) abrirEditorCodigo(id string) {
	t := a.tal
	n := t.gr.g.nodo(id)
	if n == nil {
		return
	}
	tp := t.tiposNodo()[n.Tipo]
	if tp == nil || tp.esSalida {
		return
	}
	cod := tp.Codigo
	if n.Codigo != nil {
		cod = *n.Codigo
	}
	t.lz.cod = &editorCodigo{nodo: id, lineas: strings.Split(cod, "\n")}
	t.lz.edit, t.lz.pal = nil, false
}

func (e *editorCodigo) texto() string { return strings.Join(e.lineas, "\n") }

func (a *App) teclearCodigo() {
	t := a.tal
	e := t.lz.cod
	ctrl := rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl)
	if e.nombre != nil { // el nombre del nodo nuevo
		for r := rl.GetCharPressed(); r != 0; r = rl.GetCharPressed() {
			*e.nombre += string(r)
		}
		if pulsada(rl.KeyBackspace) && len(*e.nombre) > 0 {
			*e.nombre = (*e.nombre)[:len(*e.nombre)-1]
		}
		if rl.IsKeyPressed(rl.KeyEscape) {
			e.nombre = nil
		} else if rl.IsKeyPressed(rl.KeyEnter) || rl.IsKeyPressed(rl.KeyKpEnter) {
			if err := a.guardarComoNodo(e.nodo, *e.nombre, e.texto()); err != nil {
				t.anotar("ERROR " + err.Error())
			} else {
				t.lz.cod = nil
			}
		}
		return
	}
	if rl.IsKeyPressed(rl.KeyEscape) {
		t.lz.cod = nil
		return
	}
	if ctrl && rl.IsKeyPressed(rl.KeyS) || ctrl && rl.IsKeyPressed(rl.KeyEnter) {
		a.aplicarCodigo()
		return
	}
	if ctrl && rl.IsKeyPressed(rl.KeyV) {
		for i, l := range strings.Split(strings.ReplaceAll(rl.GetClipboardText(), "\r", ""), "\n") {
			if i > 0 {
				e.nuevaLinea()
			}
			e.insertar(strings.ReplaceAll(l, "\t", "    "))
		}
	}
	for r := rl.GetCharPressed(); r != 0; r = rl.GetCharPressed() {
		if !ctrl {
			e.insertar(string(r))
		}
	}
	l := []rune(e.lineas[e.fila])
	switch {
	case pulsada(rl.KeyEnter) || pulsada(rl.KeyKpEnter):
		e.nuevaLinea()
	case pulsada(rl.KeyTab):
		e.insertar("    ")
	case pulsada(rl.KeyBackspace):
		if e.col > 0 {
			e.lineas[e.fila] = string(l[:e.col-1]) + string(l[e.col:])
			e.col--
		} else if e.fila > 0 {
			ant := []rune(e.lineas[e.fila-1])
			e.lineas[e.fila-1] = string(ant) + string(l)
			e.lineas = append(e.lineas[:e.fila], e.lineas[e.fila+1:]...)
			e.fila--
			e.col = len(ant)
		}
		e.cambiado = true
	case pulsada(rl.KeyDelete):
		if e.col < len(l) {
			e.lineas[e.fila] = string(l[:e.col]) + string(l[e.col+1:])
		} else if e.fila < len(e.lineas)-1 {
			e.lineas[e.fila] += e.lineas[e.fila+1]
			e.lineas = append(e.lineas[:e.fila+1], e.lineas[e.fila+2:]...)
		}
		e.cambiado = true
	case pulsada(rl.KeyLeft):
		if e.col > 0 {
			e.col--
		} else if e.fila > 0 {
			e.fila--
			e.col = len([]rune(e.lineas[e.fila]))
		}
	case pulsada(rl.KeyRight):
		if e.col < len(l) {
			e.col++
		} else if e.fila < len(e.lineas)-1 {
			e.fila++
			e.col = 0
		}
	case pulsada(rl.KeyUp):
		if e.fila > 0 {
			e.fila--
		}
	case pulsada(rl.KeyDown):
		if e.fila < len(e.lineas)-1 {
			e.fila++
		}
	case pulsada(rl.KeyHome):
		e.col = 0
	case pulsada(rl.KeyEnd):
		e.col = len(l)
	}
	e.col = min(e.col, len([]rune(e.lineas[e.fila])))
}

func (e *editorCodigo) insertar(s string) {
	l := []rune(e.lineas[e.fila])
	e.lineas[e.fila] = string(l[:e.col]) + s + string(l[e.col:])
	e.col += len([]rune(s))
	e.cambiado = true
}

func (e *editorCodigo) nuevaLinea() {
	l := []rune(e.lineas[e.fila])
	sangria := len(l) - len([]rune(strings.TrimLeft(string(l), " ")))
	resto := strings.Repeat(" ", min(sangria, e.col)) + string(l[e.col:])
	e.lineas[e.fila] = string(l[:e.col])
	e.lineas = append(e.lineas[:e.fila+1], append([]string{resto}, e.lineas[e.fila+1:]...)...)
	e.fila++
	e.col = min(sangria, e.col)
	e.cambiado = true
}

func (a *App) aplicarCodigo() {
	t := a.tal
	e := t.lz.cod
	if err := a.codigoNodo(e.nodo, e.texto()); err != nil {
		t.anotar("ERROR " + err.Error())
		return
	}
	e.cambiado = false
}

// guardarComoNodo: un tipo de nodo nuevo en el proyecto (<raíz>/taller/nodos), con este código; el nodo pasa a serlo.
func (a *App) guardarComoNodo(id, nombre, cod string) error {
	t := a.tal
	nombre = strings.TrimSpace(nombre)
	if nombre == "" {
		return fmt.Errorf("the new node needs a name")
	}
	n := t.gr.g.nodo(id)
	if n == nil {
		return fmt.Errorf("there is no node %s", id)
	}
	tp := t.tiposNodo()[n.Tipo]
	archivo := strings.ToLower(strings.Join(strings.FieldsFunc(nombre, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9')
	}), "_"))
	if archivo == "" {
		return fmt.Errorf("«%s» needs some letters or digits", nombre)
	}
	if t.tiposNodo()[archivo] != nil {
		return fmt.Errorf("there is already a node «%s»", archivo)
	}
	nuevo := *tp
	nuevo.Nombre, nuevo.Grupo, nuevo.Codigo = nombre, "Mine", strings.TrimRight(cod, "\n ")
	nuevo.Acerca = strings.TrimSpace(tp.Acerca + " (made from " + tp.Nombre + ")")
	dir := filepath.Join(t.raiz, "taller", "nodos")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	ruta := filepath.Join(dir, archivo+".nodo")
	if err := os.WriteFile(ruta, []byte(nuevo.textoNodo()), 0o644); err != nil {
		return err
	}
	t.gr.tipos = nil // se vuelven a leer, con el nuevo
	n.Tipo, n.Codigo = archivo, nil
	rel, _ := filepath.Rel(t.raiz, ruta)
	a.cambioGrafo(fmt.Sprintf("new node «%s» (%s), in the palette", nombre, rel))
	return nil
}

// textoNodo: un tipo de nodo como archivo .nodo.
func (tp *TipoNodo) textoNodo() string {
	var b strings.Builder
	fmt.Fprintf(&b, "name: %s\n", tp.Nombre)
	if tp.Acerca != "" {
		fmt.Fprintf(&b, "about: %s\n", tp.Acerca)
	}
	if tp.Grupo != "" {
		fmt.Fprintf(&b, "group: %s\n", tp.Grupo)
	}
	for _, x := range []struct {
		cual string
		ps   []Puerto
	}{{"in", tp.Entran}, {"param", tp.Params}, {"out", tp.Salen}} {
		for _, p := range x.ps {
			fmt.Fprintf(&b, "%s %s %s", x.cual, p.Tipo, p.Nombre)
			if p.Def != "" {
				fmt.Fprintf(&b, " = %s", p.Def)
			}
			b.WriteString("\n")
		}
	}
	if tp.Global != "" {
		b.WriteString("global\n" + tp.Global + "\n")
	}
	b.WriteString("code\n" + tp.Codigo + "\n")
	return b.String()
}

// dibujarEditorCodigo: el editor, encima del lienzo.
func (a *App) dibujarEditorCodigo(r rl.Rectangle) {
	t := a.tal
	if t == nil || t.lz.cod == nil || t.gr.g == nil {
		return
	}
	e := t.lz.cod
	n := t.gr.g.nodo(e.nodo)
	if n == nil {
		t.lz.cod = nil
		return
	}
	tp := t.tiposNodo()[n.Tipo]
	w, h := float32(math.Min(900, float64(r.Width-40))), float32(math.Min(620, float64(r.Height-40)))
	x, y := r.X+(r.Width-w)/2, r.Y+(r.Height-h)/2
	e.r = rl.Rectangle{X: x, Y: y, Width: w, Height: h}
	rl.DrawRectangleRec(r, rl.Color{0, 0, 0, 150})
	col := colorDeGrupo(tp.Grupo)
	chaflan(x, y, w, h, 10, rl.Color{8, 6, 14, 252}, col)
	a.fUI.Texto(fmt.Sprintf("%s · %s · ITS CODE", e.nodo, strings.ToUpper(tp.Nombre)), x+16, y+10, col)
	// lo que el código puede usar
	var ins, outs []string
	for _, p := range tp.Entran {
		ins = append(ins, p.Tipo+" "+p.Nombre)
	}
	for _, p := range tp.Params {
		ins = append(ins, tipoGLSL(p.Tipo)+" "+p.Nombre+" (knob)")
	}
	for _, p := range tp.Salen {
		outs = append(outs, p.Tipo+" "+p.Nombre)
	}
	a.fUIc.Texto(recortar(a.fUIc, "reads: "+strings.Join(ins, ", ")+" · TIME UV NORMAL VIEW POSITION", w-32), x+16, y+42, tenue)
	a.fUIc.Texto(recortar(a.fUIc, "writes: "+strings.Join(outs, ", "), w-32), x+16, y+62, tenue)
	// el texto
	area := rl.Rectangle{X: x + 16, Y: y + 92, Width: w - 32, Height: h - 150}
	rl.DrawRectangleRec(area, rl.Color{0, 0, 0, 255})
	alto := int(area.Height / 20)
	if e.fila < e.desp {
		e.desp = e.fila
	}
	if e.fila >= e.desp+alto {
		e.desp = e.fila - alto + 1
	}
	cw := a.fUIc.Medir("M")
	for i := e.desp; i < len(e.lineas) && i < e.desp+alto; i++ {
		ly := area.Y + 4 + float32(i-e.desp)*20
		a.fUIc.Texto(fmt.Sprintf("%3d", i+1), area.X+4, ly, rl.Color{0x7a, 0x70, 0x8c, 140})
		a.fUIc.Texto(e.lineas[i], area.X+44, ly, textoUI)
		if i == e.fila && int(a.t*2)%2 == 0 {
			cx := area.X + 44 + a.fUIc.Medir(string([]rune(e.lineas[i])[:e.col]))
			_ = cw
			rl.DrawRectangle(int32(cx), int32(ly), 2, 18, ambarUI)
		}
	}
	// clic en el texto: el cursor ahí
	m := rl.GetMousePosition()
	if rl.IsMouseButtonPressed(rl.MouseButtonLeft) && rl.CheckCollisionPointRec(m, area) {
		f := e.desp + int((m.Y-area.Y-4)/20)
		if f >= 0 && f < len(e.lineas) {
			e.fila = f
			rs := []rune(e.lineas[f])
			e.col = len(rs)
			for c := 0; c <= len(rs); c++ {
				if area.X+44+a.fUIc.Medir(string(rs[:c])) > m.X {
					e.col = max(0, c-1)
					break
				}
			}
		}
	}
	// los botones
	by := y + h - 46
	bx := x + 16
	boton := func(s string, c rl.Color) bool {
		bw := a.fUIc.Medir(s) + 28
		b := rl.Rectangle{X: bx, Y: by, Width: bw, Height: 30}
		bx += bw + 10
		enc := rl.CheckCollisionPointRec(m, b)
		f := rl.Color{c.R / 8, c.G / 8, c.B / 8, 255}
		if enc {
			f = rl.Color{c.R / 4, c.G / 4, c.B / 4, 255}
		}
		chaflan(b.X, b.Y, b.Width, b.Height, 6, f, c)
		a.fUIc.Texto(s, b.X+14, b.Y+5, textoUI)
		return enc && rl.IsMouseButtonPressed(rl.MouseButtonLeft)
	}
	if e.nombre != nil {
		cur := ""
		if int(a.t*2)%2 == 0 {
			cur = "▏"
		}
		a.fUIc.Texto("name of the new node, Enter: "+*e.nombre+cur, bx, by+5, ambarUI)
		return
	}
	if boton("APPLY  (Ctrl+S)", verdeUI) {
		a.aplicarCodigo()
	}
	if tp.Mano == nil && boton("SAVE AS NEW NODE…", ambarUI) {
		s := ""
		e.nombre = &s
	}
	if n.Codigo != nil && boton("BACK TO "+strings.ToUpper(tp.Nombre)+"'S CODE", tenue) {
		if err := a.codigoNodo(e.nodo, ""); err == nil {
			e.lineas = strings.Split(tp.Codigo, "\n")
			e.fila, e.col = 0, 0
		}
	}
	if boton("CLOSE  (Esc)", tenue) {
		t.lz.cod = nil
	}
	if e.cambiado {
		a.fUIc.Texto("not applied", x+w-120, by+5, ambarUI)
	} else if t.msg != "" && t.gr.errNodo == e.nodo {
		a.fUIc.Texto(recortar(a.fUIc, t.msg, w-bx+x-30), bx, by+5, rojoNeon)
	}
}
