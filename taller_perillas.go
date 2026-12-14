package main

// Las perillas del taller (etapa 1): el panel se arma SOLO a partir del .j3md
// que le manda el motor (evento "perillas"): cada parámetro con su control,
// en el orden en que está escrito y con el comentario que lo explica.
//
//   Float, Int       barra para arrastrar (Shift: fino); clic: escribir el valor
//   Boolean          casilla
//   Color            muestra; clic: selector (tono, saturación, brillo, #hex)
//   Vector2/3/4      una barra por componente
//   Texture2D        clic: elegir una imagen de los recursos del proyecto
//   clic derecho     vuelve al valor por defecto del .j3md
//
// El valor de verdad lo tiene el motor: cada cambio se manda y el motor
// contesta el valor que quedó (evento "param"); así lo que se ve es lo que
// hay, venga de la persona o, más adelante, de un agente.

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type Perilla struct {
	K, Tipo, Texto, Def, V, Nota string
	Lineal                       bool    // una textura -LINEAR (datos); si no, sRGB
	lo, hi                       float64 // rango de la barra (se agranda si el valor se sale)
	paso                         float64 // el del comentario del .j3md ([0..1 step 0.01]); 0: libre
	fijo                         bool    // el rango salió del comentario
}

// estado de la edición de perillas (en el Taller)
type edicionPerillas struct {
	lista     []*Perilla
	desp      float32 // scroll del panel
	alto      float32 // alto del contenido (para el scroll)
	editK     string  // perilla que se está escribiendo
	editBuf   string
	arrK      string // perilla que se está arrastrando
	arrComp   int
	arrX0     float32
	arrV0     float64
	arrMovio  bool
	popK      string // perilla con el selector abierto (color o textura)
	popX      float32
	popY      float32
	popHSV    rl.Vector3
	popA      uint8
	popArr    int      // 1: arrastrando en el cuadro de saturación y brillo · 2: en el tono
	popDesp   float32  // scroll de la lista de texturas
	texturas  []string // imágenes de los recursos del proyecto (y de su raíz)
	popFiltro string   // lo que se escribió para achicar la lista de texturas
	antes     map[string]string
	bloqueo   bool // este cuadro el clic es del selector
}

func (t *Taller) perilla(k string) *Perilla {
	for _, p := range t.per.lista {
		if p.K == k {
			return p
		}
	}
	return nil
}

// perillasDesde: el evento "perillas" del motor.
func (t *Taller) perillasDesde(ev map[string]any) {
	ls, _ := ev["lista"].([]any)
	var out []*Perilla
	for _, x := range ls {
		o, _ := x.(map[string]any)
		s := func(k string) string { v, _ := o[k].(string); return v }
		p := &Perilla{K: s("k"), Tipo: s("tipo"), Texto: s("texto"), Def: s("def"), V: s("v"), Nota: s("nota")}
		p.Lineal, _ = o["lineal"].(bool)
		p.rango()
		out = append(out, p)
	}
	t.per.lista, t.per.desp, t.per.editK, t.per.arrK, t.per.popK = out, 0, "", "", ""
	t.per.antes = map[string]string{}
}

// rango: hasta dónde llega la barra de un número, según su valor y su valor por defecto.
func (p *Perilla) rango() {
	if lo, hi, paso, ok := rangoDeNota(p.Nota); ok { // declarado en el .j3md: // humedad [0..1]
		p.lo, p.hi, p.paso, p.fijo = lo, hi, paso, true
		return
	}
	base := 0.0
	for _, s := range append(strings.Fields(p.Def), strings.Fields(p.V)...) {
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			base = math.Max(base, math.Abs(f))
		}
	}
	hi := 1.0
	if base > 0 {
		hi = math.Max(1, base*2)
	}
	lo := 0.0
	for _, s := range append(strings.Fields(p.Def), strings.Fields(p.V)...) {
		if f, err := strconv.ParseFloat(s, 64); err == nil && f < 0 {
			lo = -hi
		}
	}
	if strings.HasPrefix(p.Tipo, "Vector") {
		lo = -hi
	}
	p.lo, p.hi = lo, hi
}

