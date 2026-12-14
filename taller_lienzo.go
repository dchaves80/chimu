package main

// El lienzo de nodos (etapa 3): el grafo abierto, dibujado con cajas y cables.
// Arrastrar el título mueve un nodo; de una salida a una entrada, un cable; un
// clic en una entrada con cable lo suelta (y se lo puede llevar a otra); un clic
// en un valor lo escribe; doble clic en un nodo abre su código; Supr lo borra.
// Arrastrar el fondo mueve el lienzo; clic derecho en el fondo, la paleta.
// Arriba a la derecha, la vista del material, chica, en vivo.

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type estadoLienzo struct {
	modo       string // "view", "graph" o "code"
	ox, oy     float32
	zoom       float32    // 1: tamaño real; la rueda acerca y aleja (0 vale 1)
	encuadrar  bool       // en el próximo cuadro: que entre todo el grafo
	raton      rl.Vector2 // el mouse en coordenadas del lienzo (con el zoom)
	sel        string
	moviendo   string
	movDX      float32
	movDY      float32
	paneo      *rl.Vector2
	cableDe    string // «n2.result»: arrastrando un cable desde esa salida
	pal        bool   // la paleta abierta
	palX, palY float32
	palMundo   rl.Vector2
	palFiltro  string
	palRect    rl.Rectangle
	edit       *edicionValor
	cod        *editorCodigo
	nombre     *string // el nombre de un grafo nuevo, mientras se escribe
	ultClic    float64
	ultNodo    string
	codDesp    int
	puertos    map[string]rl.Vector2 // «n2.result» / «n4.a» → su lugar en pantalla
	cajas      map[string]rl.Rectangle
}

type edicionValor struct {
	nodo, k, buf string
	r            rl.Rectangle
}

const (
	lzAncho = float32(200)
	lzCab   = float32(28)
	lzFila  = float32(24)
)

var colorGrupo = map[string]rl.Color{
	"Knobs": {0xb0, 0x6c, 0xff, 255}, "Inputs": {0x00, 0xf0, 0xff, 255}, "Effects": {0xff, 0x5c, 0xc8, 255},
	"Math": {0x5c, 0xa8, 0xff, 255}, "Code": {0xfe, 0xca, 0x57, 255}, "Output": {0x00, 0xff, 0x66, 255},
}

func colorDeGrupo(g string) rl.Color {
	if c, ok := colorGrupo[g]; ok {
		return c
	}
	return rl.Color{0xff, 0x9f, 0x43, 255} // los del proyecto
}

// pestañasVista: VIEW · GRAPH · CODE, arriba de la vista. Devuelve el rectángulo que queda.
func (a *App) pestañasVista(r rl.Rectangle) rl.Rectangle {
	t := a.tal
	if t == nil || t.mod.Build == "" {
		return r
	}
	lz := &t.lz
	if lz.modo == "" {
		lz.modo = "view"
	}
	x := r.X
	for _, p := range []struct{ m, s string }{{"view", "◆ VIEW"}, {"graph", "⬡ GRAPH"}, {"code", "‹› CODE"}} {
		w := a.fUIc.Medir(p.s) + 24
		if a.chipTaller(x, r.Y, w, p.s, lz.modo == p.m, ambarUI) {
			lz.modo = p.m
		}
		x += w + 6
	}
	if g := t.gr.g; g != nil {
		s := g.Nombre
		c := verdeUI
		if t.gr.sucio {
			s += " · not saved"
			c = ambarUI
		}
		x += 10
		x += a.fUIc.Texto(s, x, r.Y+4, c) + 12
		if t.gr.sucio && a.chipTaller(x, r.Y, a.fUIc.Medir("▼ SAVE IN GAME")+24, "▼ SAVE IN GAME", false, verdeUI) {
			if _, err := a.guardarGrafo(); err != nil {
				t.anotar("ERROR " + err.Error())
			}
		}
		if lz.modo == "graph" {
			bw := a.fUIc.Medir("+ NODE  ▾") + 24
			if a.chipTaller(r.X+r.Width-bw, r.Y, bw, "+ NODE  ▾", lz.pal, ambarUI) {
				a.abrirPaleta(r.X+r.Width-420, r.Y+32, rl.Vector2{X: lz.ox + 80, Y: lz.oy + 80})
			}
		}
	}
	return rl.Rectangle{X: r.X, Y: r.Y + 34, Width: r.Width, Height: r.Height - 34}
}

