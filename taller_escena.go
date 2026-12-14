package main

// La escena del juego (etapa 2): un .j3o que el juego guardó con su escena tal
// cual la arma (la malla, las texturas que genera en código, los valores que
// calcula al correr). El taller la abre con sus propios materiales, y cada uno
// se edita por separado: las perillas son las de ese material, con sus valores.

import (
	"fmt"
	"strconv"
	"strings"
)

type parteEscena struct {
	I      int
	Def    string
	Nombre string
	Geoms  int
}

func (p parteEscena) texto() string {
	n := p.Nombre
	if n == "" {
		n = nombreMaterial(p.Def)
	}
	return fmt.Sprintf("%d %s", p.I+1, strings.ToUpper(n))
}

// escenaDesde: el evento «escena» del motor (una lista vacía: ya no hay escena).
func (t *Taller) escenaDesde(ev map[string]any) {
	t.escena = nil
	t.editando = 0
	l, _ := ev["materiales"].([]any)
	for _, x := range l {
		m, _ := x.(map[string]any)
		i, _ := m["i"].(float64)
		g, _ := m["geometrias"].(float64)
		d, _ := m["def"].(string)
		n, _ := m["nombre"].(string)
		t.escena = append(t.escena, parteEscena{int(i), d, n, int(g)})
	}
	if len(t.escena) > 0 {
		var ns []string
		for _, p := range t.escena {
			ns = append(ns, p.texto())
		}
		t.anotar(fmt.Sprintf("scene with its own materials: %s", strings.Join(ns, " · ")))
	}
}

func (a *App) tallerEditar(i int) {
	t := a.tal
	if t == nil || i < 0 || i >= len(t.escena) {
		return
	}
	t.enviar(map[string]any{"cmd": "editar", "i": i})
	t.anotar(t.yo() + ": editing → " + t.escena[i].texto())
}

// parteDe: «2», «terreno» o el .j3md de una parte de la escena.
func (t *Taller) parteDe(arg string) int {
	if n, err := strconv.Atoi(arg); err == nil && n >= 1 && n <= len(t.escena) {
		return n - 1
	}
	for _, p := range t.escena {
		if strings.EqualFold(p.Nombre, arg) || p.Def == arg || strings.EqualFold(nombreMaterial(p.Def), arg) {
			return p.I
		}
	}
	return -1
}

// filaEscena: las partes de la escena, en dos columnas; devuelve el alto que ocupó.
func (a *App) filaEscena(x, y, w float32) float32 {
	t := a.tal
	if t == nil || len(t.escena) == 0 {
		return 0
	}
	a.fUIc.Texto("SCENE · ITS OWN MATERIALS · CLICK ONE TO EDIT IT", x, y+2, tenue)
	y += 26
	cw := (w - 8) / 2
	for i, p := range t.escena {
		cx := x + float32(i%2)*(cw+8)
		txt := p.texto()
		if p.Geoms > 1 {
			txt += fmt.Sprintf(" ×%d", p.Geoms)
		}
		if a.chipTaller(cx, y+float32(i/2)*30, cw, txt, i == t.editando, ambarUI) {
			a.tallerEditar(i)
		}
	}
	return 26 + float32((len(t.escena)+1)/2)*30 + 6
}

func (t *Taller) textoEscena() string {
	var b strings.Builder
	for _, p := range t.escena {
		marca := "  "
		if p.I == t.editando {
			marca = "● "
		}
		fmt.Fprintf(&b, "%s%d  %-18s %-28s %s\n", marca, p.I+1, p.Nombre, p.Def, cuantos(p.Geoms, "geometry", "geometries"))
	}
	return b.String()
}