func (p *Perilla) agrandar(v float64) {
	if p.fijo { // el rango lo declaró el .j3md
		return
	}
	if v > p.hi {
		p.hi = v * 1.25
	}
	if v < p.lo {
		p.lo = v * 1.25
	}
}

// valor: el valor actual (o el de por defecto si el material no tiene uno).
func (p *Perilla) valor() string {
	if p.V != "" {
		return p.V
	}
	return p.Def
}

func (p *Perilla) numeros() []float64 {
	var fs []float64
	for _, s := range strings.Fields(p.valor()) {
		f, _ := strconv.ParseFloat(s, 64)
		fs = append(fs, f)
	}
	return fs
}

func (p *Perilla) comps() int {
	switch p.Tipo {
	case "Vector2":
		return 2
	case "Vector3":
		return 3
	case "Vector4":
		return 4
	}
	return 1
}

// fmtNum: con los decimales que pide el rango de la barra.
func fmtNum(v float64, lo, hi float64, entero bool) string {
	if entero {
		return strconv.Itoa(int(math.Round(v)))
	}
	paso := (hi - lo) / 1000
	dec := 3
	if paso > 0 {
		dec = int(math.Max(0, math.Min(5, -math.Floor(math.Log10(paso)))))
	}
	s := strconv.FormatFloat(v, 'f', dec, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if s == "-0" {
		s = "0"
	}
	return s
}

func hexAColor(h string) (rl.Color, bool) {
	h = strings.TrimPrefix(strings.TrimSpace(h), "#")
	if len(h) != 6 && len(h) != 8 {
		return rl.Color{}, false
	}
	if len(h) == 6 {
		h += "ff"
	}
	n, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return rl.Color{}, false
	}
	return rl.Color{R: uint8(n >> 24), G: uint8(n >> 16), B: uint8(n >> 8), A: uint8(n)}, true
}

func colorAHex(c rl.Color) string {
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}

// ---------- mandar ----------

// tallerParam: cambia una perilla en el motor; con anotar, queda en el registro.
func (a *App) tallerParam(k, v string, anotar bool) {
	t := a.tal
	if t == nil {
		return
	}
	if p := t.perilla(k); p != nil {
		p.V = v
	}
	t.enviar(map[string]any{"cmd": "param", "k": k, "v": v})
	if anotar {
		t.anotarParam(k, v)
		if p := t.perilla(k); p != nil {
			if w := avisoEspacioDeColor(p, leerLectura(v).Ruta); w != "" {
				t.anotar(w)
			}
		}
	}
}

func (t *Taller) anotarParam(k, v string) {
	t.guardarEnLiga(k, v) // si está ligada a un JSON del juego, se guarda ahí
	t.perillaDelGrafo(k, v)
	if v == "" {
		v = "none"
	}
	t.anotar(t.yo() + ": " + k + " → " + v)
}

// soltarPerilla: terminó un arrastre o se cerró un selector: queda anotado el valor final.
func (a *App) soltarPerilla(k string) {
	t := a.tal
	if t == nil || k == "" {
		return
	}
	p := t.perilla(k)
	if p == nil {
		return
	}
	if antes, ok := t.per.antes[k]; ok && antes != p.V {
		t.anotarParam(k, p.V)
	}
	delete(t.per.antes, k)
	for _, f := range p.numeros() {
		p.agrandar(f)
	}
}

// ---------- el panel ----------