// lienzo: el centro en modo GRAPH.
func (a *App) lienzo(r rl.Rectangle) {
	t := a.tal
	lz := &t.lz
	rl.DrawRectangleRec(r, rl.Color{6, 5, 10, 255})
	if t.gr.g == nil {
		a.sinGrafo(r)
		return
	}
	// a la derecha, una columna: la vista del material en vivo y el nodo elegido; el resto, el lienzo
	pw := float32(math.Min(340, float64(r.Width)*0.3))
	col := rl.Rectangle{X: r.X + r.Width - pw, Y: r.Y, Width: pw, Height: r.Height}
	r.Width -= pw + 10
	pv := rl.Rectangle{X: col.X, Y: col.Y, Width: pw, Height: pw * 1.05}
	defer a.columnaNodo(rl.Rectangle{X: col.X, Y: pv.Y + pv.Height + 12, Width: pw, Height: col.Height - pv.Height - 12})
	// la cuadrícula
	g := t.gr.g
	tipos := t.tiposNodo()
	if lz.encuadrar {
		lz.encuadrar = false
		a.encuadrarGrafo(r, tipos)
	}
	z := lz.zoomDe()
	cam := rl.Camera2D{Offset: rl.Vector2{X: r.X, Y: r.Y}, Target: rl.Vector2{X: r.X, Y: r.Y}, Zoom: z}
	lz.raton = rl.GetScreenToWorld2D(rl.GetMousePosition(), cam)
	rl.BeginScissorMode(int32(r.X), int32(r.Y), int32(r.Width), int32(r.Height))
	rl.BeginMode2D(cam)
	paso := float32(40)
	rw, rh := r.Width/z, r.Height/z
	for gx := float32(math.Mod(float64(-lz.ox), float64(paso))); gx < rw; gx += paso {
		rl.DrawLine(int32(r.X+gx), int32(r.Y), int32(r.X+gx), int32(r.Y+rh), rl.Color{0x20, 0x18, 0x30, 255})
	}
	for gy := float32(math.Mod(float64(-lz.oy), float64(paso))); gy < rh; gy += paso {
		rl.DrawLine(int32(r.X), int32(r.Y+gy), int32(r.X+rw), int32(r.Y+gy), rl.Color{0x20, 0x18, 0x30, 255})
	}
	lz.puertos, lz.cajas = map[string]rl.Vector2{}, map[string]rl.Rectangle{}
	// primero las cajas (calcula los puertos), después los cables encima del fondo y debajo de… las cajas de nuevo
	for i := range g.Nodos {
		a.medirNodo(r, &g.Nodos[i], tipos)
	}
	for _, c := range g.Cables {
		p1, ok1 := lz.puertos[c.De]
		p2, ok2 := lz.puertos[c.A]
		if ok1 && ok2 {
			col := rl.Color{0xb0, 0x6c, 0xff, 200}
			if dn, _ := partir(c.De); dn == lz.sel {
				col = ambarUI
			}
			rl.DrawLineBezier(p1, p2, 2.5, col)
		}
	}
	mouse := lz.raton
	if lz.cableDe != "" {
		if p1, ok := lz.puertos[lz.cableDe]; ok {
			rl.DrawLineBezier(p1, mouse, 2.5, ambarUI)
		}
	}
	for i := range g.Nodos {
		a.dibujarNodo(&g.Nodos[i], tipos)
	}
	rl.EndMode2D()
	rl.EndScissorMode()
	if z != 1 {
		a.fUIc.Texto(fmt.Sprintf("%d%%", int(z*100+0.5)), r.X+r.Width-52, r.Y+6, tenue)
	}

	// la vista del material, en vivo
	chaflan(pv.X-2, pv.Y-2, pv.Width+4, pv.Height+4, 8, rl.Color{0, 0, 0, 255}, rl.Color{0xb0, 0x6c, 0xff, 120})
	a.vistaTaller(pv)
	ayuda := "right-click: add node · drag title: move · output → input: wire · click input: unwire · click value: type · double-click: its code · Del: delete · drag the background: pan · wheel: zoom · F: fit"
	ls := acomodar(a.fUIc, ayuda, r.Width-20)
	for i, l := range ls {
		a.fUIc.Texto(l, r.X+10, r.Y+r.Height-float32(len(ls)-i)*22-4, rl.Color{0x7a, 0x70, 0x8c, 150})
	}
	if t.gr.err != "" {
		for i, l := range acomodar(a.fUIc, "GRAPH: "+t.gr.err, r.Width-20) {
			a.fUIc.Texto(l, r.X+10, r.Y+8+float32(i)*22, rojoNeon)
		}
	} else if t.msg != "" && t.gr.errNodo != "" {
		for i, l := range acomodar(a.fUIc, t.msg, r.Width-20) {
			a.fUIc.Texto(l, r.X+10, r.Y+8+float32(i)*22, rojoNeon)
		}
	}
	a.ratonLienzo(r, pv)
}

