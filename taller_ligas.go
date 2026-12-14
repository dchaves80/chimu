package main

// Perillas ligadas a un JSON del juego (etapa 1, paso 6; punto 5 del
// requerimiento). Un juego puede tener sus perillas fuera del .j3md: en Vein
// Diggers, gemas_brillo.json, que escribe el diseñador. Una liga dice qué
// parámetro del material sale de qué clave de qué archivo:
//
//   taller/ligas.json (en la raíz del proyecto, viaja con el juego en git)
//   {"ligas": [{"material": "MatDefs/Gema.j3md",
//               "archivo": "arte/exportados/gemas_brillo.json",
//               "grupo": "gemas",                 // las variantes: rubí, oro… ("" si no hay)
//               "objeto": "",                     // sin grupo: el objeto con las claves ("" = la raíz)
//               "params": {"Color": "color", "Brillo": "brillo", "Late": "late", "Ritmo": "ritmo_s"}}]}
//
// Con la liga puesta, el material abre con los valores del archivo (de la
// variante elegida), lo que se toca se guarda ahí cambiando solo esa clave, y si
// otro cambia el archivo, el taller lo vuelve a leer. Si no hay liga, el taller
// busca un JSON del proyecto con claves que se parezcan a las perillas y la propone.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type Liga struct {
	Material string            `json:"material"`
	Archivo  string            `json:"archivo"`
	Grupo    string            `json:"grupo,omitempty"`
	Objeto   string            `json:"objeto,omitempty"`
	Params   map[string]string `json:"params"`
	// solo para proponerla
	enCodigo bool
}

type estadoLiga struct {
	liga      *Liga    // la del material abierto (nil: no tiene)
	variante  string   // con grupo: cuál (rubi, oro…)
	variantes []string // con grupo: todas
	mod       time.Time
	prop      []Liga // las que se proponen, la mejor primero
	propDe    string // para qué material se buscaron
	vpop      bool   // la lista de variantes, abierta
	jsons     []string
	reloj     float32
}

func archivoLigas(raiz string) string { return filepath.Join(raiz, "taller", "ligas.json") }

func leerLigas(raiz string) []Liga {
	var f struct {
		Ligas []Liga `json:"ligas"`
	}
	if bs, err := os.ReadFile(archivoLigas(raiz)); err == nil {
		json.Unmarshal(bs, &f)
	}
	return f.Ligas
}

func guardarLigas(raiz string, ls []Liga) error {
	sort.Slice(ls, func(i, j int) bool { return ls[i].Material < ls[j].Material })
	bs, err := json.MarshalIndent(map[string]any{"ligas": ls}, "", "  ")
	if err != nil {
		return err
	}
	os.MkdirAll(filepath.Dir(archivoLigas(raiz)), 0o755)
	return os.WriteFile(archivoLigas(raiz), append(bs, '\n'), 0o644)
}

// ---------- leer y escribir valores en el JSON del juego ----------

// ruta: "gemas.rubi" → ["gemas", "rubi"]; "" → la raíz.
func ruta(p string) []string {
	if p == "" {
		return nil
	}
	return strings.Split(p, ".")
}

func (l *Liga) objeto(variante string) []string {
	if l.Grupo != "" {
		return append(ruta(l.Grupo), variante)
	}
	return ruta(l.Objeto)
}

func bajar(v any, camino []string) (any, bool) {
	for _, c := range camino {
		m, ok := v.(map[string]any)
		if !ok {
			return nil, false
		}
		if v, ok = m[c]; !ok {
			return nil, false
		}
	}
	return v, true
}

// variantesDe: las claves del grupo cuyo valor es un objeto, en el orden del archivo.
func variantesDe(src []byte, grupo string) []string {
	d := json.NewDecoder(bytes.NewReader(src))
	var out []string
	camino := []string{}
	objetivo := strings.Join(ruta(grupo), ".")
	recorrerJSON(d, camino, func(c []string, esObjeto bool) {
		if esObjeto && len(c) > 0 && strings.Join(c[:len(c)-1], ".") == objetivo {
			out = append(out, c[len(c)-1])
		}
	})
	return out
}

