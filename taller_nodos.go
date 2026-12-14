package main

// Los nodos del taller (etapa 3). Un nodo es un archivo de texto (.nodo) con su
// nombre, para qué sirve, sus entradas y salidas, y su pedazo de GLSL. Los del
// editor (taller/nodos) están hechos igual que los que crea el especialista en
// el proyecto (<raíz>/taller/nodos): no hay nodos especiales.
//
// Un grafo (.graph.json) une nodos con cables. El generador lo convierte en un
// material común de jME: un .j3md con su .vert y dos .frag (el color y la pasada
// Glow del bloom). Mientras se edita, eso se escribe en una carpeta de trabajo
// (el shader temporal) y el motor lo recarga; al guardar, va al juego.
//
// El formato de un .nodo:
//
//	name: Pulse
//	about: Goes up and down with time.
//	group: Effects
//	in float time = TIME          (entrada: tipo, nombre, valor si no hay cable)
//	param float value = 1.0       (una perilla del material: float, color o texture)
//	out float result              (salida)
//	global                        (opcional: funciones, una vez por tipo de nodo)
//	float f(float x) { … }
//	code                          (el cuerpo: lee las entradas, escribe las salidas)
//	result = …;
//
// En el código y en los valores: TIME (segundos), UV, NORMAL y VIEW (normalizados,
// en el mundo) y POSITION (en el mundo).

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

//go:embed taller/nodos/*.nodo
var nodosDeFabrica embed.FS

type Puerto struct {
	Nombre  string `json:"name"`
	Tipo    string `json:"type"` // float, vec2, vec3, vec4; en las perillas también color y texture
	Def     string `json:"default,omitempty"`
	J3md    string `json:"-"`               // en un material a mano: su tipo en el .j3md (Float, Color, Texture2D…)
	Marcas  string `json:"-"`               // en un .j3md: lo que va después del nombre («-LINEAR»)
	Nota    string `json:"about,omitempty"` // su explicación, con su rango si tiene («cuánto moja [0..1]»)
	Perilla bool   `json:"knob,omitempty"`  // en un nodo función: sin cable, es una perilla del material
}

type TipoNodo struct {
	ID     string      `json:"id"` // el nombre del archivo, sin .nodo
	Nombre string      `json:"name"`
	Acerca string      `json:"about,omitempty"`
	Grupo  string      `json:"group,omitempty"`
	Entran []Puerto    `json:"in,omitempty"`
	Params []Puerto    `json:"params,omitempty"`
	Salen  []Puerto    `json:"out,omitempty"`
	Global string      `json:"global,omitempty"`
	Codigo string      `json:"code"`
	Origen string      `json:"origin"` // "chimu" o la ruta en el proyecto
	Mano   *fuenteMano `json:"-"`      // un material escrito a mano, entero (taller_mano.go)
	// un nodo propio hecho función GLSL (taller_funciones.go): el archivo que lo trae y la función que se llama
	Funcion, Retorno string   `json:"-"`
	Archivo          string   `json:"file,omitempty"` // «Nodos/Agua.glsllib»
	Linea, LineaFin  int      `json:"-"`
	Firma            []string `json:"-"` // los parámetros en el orden de la función
	esSalida         bool
}

var reIdent = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

var talTipos = map[string]int{"float": 1, "vec2": 2, "vec3": 3, "vec4": 4, "color": 4, "texture": 0, "int": 1, "bool": 1, "sampler2D": 0, "samplerCube": 0}

// leerNodo: un .nodo. id es el nombre del archivo.
func leerNodo(id, texto, origen string) (*TipoNodo, error) {
	n := &TipoNodo{ID: id, Origen: origen}
	var global, codigo []string
	seccion := ""
	for i, l := range strings.Split(strings.ReplaceAll(texto, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(l)
		switch {
		case seccion == "" && t == "global":
			seccion = "global"
		case seccion != "code" && t == "code":
			seccion = "code"
		case seccion == "global":
			global = append(global, l)
		case seccion == "code":
			codigo = append(codigo, l)
		case t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "//"):
		case strings.HasPrefix(t, "name:"):
			n.Nombre = strings.TrimSpace(t[5:])
		case strings.HasPrefix(t, "about:"):
			n.Acerca = strings.TrimSpace(t[6:])
		case strings.HasPrefix(t, "group:"):
			n.Grupo = strings.TrimSpace(t[6:])
		default:
			p, cual, err := leerPuerto(t)
			if err != nil {
				return nil, fmt.Errorf("%s line %d: %v", id, i+1, err)
			}
			switch cual {
			case "in":
				n.Entran = append(n.Entran, p)
			case "param":
				n.Params = append(n.Params, p)
			case "out":
				n.Salen = append(n.Salen, p)
			}
		}
	}
	if n.Nombre == "" {
		n.Nombre = id
	}
	n.Global = strings.TrimRight(strings.Join(global, "\n"), "\n ")
	n.Codigo = strings.TrimRight(strings.Join(codigo, "\n"), "\n ")
	n.esSalida = id == "output" || id == "surface"
	vistos := map[string]bool{}
	for _, ps := range [][]Puerto{n.Entran, n.Params, n.Salen} {
		for _, p := range ps {
			if vistos[p.Nombre] {
				return nil, fmt.Errorf("%s: «%s» is there twice", id, p.Nombre)
			}
			vistos[p.Nombre] = true
		}
	}
	return n, nil
}

func leerPuerto(t string) (Puerto, string, error) {
	def := ""
	if i := strings.Index(t, "="); i >= 0 {
		def = strings.TrimSpace(t[i+1:])
		t = strings.TrimSpace(t[:i])
	}
	f := strings.Fields(t)
	marcas := ""
	if len(f) == 4 && f[0] == "param" && f[1] == "texture" && (f[3] == "linear" || f[3] == "lineal") { // una textura de datos
		f, marcas = f[:3], "-LINEAR"
	}
	if len(f) != 3 || (f[0] != "in" && f[0] != "out" && f[0] != "param") {
		return Puerto{}, "", fmt.Errorf("expected «in|param|out TYPE NAME [= VALUE]» (a param texture can end in «linear»), got «%s»", t)
	}
	tipo, nombre := f[1], f[2]
	if f[0] == "out" && tipo == "sampler2D" { // la imagen de un param texture, entera, para un nodo que la lea a su modo
		if !reIdent.MatchString(def) {
			return Puerto{}, "", fmt.Errorf("«out sampler2D %s = PARAM»: the texture param it gives out", nombre)
		}
	} else if _, ok := talTipos[tipo]; !ok || tipo == "int" || tipo == "bool" || esMuestreo(tipo) || (f[0] != "param" && (tipo == "color" || tipo == "texture")) {
		return Puerto{}, "", fmt.Errorf("unknown type «%s» (float, vec2, vec3, vec4; for a param also color and texture; out sampler2D = PARAM)", tipo)
	}
	if !reIdent.MatchString(nombre) || palabraGLSL[nombre] {
		return Puerto{}, "", fmt.Errorf("«%s» can't be a name in GLSL", nombre)
	}
	return Puerto{Nombre: nombre, Tipo: tipo, Def: def, Marcas: marcas}, f[0], nil
}