// sinGrafo: el lienzo sin grafo: los del módulo para abrir, y uno nuevo.
func (a *App) sinGrafo(r rl.Rectangle) {
	t := a.tal
	lz := &t.lz
	x, y := r.X+40, r.Y+40
	a.fUI.Texto("MATERIALS MADE OF NODES", x, y, ambarUI)
	y += 40
	a.fUIc.Texto("Open one of this module's graphs, or start a new one. Every change recompiles at once,", x, y, tenue)
	a.fUIc.Texto("in a working copy outside the game; SAVE IN GAME writes the material into the project.", x, y+22, tenue)
	y += 66
	for _, gn := range t.grafosDe() {
		if a.chipTaller(x, y, 300, "⬡ "+gn, false, ambarUI) {
			if err := a.abrirGrafo(gn, false); err != nil {
				t.anotar("ERROR " + err.Error())
			}
		}
		y += 32
	}
	// a la derecha: los materiales escritos a mano, para abrir uno como un nodo
	if ms := t.materialesAMano(); len(ms) > 0 && r.Width > 760 {
		mx, my := x+380, r.Y+146
		a.fUIc.Texto("HAND-WRITTEN → AS ONE NODE", mx, my, tenue)
		my += 28
		for _, m := range ms {
			nom := strings.TrimSuffix(filepath.Base(m), ".j3md")
			if a.chipTaller(mx, my, 300, "‹› "+nom, false, colorGrupo["Code"]) {
				if err := a.grafoDeMano(m, ""); err != nil {
					t.anotar("ERROR " + err.Error())
				}
			}
			my += 32
		}
	}
	y += 10
	a.fUIc.Texto("EXAMPLES FROM CHIMU", x, y, tenue)
	y += 28
	for _, gn := range ejemplosDeGrafo() {
		if a.chipTaller(x, y, 300, "✦ "+gn, false, cianNeon) {
			if err := a.abrirGrafo(gn, false); err != nil {
				t.anotar("ERROR " + err.Error())
			}
		}
		y += 32
	}
	y += 10
	if lz.nombre == nil {
		if a.chipTaller(x, y, 300, "+ NEW GRAPH", false, verdeUI) {
			s := ""
			lz.nombre = &s
		}
		return
	}
	a.fUIc.Texto("name (letters, digits, _), Enter:", x, y+4, tenue)
	caja := rl.Rectangle{X: x + 260, Y: y, Width: 280, Height: 26}
	chaflan(caja.X, caja.Y, caja.Width, caja.Height, 5, rl.Color{0, 0, 0, 255}, ambarUI)
	cur := ""
	if int(a.t*2)%2 == 0 {
		cur = "▏"
	}
	a.fUIc.Texto(*lz.nombre+cur, caja.X+8, caja.Y+3, textoUI)
}

// alto de un nodo: el título, las salidas (a la derecha) y debajo las entradas y perillas (a la izquierda).
func altoNodo(tp *TipoNodo) float32 {
	n := len(tp.Entran) + len(tp.Params) + len(tp.Salen)
	h := lzCab + float32(max(n, 1))*lzFila + 8
	if tieneMini(tp) {
		h += lzMini
	}
	return h
}

func (a *App) medirNodo(r rl.Rectangle, n *NodoGrafo, tipos map[string]*TipoNodo) {
	lz := &a.tal.lz
	tp := tipos[n.Tipo]
	if tp == nil {
		return
	}
	x, y := r.X+n.X-lz.ox, r.Y+n.Y-lz.oy
	h := altoNodo(tp)
	lz.cajas[n.ID] = rl.Rectangle{X: x, Y: y, Width: lzAncho, Height: h}
	for i, p := range tp.Entran {
		lz.puertos[n.ID+"."+p.Nombre] = rl.Vector2{X: x, Y: y + lzCab + float32(len(tp.Salen)+i)*lzFila + lzFila/2}
	}
	for i, p := range tp.Salen {
		lz.puertos[n.ID+"."+p.Nombre] = rl.Vector2{X: x + lzAncho, Y: y + lzCab + float32(i)*lzFila + lzFila/2}
	}
}