// recorrerJSON: llama a f con el camino de cada valor (y si es un objeto), en orden.
func recorrerJSON(d *json.Decoder, camino []string, f func([]string, bool)) error {
	t, err := d.Token()
	if err != nil {
		return err
	}
	switch t {
	case json.Delim('{'):
		f(camino, true)
		for d.More() {
			k, err := d.Token()
			if err != nil {
				return err
			}
			if err := recorrerJSON(d, append(append([]string{}, camino...), k.(string)), f); err != nil {
				return err
			}
		}
		_, err = d.Token()
		return err
	case json.Delim('['):
		f(camino, false)
		for i := 0; d.More(); i++ {
			if err := recorrerJSON(d, append(append([]string{}, camino...), strconv.Itoa(i)), f); err != nil {
				return err
			}
		}
		_, err = d.Token()
		return err
	}
	f(camino, false)
	return nil
}

// reemplazarValor: cambia en el texto solo el valor de esa clave (un número, un
// texto o un booleano), sin tocar el resto del archivo: ni el orden, ni los
// espacios, ni las otras claves.
func reemplazarValor(src []byte, camino []string, nuevo string) ([]byte, error) {
	d := json.NewDecoder(bytes.NewReader(src))
	d.UseNumber()
	ini, fin := -1, -1
	var buscar func(c []string) error
	buscar = func(c []string) error {
		antes := int(d.InputOffset())
		t, err := d.Token()
		if err != nil {
			return err
		}
		switch t {
		case json.Delim('{'):
			for d.More() {
				k, err := d.Token()
				if err != nil {
					return err
				}
				if err := buscar(append(append([]string{}, c...), k.(string))); err != nil {
					return err
				}
			}
			_, err = d.Token()
			return err
		case json.Delim('['):
			for i := 0; d.More(); i++ {
				if err := buscar(append(append([]string{}, c...), strconv.Itoa(i))); err != nil {
					return err
				}
			}
			_, err = d.Token()
			return err
		}
		if fin < 0 && strings.Join(c, "\x00") == strings.Join(camino, "\x00") {
			// el valor empieza después de los espacios, los dos puntos y las comas que hay desde el token anterior
			i := antes
			for i < len(src) && strings.ContainsRune(" \t\r\n:,", rune(src[i])) {
				i++
			}
			ini, fin = i, int(d.InputOffset())
		}
		return nil
	}
	if err := buscar(nil); err != nil {
		return nil, err
	}
	if ini < 0 {
		return nil, fmt.Errorf("no está la clave %s", strings.Join(camino, "."))
	}
	out := append([]byte{}, src[:ini]...)
	out = append(out, nuevo...)
	return append(out, src[fin:]...), nil
}

// valorParaJSON: el valor de una perilla, escrito como el que ya estaba en el archivo.
func valorParaJSON(p *Perilla, viejo any, v string) (string, bool) {
	switch x := viejo.(type) {
	case string:
		if p.Tipo == "Vector4" && p.Texto == "Color" && strings.HasPrefix(x, "#") {
			v = strings.ToLower(v)
			if len(x) == 7 && len(v) == 9 && strings.HasSuffix(v, "ff") {
				v = v[:7]
			}
			b, _ := json.Marshal(v)
			return string(b), true
		}
	case float64:
		if p.Tipo == "Float" || p.Tipo == "Int" {
			f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
			if err != nil {
				return "", false
			}
			s := strconv.FormatFloat(f, 'f', -1, 64)
			if p.Tipo == "Float" && !strings.Contains(s, ".") && !strings.ContainsAny(s, "eE") {
				s += ".0"
			}
			return s, true
		}
	case bool:
		if p.Tipo == "Boolean" {
			return strconv.FormatBool(v == "true"), true
		}
	}
	return "", false
}