var palabraGLSL = map[string]bool{"in": true, "out": true, "inout": true, "uniform": true, "varying": true, "attribute": true,
	"float": true, "int": true, "bool": true, "vec2": true, "vec3": true, "vec4": true, "mat4": true, "sampler2D": true,
	"if": true, "else": true, "for": true, "while": true, "return": true, "main": true, "texture": true, "discard": true,
	"const": true, "void": true, "true": true, "false": true, "struct": true}

// tiposDeNodo: los de fábrica y los del proyecto (que pueden reemplazar a uno de fábrica con el mismo nombre de archivo),
// y los nodos función de Nodos/*.glsllib en las carpetas de recursos (esos no reemplazan a nadie).
func tiposDeNodo(raiz string, recursos ...string) (map[string]*TipoNodo, []error) {
	out := map[string]*TipoNodo{}
	var errs []error
	ms, _ := nodosDeFabrica.ReadDir("taller/nodos")
	for _, m := range ms {
		b, _ := nodosDeFabrica.ReadFile("taller/nodos/" + m.Name())
		id := strings.TrimSuffix(m.Name(), ".nodo")
		n, err := leerNodo(id, string(b), "chimu")
		if err != nil {
			errs = append(errs, err)
			continue
		}
		out[id] = n
	}
	if raiz != "" {
		ps, _ := filepath.Glob(filepath.Join(raiz, "taller", "nodos", "*.nodo"))
		for _, p := range ps {
			b, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			id := strings.TrimSuffix(filepath.Base(p), ".nodo")
			rel, _ := filepath.Rel(raiz, p)
			n, err := leerNodo(id, string(b), rel)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			out[id] = n
		}
	}
	fs, es := funcionesDelModulo(raiz, recursos)
	errs = append(errs, es...)
	for _, n := range fs {
		if x := out[n.ID]; x != nil {
			errs = append(errs, fmt.Errorf("%s: node %s: there is already a node «%s» (%s): rename the function", n.Origen, n.Nombre, n.ID, x.Origen))
			continue
		}
		out[n.ID] = n
	}
	return out, errs
}

// ---------- el grafo ----------

type NodoGrafo struct {
	ID      string            `json:"id"`
	Tipo    string            `json:"type"`
	X       float32           `json:"x"`
	Y       float32           `json:"y"`
	Nombre  string            `json:"name,omitempty"`   // su nombre propio en este grafo («Humedad de la base»): lo que es acá, no su tipo
	Perilla string            `json:"knob,omitempty"`   // el nombre de su perilla en el material (si tiene params)
	Valores map[string]string `json:"values,omitempty"` // entradas sin cable y params: su valor
	Codigo  *string           `json:"code,omitempty"`   // su propio código, en vez del de su tipo
}

type Cable struct {
	De string `json:"from"` // nodo.salida
	A  string `json:"to"`   // nodo.entrada
}

type Grafo struct {
	Nombre string      `json:"name"`
	Nodos  []NodoGrafo `json:"nodes"`
	Cables []Cable     `json:"wires"`
}

func (g *Grafo) nodo(id string) *NodoGrafo {
	for i := range g.Nodos {
		if g.Nodos[i].ID == id {
			return &g.Nodos[i]
		}
	}
	return nil
}

func leerGrafo(ruta string) (*Grafo, error) {
	b, err := os.ReadFile(ruta)
	if err != nil {
		return nil, err
	}
	var g Grafo
	if err := json.Unmarshal(b, &g); err != nil {
		return nil, fmt.Errorf("%s: %v", ruta, err)
	}
	return &g, nil
}

func partir(s string) (string, string) {
	i := strings.LastIndex(s, ".")
	if i < 0 {
		return s, ""
	}
	return s[:i], s[i+1:]
}

// rotuloNodo: cómo se llama un nodo: su nombre propio («Humedad de la base · Mix») o, si no tiene, el de su tipo.
func rotuloNodo(n *NodoGrafo, t *TipoNodo) string {
	if n.Nombre != "" {
		return n.Nombre + " · " + t.Nombre
	}
	return t.Nombre
}

// ---------- el generador ----------

// Generado: los archivos de un material, y de qué nodo es cada línea de los .frag (para marcar el nodo de un error).
type Generado struct {
	J3md, Vert, Frag, Glow string
	LineaNodo              map[int]string // línea del .frag (1…) → id del nodo; vale igual para el de Glow
	Perillas               []PerillaGen
	Minis                  []string       // solo en el de las vistas chicas: el nodo de cada Ver (0, 1, 2…)
	Salidas                map[string]int // también ahí: cada salida («n3.normal») → su Ver; las primeras son las de Minis
	Avisos                 []string       // cables que quedaron sin enchufe (el nodo cambió): siguen en el grafo, sin usarse
}

type PerillaGen struct {
	Nombre, Tipo, Def, Nodo string
	J3md                    string // de un material a mano: su tipo en el .j3md; su código ya la declara
	Marcas, Nota            string // «-LINEAR»; su comentario en el .j3md (la explicación y el rango)
	Puerto                  string // el param (o la entrada sin cable de un nodo función) del nodo que la da
}

// rutasMaterial: dónde van los archivos del material «nombre» bajo una carpeta de recursos.
func rutasMaterial(nombre string) (j3md, vert, frag, glow string) {
	return "MatDefs/" + nombre + ".j3md", "Shaders/" + nombre + ".vert", "Shaders/" + nombre + ".frag", "Shaders/" + nombre + "Glow.frag"
}

func generar(g *Grafo, tipos map[string]*TipoNodo) (*Generado, error) {
	return generarCon(g, tipos, false)
}