func (a *App) dibujarNodo(n *NodoGrafo, tipos map[string]*TipoNodo) {
	t := a.tal
	lz := &t.lz
	tp := tipos[n.Tipo]
	b, ok := lz.cajas[n.ID]
	if tp == nil || !ok {
		return
	}
	col := colorDeGrupo(tp.Grupo)
	borde := rl.Color{col.R, col.G, col.B, 110}
	if n.ID == lz.sel {
		borde = col
	}
	if n.ID == t.gr.errNodo && t.msg != "" {
		borde = rojoNeon
	}
	chaflan(b.X, b.Y, b.Width, b.Height, 7, rl.Color{12, 10, 20, 245}, borde)
	a.dibujarMini(n, tp, b)
	rl.DrawRectangle(int32(b.X+7), int32(b.Y+1), int32(b.Width-8), int32(lzCab-2), rl.Color{col.R / 5, col.G / 5, col.B / 5, 255})
	tit := tp.Nombre
	if n.Nombre != "" { // su nombre propio, y el tipo más chico al lado (en el mismo renglón: no cambia el alto)
		tit = n.Nombre + " · " + tp.Nombre
	}
	if n.Codigo != nil {
		tit += " ✎"
	}
	a.fUIc.Texto(recortar(a.fUIc, tit, b.Width-60), b.X+10, b.Y+3, col)
	a.fUIc.Texto(n.ID, b.X+b.Width-a.fUIc.Medir(n.ID)-8, b.Y+3, rl.Color{0x7a, 0x70, 0x8c, 160})
	y := b.Y + lzCab + float32(len(tp.Salen))*lzFila
	// entradas: el puerto, el nombre y, sin cable, su valor
	for _, p := range tp.Entran {
		k := n.ID + "." + p.Nombre
		pp := lz.puertos[k]
		conCable := t.gr.g.llega(k)
		pc := rl.Color{0x7a, 0x70, 0x8c, 255}
		if conCable {
			pc = rl.Color{0xb0, 0x6c, 0xff, 255}
		}
		rl.DrawCircleV(pp, 5, pc)
		a.fUIc.Texto(p.Nombre, b.X+12, y+2, textoUI)
		if !conCable {
			v := p.Def
			if x, ok := n.Valores[p.Nombre]; ok {
				v = x
			}
			a.campoValor(n, p, v, rl.Rectangle{X: b.X + 92, Y: y + 2, Width: b.Width - 100, Height: lzFila - 4})
		}
		y += lzFila
	}
	// perillas: su nombre en el material y su valor
	for _, p := range tp.Params {
		v := p.Def
		if x, ok := n.Valores[p.Nombre]; ok {
			v = x
		}
		a.fUIc.Texto("◆ "+recortar(a.fUIc, nombrePerilla(n, tp, p), 76), b.X+8, y+2, rl.Color{0xb0, 0x6c, 0xff, 255})
		if p.Tipo == "texture" {
			a.fUIc.Texto(recortar(a.fUIc, filepath.Base(v), b.Width-100), b.X+92, y+2, tenue)
		} else {
			a.campoValor(n, p, v, rl.Rectangle{X: b.X + 92, Y: y + 2, Width: b.Width - 100, Height: lzFila - 4})
		}
		y += lzFila
	}
	// salidas, arriba a la derecha
	for _, p := range tp.Salen {
		pp := lz.puertos[n.ID+"."+p.Nombre]
		a.fUIc.Texto(p.Tipo, b.X+12, pp.Y-11, rl.Color{0x7a, 0x70, 0x8c, 140})
		a.fUIc.Texto(p.Nombre, b.X+b.Width-a.fUIc.Medir(p.Nombre)-12, pp.Y-11, textoUI)
		rl.DrawCircleV(pp, 5, col)
	}
}

// campoValor: el valor de una entrada sin cable (o de una perilla): clic para escribirlo.
func (a *App) campoValor(n *NodoGrafo, p Puerto, v string, r rl.Rectangle) {
	lz := &a.tal.lz
	if e := lz.edit; e != nil && e.nodo == n.ID && e.k == p.Nombre {
		e.r = r
		rl.DrawRectangleRec(r, rl.Color{0, 0, 0, 255})
		rl.DrawRectangleLinesEx(r, 1, ambarUI)
		cur := ""
		if int(a.t*2)%2 == 0 {
			cur = "▏"
		}
		a.fUIc.Texto(recortar(a.fUIc, e.buf+cur, r.Width-6), r.X+4, r.Y, textoUI)
		return
	}
	if c, ok := hexALineal(v); ok && (p.Tipo == "color" || p.Tipo == "vec3" || p.Tipo == "vec4") {
		s := srgbHex(c)
		rl.DrawRectangle(int32(r.X), int32(r.Y+3), 16, int32(r.Height-6), rl.Color{s[0], s[1], s[2], 255})
		a.fUIc.Texto(recortar(a.fUIc, v, r.Width-22), r.X+20, r.Y, tenue)
	} else {
		rl.DrawRectangleRec(r, rl.Color{20, 16, 30, 255})
		a.fUIc.Texto(recortar(a.fUIc, v, r.Width-6), r.X+4, r.Y, tenue)
	}
	if rl.CheckCollisionPointRec(lz.raton, r) && rl.IsMouseButtonPressed(rl.MouseButtonLeft) && !a.tal.per.bloqueo && lz.cod == nil && !lz.pal {
		lz.edit = &edicionValor{nodo: n.ID, k: p.Nombre, buf: v, r: r}
		lz.sel = n.ID
		a.tal.per.bloqueo = true // que el clic no siga al lienzo
	}
}

