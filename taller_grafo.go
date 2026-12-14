package main

// El grafo abierto en el taller: se edita (por la solapa o por comando), y con
// cada cambio se vuelve a generar el shader en la carpeta de trabajo, fuera del
// juego; el motor lo ve cambiar y lo recarga. Recién al guardar, el grafo y su
// material van a los recursos del juego.

import (
	"crypto/sha1"
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Los grafos de ejemplo que vienen con Chimu (taller/ejemplos): se abren en cualquier proyecto, como uno nuevo.
//
//go:embed taller/ejemplos/*.graph.json
var ejemplosGrafo embed.FS

func ejemplosDeGrafo() []string {
	var out []string
	ms, _ := ejemplosGrafo.ReadDir("taller/ejemplos")
	for _, m := range ms {
		out = append(out, strings.TrimSuffix(m.Name(), ".graph.json"))
	}
	return out
}

func leerEjemplo(nombre string) (*Grafo, error) {
	b, err := ejemplosGrafo.ReadFile("taller/ejemplos/" + nombre + ".graph.json")
	if err != nil {
		return nil, err
	}
	var g Grafo
	if err := json.Unmarshal(b, &g); err != nil {
		return nil, err
	}
	return &g, nil
}

type estadoGrafo struct {
	g         *Grafo
	tipos     map[string]*TipoNodo
	gen       *Generado
	err       string // por qué no se pudo generar (un cable que no va, un ciclo…)
	sucio     bool   // con cambios sin guardar en el juego
	errNodo   string // el nodo del último error de compilación
	pendiente *Grafo // uno nuevo ya armado (de un material a mano), que abrirGrafo toma en vez del vacío
}

// carpetaTrabajo: donde se escribe el shader temporal de este proyecto (fuera del juego).
func carpetaTrabajo(raiz string) string {
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	h := sha1.Sum([]byte(raiz))
	return filepath.Join(base, "chimu", "taller", fmt.Sprintf("%x", h[:6]))
}

// archivoGrafo: el .graph.json de un material, en los recursos del módulo (junto a su .j3md).
func (t *Taller) archivoGrafo(nombre string) string {
	if len(t.mod.Recursos) == 0 {
		return ""
	}
	return filepath.Join(t.mod.Recursos[0], "MatDefs", nombre+".graph.json")
}

// grafosDe: los grafos del módulo (los .graph.json de sus recursos).
func (t *Taller) grafosDe() []string {
	var out []string
	for _, r := range t.mod.Recursos {
		ps, _ := filepath.Glob(filepath.Join(r, "MatDefs", "*.graph.json"))
		for _, p := range ps {
			out = append(out, strings.TrimSuffix(filepath.Base(p), ".graph.json"))
		}
	}
	return out
}

func (t *Taller) tiposNodo() map[string]*TipoNodo {
	if t.gr.tipos == nil {
		var errs []error
		t.gr.tipos, errs = tiposDeNodo(t.raiz)
		for _, e := range errs {
			t.anotar("ERROR node file " + e.Error())
		}
		t.cargarManos()
	}
	return t.gr.tipos
}

// abrirGrafo: uno nuevo (con su salida) o el que está guardado en el juego.
func (a *App) abrirGrafo(nombre string, nuevo bool) error {
	t := a.tal
	if !reIdent.MatchString(nombre) {
		return fmt.Errorf("«%s» can't be a material name (letters, digits and _)", nombre)
	}
	var g *Grafo
	if nuevo {
		for _, m := range t.mats {
			if strings.TrimSuffix(filepath.Base(m), ".j3md") == nombre {
				return fmt.Errorf("there is already a material «%s» in the project", nombre)
			}
		}
		g = &Grafo{Nombre: nombre, Nodos: []NodoGrafo{{ID: "n1", Tipo: "output", X: 640, Y: 220}}}
		if p := t.gr.pendiente; p != nil && p.Nombre == nombre {
			g = p
		}
	} else {
		var err error
		if g, err = leerGrafo(t.archivoGrafo(nombre)); err != nil {
			if g, err = leerEjemplo(nombre); err != nil { // uno de los ejemplos de Chimu: entra al proyecto como nuevo
				return fmt.Errorf("no graph «%s» in the project nor among Chimu's examples (chimu taller graphs)", nombre)
			}
			nuevo = true
			t.anotar(t.yo() + ": example " + nombre + " (from Chimu) → this project, not saved yet")
		}
	}
	t.gr = estadoGrafo{g: g, tipos: t.gr.tipos, sucio: nuevo}
	t.lz.modo, t.lz.sel, t.lz.ox, t.lz.oy, t.lz.encuadrar = "graph", "", 0, 0, true
	for i, n := range g.Nodos { // el lienzo empieza donde están los nodos
		if i == 0 || n.X-30 < t.lz.ox {
			t.lz.ox = n.X - 30
		}
		if i == 0 || n.Y-30 < t.lz.oy {
			t.lz.oy = n.Y - 30
		}
	}
	t.gr.tipos = nil // se vuelven a leer: puede haber nodos nuevos en el proyecto
	if nuevo {
		t.anotar(t.yo() + ": new graph " + nombre)
	} else {
		t.anotar(t.yo() + ": graph → " + nombre)
	}
	a.regenerar(true)
	return nil
}

// volverGrafo: lo que había en pantalla antes de pasar un material a mano a grafo (graph from). Si no compila, se
// vuelve a eso (abrir un grafo propio que no compila, en cambio, lo deja abierto: es para arreglarlo): el material del motor ya es el anterior (el que no compila no se pone), y el lienzo vuelve a su grafo.
type volverGrafo struct {
	def    string      // el .j3md del grafo nuevo, para reconocer su error
	gr     estadoGrafo // el grafo que estaba abierto (o ninguno)
	lzModo string
}

func (a *App) recordarPantalla(nombre string) {
	t := a.tal
	j, _, _, _ := rutasMaterial(nombre)
	t.volver = &volverGrafo{def: j, gr: t.gr, lzModo: t.lz.modo}
}

// volverDeGrafo: el grafo recién abierto no compila: vuelve lo de antes; el grafo queda a mano (graph new NOMBRE).
func (a *App) volverDeGrafo() {
	t := a.tal
	v := t.volver
	t.volver = nil
	fallido := t.gr.g
	t.gr, t.lz.modo = v.gr, v.lzModo
	if fallido != nil {
		t.gr.pendiente = fallido
	}
	que := nombreMaterial(t.material)
	if t.material == "" {
		que = "the previous material"
	}
	t.anotar(fmt.Sprintf("the converted graph does not compile: the screen is back to %s. The error is above: it is something Chimu does not convert yet (say so); «chimu taller graph new %s» opens the graph anyway, to look at it", que, fallido.Nombre))
	if t.gr.g != nil {
		a.pedirMinis()
	} else {
		a.apagarMinis()
	}
}

// regenerar: el grafo → el shader temporal; el motor lo recarga solo. Con poner, además se lo elige como material.
func (a *App) regenerar(poner bool) {
	t := a.tal
	g := t.gr.g
	if g == nil {
		return
	}
	t.cargarManos() // un material a mano se lee de nuevo: si se editó su archivo, el grafo lo toma
	gen, err := generar(g, t.tiposNodo())
	if err != nil {
		t.gr.err = err.Error()
		t.anotar("ERROR graph: " + t.gr.err)
		return
	}
	t.gr.err, t.gr.gen = "", gen
	if err := escribirGenerado(t.trabajo, g.Nombre, gen); err != nil {
		t.gr.err = err.Error()
		t.anotar("ERROR " + err.Error())
		return
	}
	j, _, _, _ := rutasMaterial(g.Nombre)
	t.gr.errNodo = ""
	defer a.pedirMinis() // después del material: las vistas chicas copian sus perillas
	if poner || t.material != j {
		t.pedido = j
		t.enviar(map[string]any{"cmd": "material", "def": j, "fresco": true})
	} else {
		t.enviar(map[string]any{"cmd": "recargar", "que": "graph " + g.Nombre})
	}
}

// cambioGrafo: después de tocar el grafo: queda sucio, se regenera.
func (a *App) cambioGrafo(nota string) {
	t := a.tal
	t.gr.sucio = true
	if nota != "" {
		t.anotar(t.yo() + ": " + nota)
	}
	a.regenerar(false)
}

func (g *Grafo) nuevoID() string {
	max := 0
	for _, n := range g.Nodos {
		if x, err := strconv.Atoi(strings.TrimPrefix(n.ID, "n")); err == nil && x > max {
			max = x
		}
	}
	return fmt.Sprintf("n%d", max+1)
}

func (a *App) agregarNodo(tipo string, x, y float32, perilla string) (string, error) {
	t := a.tal
	g := t.gr.g
	tp := t.tiposNodo()[tipo]
	if tp == nil {
		for id, x := range t.tiposNodo() { // también por su nombre («GLSL code»)
			if strings.EqualFold(x.Nombre, tipo) {
				tp, tipo = x, id
			}
		}
	}
	if tp == nil {
		return "", fmt.Errorf("there is no node «%s» (chimu taller nodes)", tipo)
	}
	if tp.esSalida {
		return "", fmt.Errorf("the graph already has its Output")
	}
	id := g.nuevoID()
	g.Nodos = append(g.Nodos, NodoGrafo{ID: id, Tipo: tipo, X: x, Y: y, Perilla: perilla})
	a.cambioGrafo(fmt.Sprintf("+ %s (%s)", tp.Nombre, id))
	return id, nil
}

func (a *App) quitarNodo(id string) error {
	t := a.tal
	g := t.gr.g
	n := g.nodo(id)
	if n == nil {
		return fmt.Errorf("there is no node %s", id)
	}
	if t.tiposNodo()[n.Tipo] != nil && t.tiposNodo()[n.Tipo].esSalida {
		return fmt.Errorf("the Output can't go")
	}
	var cs []Cable
	for _, c := range g.Cables {
		if d, _ := partir(c.De); d == id {
			continue
		}
		if h, _ := partir(c.A); h == id {
			continue
		}
		cs = append(cs, c)
	}
	g.Cables = cs
	for i := range g.Nodos {
		if g.Nodos[i].ID == id {
			g.Nodos = append(g.Nodos[:i], g.Nodos[i+1:]...)
			break
		}
	}
	a.cambioGrafo("− " + id)
	return nil
}

// conectar: un cable de «nodo.salida» a «nodo.entrada» (lo que llegaba a esa entrada se suelta).
// Con un nodo sin puerto, la primera salida o la primera entrada libre.
func (a *App) conectar(de, hacia string) error {
	t := a.tal
	g := t.gr.g
	dn, dp := partir(de)
	if !strings.Contains(de, ".") {
		dn, dp = de, ""
	}
	hn, hp := partir(hacia)
	if !strings.Contains(hacia, ".") {
		hn, hp = hacia, ""
	}
	nd, nh := g.nodo(dn), g.nodo(hn)
	if nd == nil || nh == nil {
		return fmt.Errorf("no such node (%s or %s)", dn, hn)
	}
	td, th := t.tiposNodo()[nd.Tipo], t.tiposNodo()[nh.Tipo]
	if dp == "" && len(td.Salen) > 0 {
		dp = td.Salen[0].Nombre
	}
	if hp == "" {
		for _, p := range th.Entran {
			if !g.llega(hn + "." + p.Nombre) {
				hp = p.Nombre
				break
			}
		}
	}
	if puerto(td.Salen, dp) == nil {
		return fmt.Errorf("%s (%s) has no output «%s»: %s", dn, td.Nombre, dp, nombresPuertos(td.Salen))
	}
	if puerto(th.Entran, hp) == nil {
		return fmt.Errorf("%s (%s) has no input «%s»: %s", hn, th.Nombre, hp, nombresPuertos(th.Entran))
	}
	a.soltar(hn + "." + hp)
	g.Cables = append(g.Cables, Cable{dn + "." + dp, hn + "." + hp})
	a.cambioGrafo(fmt.Sprintf("wire %s.%s → %s.%s", dn, dp, hn, hp))
	return nil
}

func (g *Grafo) llega(entrada string) bool {
	for _, c := range g.Cables {
		if c.A == entrada {
			return true
		}
	}
	return false
}

// soltar: quita el cable que llega a una entrada (sin regenerar).
func (a *App) soltar(entrada string) bool {
	g := a.tal.gr.g
	for i, c := range g.Cables {
		if c.A == entrada {
			g.Cables = append(g.Cables[:i], g.Cables[i+1:]...)
			return true
		}
	}
	return false
}

func nombresPuertos(ps []Puerto) string {
	var s []string
	for _, p := range ps {
		s = append(s, p.Nombre)
	}
	if len(s) == 0 {
		return "it has none"
	}
	return strings.Join(s, ", ")
}

// valorNodo: el valor de una entrada sin cable o de un param (el de un param también es la perilla del material).
func (a *App) valorNodo(id, k, v string) error {
	t := a.tal
	n := t.gr.g.nodo(id)
	if n == nil {
		return fmt.Errorf("there is no node %s", id)
	}
	tp := t.tiposNodo()[n.Tipo]
	if puerto(tp.Entran, k) == nil && puerto(tp.Params, k) == nil {
		return fmt.Errorf("%s (%s) has no input «%s»: %s", id, tp.Nombre, k, nombresPuertos(append(append([]Puerto{}, tp.Entran...), tp.Params...)))
	}
	if n.Valores == nil {
		n.Valores = map[string]string{}
	}
	n.Valores[k] = v
	a.cambioGrafo(fmt.Sprintf("%s.%s = %s", id, k, v))
	if p := puerto(tp.Params, k); p != nil && p.Tipo != "texture" && t.gr.gen != nil { // y la perilla, ya: sin esperar a recompilar
		k := nombrePerilla(n, tp, *p)
		for _, x := range t.gr.gen.Perillas { // solo si el nodo ya llega a la salida (si no, el material no la tiene)
			if x.Nombre == k {
				t.enviar(map[string]any{"cmd": "param", "k": k, "v": v})
			}
		}
	}
	return nil
}

// codigoNodo: el código propio de un nodo (vacío: vuelve al de su tipo).
func (a *App) codigoNodo(id, cod string) error {
	t := a.tal
	n := t.gr.g.nodo(id)
	if n == nil {
		return fmt.Errorf("there is no node %s", id)
	}
	if strings.TrimSpace(cod) == "" {
		n.Codigo = nil
		a.cambioGrafo(id + ": code back to its type's")
		return nil
	}
	c := strings.TrimRight(cod, "\n ")
	n.Codigo = &c
	a.cambioGrafo(id + ": its own code")
	return nil
}

// perillaDelGrafo: si la perilla k del material es de un nodo, su valor queda en el grafo (y así se guarda).
func (t *Taller) perillaDelGrafo(k, v string) {
	if t.gr.g == nil || t.gr.gen == nil {
		return
	}
	j, _, _, _ := rutasMaterial(t.gr.g.Nombre)
	if t.material != j {
		return
	}
	for _, p := range t.gr.gen.Perillas {
		if p.Nombre != k {
			continue
		}
		n := t.gr.g.nodo(p.Nodo)
		tp := t.tiposNodo()[n.Tipo]
		for _, x := range tp.Params {
			if nombrePerilla(n, tp, x) == k {
				if n.Valores == nil {
					n.Valores = map[string]string{}
				}
				n.Valores[x.Nombre] = v
				t.gr.sucio = true
			}
		}
	}
}

// guardarGrafo: el grafo y su material, a los recursos del juego.
func (a *App) guardarGrafo() (string, error) {
	t := a.tal
	g := t.gr.g
	if g == nil {
		return "", fmt.Errorf("no graph open")
	}
	if t.gr.err != "" {
		return "", fmt.Errorf("the graph does not generate: %s", t.gr.err)
	}
	if len(t.mod.Recursos) == 0 {
		return "", fmt.Errorf("the module has no resources folder")
	}
	dir := t.mod.Recursos[0]
	b, _ := json.MarshalIndent(g, "", "  ")
	ruta := t.archivoGrafo(g.Nombre)
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(ruta, append(b, '\n'), 0o644); err != nil {
		return "", err
	}
	if err := escribirGenerado(dir, g.Nombre, t.gr.gen); err != nil {
		return "", err
	}
	t.gr.sucio = false
	j, v, f, gl := rutasMaterial(g.Nombre)
	rel, _ := filepath.Rel(t.raiz, dir)
	if j := filepath.ToSlash(j); !strings.Contains(strings.Join(t.mod.Mats, "\n"), j) {
		t.mod.Mats = append(t.mod.Mats, j) // ya es un material más del juego
	}
	t.mats = materialesDe(t.mod)
	t.anotar(fmt.Sprintf("%s: saved %s in the game (%s: %s, %s, %s, %s)", t.yo(), g.Nombre, rel, j, v, f, gl))
	return rel, nil
}

// errorDeGrafo: un error de compilación en el shader generado: de qué nodo es esa línea.
func (t *Taller) errorDeGrafo(archivo string, linea int) string {
	if t.gr.g == nil || t.gr.gen == nil {
		return ""
	}
	_, _, f, gl := rutasMaterial(t.gr.g.Nombre)
	if archivo != f && archivo != gl {
		return ""
	}
	id := t.gr.gen.LineaNodo[linea]
	t.gr.errNodo = id
	if n := t.gr.g.nodo(id); n != nil {
		if tp := t.tiposNodo()[n.Tipo]; tp != nil {
			return fmt.Sprintf("node %s (%s)", id, tp.Nombre)
		}
	}
	return ""
}

// textoGrafo: el grafo por escrito (para el agente).
func (t *Taller) textoGrafo() string {
	g := t.gr.g
	if g == nil {
		return "No graph open. chimu taller graph new NAME, or graph open NAME (chimu taller graphs)."
	}
	var b strings.Builder
	estado := "saved in the game"
	if t.gr.sucio {
		estado = "not saved yet (chimu taller graph save)"
	}
	j, _, f, _ := rutasMaterial(g.Nombre)
	fmt.Fprintf(&b, "graph %s · %s · %s\nlive shader: %s\n", g.Nombre, estado, j, filepath.Join(t.trabajo, filepath.FromSlash(f)))
	if t.gr.err != "" {
		fmt.Fprintf(&b, "ERROR graph: %s\n", t.gr.err)
	}
	b.WriteString("nodes:\n")
	for _, n := range g.Nodos {
		tp := t.tiposNodo()[n.Tipo]
		if tp == nil {
			fmt.Fprintf(&b, "  %-4s ?%s (no such node type)\n", n.ID, n.Tipo)
			continue
		}
		var ins []string
		for _, p := range tp.Entran {
			v := p.Def
			if x, ok := n.Valores[p.Nombre]; ok {
				v = x
			}
			if c := g.cableA(n.ID + "." + p.Nombre); c != "" {
				v = "← " + c
			}
			ins = append(ins, fmt.Sprintf("%s %s=%s", p.Tipo, p.Nombre, v))
		}
		for _, p := range tp.Params {
			v := p.Def
			if x, ok := n.Valores[p.Nombre]; ok {
				v = x
			}
			ins = append(ins, fmt.Sprintf("knob %s %s=%s", nombrePerilla(&n, tp, p), p.Nombre, v))
		}
		var outs []string
		for _, p := range tp.Salen {
			outs = append(outs, p.Tipo+" "+p.Nombre)
		}
		propio := ""
		if n.Codigo != nil {
			propio = " · own code"
		}
		marca := "  "
		if n.ID == t.gr.errNodo && t.msg != "" {
			marca = "✗ "
		}
		fmt.Fprintf(&b, "%s%-4s %-10s in: %s · out: %s%s\n", marca, n.ID, n.Tipo, strings.Join(ins, ", "), strings.Join(outs, ", "), propio)
	}
	return b.String()
}

func (g *Grafo) cableA(entrada string) string {
	for _, c := range g.Cables {
		if c.A == entrada {
			return c.De
		}
	}
	return ""
}

// textoNodos: la paleta, para el agente.
func (t *Taller) textoNodos() string {
	tipos := t.tiposNodo()
	var b strings.Builder
	grupo := ""
	for _, id := range gruposDeNodos(tipos) {
		tp := tipos[id]
		if tp.Grupo != grupo {
			grupo = tp.Grupo
			fmt.Fprintf(&b, "%s:\n", grupo)
		}
		var ins, outs []string
		for _, p := range tp.Entran {
			ins = append(ins, p.Tipo+" "+p.Nombre)
		}
		for _, p := range tp.Params {
			ins = append(ins, "knob "+p.Tipo+" "+p.Nombre)
		}
		for _, p := range tp.Salen {
			outs = append(outs, p.Tipo+" "+p.Nombre)
		}
		origen := ""
		if tp.Origen != "chimu" {
			origen = "  [" + tp.Origen + "]"
		}
		fmt.Fprintf(&b, "  %-10s %s — %s  (in: %s · out: %s)%s\n", id, tp.Nombre, tp.Acerca, strings.Join(ins, ", "), strings.Join(outs, ", "), origen)
	}
	return b.String()
}

// ordenGrafo: `chimu taller graph|node|wire|unwire …`. Devuelve la respuesta, y si hay que esperar al motor.
func (a *App) ordenGrafo(que string, args []string, o orden) (string, bool) {
	t := a.tal
	sub := ""
	if len(args) > 1 {
		sub = strings.ToLower(args[1])
	}
	arg := func(i int) string {
		if i < len(args) {
			return args[i]
		}
		return ""
	}
	sinGrafo := "error: no graph open (chimu taller graph new NAME, or graph open NAME)"
	switch que {
	case "grafo":
		switch sub {
		case "", "show", "ver":
			return t.textoGrafo(), false
		case "new", "nuevo":
			if err := a.abrirGrafo(arg(2), true); err != nil {
				return "error: " + err.Error(), false
			}
		case "open", "abrir":
			if err := a.abrirGrafo(arg(2), false); err != nil {
				return "error: " + err.Error(), false
			}
		case "from", "desde", "hand":
			if err := a.grafoDeMano(arg(2), arg(3)); err != nil {
				return "error: " + err.Error(), false
			}
		case "save", "guardar":
			if _, err := a.guardarGrafo(); err != nil {
				return "error: " + err.Error(), false
			}
		case "code", "codigo", "shader":
			if t.gr.gen == nil {
				return sinGrafo, false
			}
			return t.gr.gen.Frag, false
		default:
			return "error: graph [show] | new NAME | open NAME | save | code", false
		}
		return "", true
	}
	if t.gr.g == nil {
		return sinGrafo, false
	}
	switch que {
	case "nodo":
		switch sub {
		case "add", "agregar", "+":
			var x, y float32 = 120 + float32(len(t.gr.g.Nodos)%4)*200, 80 + float32(len(t.gr.g.Nodos)/4)*170
			perilla := ""
			for i := 3; i < len(args); i++ {
				switch args[i] {
				case "--at":
					if i+2 < len(args) {
						fx, _ := strconv.ParseFloat(args[i+1], 32)
						fy, _ := strconv.ParseFloat(args[i+2], 32)
						x, y = float32(fx), float32(fy)
						i += 2
					}
				case "--knob":
					if i+1 < len(args) {
						perilla = args[i+1]
						i++
					}
				}
			}
			if _, err := a.agregarNodo(arg(2), x, y, perilla); err != nil {
				return "error: " + err.Error(), false
			}
		case "rm", "remove", "quitar", "-":
			if err := a.quitarNodo(arg(2)); err != nil {
				return "error: " + err.Error(), false
			}
		case "set", "poner":
			if len(args) < 5 {
				return "error: node set ID INPUT VALUE", false
			}
			if err := a.valorNodo(arg(2), arg(3), strings.Join(args[4:], " ")); err != nil {
				return "error: " + err.Error(), false
			}
		case "knob", "perilla":
			n := t.gr.g.nodo(arg(2))
			if n == nil || !reIdent.MatchString(arg(3)) {
				return "error: node knob ID NAME (letters, digits and _)", false
			}
			n.Perilla = arg(3)
			a.cambioGrafo(n.ID + ": knob → " + arg(3))
		case "code", "codigo":
			n := t.gr.g.nodo(arg(2))
			if n == nil {
				return "error: node code ID [--file FILE | --reset]", false
			}
			switch arg(3) {
			case "":
				tp := t.tiposNodo()[n.Tipo]
				if n.Codigo != nil {
					return "// " + n.ID + ": its own code\n" + *n.Codigo, false
				}
				return "// " + n.ID + ": the code of " + tp.Nombre + " (" + tp.Origen + ")\n" + tp.Codigo, false
			case "--reset":
				if err := a.codigoNodo(n.ID, ""); err != nil {
					return "error: " + err.Error(), false
				}
			case "--file":
				p := arg(4)
				if !filepath.IsAbs(p) {
					p = filepath.Join(o.Cwd, p)
				}
				b, err := os.ReadFile(p)
				if err != nil {
					return "error: " + err.Error(), false
				}
				if err := a.codigoNodo(n.ID, string(b)); err != nil {
					return "error: " + err.Error(), false
				}
			default:
				return "error: node code ID [--file FILE | --reset]", false
			}
		case "move", "mover":
			n := t.gr.g.nodo(arg(2))
			fx, e1 := strconv.ParseFloat(arg(3), 32)
			fy, e2 := strconv.ParseFloat(arg(4), 32)
			if n == nil || e1 != nil || e2 != nil {
				return "error: node move ID X Y", false
			}
			n.X, n.Y = float32(fx), float32(fy)
			t.gr.sucio = true
			return "", true
		default:
			return "error: node add TYPE [--knob NAME] [--at X Y] | rm ID | set ID INPUT VALUE | knob ID NAME | code ID [--file F | --reset] | move ID X Y", false
		}
	case "cable":
		if len(args) < 3 {
			return "error: wire FROM TO (node.output node.input; a bare node takes its first output / first free input)", false
		}
		if err := a.conectar(args[1], args[2]); err != nil {
			return "error: " + err.Error(), false
		}
	case "soltar":
		if !a.soltar(arg(1)) {
			return "error: nothing reaches «" + arg(1) + "» (unwire node.input)", false
		}
		a.cambioGrafo("unwire " + arg(1))
	}
	return "", true
}