// generarMini: el shader de las vistas chicas. Calcula todos los nodos (también los sueltos) y pinta lo que sale de
// uno solo, el que dice la perilla Ver (0, 1, 2… en el orden de gen.Minis). El motor pone una esfera por nodo, cada
// una con su Ver, sobre un mismo material: una sola compilación para todas.
func generarMini(g *Grafo, tipos map[string]*TipoNodo) (*Generado, error) {
	return generarCon(g, tipos, true)
}

// nombreMini: el material de las vistas chicas de un grafo (vive solo en la carpeta de trabajo).
func nombreMini(nombre string) string { return nombre + "_Mini" }

func generarCon(g *Grafo, tipos map[string]*TipoNodo, mini bool) (*Generado, error) {
	if !reIdent.MatchString(g.Nombre) {
		return nil, fmt.Errorf("«%s» can't be a material name (letters, digits and _)", g.Nombre)
	}
	var salida *NodoGrafo
	for i := range g.Nodos {
		n := &g.Nodos[i]
		if tipos[n.Tipo] == nil {
			return nil, fmt.Errorf("node %s: there is no node type «%s»", n.ID, n.Tipo)
		}
		if tipos[n.Tipo].esSalida {
			if salida != nil {
				return nil, fmt.Errorf("the graph has two Output nodes (%s and %s)", salida.ID, n.ID)
			}
			salida = n
		}
	}
	if salida == nil {
		return nil, fmt.Errorf("the graph has no Output node")
	}
	mn, fm, err := manoDelGrafo(g, tipos)
	if err != nil {
		return nil, err
	}
	sup := salida.Tipo == "surface" // la salida iluminada: la luz de PBRLighting de jME
	if sup && fm != nil {
		return nil, fmt.Errorf("a hand-written material goes into Output, not into Surface (it brings its own light)")
	}
	// lo que llega a cada entrada
	entra := map[string]Cable{} // "nodo.entrada" → cable
	var avisos []string
	for _, c := range g.Cables {
		dn, dp := partir(c.De)
		an, ap := partir(c.A)
		nd, na := g.nodo(dn), g.nodo(an)
		if nd == nil || na == nil {
			return nil, fmt.Errorf("wire %s → %s: no such node", c.De, c.A)
		}
		pd, pa := puerto(tipos[nd.Tipo].Salen, dp), puerto(tipos[na.Tipo].Entran, ap)
		if pd == nil { // el nodo cambió (su archivo): el cable queda, sin usarse, y se avisa
			avisos = append(avisos, fmt.Sprintf("%s no longer exists in %s: the wire %s → %s stays, unused (%s)", c.De, tipos[nd.Tipo].Nombre, c.De, c.A, nombresPuertos(tipos[nd.Tipo].Salen)))
			continue
		}
		if pa == nil {
			avisos = append(avisos, fmt.Sprintf("%s no longer exists in %s: the wire %s → %s stays, unused, and %s goes by its default (%s)", c.A, tipos[na.Tipo].Nombre, c.De, c.A, tipos[na.Tipo].Nombre, nombresPuertos(tipos[na.Tipo].Entran)))
			continue
		}
		if (esMuestreo(pd.Tipo) || esMuestreo(pa.Tipo)) && pd.Tipo != pa.Tipo {
			return nil, fmt.Errorf("wire %s → %s: a texture (%s) only goes into a texture input of the same kind (%s → %s)", c.De, c.A, "sampler2D", pd.Tipo, pa.Tipo)
		}
		entra[c.A] = c
	}
	// el orden: desde la salida para atrás (lo que no llega a la salida no se genera)
	var orden []*NodoGrafo
	estado := map[string]int{} // 1: visitando, 2: listo
	var visitar func(n *NodoGrafo) error
	visitar = func(n *NodoGrafo) error {
		switch estado[n.ID] {
		case 1:
			return fmt.Errorf("the wires go round in a circle through %s", n.ID)
		case 2:
			return nil
		}
		estado[n.ID] = 1
		for _, p := range tipos[n.Tipo].Entran {
			if c, ok := entra[n.ID+"."+p.Nombre]; ok {
				dn, _ := partir(c.De)
				if err := visitar(g.nodo(dn)); err != nil {
					return err
				}
			}
		}
		estado[n.ID] = 2
		orden = append(orden, n)
		return nil
	}
	if err := visitar(salida); err != nil {
		return nil, err
	}
	if mini { // también los sueltos: su vista chica sirve igual
		for i := range g.Nodos {
			if err := visitar(&g.Nodos[i]); err != nil {
				return nil, err
			}
		}
	}

	gen := &Generado{LineaNodo: map[int]string{}, Avisos: avisos}
	// una textura entera que entra en una entrada «· linear» (datos: altura, normales…): su perilla se lee lineal
	lineal := map[string]bool{} // "nodo.param"
	for _, c := range entra {
		dn, dp := partir(c.De)
		an, ap := partir(c.A)
		td, ta := tipos[g.nodo(dn).Tipo], tipos[g.nodo(an).Tipo]
		if pd, pa := puerto(td.Salen, dp), puerto(ta.Entran, ap); pd != nil && pa != nil && esMuestreo(pd.Tipo) && pa.Marcas == "-LINEAR" {
			lineal[dn+"."+pd.Def] = true
		}
	}
	// las perillas (params): una por param de cada nodo usado; el nombre lo da el nodo
	usadas := map[string]string{}
	for _, n := range orden {
		t := tipos[n.Tipo]
		for _, p := range t.Params {
			nom := nombrePerilla(n, t, p)
			if !reIdent.MatchString(nom) || palabraGLSL[nom] {
				return nil, fmt.Errorf("node %s: «%s» can't be a knob name (letters, digits and _)", n.ID, nom)
			}
			if otro, ok := usadas[nom]; ok {
				return nil, fmt.Errorf("two nodes (%s and %s) use the knob name «%s»", otro, n.ID, nom)
			}
			usadas[nom] = n.ID
			def := p.Def
			if v, ok := n.Valores[p.Nombre]; ok {
				def = v
			}
			marcas := p.Marcas
			if lineal[n.ID+"."+p.Nombre] {
				marcas = "-LINEAR"
			}
			gen.Perillas = append(gen.Perillas, PerillaGen{Nombre: nom, Tipo: p.Tipo, Def: def, Nodo: n.ID, J3md: p.J3md, Marcas: marcas, Nota: p.Nota, Puerto: p.Nombre})
		}
	}
	// las entradas sin cable de un nodo función que son perillas («· knob», o una textura): una perilla cada una
	perillaDe := map[string]string{} // "nodo.entrada" → la perilla
	for _, n := range orden {
		t := tipos[n.Tipo]
		if t.Funcion == "" {
			continue
		}
		for _, p := range t.Entran {
			if _, ok := entra[n.ID+"."+p.Nombre]; ok || !(p.Perilla || esMuestreo(p.Tipo)) {
				continue
			}
			nom := nombrePerillaEntrada(n, p, usadas)
			if otro, ok := usadas[nom]; ok && otro != n.ID {
				return nil, fmt.Errorf("two nodes (%s and %s) use the knob name «%s» (chimu taller node knob ID NAME)", otro, n.ID, nom)
			}
			usadas[nom] = n.ID
			perillaDe[n.ID+"."+p.Nombre] = nom
			def := p.Def
			if v, ok := n.Valores[p.Nombre]; ok {
				def = v
			}
			gen.Perillas = append(gen.Perillas, PerillaGen{Nombre: nom, Tipo: p.Tipo, Def: def, Nodo: n.ID, Marcas: p.Marcas, Nota: p.Nota, Puerto: p.Nombre})
		}
	}

	// ---- el .frag (y el de Glow: el mismo, con otra última línea)
	var f []string
	linea := func(nodo, s string) {
		for _, l := range strings.Split(s, "\n") {
			f = append(f, l)
			if nodo != "" {
				gen.LineaNodo[len(f)] = nodo
			}
		}
	}
	linea("", fmt.Sprintf("// Made by Chimu's shader lab from %s.graph.json: edit the graph, not this file.", g.Nombre))
	linea("", `#import "Common/ShaderLib/GLSLCompat.glsllib"`)
	lineaGlow := 0 // la línea que cambia en la pasada Glow (y en las vistas chicas): ahí no hay luz
	if sup {
		marca := "// the lit pass: jME's PBR light"
		if mini {
			marca = "#define CHIMU_GLOW 1"
		}
		linea("", marca)
		lineaGlow = len(f)
		linea("", cabeceraSuperficie)
	}
	manoIni, manoFin := 0, 0
	var manoGlow string
	if fm != nil { // lo que el código a mano ya declara no se vuelve a declarar
		todo := fm.FragVisto
		for _, d := range [][2]string{{"uniform float g_Time;", "g_Time"}, {"uniform vec3 g_CameraPosition;", "g_CameraPosition"}, {"uniform vec2 g_Resolution;", "g_Resolution"}, {"varying vec2 texCoord;", "texCoord"}, {"varying vec3 wNormal;", "wNormal"}, {"varying vec3 wPosition;", "wPosition"}, {"varying vec4 wTangent;", "wTangent"}} {
			if !declara(todo, d[1]) {
				linea("", d[0])
			}
		}
		linea("", strings.TrimRight(varyingsDeMalla, "\n"))
		src := fm.Tec.FragSrc
		if mn.Codigo != nil {
			src = *mn.Codigo
		}
		manoIni = len(f)
		linea(mn.ID, fuenteManoFrag(src, "vec3(0.0)"))
		manoFin = len(f)
		if fm.Glow != nil {
			manoGlow = fuenteManoFrag(fm.Glow.FragSrc, "chimuManoColor.rgb")
		} else {
			manoGlow = fuenteManoFrag(src, "vec3(0.0)")
		}
	} else {
		linea("", "uniform float g_Time;\nuniform vec3 g_CameraPosition;\nuniform vec2 g_Resolution;")
		if !sup { // con la salida iluminada, estos los declara la biblioteca de PBR de jME
			linea("", "varying vec2 texCoord;\nvarying vec3 wNormal;\nvarying vec3 wPosition;\nvarying vec4 wTangent;")
		}
		linea("", strings.TrimRight(varyingsDeMalla, "\n"))
	}
	linea("", "#define TIME g_Time\n#define UV texCoord\n#define NORMAL normalize(wNormal)\n#define VIEW normalize(g_CameraPosition - wPosition)\n#define POSITION wPosition")
	for _, p := range gen.Perillas {
		if p.J3md == "" {
			linea(p.Nodo, fmt.Sprintf("uniform %s m_%s;", tipoGLSL(p.Tipo), p.Nombre))
		}
	}
	if mini {
		linea("", "uniform float m_Ver;")
	}
	importados := map[string]bool{} // los archivos de nodos función: una vez cada uno, después de UV, NORMAL…
	for _, n := range orden {
		if t := tipos[n.Tipo]; t.Archivo != "" && !importados[t.Archivo] {
			importados[t.Archivo] = true
			linea(n.ID, fmt.Sprintf(`#import "%s"`, t.Archivo))
		}
	}
	globales := map[string]bool{}
	for _, n := range orden {
		if t := tipos[n.Tipo]; t.Global != "" && !globales[n.Tipo] {
			globales[n.Tipo] = true
			linea(n.ID, "// "+t.Nombre+"\n"+t.Global)
		}
	}
	linea("", "void main() {")
	for _, n := range orden {
		t := tipos[n.Tipo]
		if t.esSalida {
			continue
		}
		if t.Funcion != "" { // un nodo función: sus salidas, y la llamada con lo que llega a cada parámetro
			var b strings.Builder
			fmt.Fprintf(&b, "    // %s · %s\n", n.ID, rotuloNodo(n, t))
			for _, p := range t.Salen {
				fmt.Fprintf(&b, "    %s %s_%s;\n", tipoGLSL(p.Tipo), n.ID, p.Nombre)
			}
			var args []string
			for _, nom := range t.Firma {
				if p := puerto(t.Entran, nom); p != nil {
					switch {
					case perillaDe[n.ID+"."+nom] != "":
						args = append(args, "m_"+perillaDe[n.ID+"."+nom])
					default:
						args = append(args, valorEntrada(g, n, *p, entra, tipos))
					}
				} else {
					args = append(args, n.ID+"_"+nom)
				}
			}
			llamada := fmt.Sprintf("%s(%s);", t.Funcion, strings.Join(args, ", "))
			if t.Retorno != "void" {
				llamada = n.ID + "_result = " + llamada
			}
			b.WriteString("    " + llamada)
			linea(n.ID, b.String())
			continue
		}
		if t.Mano != nil {
			linea(n.ID, fmt.Sprintf("    // %s · %s\n    vec3 %s_rgb;\n    float %s_alpha;\n    vec3 %s_glow;\n    {\n        chimuMano();\n        %s_rgb = chimuManoColor.rgb;\n        %s_alpha = chimuManoColor.a;\n        %s_glow = CHIMU_MANO_GLOW;\n    }",
				n.ID, rotuloNodo(n, t), n.ID, n.ID, n.ID, n.ID, n.ID, n.ID))
			continue
		}
		var b strings.Builder
		fmt.Fprintf(&b, "    // %s · %s\n", n.ID, rotuloNodo(n, t))
		for _, p := range t.Salen {
			if esMuestreo(p.Tipo) { // la imagen entera: el uniform de su param, con otro nombre (hasta el final)
				if q := puerto(t.Params, p.Def); q != nil {
					fmt.Fprintf(&b, "    #define %s_%s m_%s\n", n.ID, p.Nombre, nombrePerilla(n, t, *q))
				}
				continue
			}
			fmt.Fprintf(&b, "    %s %s_%s;\n", tipoGLSL(p.Tipo), n.ID, p.Nombre)
		}
		for _, p := range t.Params { // una textura no se copia a una variable: su nombre pasa a ser el del uniform
			if p.Tipo == "texture" {
				fmt.Fprintf(&b, "    #define %s m_%s\n", p.Nombre, nombrePerilla(n, t, p))
			}
		}
		b.WriteString("    {\n")
		for _, p := range t.Entran {
			fmt.Fprintf(&b, "        %s %s = %s;\n", tipoGLSL(p.Tipo), p.Nombre, valorEntrada(g, n, p, entra, tipos))
		}
		for _, p := range t.Params {
			if p.Tipo != "texture" {
				fmt.Fprintf(&b, "        %s %s = m_%s;\n", tipoGLSL(p.Tipo), p.Nombre, nombrePerilla(n, t, p))
			}
		}
		for _, p := range t.Salen {
			if !esMuestreo(p.Tipo) {
				fmt.Fprintf(&b, "        %s %s = %s(0.0);\n", tipoGLSL(p.Tipo), p.Nombre, tipoGLSL(p.Tipo))
			}
		}
		cod := t.Codigo
		if n.Codigo != nil {
			cod = *n.Codigo
		}
		for _, l := range strings.Split(cod, "\n") {
			b.WriteString("        " + l + "\n")
		}
		for _, p := range t.Salen {
			if !esMuestreo(p.Tipo) {
				fmt.Fprintf(&b, "        %s_%s = %s;\n", n.ID, p.Nombre, p.Nombre)
			}
		}
		b.WriteString("    }")
		for _, p := range t.Params {
			if p.Tipo == "texture" {
				fmt.Fprintf(&b, "\n    #undef %s", p.Nombre)
			}
		}
		linea(n.ID, b.String())
	}
	if mini {
		return terminarMini(g, tipos, gen, f, fm)
	}
	t := tipos[salida.Tipo]
	for _, p := range t.Entran {
		linea(salida.ID, fmt.Sprintf("    %s out_%s = %s;", tipoGLSL(p.Tipo), p.Nombre, valorEntrada(g, salida, p, entra, tipos)))
	}
	cuerpo := f
	ultima := len(f)
	cuerpoGlow := append([]string{}, cuerpo...)
	if fm != nil { // en el de Glow va el .frag de su técnica Glow
		cuerpoGlow = append(append(append([]string{}, cuerpo[:manoIni]...), strings.Split(manoGlow, "\n")...), cuerpo[manoFin:]...)
	}
	if sup { // los dos terminan igual; la pasada Glow tiene definido CHIMU_GLOW y se queda con el glow
		cuerpoGlow[lineaGlow-1] = "#define CHIMU_GLOW 1"
		fin := strings.Split(finSuperficie, "\n")
		gen.Frag = strings.Join(append(append([]string{}, cuerpo...), fin...), "\n") + "\n"
		gen.Glow = strings.Join(append(append([]string{}, cuerpoGlow...), fin...), "\n") + "\n"
		for i := range fin {
			gen.LineaNodo[ultima+1+i] = salida.ID
		}
	} else {
		gen.Frag = strings.Join(append(append([]string{}, cuerpo...), "    gl_FragColor = vec4(out_color, out_alpha);", "}"), "\n") + "\n"
		gen.Glow = strings.Join(append(append([]string{}, cuerpoGlow...), "    gl_FragColor = vec4(out_glow, 1.0);", "}"), "\n") + "\n"
		gen.LineaNodo[ultima+1] = salida.ID
	}

	// ---- el .vert: lo mismo para todos
	gen.Vert = vertGrafo
	if fm != nil {
		gen.Vert = vertMano(fm.VertSrc, fm.VertVisto)
	}
	_, v, fr, gl := rutasMaterial(g.Nombre)
	var j strings.Builder
	fmt.Fprintf(&j, "// Made by Chimu's shader lab from %s.graph.json: edit the graph, not this file.\nMaterialDef %s {\n    MaterialParameters {\n", g.Nombre, g.Nombre)
	j3mdPerillas(&j, gen.Perillas)
	j.WriteString("    }\n")
	tec, tecG := tecnicaDe(fm, false), tecnicaDe(fm, true)
	if sup {
		tec.Sueltas = []string{"LightMode SinglePassAndImageBased"} // las luces de jME, como PBRLighting
	}
	j3mdTecnica(&j, "", v, fr, tec)
	j3mdTecnica(&j, " Glow", v, gl, tecG)
	j.WriteString("}\n")
	gen.J3md = j.String()
	return gen, nil
}