func srgbHex(c [4]float64) [3]uint8 {
	var o [3]uint8
	for i := 0; i < 3; i++ {
		x := c[i]
		if x <= 0.0031308 {
			x *= 12.92
		} else {
			x = 1.055*math.Pow(x, 1/2.4) - 0.055
		}
		o[i] = uint8(math.Max(0, math.Min(255, x*255+0.5)))
	}
	return o
}

// ratonLienzo: mover, unir, soltar, seleccionar, panear, la paleta.
func (a *App) ratonLienzo(r, pv rl.Rectangle) {
	t := a.tal
	lz := &t.lz
	if t.per.bloqueo || lz.cod != nil {
		return
	}
	pm := rl.GetMousePosition() // en pantalla
	m := lz.raton               // en el lienzo
	dentro := rl.CheckCollisionPointRec(pm, r) && !rl.CheckCollisionPointRec(pm, pv)
	z := lz.zoomDe()
	g := t.gr.g
	cerca := func(k string) bool {
		p, ok := lz.puertos[k]
		return ok && rl.Vector2Distance(p, m) < 10
	}
	if dentro && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
		lz.edit = nil
		hecho := false
		// una salida: empieza un cable
		for k := range lz.puertos {
			n, pn := partir(k)
			nd := g.nodo(n)
			if nd == nil || !cerca(k) {
				continue
			}
			if puerto(t.tiposNodo()[nd.Tipo].Salen, pn) != nil {
				lz.cableDe, hecho = k, true
			} else if de := g.cableA(k); de != "" { // una entrada con cable: se suelta y se la lleva
				a.soltar(k)
				a.cambioGrafo("unwire " + k)
				lz.cableDe, hecho = de, true
			}
			break
		}
		if !hecho {
			for i := len(g.Nodos) - 1; i >= 0; i-- {
				n := &g.Nodos[i]
				b := lz.cajas[n.ID]
				if !rl.CheckCollisionPointRec(m, b) {
					continue
				}
				lz.sel, hecho = n.ID, true
				if rl.GetTime()-lz.ultClic < 0.35 && lz.ultNodo == n.ID {
					a.abrirEditorCodigo(n.ID)
				} else if m.Y < b.Y+lzCab {
					lz.moviendo, lz.movDX, lz.movDY = n.ID, m.X-b.X, m.Y-b.Y
				}
				lz.ultClic, lz.ultNodo = rl.GetTime(), n.ID
				break
			}
		}
		if !hecho { // el fondo: se mueve el lienzo
			lz.sel = ""
			p := m
			lz.paneo = &p
		}
	}
	if dentro && rl.IsMouseButtonPressed(rl.MouseButtonRight) {
		a.abrirPaleta(pm.X, pm.Y, rl.Vector2{X: m.X - r.X + lz.ox, Y: m.Y - r.Y + lz.oy})
	}
	if dentro {
		if w := rl.GetMouseWheelMove(); w != 0 { // acercar y alejar, con el punto bajo el mouse quieto
			cx, cy := m.X-r.X+lz.ox, m.Y-r.Y+lz.oy
			nz := float32(math.Max(0.3, math.Min(1.6, float64(z)*math.Pow(1.12, float64(w)))))
			lz.zoom = nz
			lz.ox, lz.oy = cx-(pm.X-r.X)/nz, cy-(pm.Y-r.Y)/nz
		}
	}
	if lz.moviendo != "" {
		if n := g.nodo(lz.moviendo); n != nil {
			n.X, n.Y = m.X-lz.movDX-r.X+lz.ox, m.Y-lz.movDY-r.Y+lz.oy
		}
		if rl.IsMouseButtonReleased(rl.MouseButtonLeft) {
			lz.moviendo = ""
			t.gr.sucio = true
		}
	}
	if lz.paneo != nil {
		d := rl.GetMouseDelta()
		lz.ox -= d.X / z
		lz.oy -= d.Y / z
		if rl.IsMouseButtonReleased(rl.MouseButtonLeft) {
			lz.paneo = nil
		}
	}
	if lz.cableDe != "" && rl.IsMouseButtonReleased(rl.MouseButtonLeft) {
		de := lz.cableDe
		lz.cableDe = ""
		for k := range lz.puertos {
			n, pn := partir(k)
			nd := g.nodo(n)
			if nd == nil || !cerca(k) || puerto(t.tiposNodo()[nd.Tipo].Entran, pn) == nil {
				continue
			}
			if err := a.conectar(de, k); err != nil {
				t.anotar("ERROR " + err.Error())
			}
			break
		}
	}
}