// panelPerillas: las perillas del material, en el área dada, con scroll.
func (a *App) panelPerillas(r rl.Rectangle) {
	t := a.tal
	if t == nil {
		return
	}
	e := &t.per
	if len(e.lista) == 0 {
		msg := "Knobs appear when the material compiles."
		if t.estado != "listo" {
			msg = "Waiting for the engine…"
		}
		a.fUIc.Texto(msg, r.X, r.Y+4, tenue)
		return
	}
	mouse := rl.GetMousePosition()
	dentro := rl.CheckCollisionPointRec(mouse, r)
	if dentro && e.popK == "" {
		if w := rl.GetMouseWheelMove(); w != 0 {
			e.desp -= w * 60
		}
	}
	e.desp = float32(math.Max(0, math.Min(float64(e.desp), float64(e.alto-r.Height+20))))
	rl.BeginScissorMode(int32(r.X), int32(r.Y), int32(r.Width), int32(r.Height))
	y := r.Y - e.desp
	for _, p := range e.lista {
		y = a.filaPerilla(p, r, y, dentro)
	}
	rl.EndScissorMode()
	e.alto = y + e.desp - r.Y
	// la barra del scroll
	if e.alto > r.Height {
		h := r.Height * r.Height / e.alto
		yb := r.Y + (r.Height-h)*e.desp/(e.alto-r.Height+20)
		rl.DrawRectangleRec(rl.Rectangle{X: r.X + r.Width + 4, Y: yb, Width: 3, Height: h}, rl.Color{0xb0, 0x6c, 0xff, 120})
	}
	// soltar el arrastre
	if e.arrK != "" && !rl.IsMouseButtonDown(rl.MouseButtonLeft) {
		k := e.arrK
		if !e.arrMovio { // fue un clic: a escribir el valor
			if p := t.perilla(k); p != nil {
				e.editK, e.editBuf = k, p.valor()
			}
		}
		e.arrK = ""
		a.soltarPerilla(k)
	}
}

// filaPerilla: el nombre, el control y la explicación de una perilla; devuelve la y de la siguiente.
func (a *App) filaPerilla(p *Perilla, r rl.Rectangle, y float32, dentro bool) float32 {
	t := a.tal
	e := &t.per
	visible := y+120 > r.Y && y < r.Y+r.Height
	// nombre y tipo
	if visible {
		c := textoUI
		if p.V == "" && p.Def == "" {
			c = tenue
		}
		nombre := p.K
		if t.sinGuardar(p) { // cambió desde que se abrió o guardó el .j3m
			nombre += " *"
		}
		a.fUIc.Texto(nombre, r.X, y, c)
		tipo := strings.ToLower(p.Texto)
		if p.Tipo == "Texture2D" {
			tipo += map[bool]string{true: " · linear", false: " · sRGB"}[p.Lineal]
		}
		if l := t.lg.liga; l != nil && l.Params[p.K] != "" { // ligada: la clave del JSON
			tipo = "← " + l.Params[p.K] + " · " + tipo
		}
		a.fUIc.Texto(tipo, r.X+r.Width-a.fUIc.Medir(tipo), y, rl.Color{0x7a, 0x70, 0x8c, 150})
	}
	y += 23
	ctl := rl.Rectangle{X: r.X, Y: y, Width: r.Width, Height: 24}
	mouse := rl.GetMousePosition()
	enc := dentro && !e.bloqueo && rl.CheckCollisionPointRec(mouse, ctl)
	clic := enc && rl.IsMouseButtonPressed(rl.MouseButtonLeft)
	if enc && rl.IsMouseButtonPressed(rl.MouseButtonRight) { // volver al de por defecto
		e.editK = ""
		a.tallerParam(p.K, p.Def, true)
	}
	if visible {
		switch {
		case e.editK == p.K:
			a.campoTexto(ctl, e.editBuf)
		case p.Tipo == "Float" || p.Tipo == "Int":
			a.barraNumero(p, ctl, 0, clic)
		case p.Tipo == "Boolean":
			a.casilla(p, ctl, clic)
		case p.Tipo == "Vector4" && p.Texto == "Color":
			a.muestraColor(p, ctl, clic)
		case strings.HasPrefix(p.Tipo, "Vector"):
			n := p.comps()
			w := (ctl.Width - float32(n-1)*6) / float32(n)
			for i := 0; i < n; i++ {
				c := rl.Rectangle{X: ctl.X + float32(i)*(w+6), Y: ctl.Y, Width: w, Height: ctl.Height}
				a.barraNumero(p, c, i, enc && rl.IsMouseButtonPressed(rl.MouseButtonLeft) && rl.CheckCollisionPointRec(mouse, c))
			}
		case p.Tipo == "Texture2D":
			a.cajaTextura(p, ctl, clic)
		default:
			s := p.valor()
			if s == "" {
				s = "—"
			}
			chaflan(ctl.X, ctl.Y, ctl.Width, ctl.Height, 4, rl.Color{12, 8, 18, 255}, rl.Color{60, 50, 70, 255})
			a.fUIc.Texto(recortar(a.fUIc, s+"  (not editable yet)", ctl.Width-16), ctl.X+8, ctl.Y+2, tenue)
		}
	}
	y += 30
	if p.Nota != "" {
		for _, l := range acomodar(a.fUIc, p.Nota, r.Width) {
			if visible {
				a.fUIc.Texto(l, r.X, y, rl.Color{0x7a, 0x70, 0x8c, 200})
			}
			y += 20
		}
	}
	return y + 12
}