// terminarMini: el final del shader de las vistas chicas (f: hasta los nodos, sin la salida).
func terminarMini(g *Grafo, tipos map[string]*TipoNodo, gen *Generado, f []string, fm *fuenteMano) (*Generado, error) {
	f = append(f, "    vec3 chimuVer = vec3(0.0);")
	gen.Salidas = map[string]int{}
	for _, n := range g.Nodos {
		t := tipos[n.Tipo]
		if t.esSalida || len(t.Salen) == 0 {
			continue
		}
		p := t.Salen[0]
		if esMuestreo(p.Tipo) {
			if len(t.Salen) < 2 {
				continue
			}
			p = t.Salen[1]
		}
		f = append(f, fmt.Sprintf("    if (abs(m_Ver - %d.0) < 0.5) chimuVer = %s;", len(gen.Minis), convertir(n.ID+"_"+p.Nombre, p.Tipo, "vec3")))
		gen.Salidas[n.ID+"."+p.Nombre] = len(gen.Minis)
		gen.Minis = append(gen.Minis, n.ID)
	}
	ver := len(gen.Minis) // las demás salidas, para chimu taller view node ID.SALIDA (no tienen esfera)
	for _, n := range g.Nodos {
		t := tipos[n.Tipo]
		if t.esSalida {
			continue
		}
		for _, p := range t.Salen {
			if _, ya := gen.Salidas[n.ID+"."+p.Nombre]; ya || esMuestreo(p.Tipo) {
				continue
			}
			f = append(f, fmt.Sprintf("    if (abs(m_Ver - %d.0) < 0.5) chimuVer = %s;", ver, convertir(n.ID+"_"+p.Nombre, p.Tipo, "vec3")))
			gen.Salidas[n.ID+"."+p.Nombre] = ver
			ver++
		}
	}
	gen.Frag = strings.Join(append(f, "    gl_FragColor = vec4(chimuVer, 1.0);", "}"), "\n") + "\n"
	nom := nombreMini(g.Nombre)
	_, _, fr, _ := rutasMaterial(nom)
	_, v, _, _ := rutasMaterial(g.Nombre) // el .vert es el mismo
	var b strings.Builder
	fmt.Fprintf(&b, "// Chimu's shader lab: the small views of %s's nodes. Lives only in the lab's working folder.\nMaterialDef %s {\n    MaterialParameters {\n        Float Ver : 0\n", g.Nombre, nom)
	j3mdPerillas(&b, gen.Perillas)
	b.WriteString("    }\n")
	tec := tecnicaDe(fm, false)
	tec.Estado = nil // las esferas chicas, sin la mezcla del material (un halo aditivo no se vería)
	j3mdTecnica(&b, "", v, fr, tec)
	b.WriteString("}\n")
	gen.J3md, gen.Vert = b.String(), vertGrafo
	if fm != nil {
		gen.Vert = vertMano(fm.VertSrc, fm.VertVisto)
	}
	return gen, nil
}