// ---------- la paleta ----------

func (a *App) abrirPaleta(x, y float32, mundo rl.Vector2) {
	lz := &a.tal.lz
	lz.pal, lz.palX, lz.palY, lz.palMundo, lz.palFiltro = true, x, y, mundo, ""
}

func (a *App) antesDelLienzo() {
	t := a.tal
	if t == nil {
		return
	}
	lz := &t.lz
	m := rl.GetMousePosition()
	if lz.cod != nil {
		t.per.bloqueo = true // el editor de código es modal
		return
	}
	if lz.pal {
		if rl.CheckCollisionPointRec(m, lz.palRect) {
			t.per.bloqueo = true
		} else if rl.IsMouseButtonPressed(rl.MouseButtonLeft) || rl.IsMouseButtonPressed(rl.MouseButtonRight) {
			lz.pal = false
			t.per.bloqueo = true
		}
	}
	if lz.edit != nil && rl.IsMouseButtonPressed(rl.MouseButtonLeft) && !rl.CheckCollisionPointRec(m, lz.edit.r) {
		a.confirmarValor()
	}
}

func (a *App) dibujarPaleta() {
	t := a.tal
	if t == nil || !t.lz.pal || t.lz.modo != "graph" || t.gr.g == nil {
		return
	}
	lz := &t.lz
	tipos := t.tiposNodo()
	var ids []string
	for _, id := range gruposDeNodos(tipos) {
		tp := tipos[id]
		if tp.esSalida {
			continue
		}
		if f := strings.ToLower(lz.palFiltro); f != "" && !strings.Contains(strings.ToLower(tp.Nombre+" "+tp.Grupo+" "+tp.Acerca), f) {
			continue
		}
		ids = append(ids, id)
	}
	w := float32(420)
	filas := len(ids)
	grupos := map[string]bool{}
	for _, id := range ids {
		grupos[tipos[id].Grupo] = true
	}
	h := float32(filas)*26 + float32(len(grupos))*24 + 52
	x, y := lz.palX, lz.palY
	sw, sh := float32(rl.GetScreenWidth()), float32(rl.GetScreenHeight())
	x, y = float32(math.Min(float64(x), float64(sw-w-10))), float32(math.Min(float64(y), float64(sh-h-10)))
	lz.palRect = rl.Rectangle{X: x, Y: y, Width: w, Height: h}
	chaflan(x, y, w, h, 8, rl.Color{8, 6, 14, 250}, ambarUI)
	fil := "type to filter…"
	fc := tenue
	if lz.palFiltro != "" {
		fil, fc = lz.palFiltro+"▏", textoUI
	}
	a.fUIc.Texto("ADD NODE · "+fil, x+12, y+10, fc)
	yy := y + 40
	grupo := ""
	m := rl.GetMousePosition()
	for _, id := range ids {
		tp := tipos[id]
		if tp.Grupo != grupo {
			grupo = tp.Grupo
			a.fUIc.Texto(strings.ToUpper(grupo), x+12, yy, colorDeGrupo(grupo))
			yy += 24
		}
		fila := rl.Rectangle{X: x + 6, Y: yy, Width: w - 12, Height: 24}
		enc := rl.CheckCollisionPointRec(m, fila)
		if enc {
			rl.DrawRectangleRec(fila, rl.Color{0x30, 0x20, 0x40, 255})
		}
		a.fUIc.Texto(tp.Nombre, x+24, yy+1, textoUI)
		a.fUIc.Texto(recortar(a.fUIc, tp.Acerca, w-170), x+150, yy+1, tenue)
		if enc && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
			lz.pal = false
			id2, err := a.agregarNodo(id, lz.palMundo.X, lz.palMundo.Y, "")
			if err != nil {
				t.anotar("ERROR " + err.Error())
			} else {
				lz.sel = id2
			}
		}
		yy += 26
	}
}

// ---------- el teclado del lienzo ----------