// valorDeJSON: lo que va al motor desde el valor del archivo.
func valorDeJSON(p *Perilla, v any) (string, bool) {
	switch x := v.(type) {
	case string:
		if p.Tipo == "Vector4" && p.Texto == "Color" && strings.HasPrefix(x, "#") && (len(x) == 7 || len(x) == 9) {
			if len(x) == 7 {
				x += "ff"
			}
			return strings.ToLower(x), true
		}
	case float64:
		if p.Tipo == "Float" || p.Tipo == "Int" {
			return strconv.FormatFloat(x, 'f', -1, 64), true
		}
	case bool:
		if p.Tipo == "Boolean" {
			return strconv.FormatBool(x), true
		}
	}
	return "", false
}

// ---------- proponer una liga ----------

var reNoAlfa = regexp.MustCompile(`[^a-z0-9]`)

func normal(s string) string { return reNoAlfa.ReplaceAllString(strings.ToLower(s), "") }

// seParecen: «Ritmo» y «ritmo_s», «Color» y «color».
func seParecen(param, clave string) bool {
	p, c := normal(param), normal(clave)
	if p == "" || c == "" {
		return false
	}
	return p == c || (len(p) >= 3 && strings.HasPrefix(c, p)) || (len(c) >= 3 && strings.HasPrefix(p, c))
}

// emparejar: las perillas que tienen una clave parecida, con un valor de su tipo, en el objeto.
func emparejar(ps []*Perilla, obj map[string]any) map[string]string {
	out := map[string]string{}
	usadas := map[string]bool{}
	for _, p := range ps {
		for k, v := range obj {
			if usadas[k] || !seParecen(p.K, k) {
				continue
			}
			if _, ok := valorDeJSON(p, v); ok {
				out[p.K], usadas[k] = k, true
				break
			}
		}
	}
	return out
}

// proponerLigas: los JSON del proyecto con claves que se parecen a las perillas
// del material (al menos dos), la mejor primero: la que el código del juego
// nombra con su ruta, después la que liga más perillas.
func proponerLigas(material string, ps []*Perilla, jsons []string, raiz string, codigo string) []Liga {
	var out []Liga
	for _, j := range jsons {
		bs, err := os.ReadFile(filepath.Join(raiz, j))
		if err != nil || len(bs) > 1<<20 {
			continue
		}
		var doc any
		if json.Unmarshal(bs, &doc) != nil {
			continue
		}
		mejor := Liga{}
		// cada objeto; si su padre tiene varios hermanos con las mismas claves, el padre es un grupo
		var mirar func(v any, camino []string)
		mirar = func(v any, camino []string) {
			m, ok := v.(map[string]any)
			if !ok {
				return
			}
			// al menos dos, y casi todas las claves del objeto: si no, es un parecido de casualidad
			if par := emparejar(ps, m); len(par) >= 2 && len(par)*4 >= len(m)*3 && len(par) > len(mejor.Params) {
				l := Liga{Material: material, Archivo: j, Objeto: strings.Join(camino, "."), Params: par}
				if len(camino) > 0 {
					padre, _ := bajar(doc, camino[:len(camino)-1])
					if pm, ok := padre.(map[string]any); ok {
						iguales := 0
						for _, h := range pm {
							if hm, ok := h.(map[string]any); ok && len(emparejar(ps, hm)) == len(par) {
								iguales++
							}
						}
						if iguales >= 2 {
							l.Grupo, l.Objeto = strings.Join(camino[:len(camino)-1], "."), ""
						}
					}
				}
				mejor = l
			}
			for k, h := range m {
				mirar(h, append(append([]string{}, camino...), k))
			}
		}
		mirar(doc, nil)
		if mejor.Archivo != "" {
			mejor.enCodigo = strings.Contains(codigo, j)
			out = append(out, mejor)
		}
	}
	sort.SliceStable(out, func(i, k int) bool {
		if out[i].enCodigo != out[k].enCodigo {
			return out[i].enCodigo
		}
		if len(out[i].Params) != len(out[k].Params) {
			return len(out[i].Params) > len(out[k].Params)
		}
		return out[i].Archivo < out[k].Archivo
	})
	return out
}

