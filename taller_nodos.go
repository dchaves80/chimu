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
	Nombre string `json:"name"`
	Tipo   string `json:"type"` // float, vec2, vec3, vec4; en las perillas también color y texture
	Def    string `json:"default,omitempty"`
	J3md   string `json:"-"`               // en un material a mano: su tipo en el .j3md (Float, Color, Texture2D…)
	Marcas string `json:"-"`               // en un .j3md: lo que va después del nombre («-LINEAR»)
	Nota   string `json:"about,omitempty"` // su explicación, con su rango si tiene («cuánto moja [0..1]»)
}

type TipoNodo struct {
	ID       string      `json:"id"` // el nombre del archivo, sin .nodo
	Nombre   string      `json:"name"`
	Acerca   string      `json:"about,omitempty"`
	Grupo    string      `json:"group,omitempty"`
	Entran   []Puerto    `json:"in,omitempty"`
	Params   []Puerto    `json:"params,omitempty"`
	Salen    []Puerto    `json:"out,omitempty"`
	Global   string      `json:"global,omitempty"`
	Codigo   string      `json:"code"`
	Origen   string      `json:"origin"` // "chimu" o la ruta en el proyecto
	Mano     *fuenteMano `json:"-"`      // un material escrito a mano, entero (taller_mano.go)
	esSalida bool
}

var reIdent = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

var talTipos = map[string]int{"float": 1, "vec2": 2, "vec3": 3, "vec4": 4, "color": 4, "texture": 0}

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
	n.esSalida = id == "output"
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
	if len(f) != 3 || (f[0] != "in" && f[0] != "out" && f[0] != "param") {
		return Puerto{}, "", fmt.Errorf("expected «in|param|out TYPE NAME [= VALUE]», got «%s»", t)
	}
	tipo, nombre := f[1], f[2]
	if _, ok := talTipos[tipo]; !ok || (f[0] != "param" && (tipo == "color" || tipo == "texture")) {
		return Puerto{}, "", fmt.Errorf("unknown type «%s» (float, vec2, vec3, vec4; for a param also color and texture)", tipo)
	}
	if !reIdent.MatchString(nombre) || palabraGLSL[nombre] {
		return Puerto{}, "", fmt.Errorf("«%s» can't be a name in GLSL", nombre)
	}
	return Puerto{Nombre: nombre, Tipo: tipo, Def: def}, f[0], nil
}

var palabraGLSL = map[string]bool{"in": true, "out": true, "inout": true, "uniform": true, "varying": true, "attribute": true,
	"float": true, "int": true, "bool": true, "vec2": true, "vec3": true, "vec4": true, "mat4": true, "sampler2D": true,
	"if": true, "else": true, "for": true, "while": true, "return": true, "main": true, "texture": true, "discard": true,
	"const": true, "void": true, "true": true, "false": true, "struct": true}

// tiposDeNodo: los de fábrica y los del proyecto (que pueden reemplazar a uno de fábrica con el mismo nombre de archivo).
func tiposDeNodo(raiz string) (map[string]*TipoNodo, []error) {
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
	return out, errs
}

// ---------- el grafo ----------