// teclearLienzo: el valor que se escribe, el código, la paleta, Supr. true: el teclado fue del lienzo.
func (a *App) teclearLienzo() bool {
	t := a.tal
	if t == nil {
		return false
	}
	lz := &t.lz
	if lz.cod != nil {
		a.teclearCodigo()
		return true
	}
	if lz.nombre != nil && lz.modo == "graph" && t.gr.g == nil {
		for r := rl.GetCharPressed(); r != 0; r = rl.GetCharPressed() {
			*lz.nombre += string(r)
		}
		if pulsada(rl.KeyBackspace) && len(*lz.nombre) > 0 {
			*lz.nombre = (*lz.nombre)[:len(*lz.nombre)-1]
		}
		if rl.IsKeyPressed(rl.KeyEscape) {
			lz.nombre = nil
		} else if rl.IsKeyPressed(rl.KeyEnter) || rl.IsKeyPressed(rl.KeyKpEnter) {
			n := strings.TrimSpace(*lz.nombre)
			if err := a.abrirGrafo(n, true); err != nil {
				t.anotar("ERROR " + err.Error())
			} else {
				lz.nombre = nil
			}
		}
		return true
	}
	if lz.edit != nil {
		for r := rl.GetCharPressed(); r != 0; r = rl.GetCharPressed() {
			lz.edit.buf += string(r)
		}
		if pulsada(rl.KeyBackspace) && len(lz.edit.buf) > 0 {
			rs := []rune(lz.edit.buf)
			lz.edit.buf = string(rs[:len(rs)-1])
		}
		if rl.IsKeyPressed(rl.KeyEscape) {
			lz.edit = nil
		} else if rl.IsKeyPressed(rl.KeyEnter) || rl.IsKeyPressed(rl.KeyKpEnter) {
			a.confirmarValor()
		}
		return true
	}
	if lz.pal {
		for r := rl.GetCharPressed(); r != 0; r = rl.GetCharPressed() {
			lz.palFiltro += string(r)
		}
		if pulsada(rl.KeyBackspace) && len(lz.palFiltro) > 0 {
			lz.palFiltro = lz.palFiltro[:len(lz.palFiltro)-1]
		}
		if rl.IsKeyPressed(rl.KeyEscape) {
			lz.pal = false
		}
		return true
	}
	if lz.modo == "graph" && t.gr.g != nil && rl.IsKeyPressed(rl.KeyF) && !rl.IsKeyDown(rl.KeyLeftControl) && !rl.IsKeyDown(rl.KeyLeftAlt) {
		lz.encuadrar = true // que entre todo el grafo
		return true
	}
	if lz.modo == "graph" && t.gr.g != nil && lz.sel != "" && rl.IsKeyPressed(rl.KeyDelete) {
		if err := a.quitarNodo(lz.sel); err != nil {
			t.anotar("ERROR " + err.Error())
		}
		lz.sel = ""
		return true
	}
	if lz.modo == "code" {
		if pulsada(rl.KeyDown) || pulsada(rl.KeyPageDown) {
			lz.codDesp += 10
		}
		if pulsada(rl.KeyUp) || pulsada(rl.KeyPageUp) {
			lz.codDesp = max(0, lz.codDesp-10)
		}
	}
	return false
}

func (a *App) confirmarValor() {
	t := a.tal
	e := t.lz.edit
	t.lz.edit = nil
	if e == nil {
		return
	}
	n := t.gr.g.nodo(e.nodo)
	if n == nil {
		return
	}
	viejo := ""
	if v, ok := n.Valores[e.k]; ok {
		viejo = v
	}
	if strings.TrimSpace(e.buf) == "" || e.buf == viejo {
		return
	}
	if err := a.valorNodo(e.nodo, e.k, strings.TrimSpace(e.buf)); err != nil {
		t.anotar("ERROR " + err.Error())
	}
}

// ---------- la pestaña CODE: el shader temporal, en vivo ----------

func (a *App) vistaCodigo(r rl.Rectangle) {
	t := a.tal
	lz := &t.lz
	rl.DrawRectangleRec(r, rl.Color{6, 5, 10, 255})
	if t.gr.gen == nil {
		a.fUIc.Texto("No graph open: the CODE tab shows the shader a graph makes, live.", r.X+20, r.Y+20, tenue)
		return
	}
	_, _, f, _ := rutasMaterial(t.gr.g.Nombre)
	a.fUIc.Texto("live shader · "+filepath.Join(t.trabajo, filepath.FromSlash(f))+" · made from the graph, outside the game", r.X+12, r.Y+6, tenue)
	lineas := strings.Split(t.gr.gen.Frag, "\n")
	lineaErr := 0
	if t.gr.errNodo != "" {
		fmt.Sscanf(t.msg[strings.LastIndex(t.msg, ":")+1:], "%d", &lineaErr)
		if i := strings.Index(t.msg, ".frag:"); i >= 0 {
			fmt.Sscanf(t.msg[i+6:], "%d", &lineaErr)
		}
	}
	if w := rl.GetMouseWheelMove(); w != 0 && rl.CheckCollisionPointRec(rl.GetMousePosition(), r) {
		lz.codDesp = max(0, lz.codDesp-int(w*3))
	}
	alto := int((r.Height - 40) / 20)
	lz.codDesp = min(lz.codDesp, max(0, len(lineas)-alto))
	rl.BeginScissorMode(int32(r.X), int32(r.Y+30), int32(r.Width), int32(r.Height-30))
	for i := lz.codDesp; i < len(lineas) && i < lz.codDesp+alto; i++ {
		y := r.Y + 32 + float32(i-lz.codDesp)*20
		nodo := t.gr.gen.LineaNodo[i+1]
		if nodo != "" && nodo == lz.sel {
			rl.DrawRectangle(int32(r.X), int32(y), int32(r.Width), 20, rl.Color{0x30, 0x24, 0x08, 255})
		}
		if nodo != "" && nodo == t.gr.errNodo && t.msg != "" {
			rl.DrawRectangle(int32(r.X), int32(y), int32(r.Width), 20, rl.Color{0x30, 0x04, 0x0c, 255})
		}
		if i+1 == lineaErr {
			rl.DrawRectangle(int32(r.X), int32(y), int32(r.Width), 20, rl.Color{0x60, 0x08, 0x18, 255})
		}
		a.fUIc.Texto(fmt.Sprintf("%4d", i+1), r.X+6, y, rl.Color{0x7a, 0x70, 0x8c, 140})
		a.fUIc.Texto(fmt.Sprintf("%-4s", nodo), r.X+56, y, rl.Color{0xb0, 0x6c, 0xff, 160})
		a.fUIc.Texto(strings.ReplaceAll(lineas[i], "\t", "    "), r.X+100, y, textoUI)
	}
	rl.EndScissorMode()
}