func j3mdPerillas(j *strings.Builder, ps []PerillaGen) {
	for _, p := range ps {
		d := defJ3md(p.Tipo, p.Def)
		tipo := tipoJ3md(p.Tipo)
		if p.J3md != "" { // de un material a mano: su tipo, y el valor como venía si no es uno de los nuestros
			tipo = p.J3md
			if d == "" {
				d = strings.TrimSpace(p.Def)
			}
		}
		if d != "" {
			d = " : " + d
		}
		if p.Nota != "" {
			fmt.Fprintf(j, "        // %s\n", p.Nota)
		}
		m := ""
		if p.Marcas != "" {
			m = " " + p.Marcas
		}
		fmt.Fprintf(j, "        %s %s%s%s\n", tipo, p.Nombre, m, d)
	}
}

// tecnicaDe: cómo va una técnica del .j3md del grafo; con un material a mano, con sus lenguajes, sus WorldParameters,
// su Defines y su RenderState (los de su Glow para la de Glow; si no tiene Glow, los de la normal sin RenderState).
func tecnicaDe(fm *fuenteMano, glow bool) tecnicaMano {
	world := []string{"WorldViewProjectionMatrix", "WorldMatrix", "CameraPosition", "Time", "Resolution", "WorldNormalMatrix", "ViewProjectionMatrix", "ViewMatrix"}
	if fm == nil { // GLSL300 primero: sin él, en ANGLE compila como GLSL100 (sin texelFetch ni derivadas)
		return tecnicaMano{LangV: "GLSL300 GLSL150 GLSL100", LangF: "GLSL300 GLSL150 GLSL100", World: world}
	}
	t := fm.Tec
	if glow {
		if fm.Glow != nil {
			t = *fm.Glow
			t.LangV = fm.Tec.LangV
		} else {
			t.Estado = nil
		}
	}
	vistos := map[string]bool{}
	var w []string
	for _, x := range append(append([]string{}, world...), t.World...) {
		if !vistos[x] {
			vistos[x] = true
			w = append(w, x)
		}
	}
	t.World = w
	if t.LangV == "" {
		t.LangV = "GLSL150 GLSL100"
	}
	if t.LangF == "" {
		t.LangF = t.LangV
	}
	return t
}

