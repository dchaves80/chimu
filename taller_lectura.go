package main

// Cómo se lee una textura (req002): borde (wrap), filtro y anisotropía. Viaja en el valor de la perilla, delante de
// la ruta, con las palabras de un .j3m de jME: «WrapRepeat MinTrilinear Aniso8 texturas/x.png». Sin palabras: lo de jME
// (estirar el borde, trilinear). El motor (Motor.Lectura) las aplica y las devuelve igual en el valor.

import (
	"fmt"
	"strconv"
	"strings"
)

// Lectura: lo que dice el valor de una perilla de textura.
type Lectura struct {
	WrapU, WrapV string // Repeat, EdgeClamp, MirroredRepeat ("" = lo de jME: EdgeClamp)
	Min, Mag     string // los filtros de jME ("" = Trilinear y Bilinear)
	Aniso        int
	NoFlip       bool // la imagen no se lee dada vuelta («NoFlip»; en un .j3m, sin «Flip»). Por defecto sí, como loadTexture
	Ruta         string
}

func esPalabraLectura(w string) bool {
	if w == "Flip" || w == "NoFlip" {
		return true
	}
	if strings.HasPrefix(w, "Aniso") {
		return len(w) > 5 && w[5] >= '0' && w[5] <= '9'
	}
	for _, p := range []string{"Wrap", "Min", "Mag"} {
		if strings.HasPrefix(w, p) && len(w) > len(p) && w[len(p)] >= 'A' && w[len(p)] <= 'Z' {
			return true
		}
	}
	return false
}

func leerLectura(v string) Lectura {
	var l Lectura
	ps := strings.Fields(v)
	i := 0
	for ; i < len(ps)-1 && esPalabraLectura(ps[i]); i++ {
		w := ps[i]
		switch {
		case strings.HasPrefix(w, "Wrap"):
			m := strings.TrimSuffix(strings.TrimSuffix(w[4:], "_S"), "_T")
			if !strings.HasSuffix(w, "_T") {
				l.WrapU = m
			}
			if !strings.HasSuffix(w, "_S") {
				l.WrapV = m
			}
		case strings.HasPrefix(w, "Min"):
			l.Min = w[3:]
		case strings.HasPrefix(w, "Mag"):
			l.Mag = w[3:]
		case strings.HasPrefix(w, "Aniso"):
			l.Aniso, _ = strconv.Atoi(w[5:])
		case w == "NoFlip":
			l.NoFlip = true
		case w == "Flip":
			l.NoFlip = false
		}
	}
	l.Ruta = strings.Join(ps[i:], " ")
	return l
}

// Valor: la lectura escrita como valor de perilla (solo lo que no es lo de jME).
func (l Lectura) Valor() string {
	if l.Ruta == "" {
		return ""
	}
	var ws []string
	def := func(s string) bool { return s == "" || s == "EdgeClamp" }
	if l.WrapU == l.WrapV {
		if !def(l.WrapU) {
			ws = append(ws, "Wrap"+l.WrapU)
		}
	} else {
		if !def(l.WrapU) {
			ws = append(ws, "Wrap"+l.WrapU+"_S")
		}
		if !def(l.WrapV) {
			ws = append(ws, "Wrap"+l.WrapV+"_T")
		}
	}
	if l.Min != "" && l.Min != "Trilinear" {
		ws = append(ws, "Min"+l.Min)
	}
	if l.Mag != "" && l.Mag != "Bilinear" {
		ws = append(ws, "Mag"+l.Mag)
	}
	if l.Aniso > 1 {
		ws = append(ws, fmt.Sprintf("Aniso%d", l.Aniso))
	}
	if l.NoFlip {
		ws = append([]string{"NoFlip"}, ws...)
	}
	return strings.TrimSpace(strings.Join(ws, " ") + " " + l.Ruta)
}

var wrapCLI = map[string]string{"repeat": "Repeat", "clamp": "EdgeClamp", "stretch": "EdgeClamp", "mirror": "MirroredRepeat"}
var wrapHumano = map[string]string{"": "clamp", "EdgeClamp": "clamp", "Repeat": "repeat", "MirroredRepeat": "mirror"}

// filtroCLI: nearest · linear · trilinear → (Min, Mag).
var filtroCLI = map[string][2]string{"nearest": {"NearestNoMipMaps", "Nearest"}, "linear": {"BilinearNoMipMaps", "Bilinear"},
	"bilinear": {"BilinearNoMipMaps", "Bilinear"}, "trilinear": {"Trilinear", "Bilinear"}}

// Filtro: cómo se llama el filtro, en las palabras del comando.
func (l Lectura) Filtro() string {
	switch {
	case l.Mag == "Nearest" || strings.HasPrefix(l.Min, "Nearest"):
		return "nearest"
	case l.Min == "BilinearNoMipMaps":
		return "linear"
	}
	return "trilinear"
}

// Humano: «repeat · trilinear» (y el eje si difieren, y la anisotropía).
func (l Lectura) Humano() string {
	w := wrapHumano[l.WrapU]
	if l.WrapU != l.WrapV {
		w = "U " + wrapHumano[l.WrapU] + " / V " + wrapHumano[l.WrapV]
	}
	s := w + " · " + l.Filtro()
	if l.Aniso > 1 {
		s += fmt.Sprintf(" · aniso %d", l.Aniso)
	}
	if l.NoFlip {
		s += " · not flipped"
	} else {
		s += " · flipped (Flip)"
	}
	return s
}

// conOpciones: aplica --wrap/--filter/--aniso sobre una lectura. wrap: «repeat» o «repeat/clamp» (U/V).
func (l *Lectura) conOpciones(wrap, filtro, aniso, flip string) error {
	if flip != "" {
		si, ok := siNo(flip)
		if !ok {
			return fmt.Errorf("--flip on|off")
		}
		l.NoFlip = !si
	}
	if wrap != "" {
		uv := strings.SplitN(strings.ToLower(wrap), "/", 2)
		u, ok := wrapCLI[uv[0]]
		if !ok {
			return fmt.Errorf("--wrap is repeat, clamp or mirror (or U/V, like repeat/clamp)")
		}
		v := u
		if len(uv) == 2 {
			if v, ok = wrapCLI[uv[1]]; !ok {
				return fmt.Errorf("--wrap is repeat, clamp or mirror (or U/V, like repeat/clamp)")
			}
		}
		l.WrapU, l.WrapV = u, v
	}
	if filtro != "" {
		f, ok := filtroCLI[strings.ToLower(filtro)]
		if !ok {
			return fmt.Errorf("--filter is nearest, linear or trilinear")
		}
		l.Min, l.Mag = f[0], f[1]
	}
	if aniso != "" {
		n, err := strconv.Atoi(aniso)
		if err != nil || n < 1 || n > 16 {
			return fmt.Errorf("--aniso is 1 to 16")
		}
		l.Aniso = n
	}
	return nil
}

// textoPerilla: el valor de una perilla de textura para la persona: «ruta · repeat · trilinear».
func textoTextura(v string) string {
	l := leerLectura(v)
	if l.Ruta == "" {
		return ""
	}
	return l.Ruta + " · " + l.Humano()
}