// columnaNodo: debajo de la vista, el nodo elegido: qué hace, de dónde viene, y su código.
func (a *App) columnaNodo(r rl.Rectangle) {
	t := a.tal
	lz := &t.lz
	n := t.gr.g.nodo(lz.sel)
	if n == nil {
		for i, l := range acomodar(a.fUIc, "Click a node to see what it does. The material above is the graph, live: every change recompiles it.", r.Width) {
			a.fUIc.Texto(l, r.X, r.Y+float32(i)*22, tenue)
		}
		return
	}
	tp := t.tiposNodo()[n.Tipo]
	if tp == nil {
		return
	}
	y := r.Y
	a.fUI.Texto(n.ID+" · "+strings.ToUpper(tp.Nombre), r.X, y, colorDeGrupo(tp.Grupo))
	y += 32
	if n.Nombre != "" {
		a.fUIc.Texto("«"+n.Nombre+"»", r.X, y, textoUI)
		y += 22
	}
	for _, l := range acomodar(a.fUIc, tp.Acerca, r.Width) {
		a.fUIc.Texto(l, r.X, y, textoUI)
		y += 22
	}
	origen := "made by Chimu"
	if tp.Origen != "chimu" {
		origen = "the project's: " + tp.Origen
	}
	if n.Codigo != nil {
		origen += " · with its own code"
	}
	a.fUIc.Texto(recortar(a.fUIc, origen, r.Width), r.X, y+4, tenue)
	y += 34
	if !tp.esSalida && a.chipTaller(r.X, y, 160, "‹› EDIT ITS CODE", false, ambarUI) {
		a.abrirEditorCodigo(n.ID)
	}
	if !tp.esSalida && a.chipTaller(r.X+170, y, 100, "✕ DELETE", false, rojoNeon) {
		if err := a.quitarNodo(n.ID); err != nil {
			t.anotar("ERROR " + err.Error())
		}
		lz.sel = ""
	}
}

func (lz *estadoLienzo) zoomDe() float32 {
	if lz.zoom <= 0 {
		return 1
	}
	return lz.zoom
}

// encuadrarGrafo: el zoom y el lugar para que entre todo el grafo en r (nunca más grande que el tamaño real).
func (a *App) encuadrarGrafo(r rl.Rectangle, tipos map[string]*TipoNodo) {
	lz := &a.tal.lz
	g := a.tal.gr.g
	if g == nil || len(g.Nodos) == 0 || r.Width <= 0 {
		return
	}
	x0, y0, x1, y1 := float32(math.MaxFloat32), float32(math.MaxFloat32), float32(-math.MaxFloat32), float32(-math.MaxFloat32)
	for _, n := range g.Nodos {
		h := float32(60)
		if tp := tipos[n.Tipo]; tp != nil {
			h = altoNodo(tp)
		}
		x0, y0 = min(x0, n.X), min(y0, n.Y)
		x1, y1 = max(x1, n.X+lzAncho), max(y1, n.Y+h)
	}
	m := float32(30)
	z := min(1, min(r.Width/(x1-x0+2*m), (r.Height-70)/(y1-y0+2*m)))
	z = max(z, 0.3)
	lz.zoom = z
	lz.ox = x0 - m - (r.Width/z-(x1-x0+2*m))/2
	lz.oy = y0 - m
}