// codigoDe: el código Java/Kotlin del módulo, para ver qué archivos nombra.
func codigoDe(m ModuloJME) string {
	var b strings.Builder
	if m.Build == "" {
		return ""
	}
	filepath.WalkDir(m.Dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != m.Dir && (strings.HasPrefix(d.Name(), ".") || talSaltear[d.Name()]) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(p, ".java") || strings.HasSuffix(p, ".kt") {
			if bs, err := os.ReadFile(p); err == nil {
				b.Write(bs)
			}
		}
		return nil
	})
	return b.String()
}

// ---------- en la solapa ----------

// jsonsDe: los .json del proyecto (los de git), sin los de Chimu ni los de las herramientas de Node.
func jsonsDe(raiz string) []string {
	var out []string
	for _, f := range archivosDe(raiz) {
		if strings.HasSuffix(f, ".json") && !strings.HasPrefix(f, ".claude/") && !strings.HasPrefix(f, "taller/") &&
			!strings.HasSuffix(f, "package.json") && !strings.HasSuffix(f, "package-lock.json") {
			out = append(out, f)
		}
	}
	return out
}

// ligarMaterial: con las perillas del material recién llegadas, su liga (si tiene) o una propuesta.
func (a *App) ligarMaterial() {
	t := a.tal
	lg := &t.lg
	anterior := lg.liga
	lg.liga, lg.vpop = nil, false
	if len(t.escena) > 0 { // en una escena mandan los valores que le puso el juego: no se los pisa con el JSON
		lg.prop, lg.propDe = nil, ""
		return
	}
	for _, l := range leerLigas(t.raiz) {
		if l.Material == t.material {
			l := l
			lg.liga = &l
		}
	}
	if lg.liga == nil {
		if lg.propDe != t.material && t.mod.Build != "" && t.material != talLighting {
			lg.propDe = t.material
			if lg.jsons == nil {
				lg.jsons = jsonsDe(t.raiz)
			}
			lg.prop = proponerLigas(t.material, t.per.lista, lg.jsons, t.raiz, codigoDe(t.mod))
		}
		return
	}
	nueva := anterior == nil || anterior.Archivo != lg.liga.Archivo
	if nueva {
		lg.variante = "" // recién ligada: la variante que nombra el modelo (gema_rubi.glb → rubi), o la primera
	}
	a.leerLiga(nueva)
}

// leerLiga: los valores del archivo (de la variante elegida) van al motor.
func (a *App) leerLiga(anotar bool) {
	t := a.tal
	lg := &t.lg
	l := lg.liga
	src, err := os.ReadFile(filepath.Join(t.raiz, l.Archivo))
	if err != nil {
		t.anotar("ERROR the knobs file is gone: " + l.Archivo)
		return
	}
	if st, err := os.Stat(filepath.Join(t.raiz, l.Archivo)); err == nil {
		lg.mod = st.ModTime()
	}
	var doc any
	if err := json.Unmarshal(src, &doc); err != nil {
		t.anotar("ERROR " + l.Archivo + " is not valid JSON: " + err.Error())
		return
	}
	if l.Grupo != "" {
		lg.variantes = variantesDe(src, l.Grupo)
		esta := false
		for _, v := range lg.variantes {
			esta = esta || v == lg.variante
		}
		if !esta {
			lg.variante = ""
			for _, v := range lg.variantes { // la que nombra el modelo (gema_rubi.glb → rubi), o la primera
				if strings.Contains(normal(filepath.Base(t.modelo)), normal(v)) {
					lg.variante = v
				}
			}
			if lg.variante == "" && len(lg.variantes) > 0 {
				lg.variante = lg.variantes[0]
			}
		}
	}
	obj, ok := bajar(doc, l.objeto(lg.variante))
	m, _ := obj.(map[string]any)
	if !ok || m == nil {
		t.anotar("ERROR " + l.Archivo + " has no " + strings.Join(l.objeto(lg.variante), "."))
		return
	}
	n := 0
	for param, clave := range l.Params {
		p := t.perilla(param)
		if p == nil {
			continue
		}
		if v, ok := valorDeJSON(p, m[clave]); ok {
			n++
			if v != p.V {
				a.tallerParam(param, v, false)
			}
		}
	}
	if anotar {
		s := fmt.Sprintf("knobs from %s", l.Archivo)
		if lg.variante != "" {
			s += " · " + lg.variante
		}
		t.anotar(fmt.Sprintf("%s (%d)", s, n))
	}
}

