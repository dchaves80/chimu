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
	"time"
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
	err       string   // por qué no se pudo generar (un cable que no va, un ciclo…)
	sucio     bool     // con cambios sin guardar en el juego
	errNodo   string   // el nodo del último error de compilación
	pendiente *Grafo   // uno nuevo ya armado (de un material a mano), que abrirGrafo toma en vez del vacío
	avisos    []string // los del último grafo generado (cables sin enchufe): se anotan cuando cambian
	faltan    []string // lo que el grafo usa de la malla y el modelo no trae (tangentes, color de vértice…)
	// los archivos de nodos del proyecto: cuándo se miraron y cómo estaban (taller_funciones.go)
	nodosVisto time.Time
	firmaNodos string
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
		t.gr.tipos, errs = tiposDeNodo(t.raiz, t.mod.Recursos...)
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
	if strings.Join(gen.Avisos, "\n") != strings.Join(t.gr.avisos, "\n") {
		for _, x := range gen.Avisos {
			t.anotar("WARNING " + x)
		}
	}
	t.gr.avisos = gen.Avisos
	t.avisarDatos()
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

// lugarLibre: dónde cae un nodo agregado por comando: el primer hueco de una grilla, a la izquierda de la salida,
// donde no pise a ningún otro (antes caían unos sobre otros).
func (t *Taller) lugarLibre(tipo string) (float32, float32) {
	tipos := t.tiposNodo()
	alto := float32(160)
	if tp := tipos[tipo]; tp != nil {
		alto = altoNodo(tp)
	}
	pisa := func(x, y float32) bool {
		for _, n := range t.gr.g.Nodos {
			h := float32(160)
			if tp := tipos[n.Tipo]; tp != nil {
				h = altoNodo(tp)
			}
			if x < n.X+lzAncho+30 && n.X < x+lzAncho+30 && y < n.Y+h+20 && n.Y < y+alto+20 {
				return true
			}
		}
		return false
	}
	for fila := 0; fila < 40; fila++ {
		for col := 0; col < 3; col++ {
			x, y := 120+float32(col)*240, 60+float32(fila)*120
			if !pisa(x, y) {
				return x, y
			}
		}
	}
	return 120, 60 + float32(len(t.gr.g.Nodos))*120
}

// datosQueUsa: lo que el grafo le pide a la malla y no todo modelo trae (nodo → dato de jME).
var datosQueUsa = map[string][2]string{
	"tangent": {"Tangent", "tangents"}, "normalmap": {"Tangent", "tangents"},
	"vertexcolor": {"Color", "vertex colors"}, "uv2": {"TexCoord2", "a second UV"},
}