func recortar(f *Fuente, s string, ancho float32) string {
	if f.Medir(s) <= ancho {
		return s
	}
	r := []rune(s)
	for len(r) > 1 && f.Medir(string(r)+"…") > ancho {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

func (a *App) campoTexto(r rl.Rectangle, s string) {
	chaflan(r.X, r.Y, r.Width, r.Height, 4, rl.Color{20, 10, 34, 255}, rl.Color{0xb0, 0x6c, 0xff, 255})
	x := r.X + 8 + a.fUIc.Texto(s, r.X+8, r.Y+2, textoUI)
	if int(a.t*2)%2 == 0 {
		rl.DrawRectangle(int32(x+1), int32(r.Y+4), 2, int32(r.Height-8), textoUI)
	}
}

// barraNumero: un número (o el componente i de un vector) que se cambia arrastrando.
func (a *App) barraNumero(p *Perilla, r rl.Rectangle, i int, clic bool) {
	e := &a.tal.per
	vs := p.numeros()
	for len(vs) <= i {
		vs = append(vs, 0)
	}
	v := vs[i]
	entero := p.Tipo == "Int"
	if clic {
		e.arrK, e.arrComp, e.arrX0, e.arrV0, e.arrMovio = p.K, i, rl.GetMousePosition().X, v, false
		e.antes[p.K] = p.V
		e.editK = ""
	}
	if e.arrK == p.K && e.arrComp == i && rl.IsMouseButtonDown(rl.MouseButtonLeft) {
		dx := rl.GetMousePosition().X - e.arrX0
		if math.Abs(float64(dx)) > 3 {
			e.arrMovio = true
		}
		if e.arrMovio {
			esc := (p.hi - p.lo) / float64(r.Width)
			if rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift) {
				esc /= 10
			}
			nv := e.arrV0 + float64(dx)*esc
			if entero {
				nv = math.Round(nv)
			}
			if p.fijo { // el rango y el paso del comentario del .j3md
				if p.paso > 0 {
					nv = p.lo + math.Round((nv-p.lo)/p.paso)*p.paso
				}
				nv = math.Max(p.lo, math.Min(p.hi, nv))
			}
			txt := fmtNum(nv, p.lo, p.hi, entero)
			if txt != fmtNum(v, p.lo, p.hi, entero) || p.V == "" {
				vs[i] = nv
				partes := make([]string, len(vs))
				for j, x := range vs {
					partes[j] = fmtNum(x, p.lo, p.hi, entero)
				}
				a.tallerParam(p.K, strings.Join(partes, " "), false)
				v = nv
			}
		}
	}
	activo := e.arrK == p.K && e.arrComp == i
	borde := rl.Color{0xb0, 0x6c, 0xff, 90}
	if activo {
		borde = rl.Color{0xb0, 0x6c, 0xff, 255}
	}
	chaflan(r.X, r.Y, r.Width, r.Height, 4, rl.Color{14, 8, 22, 255}, borde)
	f := (v - p.lo) / (p.hi - p.lo)
	f = math.Max(0, math.Min(1, f))
	if p.lo < 0 { // con negativos, la barra sale del cero
		z := float32((0 - p.lo) / (p.hi - p.lo))
		x0, x1 := r.X+2+(r.Width-4)*z, r.X+2+(r.Width-4)*float32(f)
		if x1 < x0 {
			x0, x1 = x1, x0
		}
		rl.DrawRectangleRec(rl.Rectangle{X: x0, Y: r.Y + 3, Width: x1 - x0, Height: r.Height - 6}, rl.Color{0x6c, 0x3c, 0xb0, 150})
	} else {
		rl.DrawRectangleRec(rl.Rectangle{X: r.X + 2, Y: r.Y + 3, Width: (r.Width - 4) * float32(f), Height: r.Height - 6}, rl.Color{0x6c, 0x3c, 0xb0, 150})
	}
	s := fmtNum(v, p.lo, p.hi, entero)
	if p.V == "" && p.Def == "" {
		s = "—"
	}
	a.fUIc.Texto(s, r.X+r.Width/2-a.fUIc.Medir(s)/2, r.Y+2, textoUI)
}

func (a *App) casilla(p *Perilla, r rl.Rectangle, clic bool) {
	on := p.valor() == "true"
	b := rl.Rectangle{X: r.X, Y: r.Y + 2, Width: 20, Height: 20}
	fondo := rl.Color{14, 8, 22, 255}
	if on {
		fondo = rl.Color{0x6c, 0x3c, 0xb0, 255}
	}
	chaflan(b.X, b.Y, b.Width, b.Height, 3, fondo, rl.Color{0xb0, 0x6c, 0xff, 200})
	if on {
		a.fUIc.Texto("✓", b.X+4, b.Y-1, textoUI)
	}
	s := "off"
	if on {
		s = "on"
	}
	a.fUIc.Texto(s, b.X+30, r.Y+2, textoUI)
	if clic {
		v := "true"
		if on {
			v = "false"
		}
		a.tallerParam(p.K, v, true)
	}
}

func (a *App) muestraColor(p *Perilla, r rl.Rectangle, clic bool) {
	c, ok := hexAColor(p.valor())
	sw := rl.Rectangle{X: r.X, Y: r.Y, Width: 56, Height: r.Height}
	if ok {
		rl.DrawRectangleRec(sw, rl.Color{R: c.R, G: c.G, B: c.B, A: 255})
	}
	rl.DrawRectangleLinesEx(sw, 1, rl.Color{0xb0, 0x6c, 0xff, 160})
	s := p.valor()
	if s == "" {
		s = "—"
	}
	a.fUIc.Texto(s, r.X+68, r.Y+2, textoUI)
	if clic {
		e := &a.tal.per
		e.editK = ""
		if e.popK == p.K {
			a.cerrarSelector()
			return
		}
		a.cerrarSelector()
		e.popK, e.popX, e.popY, e.popArr = p.K, r.X+r.Width+20, r.Y-10, 0
		if !ok {
			c = rl.White
		}
		e.popHSV, e.popA = rl.ColorToHSV(rl.Color{R: c.R, G: c.G, B: c.B, A: 255}), c.A
		e.antes[p.K] = p.V
	}
}

func (a *App) cajaTextura(p *Perilla, r rl.Rectangle, clic bool) {
	e := &a.tal.per
	chaflan(r.X, r.Y, r.Width, r.Height, 4, rl.Color{14, 8, 22, 255}, rl.Color{0xb0, 0x6c, 0xff, 90})
	l := leerLectura(p.valor())
	s := l.Ruta
	c := textoUI
	if s == "" {
		s, c = "none", tenue
	}
	// cómo se lee: dos botones chicos a la derecha (borde y filtro); un clic pasa al siguiente
	fin := r.X + r.Width
	if l.Ruta != "" {
		mouse := rl.GetMousePosition()
		sigW := map[string]string{"clamp": "repeat", "repeat": "mirror", "mirror": "clamp"}
		sigF := map[string]string{"trilinear": "linear", "linear": "nearest", "nearest": "trilinear"}
		w := wrapHumano[l.WrapU]
		if l.WrapU != l.WrapV {
			w = "u/v"
		}
		for _, b := range []struct{ txt, op, sig string }{{l.Filtro(), "f", sigF[l.Filtro()]}, {w, "w", sigW[w]}} {
			bw := a.fUIc.Medir(b.txt) + 12
			fin -= bw + 4
			br := rl.Rectangle{X: fin, Y: r.Y + 3, Width: bw, Height: r.Height - 6}
			enc := rl.CheckCollisionPointRec(mouse, br)
			fondo := rl.Color{30, 18, 48, 255}
			if enc {
				fondo = rl.Color{0x6c, 0x3c, 0xb0, 200}
			}
			chaflan(br.X, br.Y, br.Width, br.Height, 3, fondo, rl.Color{0xb0, 0x6c, 0xff, 120})
			a.fUIc.Texto(b.txt, br.X+6, br.Y, textoUI)
			if enc && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
				n := l
				if b.op == "w" {
					if b.sig == "" {
						b.sig = "clamp"
					}
					n.conOpciones(b.sig, "", "", "")
				} else {
					n.conOpciones("", b.sig, "", "")
				}
				a.tallerParam(p.K, n.Valor(), true)
				return
			}
		}
	}
	a.fUIc.Texto(recortar(a.fUIc, s, fin-r.X-34), r.X+8, r.Y+2, c)
	a.fUIc.Texto("▾", fin-20, r.Y+2, tenue)
	if clic {
		e.editK = ""
		if e.popK == p.K {
			a.cerrarSelector()
			return
		}
		a.cerrarSelector()
		if e.texturas == nil {
			e.texturas = imagenesDe(a.tal.mod, a.tal.raiz)
		}
		e.popK, e.popX, e.popY, e.popDesp, e.popFiltro = p.K, r.X+r.Width+20, r.Y-10, 0, ""
		e.antes[p.K] = p.V
	}
}