func j3mdTecnica(j *strings.Builder, nombre, vert, frag string, t tecnicaMano) {
	fmt.Fprintf(j, "    Technique%s {\n", nombre)
	for _, l := range t.Sueltas {
		j.WriteString("        " + l + "\n")
	}
	fmt.Fprintf(j, "        VertexShader %s : %s\n        FragmentShader %s : %s\n", t.LangV, vert, t.LangF, frag)
	j.WriteString("        WorldParameters {\n")
	for _, w := range t.World {
		j.WriteString("            " + w + "\n")
	}
	j.WriteString("        }\n")
	for _, b := range []struct {
		nombre string
		ls     []string
	}{{"Defines", t.Defines}, {"RenderState", t.Estado}} {
		if len(b.ls) == 0 {
			continue
		}
		j.WriteString("        " + b.nombre + " {\n")
		for _, l := range b.ls {
			j.WriteString("            " + l + "\n")
		}
		j.WriteString("        }\n")
	}
	j.WriteString("    }\n")
}

const vertGrafo = `// Made by Chimu's shader lab: edit the graph, not this file.
#import "Common/ShaderLib/GLSLCompat.glsllib"
uniform mat4 g_WorldViewProjectionMatrix;
uniform mat4 g_WorldMatrix;
attribute vec3 inPosition;
attribute vec3 inNormal;
attribute vec2 inTexCoord;
attribute vec4 inTangent;
varying vec2 texCoord;
varying vec3 wNormal;
varying vec3 wPosition;
varying vec4 wTangent;
` + atributosDeMalla + varyingsDeMalla + `void main() {
    texCoord = inTexCoord;
    wPosition = (g_WorldMatrix * vec4(inPosition, 1.0)).xyz;
    wNormal = (g_WorldMatrix * vec4(inNormal, 0.0)).xyz;
    wTangent = vec4((g_WorldMatrix * vec4(inTangent.xyz, 0.0)).xyz, inTangent.w);
` + escribirDeMalla + `    gl_Position = g_WorldViewProjectionMatrix * vec4(inPosition, 1.0);
}
`