// avisarDatos: si el grafo usa algo que el modelo que se ve no trae, lo dice (en vez de que se vea negro o plano).
func (t *Taller) avisarDatos() {
	g := t.gr.g
	if g == nil || len(t.datosModelo) == 0 {
		t.gr.faltan = nil
		return
	}
	tiene := map[string]bool{}
	for _, d := range t.datosModelo {
		tiene[d] = true
	}
	var faltan []string
	vistos := map[string]bool{}
	for _, n := range g.Nodos {
		d, ok := datosQueUsa[n.Tipo]
		if !ok && n.Tipo == "surface" && g.llega(n.ID+".normal") {
			d, ok = datosQueUsa["normalmap"]
		}
		if !ok || tiene[d[0]] || vistos[d[0]] {
			continue
		}
		vistos[d[0]] = true
		faltan = append(faltan, fmt.Sprintf("the graph uses %s (%s) and %s does not have them", d[1], n.ID, modeloCLI(t.modelo)))
	}
	if strings.Join(faltan, "\n") != strings.Join(t.gr.faltan, "\n") {
		for _, x := range faltan {
			t.anotar("WARNING " + x)
		}
	}
	t.gr.faltan = faltan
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
	if tp.esSalida { // Output ↔ Surface: la salida cambia en el lugar; los cables que van a algo que sigue estando, quedan
		for i := range g.Nodos {
			n := &g.Nodos[i]
			viejo := t.tiposNodo()[n.Tipo]
			if viejo == nil || !viejo.esSalida {
				continue
			}
			if n.Tipo == tipo {
				return n.ID, fmt.Errorf("the graph already has its %s (%s)", tp.Nombre, n.ID)
			}
			var quedan []Cable
			var sueltos []string
			for _, c := range g.Cables {
				an, ap := partir(c.A)
				if an == n.ID && puerto(tp.Entran, ap) == nil {
					sueltos = append(sueltos, c.De+" → "+c.A)
					continue
				}
				quedan = append(quedan, c)
			}
			g.Cables, n.Tipo = quedan, tipo
			nota := fmt.Sprintf("%s: %s → %s", n.ID, viejo.Nombre, tp.Nombre)
			if len(sueltos) > 0 {
				nota += " (unwired: " + strings.Join(sueltos, ", ") + ")"
			}
			a.cambioGrafo(nota)
			return n.ID, nil
		}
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
	if t.gr.gen != nil { // y la perilla, ya: sin esperar a recompilar (solo si el nodo llega a la salida)
		for _, x := range t.gr.gen.Perillas {
			if x.Nodo == id && x.Puerto == k && x.Tipo != "texture" && !esMuestreo(x.Tipo) {
				t.enviar(map[string]any{"cmd": "param", "k": x.Nombre, "v": v})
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
		if p.Nombre != k || p.Puerto == "" {
			continue
		}
		if n := t.gr.g.nodo(p.Nodo); n != nil {
			if n.Valores == nil {
				n.Valores = map[string]string{}
			}
			n.Valores[p.Puerto] = v
			t.gr.sucio = true
		}
	}
}

// texturasDelGrafo: un .j3md no lleva texturas por defecto: cuando llega el material del grafo, las que el grafo tiene
// guardadas (los valores de sus nodos) se le ponen a las perillas que están vacías.
func (t *Taller) texturasDelGrafo() {
	if t.gr.g == nil || t.gr.gen == nil {
		return
	}
	j, _, _, _ := rutasMaterial(t.gr.g.Nombre)
	if t.material != j {
		return
	}
	for _, p := range t.gr.gen.Perillas {
		if !esMuestreo(p.Tipo) && p.Tipo != "texture" {
			continue
		}
		n := t.gr.g.nodo(p.Nodo)
		if n == nil || p.Puerto == "" || n.Valores[p.Puerto] == "" {
			continue
		}
		if k := t.perilla(p.Nombre); k != nil && (k.V == "" || k.V == "—") {
			t.enviar(map[string]any{"cmd": "param", "k": p.Nombre, "v": n.Valores[p.Puerto]})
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
	if strings.HasPrefix(archivo, "Nodos/") { // en el archivo de un nodo función: el nodo cuya función tiene esa línea
		primero := ""
		for _, n := range t.gr.g.Nodos {
			tp := t.tiposNodo()[n.Tipo]
			if tp == nil || tp.Archivo != archivo {
				continue
			}
			if primero == "" {
				primero = n.ID
			}
			if linea >= tp.Linea && linea <= tp.LineaFin {
				t.gr.errNodo = n.ID
				return fmt.Sprintf("node %s (%s)", n.ID, tp.Nombre)
			}
		}
		if primero != "" {
			t.gr.errNodo = primero
			return fmt.Sprintf("node %s (%s)", primero, t.tiposNodo()[t.gr.g.nodo(primero).Tipo].Nombre)
		}
		return ""
	}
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
	for _, x := range append(append([]string{}, t.gr.avisos...), t.gr.faltan...) {
		fmt.Fprintf(&b, "WARNING %s\n", x)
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
		nombre := ""
		if n.Nombre != "" {
			nombre = "«" + n.Nombre + "» "
		}
		fmt.Fprintf(&b, "%s%-4s %-10s %sin: %s · out: %s%s\n", marca, n.ID, n.Tipo, nombre, strings.Join(ins, ", "), strings.Join(outs, ", "), propio)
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
func (t *Taller) textoNodos(soloPropios bool) string {
	tipos := t.tiposNodo()
	var b strings.Builder
	grupo := ""
	for _, id := range gruposDeNodos(tipos) {
		tp := tipos[id]
		if soloPropios {
			if tp.Origen == "chimu" {
				continue
			}
			if tp.Grupo != grupo {
				grupo = tp.Grupo
				fmt.Fprintf(&b, "%s:\n", grupo)
			}
			fmt.Fprintf(&b, "  %s — %s\n    %s\n", tp.Nombre, tp.Acerca, tp.Origen)
			for _, p := range tp.Entran {
				x := "    in  " + p.Tipo + " " + p.Nombre
				if p.Nota != "" {
					x += " — " + p.Nota
				}
				if p.Def != "" {
					x += " = " + p.Def
				}
				if p.Perilla || esMuestreo(p.Tipo) {
					x += " · knob without a wire"
				}
				fmt.Fprintln(&b, x)
			}
			for _, p := range tp.Params {
				fmt.Fprintf(&b, "    knob %s %s\n", p.Tipo, p.Nombre)
			}
			for _, p := range tp.Salen {
				x := "    out " + p.Tipo + " " + p.Nombre
				if p.Nota != "" {
					x += " — " + p.Nota
				}
				fmt.Fprintln(&b, x)
			}
			continue
		}
		if tp.Grupo != grupo {
			grupo = tp.Grupo
			fmt.Fprintf(&b, "%s:\n", grupo)
		}
		var ins, outs []string
		for _, p := range tp.Entran {
			x := p.Tipo + " " + p.Nombre
			if p.Perilla {
				x += " (knob)"
			}
			ins = append(ins, x)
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
			for _, x := range args[3:] {
				if x == "--surface" || x == "--lit" { // con la salida iluminada en vez de Output
					t.gr.pendiente = &Grafo{Nombre: arg(2), Nodos: []NodoGrafo{{ID: "n1", Tipo: "surface", X: 640, Y: 220}}}
				}
			}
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
	if que == "nodo" { // lo que no necesita un grafo abierto: escribir, compilar y ver un nodo propio
		switch sub {
		case "new", "nuevo":
			grupo := ""
			for i := 3; i+1 < len(args); i++ {
				if args[i] == "--group" || args[i] == "--grupo" {
					grupo = args[i+1]
				}
			}
			donde, err := a.nodoNuevo(arg(2), grupo)
			if err != nil {
				return "error: " + err.Error(), false
			}
			return fmt.Sprintf("New node %s: %s\nEdit the function there (it is plain GLSL); the palette and any open graph take it as you save. «chimu taller node check %s» compiles it alone; «node show %s» puts it alone on the model.", arg(2), donde, arg(2), arg(2)), false
		case "check", "probar":
			if err := a.nodoChequeo(arg(2)); err != nil {
				return "error: " + err.Error(), false
			}
			return "", true
		case "show", "ver":
			salida, forzar := "", false
			for _, x := range args[3:] {
				if x == "--force" {
					forzar = true
				} else if salida == "" {
					salida = x
				}
			}
			nom, err := a.nodoAVer(arg(2), salida, forzar)
			if err != nil {
				return "error: " + err.Error(), false
			}
			t.anotar(t.yo() + ": node " + arg(2) + " alone on the model (graph " + nom + ", not saved)")
			return "", true
		}
	}
	if t.gr.g == nil {
		return sinGrafo, false
	}
	switch que {
	case "nodo":
		switch sub {
		case "add", "agregar", "+":
			x, y := t.lugarLibre(arg(2))
			perilla, nombre := "", ""
			for i := 3; i < len(args); i++ {
				switch args[i] {
				case "--name", "--nombre":
					if i+1 < len(args) {
						nombre = strings.TrimSpace(args[i+1])
						i++
					}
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
			id, err := a.agregarNodo(arg(2), x, y, perilla)
			if err != nil {
				return "error: " + err.Error(), false
			}
			if nombre != "" {
				t.gr.g.nodo(id).Nombre = nombre
				a.cambioGrafo(id + " named «" + nombre + "»")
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
		case "name", "nombre", "rename": // node name ID "Humedad de la base" · sin texto (o "") se lo saca
			n := t.gr.g.nodo(arg(2))
			if n == nil {
				return "error: node name ID \"NAME\" (chimu taller graph lists the ids)", false
			}
			nombre := strings.TrimSpace(strings.Join(args[3:], " "))
			if strings.ContainsAny(nombre, "\n\r") {
				return "error: a node name is one line", false
			}
			n.Nombre = nombre
			if nombre == "" {
				a.cambioGrafo(n.ID + " without a name")
			} else {
				a.cambioGrafo(n.ID + " named «" + nombre + "»")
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
			return "error: node add TYPE [--knob NAME] [--name \"NAME\"] [--at X Y] | name ID \"NAME\" | rm ID | set ID INPUT VALUE | knob ID NAME | code ID [--file F | --reset] | move ID X Y | new NAME [--group G] | check NAME | show NAME [OUTPUT] [--force]", false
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