func (a *App) cerrarSelector() {
	e := &a.tal.per
	if e.popK != "" {
		k := e.popK
		e.popK = ""
		a.soltarPerilla(k)
	}
}

// ---------- el selector (color o textura), encima de todo ----------

func (a *App) rectSelector() rl.Rectangle {
	e := &a.tal.per
	p := a.tal.perilla(e.popK)
	if p == nil {
		return rl.Rectangle{}
	}
	if p.Tipo == "Texture2D" {
		return rl.Rectangle{X: e.popX, Y: e.popY, Width: 460, Height: 420}
	}
	return rl.Rectangle{X: e.popX, Y: e.popY, Width: 300, Height: 284}
}

// antesDelPanel: si hay un selector abierto, el clic adentro es suyo; afuera, lo cierra.
func (a *App) antesDelPanel() {
	t := a.tal
	if t == nil {
		return
	}
	e := &t.per
	e.bloqueo = false
	if e.popK == "" {
		return
	}
	r := a.rectSelector()
	if rl.CheckCollisionPointRec(rl.GetMousePosition(), r) {
		e.bloqueo = true
	} else if rl.IsMouseButtonPressed(rl.MouseButtonLeft) && e.popArr == 0 {
		a.cerrarSelector()
		e.bloqueo = true
	}
}