// Lo que los nodos Vertex color, UV2 y Object leen de la malla. Un modelo que no trae un dato lo da en cero (el
// color de vértice, negro): el taller avisa.
const atributosDeMalla = `attribute vec4 inColor;
attribute vec2 inTexCoord2;
`

const varyingsDeMalla = `varying vec4 chimuColor;
varying vec2 chimuUV2;
varying vec3 chimuLPos;
varying vec3 chimuLNormal;
`

const escribirDeMalla = `    chimuColor = inColor;
    chimuUV2 = inTexCoord2;
    chimuLPos = inPosition;
    chimuLNormal = inNormal;
`

// La salida iluminada (el nodo Surface): las mismas cuentas que PBRLighting de jME (sus bibliotecas). La pasada Glow
// (y las vistas chicas) definen CHIMU_GLOW: ahí no hay luces.
const cabeceraSuperficie = `#define ENABLE_PBRLightingUtils_getWorldPosition 1
#define ENABLE_PBRLightingUtils_getWorldNormal 1
#define ENABLE_PBRLightingUtils_getWorldTangent 1
#define ENABLE_PBRLightingUtils_getTexCoord 1
#ifndef CHIMU_GLOW
#define ENABLE_PBRLightingUtils_computeDirectLightContribution 1
#define ENABLE_PBRLightingUtils_computeProbesContribution 1
#endif
#import "Common/ShaderLib/module/pbrlighting/PBRLightingUtils.glsllib"
#ifndef CHIMU_GLOW
uniform vec4 g_LightData[NB_LIGHTS];
uniform int g_LightCount;
uniform bool g_IsFirstLightPass;
#endif`

const finSuperficie = `#ifndef CHIMU_GLOW
    PBRSurface surface = PBRLightingUtils_createPBRSurface(normalize(g_CameraPosition - wPosition));
    surface.bakedLightContribution = vec3(0.0);
    surface.directLightContribution = vec3(0.0);
    surface.envLightContribution = vec3(0.0);
    vec3 chimuT = wTangent.xyz - surface.geometryNormal * dot(wTangent.xyz, surface.geometryNormal);
    if (dot(chimuT, chimuT) > 1e-8) { // la normal del grafo viene en espacio tangente
        chimuT = normalize(chimuT);
        vec3 chimuB = cross(surface.geometryNormal, chimuT) * wTangent.w;
        surface.tbnMat = mat3(chimuT, chimuB, surface.geometryNormal);
        surface.hasTangents = true;
        surface.normal = normalize(surface.tbnMat * normalize(out_normal));
    }
    surface.albedo = out_color;
    surface.alpha = out_alpha;
    surface.roughness = clamp(out_roughness, 1e-4, 1.0);
    surface.metallic = clamp(out_metallic, 0.0, 1.0);
    surface.ao = vec3(clamp(out_occlusion, 0.0, 1.0));
    surface.emission = out_emission;
    PBRLightingUtils_readSunLightExposureParams(surface);
    PBRLightingUtils_calculatePreLightingValues(surface);
    for (int i = 0; i < NB_LIGHTS; i += 3) {
        #if (defined(GL_ES) && __VERSION__ >= 300) || (!defined(GL_ES) && __VERSION__ >= 150)
        if (i >= g_LightCount * 3) {
            break;
        }
        #endif
        PBRLightingUtils_computeDirectLightContribution(g_LightData[i], g_LightData[i + 1], g_LightData[i + 2], surface);
    }
    PBRLightingUtils_computeProbesContribution(surface);
    gl_FragColor.rgb = surface.directLightContribution;
    if (g_IsFirstLightPass) {
        gl_FragColor.rgb += surface.bakedLightContribution + surface.envLightContribution + surface.emission;
    }
    gl_FragColor.a = surface.alpha;
#else
    gl_FragColor = vec4(out_glow, 1.0);
#endif
}`

func puerto(ps []Puerto, nombre string) *Puerto {
	for i := range ps {
		if ps[i].Nombre == nombre {
			return &ps[i]
		}
	}
	return nil
}

// nombrePerilla: la perilla de un param. Con un solo param, el nombre del nodo («knob»); si no, nodo_param.
func nombrePerilla(n *NodoGrafo, t *TipoNodo, p Puerto) string {
	if t.Mano != nil { // las de un material a mano se llaman como en su .j3md: su código las usa así
		return p.Nombre
	}
	base := n.Perilla
	if base == "" {
		base = strings.ReplaceAll(t.Nombre, " ", "") + strings.TrimLeft(n.ID, "n")
	}
	if len(t.Params) == 1 {
		return base
	}
	return base + "_" + p.Nombre
}

func tipoGLSL(t string) string {
	switch t {
	case "color":
		return "vec4"
	case "texture":
		return "sampler2D"
	}
	return t
}

func tipoJ3md(t string) string {
	return map[string]string{"float": "Float", "vec2": "Vector2", "vec3": "Vector3", "vec4": "Vector4", "color": "Color", "texture": "Texture2D",
		"int": "Int", "bool": "Boolean", "sampler2D": "Texture2D", "samplerCube": "TextureCubeMap"}[t]
}

// defJ3md: el valor por defecto como lo escribe un .j3md («1.0», «0.2 0.4 0.6 1.0»).
func defJ3md(tipo, v string) string {
	v = strings.TrimSpace(v)
	if v == "" || tipo == "texture" || esMuestreo(tipo) {
		return ""
	}
	switch tipo {
	case "bool":
		switch strings.ToLower(v) {
		case "true", "1", "on", "yes":
			return "true"
		case "false", "0", "off", "no":
			return "false"
		}
		return ""
	case "int":
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return strconv.Itoa(int(f))
		}
		return ""
	}
	if tipo == "color" {
		if c, ok := hexALineal(v); ok {
			return fmt.Sprintf("%s %s %s %s", fnum(c[0]), fnum(c[1]), fnum(c[2]), fnum(c[3]))
		}
		return ""
	}
	n := talTipos[tipo]
	f := strings.Fields(strings.ReplaceAll(v, ",", " "))
	for _, x := range f {
		if _, err := strconv.ParseFloat(x, 64); err != nil {
			return ""
		}
	}
	if len(f) == 1 && n > 1 {
		for len(f) < n {
			f = append(f, f[0])
		}
	}
	if len(f) != n {
		return ""
	}
	return strings.Join(f, " ")
}