// guardarEnLiga: una perilla ligada que se tocó: se guarda en el archivo, solo esa clave.
func (t *Taller) guardarEnLiga(k, v string) {
	l := t.lg.liga
	if l == nil || t.noGuardar {
		return
	}
	clave, ok := l.Params[k]
	p := t.perilla(k)
	if !ok || p == nil {
		return
	}
	ruta := filepath.Join(t.raiz, l.Archivo)
	src, err := os.ReadFile(ruta)
	if err != nil {
		t.anotar("ERROR could not read " + l.Archivo)
		return
	}
	var doc any
	json.Unmarshal(src, &doc)
	camino := append(l.objeto(t.lg.variante), clave)
	viejo, _ := bajar(doc, camino)
	nuevo, ok := valorParaJSON(p, viejo, v)
	if !ok {
		return
	}
	out, err := reemplazarValor(src, camino, nuevo)
	if err != nil {
		t.anotar("ERROR " + err.Error())
		return
	}
	if bytes.Equal(out, src) {
		return
	}
	if err := os.WriteFile(ruta, out, 0o644); err != nil {
		t.anotar("ERROR could not save " + l.Archivo + ": " + err.Error())
		return
	}
	if st, err := os.Stat(ruta); err == nil {
		t.lg.mod = st.ModTime()
	}
	t.anotar(fmt.Sprintf("saved %s = %s in %s", strings.Join(camino, "."), nuevo, filepath.Base(l.Archivo)))
}

// pasoLiga: cada segundo, si otro cambió el archivo (el diseñador, un agente), se lo vuelve a leer.
func (a *App) pasoLiga(dt float32) {
	t := a.tal
	lg := &t.lg
	if lg.liga == nil {
		return
	}
	if lg.reloj += dt; lg.reloj < 1 {
		return
	}
	lg.reloj = 0
	if st, err := os.Stat(filepath.Join(t.raiz, lg.liga.Archivo)); err == nil && !st.ModTime().Equal(lg.mod) {
		t.anotar("reloaded: " + lg.liga.Archivo)
		a.leerLiga(false)
	}
}

// ligar: guarda la propuesta en taller/ligas.json y la usa.
func (a *App) ligar(l Liga) {
	t := a.tal
	ls := leerLigas(t.raiz)
	out := ls[:0]
	for _, x := range ls {
		if x.Material != l.Material {
			out = append(out, x)
		}
	}
	out = append(out, l)
	if err := guardarLigas(t.raiz, out); err != nil {
		t.anotar("ERROR could not save the binding: " + err.Error())
		return
	}
	ks := make([]string, 0, len(l.Params))
	for k, v := range l.Params {
		ks = append(ks, k+"←"+v)
	}
	sort.Strings(ks)
	t.anotar(t.yo() + fmt.Sprintf(": bound %s to %s (%s) · saved in taller/ligas.json", nombreMaterial(l.Material), l.Archivo, strings.Join(ks, ", ")))
	a.ligarMaterial()
}

func (a *App) desligar() {
	t := a.tal
	if t.lg.liga == nil {
		return
	}
	ls := leerLigas(t.raiz)
	out := ls[:0]
	for _, x := range ls {
		if x.Material != t.material {
			out = append(out, x)
		}
	}
	if err := guardarLigas(t.raiz, out); err != nil {
		t.anotar("ERROR " + err.Error())
		return
	}
	t.anotar(t.yo() + ": unbound " + nombreMaterial(t.material) + " from " + t.lg.liga.Archivo)
	t.lg.liga, t.lg.propDe = nil, ""
	a.ligarMaterial()
}