func (a *App) dibujarSelector() {
	t := a.tal
	if t == nil || t.per.popK == "" {
		return
	}
	e := &t.per
	p := t.perilla(e.popK)
	if p == nil {
		e.popK = ""
		return
	}
	r := a.rectSelector()
	acento := rl.Color{0xb0, 0x6c, 0xff, 255}
	chaflan(r.X, r.Y, r.Width, r.Height, 10, rl.Color{10, 4, 18, 250}, acento)
	a.fUIc.Texto(p.K, r.X+14, r.Y+8, acento)
	mouse := rl.GetMousePosition()
	if p.Tipo == "Texture2D" {
		lista := append([]string{""}, filtrar(e.texturas, e.popFiltro)...)
		f := "type to filter"
		if e.popFiltro != "" {
			f = "filter: " + e.popFiltro + "_"
		}
		f += fmt.Sprintf(" · %d", len(lista)-1)
		a.fUIc.Texto(recortar(a.fUIc, f, r.Width-a.fUIc.Medir(p.K)-44), r.X+r.Width-14-a.fUIc.Medir(recortar(a.fUIc, f, r.Width-a.fUIc.Medir(p.K)-44)), r.Y+8, tenue)
		area := rl.Rectangle{X: r.X + 10, Y: r.Y + 36, Width: r.Width - 20, Height: r.Height - 46}
		if rl.CheckCollisionPointRec(mouse, area) {
			if w := rl.GetMouseWheelMove(); w != 0 {
				e.popDesp -= w * 60
			}
		}
		e.popDesp = float32(math.Max(0, math.Min(float64(e.popDesp), float64(len(lista))*26-float64(area.Height))))
		rl.BeginScissorMode(int32(area.X), int32(area.Y), int32(area.Width), int32(area.Height))
		for i, tx := range lista {
			y := area.Y + float32(i)*26 - e.popDesp
			if y+26 < area.Y || y > area.Y+area.Height {
				continue
			}
			fila := rl.Rectangle{X: area.X, Y: y, Width: area.Width, Height: 24}
			enc := rl.CheckCollisionPointRec(mouse, fila) && rl.CheckCollisionPointRec(mouse, area)
			s, c := tx, textoUI
			if tx == "" {
				s, c = "none", tenue
			}
			if tx == leerLectura(p.valor()).Ruta {
				rl.DrawRectangleRec(fila, rl.Color{0x6c, 0x3c, 0xb0, 160})
			} else if enc {
				rl.DrawRectangleRec(fila, rl.Color{0x6c, 0x3c, 0xb0, 70})
			}
			a.fUIc.Texto(recortar(a.fUIc, s, fila.Width-12), fila.X+6, fila.Y+2, c)
			if enc && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
				l := leerLectura(p.V) // la imagen nueva se lee como la anterior
				l.Ruta = tx
				a.tallerParam(p.K, l.Valor(), false)
				a.cerrarSelector()
			}
		}
		rl.EndScissorMode()
		if len(e.texturas) == 0 {
			a.fUIc.Texto("No images in the project.", area.X+6, area.Y+34, tenue)
		} else if len(lista) == 1 {
			a.fUIc.Texto("No image matches the filter.", area.X+6, area.Y+34, tenue)
		}
		return
	}
	// color: cuadro de saturación (→) y brillo (↑), barra de tono, y el #hex
	sv := rl.Rectangle{X: r.X + 14, Y: r.Y + 36, Width: r.Width - 28, Height: 170}
	tono := rl.Rectangle{X: sv.X, Y: sv.Y + sv.Height + 10, Width: sv.Width, Height: 16}
	puro := rl.ColorFromHSV(e.popHSV.X, 1, 1)
	rl.DrawRectangleGradientH(int32(sv.X), int32(sv.Y), int32(sv.Width), int32(sv.Height), rl.White, puro)
	rl.DrawRectangleGradientV(int32(sv.X), int32(sv.Y), int32(sv.Width), int32(sv.Height), rl.Color{0, 0, 0, 0}, rl.Black)
	for i := 0; i < int(tono.Width); i += 2 {
		rl.DrawRectangle(int32(tono.X)+int32(i), int32(tono.Y), 2, int32(tono.Height), rl.ColorFromHSV(float32(i)/tono.Width*360, 1, 1))
	}
	// marcas
	mx, my := sv.X+e.popHSV.Y*sv.Width, sv.Y+(1-e.popHSV.Z)*sv.Height
	rl.DrawCircleLines(int32(mx), int32(my), 6, rl.White)
	rl.DrawCircleLines(int32(mx), int32(my), 7, rl.Black)
	tx := tono.X + e.popHSV.X/360*tono.Width
	rl.DrawRectangleLinesEx(rl.Rectangle{X: tx - 2, Y: tono.Y - 3, Width: 5, Height: tono.Height + 6}, 1, rl.White)
	if rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
		if rl.CheckCollisionPointRec(mouse, sv) {
			e.popArr = 1
		} else if rl.CheckCollisionPointRec(mouse, tono) {
			e.popArr = 2
		}
	}
	if !rl.IsMouseButtonDown(rl.MouseButtonLeft) {
		e.popArr = 0
	}
	cambio := false
	switch e.popArr {
	case 1:
		e.popHSV.Y = float32(math.Max(0, math.Min(1, float64((mouse.X-sv.X)/sv.Width))))
		e.popHSV.Z = float32(math.Max(0, math.Min(1, float64(1-(mouse.Y-sv.Y)/sv.Height))))
		cambio = true
	case 2:
		e.popHSV.X = float32(math.Max(0, math.Min(359.9, float64((mouse.X-tono.X)/tono.Width*360))))
		cambio = true
	}
	c := rl.ColorFromHSV(e.popHSV.X, e.popHSV.Y, e.popHSV.Z)
	c.A = e.popA
	hex := colorAHex(c)
	if cambio && hex != p.V {
		a.tallerParam(p.K, hex, false)
	}
	// abajo: la muestra y el #hex (clic: escribirlo)
	y := tono.Y + tono.Height + 14
	rl.DrawRectangleRec(rl.Rectangle{X: sv.X, Y: y, Width: 40, Height: 24}, rl.Color{R: c.R, G: c.G, B: c.B, A: 255})
	caja := rl.Rectangle{X: sv.X + 52, Y: y, Width: sv.Width - 52, Height: 24}
	if e.editK == "#"+p.K {
		a.campoTexto(caja, e.editBuf)
	} else {
		chaflan(caja.X, caja.Y, caja.Width, caja.Height, 4, rl.Color{14, 8, 22, 255}, rl.Color{0xb0, 0x6c, 0xff, 90})
		a.fUIc.Texto(p.valor()+"   (sRGB)", caja.X+8, caja.Y+2, textoUI)
		if rl.CheckCollisionPointRec(mouse, caja) && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
			e.editK, e.editBuf = "#"+p.K, p.valor()
		}
	}
}

