package main

// Los agentes en la solapa del taller (etapa 2, a1): la persona invita a los
// que quiera (en general uno, el de shaders) y su consola aparece a un costado:
// la misma sesión de siempre, no una copia. Lo que cada uno hace queda en el
// registro con su nombre. Clic en una consola: el teclado es de ella; clic en
// el resto del taller: vuelve al taller.

import (
	"fmt"
	"slices"
	"strings"

	ultraviolet "github.com/charmbracelet/ultraviolet"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// invitarAlTaller: suma la consola del rol a la solapa. Con avisar, se le escribe en
// su consola que está en el taller (cuando lo invita la persona, no cuando entra solo).
func (a *App) invitarAlTaller(id string, avisar bool) error {
	t := a.tal
	if t == nil {
		return fmt.Errorf("the lab is not open")
	}
	term := a.terms[id]
	if term == nil {
		return fmt.Errorf("there is no «%s» in the team", id)
	}
	if slices.Contains(t.invitados, id) {
		return nil
	}
	t.invitados = append(t.invitados, id)
	nom, _ := a.nombreDe(id)
	if avisar {
		t.anotar(t.yo() + " invited " + nom)
		if term.viva.Load() {
			term.Pegar(personalizar(fmt.Sprintf("[Taller de shaders] {persona} te invitó al taller (⬡ SHADER LAB): ve en vivo todo lo que hagas "+
				"con `chimu taller …` y tu consola está a su lado. Ahora hay %s sobre %s. Mirá el estado con `chimu taller` "+
				"(`chimu taller --help` dice todo) y esperá lo que te pida, o contale en una línea qué vas a hacer.",
				nombreMaterial(t.material), nombreModelo(t.modelo))))
			term.enviar(ultraviolet.KeyPressEvent{Code: ultraviolet.KeyEnter})
		}
	} else {
		t.anotar(nom + " joined the lab")
	}
	return nil
}

func (a *App) sacarDelTaller(id string) {
	t := a.tal
	if t == nil {
		return
	}
	i := slices.Index(t.invitados, id)
	if i < 0 {
		return
	}
	t.invitados = slices.Delete(t.invitados, i, i+1)
	if t.consola == id {
		t.consola = ""
	}
	nom, _ := a.nombreDe(id)
	t.anotar(nom + " left the lab")
}

// anchoAgentes: el panel de la derecha, más ancho si hay consolas.
func (a *App) anchoAgentes(W float32) float32 {
	if a.tal != nil && len(a.tal.invitados) > 0 {
		return float32(min(640, max(420, float64(W)*0.30)))
	}
	return 260
}

// panelAgentes: las consolas de los invitados, una debajo de la otra, y el botón para invitar.
func (a *App) panelAgentes(r rl.Rectangle) {
	t := a.tal
	t.areaCons = map[string]rl.Rectangle{}
	// arriba: invitar (la lista de los que no están)
	b := "+ INVITE  ▾"
	bw := a.fUIc.Medir(b) + 24
	if a.chipTaller(r.X+r.Width-bw, r.Y, bw, b, t.invPop, cianNeon) {
		t.invPop = !t.invPop
	}
	y := r.Y + 38
	if len(t.invitados) == 0 {
		for i, l := range acomodar(a.fUIc, "Invite an agent: its console comes here, with its own session, and whatever it does with `chimu taller` shows up live.", r.Width) {
			a.fUIc.Texto(l, r.X, y+4+float32(i)*22, tenue)
		}
	} else {
		h := (r.Y + r.Height - y) / float32(len(t.invitados))
		for _, id := range slices.Clone(t.invitados) {
			if a.terms[id] == nil {
				continue
			}
			cr := rl.Rectangle{X: r.X, Y: y, Width: r.Width, Height: h - 8}
			a.dibujarTerm(id, cr, a.fTm, a.fTmb, t.consola == id)
			t.areaCons[id] = a.areaTerm[id]
			// ✕ arriba a la derecha: sale del taller (su sesión sigue)
			if a.chipTaller(cr.X+cr.Width-34, cr.Y, 30, "✕", false, tenue) {
				a.sacarDelTaller(id)
			}
			y += h
		}
	}
	if t.invPop {
		a.listaInvitar(rl.Rectangle{X: r.X + r.Width - 260, Y: r.Y + 34, Width: 260})
	}
}

func (a *App) listaInvitar(r rl.Rectangle) {
	t := a.tal
	var ids []string
	for _, id := range a.orden {
		if !slices.Contains(t.invitados, id) {
			ids = append(ids, id)
		}
	}
	r.Height = float32(len(ids))*28 + 16
	if len(ids) == 0 {
		r.Height = 44
	}
	t.rectInv = r
	chaflan(r.X, r.Y, r.Width, r.Height, 8, rl.Color{0, 14, 18, 250}, cianNeon)
	if len(ids) == 0 {
		a.fUIc.Texto("everyone is here", r.X+12, r.Y+12, tenue)
		return
	}
	mouse := rl.GetMousePosition()
	for i, id := range ids {
		fila := rl.Rectangle{X: r.X + 8, Y: r.Y + 8 + float32(i)*28, Width: r.Width - 16, Height: 26}
		enc := rl.CheckCollisionPointRec(mouse, fila)
		if enc {
			rl.DrawRectangleRec(fila, rl.Color{0x10, 0x50, 0x60, 120})
		}
		nom, col := a.nombreDe(id)
		rl.DrawRectangle(int32(fila.X+4), int32(fila.Y+8), 8, 8, col)
		a.fUIc.Texto(nom, fila.X+20, fila.Y+3, textoUI)
		if enc && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
			if err := a.invitarAlTaller(id, true); err != nil {
				t.anotar("ERROR " + err.Error())
			}
			t.invPop = false
		}
	}
}

// antesDeAgentes: la lista de invitar se cierra con un clic afuera; un clic en
// una consola le da el teclado, y uno en el resto del taller se lo devuelve.
func (a *App) antesDeAgentes() {
	t := a.tal
	if t == nil {
		return
	}
	mouse := rl.GetMousePosition()
	if !rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
		return
	}
	if t.invPop {
		if rl.CheckCollisionPointRec(mouse, t.rectInv) {
			t.per.bloqueo = true
			return
		}
		t.invPop = false
	}
	t.consola = ""
	for id, ar := range t.areaCons {
		if rl.CheckCollisionPointRec(mouse, ar) {
			t.consola = id
			a.enfocar(id)
		}
	}
}

// entradaConsolaTaller: con una consola del taller elegida, el teclado y el mouse son suyos.
// Devuelve true si se ocupó del teclado (los atajos del taller no corren).
func (a *App) entradaConsolaTaller() bool {
	t := a.tal
	if t == nil {
		return false
	}
	shift := rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift)
	vent := rl.IsWindowFocused()
	for _, id := range t.invitados {
		if term := a.terms[id]; term != nil {
			term.Enfocar(vent && t.consola == id)
		}
	}
	a.ratonTerminales(t.areaCons, rl.GetMousePosition(), rl.GetMouseWheelMove(), shift)
	if t.consola == "" || a.terms[t.consola] == nil {
		return false
	}
	ctrl := rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl)
	alt := rl.IsKeyDown(rl.KeyLeftAlt)
	if alt {
		return false // Alt+T, Alt+I…: los atajos de la app siguen andando
	}
	a.teclearTerminal(a.terms[t.consola], alt, ctrl, shift)
	return true
}

func invitadosTexto(a *App) string {
	var ns []string
	for _, id := range a.tal.invitados {
		n, _ := a.nombreDe(id)
		ns = append(ns, n)
	}
	return strings.Join(ns, ", ")
}