func (a *App) elegirVariante(v string, porModelo bool) {
	t := a.tal
	if t.lg.liga == nil || v == t.lg.variante {
		return
	}
	t.lg.variante = v
	if porModelo {
		t.anotar(t.lg.liga.Grupo + " → " + v + " (it matches the model)")
	} else {
		t.anotar(t.yo() + ": " + t.lg.liga.Grupo + " → " + v)
	}
	a.leerLiga(false)
}

// filaLiga: debajo del modelo, de dónde salen las perillas (o la propuesta de ligarlas).
func (a *App) filaLiga(x, y, w float32) {
	t := a.tal
	lg := &t.lg
	verde := verdeUI
	if lg.liga != nil {
		vw := float32(0)
		if lg.liga.Grupo != "" {
			vw = 150
		}
		s := "JSON  " + filepath.Base(lg.liga.Archivo)
		if a.chipTaller(x, y, w-vw-44, s, true, verde) {
			lg.vpop = false
		}
		if vw > 0 && a.chipTaller(x+w-vw-38, y, vw, mayus(lg.variante)+"  ▾", lg.vpop, verde) {
			lg.vpop = !lg.vpop
		}
		if a.chipTaller(x+w-32, y, 32, "✕", false, tenue) {
			a.desligar()
		}
		return
	}
	if len(t.escena) > 0 {
		a.fUIc.Texto(recortar(a.fUIc, "values as the game left them in the scene", w), x, y+4, tenue)
		return
	}
	if len(lg.prop) == 0 {
		a.fUIc.Texto(recortar(a.fUIc, "no game JSON has these knobs", w), x, y+4, tenue)
		return
	}
	p := lg.prop[0]
	s := fmt.Sprintf("BIND KNOBS TO %s (%d)", filepath.Base(p.Archivo), len(p.Params))
	if a.chipTaller(x, y, w, s, false, verde) {
		a.ligar(p)
	}
}

func (t *Taller) rectVariantes(x, y float32) rl.Rectangle {
	return rl.Rectangle{X: x, Y: y, Width: 220, Height: float32(len(t.lg.variantes))*28 + 16}
}

// antesDeVariantes y dibujarVariantes: la lista de variantes (rubí, oro…), encima de todo.
func (a *App) antesDeVariantes(x, y float32) {
	t := a.tal
	if t == nil || !t.lg.vpop {
		return
	}
	if rl.CheckCollisionPointRec(rl.GetMousePosition(), t.rectVariantes(x, y)) {
		t.per.bloqueo = true
	} else if rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
		t.lg.vpop, t.per.bloqueo = false, true
	}
}

func (a *App) dibujarVariantes(x, y float32) {
	t := a.tal
	if t == nil || !t.lg.vpop {
		return
	}
	r := t.rectVariantes(x, y)
	chaflan(r.X, r.Y, r.Width, r.Height, 8, rl.Color{4, 14, 8, 250}, verdeUI)
	mouse := rl.GetMousePosition()
	for i, v := range t.lg.variantes {
		fila := rl.Rectangle{X: r.X + 8, Y: r.Y + 8 + float32(i)*28, Width: r.Width - 16, Height: 26}
		enc := rl.CheckCollisionPointRec(mouse, fila)
		if v == t.lg.variante {
			rl.DrawRectangleRec(fila, rl.Color{0x10, 0x60, 0x30, 170})
		} else if enc {
			rl.DrawRectangleRec(fila, rl.Color{0x10, 0x60, 0x30, 80})
		}
		a.fUIc.Texto(v, fila.X+8, fila.Y+3, textoUI)
		if enc && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
			a.elegirVariante(v, false)
			t.lg.vpop = false
		}
	}
}