// teclearPerilla: el teclado mientras se escribe un valor. Devuelve true si lo tomó.
func (a *App) teclearPerilla() bool {
	t := a.tal
	if t == nil {
		return false
	}
	e := &t.per
	if e.editK == "" {
		if e.popK == "" {
			return false
		}
		if rl.IsKeyPressed(rl.KeyEscape) {
			a.cerrarSelector()
			return true
		}
		if p := t.perilla(e.popK); p != nil && p.Tipo == "Texture2D" { // escribir achica la lista
			for c := rl.GetCharPressed(); c != 0; c = rl.GetCharPressed() {
				e.popFiltro += string(rune(c))
				e.popDesp = 0
			}
			if (rl.IsKeyPressed(rl.KeyBackspace) || rl.IsKeyPressedRepeat(rl.KeyBackspace)) && e.popFiltro != "" {
				r := []rune(e.popFiltro)
				e.popFiltro = string(r[:len(r)-1])
				e.popDesp = 0
			}
			return true
		}
		return false
	}
	for {
		c := rl.GetCharPressed()
		if c == 0 {
			break
		}
		e.editBuf += string(rune(c))
	}
	if (rl.IsKeyPressed(rl.KeyBackspace) || rl.IsKeyPressedRepeat(rl.KeyBackspace)) && len(e.editBuf) > 0 {
		r := []rune(e.editBuf)
		e.editBuf = string(r[:len(r)-1])
	}
	if rl.IsKeyPressed(rl.KeyEscape) {
		e.editK = ""
		return true
	}
	if rl.IsKeyPressed(rl.KeyEnter) || rl.IsKeyPressed(rl.KeyKpEnter) {
		k, v := e.editK, strings.TrimSpace(e.editBuf)
		e.editK = ""
		if strings.HasPrefix(k, "#") { // el #hex del selector de color
			k = k[1:]
			if c, ok := hexAColor(v); ok {
				e.popHSV, e.popA = rl.ColorToHSV(rl.Color{R: c.R, G: c.G, B: c.B, A: 255}), c.A
				v = colorAHex(c)
			}
		}
		a.tallerParam(k, v, true)
		if p := t.perilla(k); p != nil {
			for _, f := range p.numeros() {
				p.agrandar(f)
			}
		}
	}
	return true
}

// filtrar: las que contienen todas las palabras del filtro (sin mayúsculas).
func filtrar(l []string, filtro string) []string {
	ps := strings.Fields(strings.ToLower(filtro))
	if len(ps) == 0 {
		return l
	}
	var out []string
fuera:
	for _, x := range l {
		lx := strings.ToLower(x)
		for _, p := range ps {
			if !strings.Contains(lx, p) {
				continue fuera
			}
		}
		out = append(out, x)
	}
	return out
}
