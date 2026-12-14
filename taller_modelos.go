package main

// Los modelos del proyecto en el taller (etapa 1, paso 5): una lista con todos
// los .glb, .gltf, .j3o y .obj del proyecto, que se achica escribiendo. El motor
// carga el elegido centrado y sin cambiarle el tamaño, y lo vuelve a cargar
// cuando el diseñador lo exporta de nuevo.

import (
	"fmt"
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type listaModelos struct {
	abierta bool
	x, y    float32
	filtro  string
	desp    float32
	todos   []string // los del proyecto (se buscan al abrir la lista por primera vez)
	leidos  bool
}

func (t *Taller) rectListaModelos() rl.Rectangle {
	return rl.Rectangle{X: t.lm.x, Y: t.lm.y, Width: 520, Height: 460}
}

// chipModeloProyecto: debajo de las primitivas, el modelo del proyecto (clic: la lista).
func (a *App) chipModeloProyecto(x, y, w float32) {
	t := a.tal
	s := "PROJECT MODEL…"
	activo := false
	if _, prim := talNombreModelo[t.modelo]; !prim {
		s, activo = nombreModelo(t.modelo), true
	}
	if a.chipTaller(x, y, w, s+"  ▾", activo || t.lm.abierta, cianNeon) {
		a.abrirListaModelos(x+w+20, y-10)
	}
}

func (a *App) abrirListaModelos(x, y float32) {
	t := a.tal
	if t.lm.abierta {
		t.lm.abierta = false
		return
	}
	a.cerrarSelector()
	t.modPop = false
	if !t.lm.leidos {
		t.lm.todos, t.lm.leidos = modelosDe(t.mod, t.raiz), true
	}
	t.lm.abierta, t.lm.x, t.lm.y, t.lm.filtro, t.lm.desp = true, x, y, "", 0
}

// antesDeListaModelos: con la lista abierta, el clic adentro es suyo; afuera, la cierra.
func (a *App) antesDeListaModelos() {
	t := a.tal
	if t == nil || !t.lm.abierta {
		return
	}
	if rl.CheckCollisionPointRec(rl.GetMousePosition(), t.rectListaModelos()) {
		t.per.bloqueo = true
	} else if rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
		t.lm.abierta, t.per.bloqueo = false, true
	}
}

// teclearListaModelos: escribir achica la lista; Esc la cierra. Devuelve true si tomó el teclado.
func (a *App) teclearListaModelos() bool {
	t := a.tal
	if t == nil || !t.lm.abierta {
		return false
	}
	for c := rl.GetCharPressed(); c != 0; c = rl.GetCharPressed() {
		t.lm.filtro += string(rune(c))
		t.lm.desp = 0
	}
	if (rl.IsKeyPressed(rl.KeyBackspace) || rl.IsKeyPressedRepeat(rl.KeyBackspace)) && t.lm.filtro != "" {
		r := []rune(t.lm.filtro)
		t.lm.filtro, t.lm.desp = string(r[:len(r)-1]), 0
	}
	if rl.IsKeyPressed(rl.KeyEscape) {
		t.lm.abierta = false
	}
	return true
}

func (a *App) dibujarListaModelos() {
	t := a.tal
	if t == nil || !t.lm.abierta {
		return
	}
	r := t.rectListaModelos()
	chaflan(r.X, r.Y, r.Width, r.Height, 10, rl.Color{10, 4, 18, 250}, cianNeon)
	a.fUIc.Texto("PROJECT MODELS", r.X+14, r.Y+8, cianNeon)
	lista := filtrar(t.lm.todos, t.lm.filtro)
	f := "type to filter"
	if t.lm.filtro != "" {
		f = "filter: " + t.lm.filtro + "_"
	}
	f = recortar(a.fUIc, f+fmt.Sprintf(" · %d", len(lista)), r.Width-a.fUIc.Medir("PROJECT MODELS")-44)
	a.fUIc.Texto(f, r.X+r.Width-14-a.fUIc.Medir(f), r.Y+8, tenue)
	area := rl.Rectangle{X: r.X + 10, Y: r.Y + 36, Width: r.Width - 20, Height: r.Height - 46}
	mouse := rl.GetMousePosition()
	if rl.CheckCollisionPointRec(mouse, area) {
		if w := rl.GetMouseWheelMove(); w != 0 {
			t.lm.desp -= w * 60
		}
	}
	t.lm.desp = float32(math.Max(0, math.Min(float64(t.lm.desp), float64(len(lista))*26-float64(area.Height))))
	rl.BeginScissorMode(int32(area.X), int32(area.Y), int32(area.Width), int32(area.Height))
	for i, m := range lista {
		y := area.Y + float32(i)*26 - t.lm.desp
		if y+26 < area.Y || y > area.Y+area.Height {
			continue
		}
		fila := rl.Rectangle{X: area.X, Y: y, Width: area.Width, Height: 24}
		enc := rl.CheckCollisionPointRec(mouse, fila) && rl.CheckCollisionPointRec(mouse, area)
		if m == t.modelo {
			rl.DrawRectangleRec(fila, rl.Color{0x10, 0x60, 0x70, 170})
		} else if enc {
			rl.DrawRectangleRec(fila, rl.Color{0x10, 0x60, 0x70, 80})
		}
		a.fUIc.Texto(recortar(a.fUIc, m, fila.Width-12), fila.X+6, fila.Y+2, textoUI)
		if enc && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
			a.tallerModelo(m)
			t.lm.abierta = false
		}
	}
	rl.EndScissorMode()
	switch {
	case len(t.lm.todos) == 0:
		a.fUIc.Texto("No .glb, .gltf, .j3o or .obj in the project.", area.X+6, area.Y+8, tenue)
	case len(lista) == 0:
		a.fUIc.Texto("No model matches the filter.", area.X+6, area.Y+8, tenue)
	}
}