type NodoGrafo struct {
	ID      string            `json:"id"`
	Tipo    string            `json:"type"`
	X       float32           `json:"x"`
	Y       float32           `json:"y"`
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

// ---------- el generador ----------

// Generado: los archivos de un material, y de qué nodo es cada línea de los .frag (para marcar el nodo de un error).
type Generado struct {
	J3md, Vert, Frag, Glow string
	LineaNodo              map[int]string // línea del .frag (1…) → id del nodo; vale igual para el de Glow
	Perillas               []PerillaGen
	Minis                  []string // solo en el de las vistas chicas: el nodo de cada Ver (0, 1, 2…)
}

type PerillaGen struct {
	Nombre, Tipo, Def, Nodo string
	J3md                    string // de un material a mano: su tipo en el .j3md; su código ya la declara
	Marcas, Nota            string // «-LINEAR»; su comentario en el .j3md (la explicación y el rango)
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
	// lo que llega a cada entrada
	entra := map[string]Cable{} // "nodo.entrada" → cable
	for _, c := range g.Cables {
		dn, dp := partir(c.De)
		an, ap := partir(c.A)
		nd, na := g.nodo(dn), g.nodo(an)
		if nd == nil || na == nil {
			return nil, fmt.Errorf("wire %s → %s: no such node", c.De, c.A)
		}
		if puerto(tipos[nd.Tipo].Salen, dp) == nil {
			return nil, fmt.Errorf("wire %s → %s: %s has no output «%s»", c.De, c.A, tipos[nd.Tipo].Nombre, dp)
		}
		if puerto(tipos[na.Tipo].Entran, ap) == nil {
			return nil, fmt.Errorf("wire %s → %s: %s has no input «%s»", c.De, c.A, tipos[na.Tipo].Nombre, ap)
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

	gen := &Generado{LineaNodo: map[int]string{}}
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
			gen.Perillas = append(gen.Perillas, PerillaGen{Nombre: nom, Tipo: p.Tipo, Def: def, Nodo: n.ID, J3md: p.J3md, Marcas: p.Marcas, Nota: p.Nota})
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
	manoIni, manoFin := 0, 0
	var manoGlow string
	if fm != nil { // lo que el código a mano ya declara no se vuelve a declarar
		todo := fm.FragVisto
		for _, d := range [][2]string{{"uniform float g_Time;", "g_Time"}, {"uniform vec3 g_CameraPosition;", "g_CameraPosition"}, {"varying vec2 texCoord;", "texCoord"}, {"varying vec3 wNormal;", "wNormal"}, {"varying vec3 wPosition;", "wPosition"}} {
			if !declara(todo, d[1]) {
				linea("", d[0])
			}
		}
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
		linea("", "uniform float g_Time;\nuniform vec3 g_CameraPosition;\nvarying vec2 texCoord;\nvarying vec3 wNormal;\nvarying vec3 wPosition;")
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
		if t.Mano != nil {
			linea(n.ID, fmt.Sprintf("    // %s · %s\n    vec3 %s_rgb;\n    float %s_alpha;\n    vec3 %s_glow;\n    {\n        chimuMano();\n        %s_rgb = chimuManoColor.rgb;\n        %s_alpha = chimuManoColor.a;\n        %s_glow = CHIMU_MANO_GLOW;\n    }",
				n.ID, t.Nombre, n.ID, n.ID, n.ID, n.ID, n.ID, n.ID))
			continue
		}
		var b strings.Builder
		fmt.Fprintf(&b, "    // %s · %s\n", n.ID, t.Nombre)
		for _, p := range t.Salen {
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
			fmt.Fprintf(&b, "        %s %s = %s(0.0);\n", tipoGLSL(p.Tipo), p.Nombre, tipoGLSL(p.Tipo))
		}
		cod := t.Codigo
		if n.Codigo != nil {
			cod = *n.Codigo
		}
		for _, l := range strings.Split(cod, "\n") {
			b.WriteString("        " + l + "\n")
		}
		for _, p := range t.Salen {
			fmt.Fprintf(&b, "        %s_%s = %s;\n", n.ID, p.Nombre, p.Nombre)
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
	cuerpoGlow := cuerpo
	if fm != nil { // en el de Glow va el .frag de su técnica Glow
		cuerpoGlow = append(append(append([]string{}, cuerpo[:manoIni]...), strings.Split(manoGlow, "\n")...), cuerpo[manoFin:]...)
	}
	gen.Frag = strings.Join(append(append([]string{}, cuerpo...), "    gl_FragColor = vec4(out_color, out_alpha);", "}"), "\n") + "\n"
	gen.Glow = strings.Join(append(append([]string{}, cuerpoGlow...), "    gl_FragColor = vec4(out_glow, 1.0);", "}"), "\n") + "\n"
	gen.LineaNodo[ultima+1] = salida.ID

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
	j3mdTecnica(&j, "", v, fr, tec)
	j3mdTecnica(&j, " Glow", v, gl, tecG)
	j.WriteString("}\n")
	gen.J3md = j.String()
	return gen, nil
}

// terminarMini: el final del shader de las vistas chicas (f: hasta los nodos, sin la salida).
func terminarMini(g *Grafo, tipos map[string]*TipoNodo, gen *Generado, f []string, fm *fuenteMano) (*Generado, error) {
	f = append(f, "    vec3 chimuVer = vec3(0.0);")
	for _, n := range g.Nodos {
		t := tipos[n.Tipo]
		if t.esSalida || len(t.Salen) == 0 {
			continue
		}
		p := t.Salen[0]
		f = append(f, fmt.Sprintf("    if (abs(m_Ver - %d.0) < 0.5) chimuVer = %s;", len(gen.Minis), convertir(n.ID+"_"+p.Nombre, p.Tipo, "vec3")))
		gen.Minis = append(gen.Minis, n.ID)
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
	world := []string{"WorldViewProjectionMatrix", "WorldMatrix", "CameraPosition", "Time"}
	if fm == nil {
		return tecnicaMano{LangV: "GLSL150 GLSL100", LangF: "GLSL150 GLSL100", World: world}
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
varying vec2 texCoord;
varying vec3 wNormal;
varying vec3 wPosition;
void main() {
    texCoord = inTexCoord;
    wPosition = (g_WorldMatrix * vec4(inPosition, 1.0)).xyz;
    wNormal = (g_WorldMatrix * vec4(inNormal, 0.0)).xyz;
    gl_Position = g_WorldViewProjectionMatrix * vec4(inPosition, 1.0);
}
`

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
	return map[string]string{"float": "Float", "vec2": "Vector2", "vec3": "Vector3", "vec4": "Vector4", "color": "Color", "texture": "Texture2D"}[t]
}

// defJ3md: el valor por defecto como lo escribe un .j3md («1.0», «0.2 0.4 0.6 1.0»).
func defJ3md(tipo, v string) string {
	v = strings.TrimSpace(v)
	if v == "" || tipo == "texture" {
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