func fnum(f float64) string {
	s := strconv.FormatFloat(f, 'f', 4, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// hexALineal: «#rrggbb[aa]» (sRGB, como lo escribe el diseñador) → lineal, como lo usa el shader.
func hexALineal(s string) ([4]float64, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 && len(s) != 8 {
		return [4]float64{}, false
	}
	if len(s) == 6 {
		s += "ff"
	}
	var c [4]float64
	for i := 0; i < 4; i++ {
		x, err := strconv.ParseUint(s[i*2:i*2+2], 16, 8)
		if err != nil {
			return c, false
		}
		c[i] = float64(x) / 255
		if i < 3 {
			c[i] = aLineal(c[i])
		}
	}
	return c, true
}

// valorEntrada: el cable que llega (convertido al tipo de la entrada), o su valor, o el de su tipo.
func valorEntrada(g *Grafo, n *NodoGrafo, p Puerto, entra map[string]Cable, tipos map[string]*TipoNodo) string {
	if c, ok := entra[n.ID+"."+p.Nombre]; ok {
		dn, dp := partir(c.De)
		de := puerto(tipos[g.nodo(dn).Tipo].Salen, dp)
		return convertir(dn+"_"+dp, de.Tipo, p.Tipo)
	}
	v := p.Def
	if x, ok := n.Valores[p.Nombre]; ok {
		v = x
	}
	return literal(v, p.Tipo)
}

// literal: un valor escrito («0.5», «1 0 0», «#ff8800») como GLSL del tipo t; otra cosa (TIME, UV.y…) va tal cual.
func literal(v, t string) string {
	v = strings.TrimSpace(v)
	n := talTipos[t]
	if v == "" {
		return tipoGLSL(t) + "(0.0)"
	}
	if t == "int" || t == "bool" {
		if d := defJ3md(t, v); d != "" {
			return d
		}
		return "(" + v + ")"
	}
	if c, ok := hexALineal(v); ok {
		switch n {
		case 1:
			return fnum((c[0] + c[1] + c[2]) / 3)
		case 3:
			return fmt.Sprintf("vec3(%s, %s, %s)", fnum(c[0]), fnum(c[1]), fnum(c[2]))
		case 4:
			return fmt.Sprintf("vec4(%s, %s, %s, %s)", fnum(c[0]), fnum(c[1]), fnum(c[2]), fnum(c[3]))
		}
	}
	f := strings.Fields(strings.ReplaceAll(v, ",", " "))
	numeros := true
	for i, x := range f {
		if _, err := strconv.ParseFloat(x, 64); err != nil {
			numeros = false
			break
		}
		f[i] = fnum(mustFloat(x))
	}
	if !numeros {
		return "(" + v + ")"
	}
	if n == 1 {
		return f[0]
	}
	if len(f) == 1 || len(f) == n {
		return fmt.Sprintf("%s(%s)", t, strings.Join(f, ", "))
	}
	return tipoGLSL(t) + "(0.0)"
}

func mustFloat(s string) float64 { f, _ := strconv.ParseFloat(s, 64); return f }

// convertir: de un tipo a otro (un número se reparte; un color pierde o gana el alfa; un vector da su primer valor).
func convertir(expr, de, a string) string {
	if de == a {
		return expr
	}
	if de == "int" || de == "bool" { // un entero o un sí/no: primero número
		return convertir("float("+expr+")", "float", a)
	}
	if a == "int" || a == "bool" {
		return a + "(" + convertir(expr, de, "float") + ")"
	}
	nd, na := talTipos[de], talTipos[a]
	if nd == na {
		return expr
	}
	switch {
	case nd == 1:
		if na == 4 {
			return fmt.Sprintf("vec4(vec3(%s), 1.0)", expr)
		}
		return fmt.Sprintf("%s(%s)", a, expr)
	case na == 1:
		if nd == 3 || nd == 4 {
			return fmt.Sprintf("dot(%s.rgb, vec3(0.2126, 0.7152, 0.0722))", expr) // un color hecho número: su luminancia
		}
		return expr + ".x"
	case nd == 4 && na == 3:
		return expr + ".rgb"
	case nd == 3 && na == 4:
		return fmt.Sprintf("vec4(%s, 1.0)", expr)
	case nd == 2 && na == 3:
		return fmt.Sprintf("vec3(%s, 0.0)", expr)
	case nd == 2 && na == 4:
		return fmt.Sprintf("vec4(%s, 0.0, 1.0)", expr)
	case nd > na:
		return expr + "." + "xyzw"[:na]
	}
	return expr
}

// escribirGenerado: los archivos del material bajo una carpeta de recursos.
func escribirGenerado(dir, nombre string, gen *Generado) error {
	j, v, f, gl := rutasMaterial(nombre)
	for _, x := range []struct{ ruta, txt string }{{j, gen.J3md}, {v, gen.Vert}, {f, gen.Frag}, {gl, gen.Glow}} {
		p := filepath.Join(dir, filepath.FromSlash(x.ruta))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if x.txt == "" {
			continue // el de las vistas chicas no tiene Glow
		}
		if viejo, err := os.ReadFile(p); err == nil && string(viejo) == x.txt {
			continue // sin cambios: que el motor no recargue de balde
		}
		if err := os.WriteFile(p, []byte(x.txt), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// gruposDeNodos: la paleta, por grupo y por nombre.
func gruposDeNodos(tipos map[string]*TipoNodo) []string {
	var ids []string
	for id := range tipos {
		if !esMano(id) { // un material a mano entra con «graph from», no desde la paleta
			ids = append(ids, id)
		}
	}
	orden := map[string]int{"Knobs": 0, "Inputs": 1, "Effects": 2, "Math": 3, "Code": 4, "Output": 9}
	sort.Slice(ids, func(i, j int) bool {
		a, b := tipos[ids[i]], tipos[ids[j]]
		oa, ok := orden[a.Grupo]
		if !ok {
			oa = 5
		}
		ob, ok := orden[b.Grupo]
		if !ok {
			ob = 5
		}
		if oa != ob {
			return oa < ob
		}
		return a.Nombre < b.Nombre
	})
	return ids
}
