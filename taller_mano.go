package main

// Un material escrito a mano (Gema, Halo…), abierto como un solo nodo del grafo (c1 del requerimiento). El nodo es el
// material entero: sus perillas, su código de vértices, su Defines, su RenderState y su técnica Glow. Da tres salidas
// (rgb, alpha, glow) que van a la Salida tal cual, así el grafo recién abierto se ve igual que el material; después se
// le pueden enganchar otros nodos en el medio.
//
// Cómo entra al shader del grafo:
//   - el .frag a mano va entero, con su main() renombrado (chimuMano) y gl_FragColor cambiado por chimuManoColor;
//     en el .frag de Glow va el de su técnica Glow (si no tiene, el mismo, y glow = 0);
//   - el .vert es el suyo, con su main() renombrado (chimuManoVert), más un main nuevo que además escribe lo que usan
//     los otros nodos (texCoord, wNormal, wPosition);
//   - sus perillas se declaran en su propio código: el grafo no las vuelve a declarar.
// El tipo del nodo es "mano:MatDefs/Gema.j3md": se lee del proyecto cada vez que se regenera (si se edita el archivo,
// el grafo lo toma). Doble clic: su .frag, para editarlo como código propio del nodo (el archivo no se toca).

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const prefijoMano = "mano:"

type tecnicaMano struct {
	Vert, Frag      string // rutas de asset
	LangV, LangF    string // «GLSL150 GLSL100»
	World           []string
	Defines, Estado []string // las líneas de Defines y de RenderState, tal cual
	Sueltas         []string // las de la técnica que no son un shader: LightMode SinglePassAndImageBased, LightSpace…
	FragSrc         string
}

type fuenteMano struct {
	J3md, Nombre string
	VertSrc      string
	// lo que ve el compilador: el código más sus #import del proyecto (para saber qué ya está declarado)
	VertVisto, FragVisto string
	Tec                  tecnicaMano
	Glow                 *tecnicaMano
}

func esMano(tipo string) bool { return strings.HasPrefix(tipo, prefijoMano) }

// leerAsset: un asset del módulo (la primera carpeta de recursos que lo tenga).
func leerAsset(dirs []string, ruta string) (string, error) {
	for _, d := range dirs {
		if b, err := os.ReadFile(filepath.Join(d, filepath.FromSlash(ruta))); err == nil {
			return string(b), nil
		}
	}
	return "", fmt.Errorf("%s is not in the project's resources", ruta)
}

var reJ3mdLinea = regexp.MustCompile(`^(\w+)\s+(\w+)((?:\s+-\w+)*)\s*(?::\s*(.*))?$`)

// leerMano: el .j3md a mano y sus shaders, como un tipo de nodo.
func leerMano(dirs []string, j3md string) (*TipoNodo, error) {
	txt, err := leerAsset(dirs, j3md)
	if err != nil {
		return nil, err
	}
	fm := &fuenteMano{J3md: j3md, Nombre: strings.TrimSuffix(filepath.Base(j3md), ".j3md")}
	tp := &TipoNodo{ID: prefijoMano + j3md, Grupo: "Code", Origen: "the project", Mano: fm}
	var pila []string
	var tec *tecnicaMano
	nota := "" // el comentario de la línea de arriba: la explicación de la perilla que sigue
	for _, l := range strings.Split(txt, "\n") {
		alLado := ""
		if i := strings.Index(l, "//"); i >= 0 {
			alLado = strings.TrimSpace(l[i+2:])
			l = l[:i]
		}
		l = strings.TrimSpace(l)
		if l == "" {
			nota = alLado // un comentario solo (o una línea vacía, que lo borra)
			continue
		}
		if strings.HasSuffix(l, "{") {
			nom := strings.Fields(strings.TrimSpace(strings.TrimSuffix(l, "{")))
			pila = append(pila, strings.Join(nom, " "))
			if len(pila) == 2 && len(nom) > 0 && nom[0] == "Technique" {
				switch {
				case len(nom) == 1:
					tec = &fm.Tec
				case nom[1] == "Glow":
					fm.Glow = &tecnicaMano{}
					tec = fm.Glow
				default:
					tec = nil // PreShadow y las demás: el grafo no las tiene
				}
			}
			continue
		}
		if l == "}" {
			if len(pila) > 0 {
				pila = pila[:len(pila)-1]
			}
			continue
		}
		dentro := ""
		if len(pila) > 0 {
			dentro = strings.Fields(pila[len(pila)-1] + " _")[0]
		}
		switch {
		case dentro == "MaterialParameters":
			m := reJ3mdLinea.FindStringSubmatch(l)
			if m == nil {
				continue
			}
			tipo := map[string]string{"Float": "float", "Color": "color", "Texture2D": "texture", "Vector2": "vec2", "Vector3": "vec3", "Vector4": "vec4", "Boolean": "bool", "Int": "int"}[m[1]]
			if tipo == "" {
				tipo = m[1]
			}
			n := alLado
			if n == "" {
				n = nota
			}
			tp.Params = append(tp.Params, Puerto{Nombre: m[2], Tipo: tipo, Def: strings.TrimSpace(m[4]), J3md: m[1], Marcas: strings.TrimSpace(m[3]), Nota: n})
			nota = ""
		case tec != nil && len(pila) == 2 && !strings.Contains(l, ":"):
			tec.Sueltas = append(tec.Sueltas, l) // LightMode y compañía: sin esto, NB_LIGHTS no existe
		case tec != nil && len(pila) == 2:
			if c := strings.Index(l, ":"); c > 0 {
				f := strings.Fields(l[:c])
				ruta := strings.TrimSpace(l[c+1:])
				if len(f) > 0 && f[0] == "VertexShader" {
					tec.Vert, tec.LangV = ruta, strings.Join(f[1:], " ")
				}
				if len(f) > 0 && f[0] == "FragmentShader" {
					tec.Frag, tec.LangF = ruta, strings.Join(f[1:], " ")
				}
			}
		case tec != nil && dentro == "WorldParameters":
			tec.World = append(tec.World, l)
		case tec != nil && dentro == "Defines":
			tec.Defines = append(tec.Defines, l)
		case tec != nil && dentro == "RenderState":
			tec.Estado = append(tec.Estado, l)
		}
	}
	if fm.Tec.Vert == "" || fm.Tec.Frag == "" {
		return nil, fmt.Errorf("%s has no default Technique with a vertex and a fragment shader", j3md)
	}
	if fm.VertSrc, err = leerAsset(dirs, fm.Tec.Vert); err != nil {
		return nil, err
	}
	if fm.Tec.FragSrc, err = leerAsset(dirs, fm.Tec.Frag); err != nil {
		return nil, err
	}
	if fm.Glow != nil {
		if fm.Glow.Frag == "" {
			fm.Glow = nil
		} else if fm.Glow.FragSrc, err = leerAsset(dirs, fm.Glow.Frag); err != nil {
			return nil, err
		}
	}
	fm.VertVisto = conImports(dirs, fm.VertSrc, map[string]bool{})
	fm.FragVisto = conImports(dirs, fm.Tec.FragSrc, map[string]bool{})
	if fm.Glow != nil {
		fm.FragVisto += "\n" + conImports(dirs, fm.Glow.FragSrc, map[string]bool{})
	}
	tp.Nombre = fm.Nombre + " (hand-written)"
	tp.Acerca = fmt.Sprintf("The hand-written material %s, whole: its knobs, its vertex code, its defines and its Glow. rgb and alpha are its color; glow, what it gives the bloom. Double-click: its fragment code.", fm.Nombre)
	tp.Salen = []Puerto{{Nombre: "rgb", Tipo: "vec3"}, {Nombre: "alpha", Tipo: "float"}, {Nombre: "glow", Tipo: "vec3"}}
	tp.Codigo = fm.Tec.FragSrc
	return tp, nil
}

var reImport = regexp.MustCompile(`(?m)^\s*#import\s+"([^"]+)"`)

// conImports: el código más el de sus #import del proyecto (los de jME, Common/…, no se leen).
func conImports(dirs []string, src string, vistos map[string]bool) string {
	out := src
	for _, m := range reImport.FindAllStringSubmatch(src, -1) {
		if strings.HasPrefix(m[1], "Common/") || vistos[m[1]] {
			continue
		}
		vistos[m[1]] = true
		if s, err := leerAsset(dirs, m[1]); err == nil {
			out += "\n" + conImports(dirs, s, vistos)
		}
	}
	return out
}

var (
	reMainFrag = regexp.MustCompile(`\bvoid\s+main\s*\(\s*(void)?\s*\)`)
	reFragCol  = regexp.MustCompile(`\bgl_FragColor\b`)
)

// declara: si el código declara NAME como attribute/varying/uniform/in/out.
func declara(src, nombre string) bool {
	re := regexp.MustCompile(`\b(attribute|varying|uniform|in|out)\s+\w+\s+[^;]*\b` + regexp.QuoteMeta(nombre) + `\b[^;]*;`)
	return re.MatchString(src)
}

// fuenteManoFrag: el .frag a mano listo para ir adentro del del grafo.
func fuenteManoFrag(src, glow string) string {
	src = reMainFrag.ReplaceAllString(src, "void chimuMano()")
	src = reFragCol.ReplaceAllString(src, "chimuManoColor")
	return "// ---- the hand-written shader, whole (its main() is chimuMano)\nvec4 chimuManoColor = vec4(0.0);\n" +
		strings.TrimRight(src, "\n") + "\n#define CHIMU_MANO_GLOW " + glow + "\n// ---- end of the hand-written shader"
}

// vertMano: su .vert, más lo que usan los otros nodos (visto: el código con sus #import, para no declarar dos veces).
func vertMano(src, visto string) string {
	var b strings.Builder
	b.WriteString("// Made by Chimu's shader lab: the hand-written vertex shader (its main() is chimuManoVert), plus what the other nodes use.\n")
	b.WriteString(reMainFrag.ReplaceAllString(src, "void chimuManoVert()"))
	b.WriteString("\n")
	falta := func(decl, nombre string) bool {
		if declara(visto, nombre) {
			return false
		}
		b.WriteString(decl + "\n")
		return true
	}
	falta("attribute vec3 inPosition;", "inPosition")
	falta("attribute vec3 inNormal;", "inNormal")
	falta("attribute vec2 inTexCoord;", "inTexCoord")
	falta("uniform mat4 g_WorldMatrix;", "g_WorldMatrix")
	tc := falta("varying vec2 texCoord;", "texCoord")
	falta("varying vec3 wNormal;", "wNormal")
	falta("varying vec3 wPosition;", "wPosition")
	falta("attribute vec4 inTangent;", "inTangent")
	tg := falta("varying vec4 wTangent;", "wTangent")
	b.WriteString(atributosDeMalla + varyingsDeMalla) // los de los nodos Vertex color, UV2, Object (el código a mano no los tiene)
	b.WriteString("void main() {\n    chimuManoVert();\n")
	if tc {
		b.WriteString("    texCoord = inTexCoord;\n")
	}
	if tg {
		b.WriteString("    wTangent = vec4((g_WorldMatrix * vec4(inTangent.xyz, 0.0)).xyz, inTangent.w);\n")
	}
	b.WriteString("    wPosition = (g_WorldMatrix * vec4(inPosition, 1.0)).xyz;\n    wNormal = (g_WorldMatrix * vec4(inNormal, 0.0)).xyz;\n")
	b.WriteString(escribirDeMalla + "}\n")
	return b.String()
}

// manoDelGrafo: el nodo a mano del grafo, si tiene (uno solo).
func manoDelGrafo(g *Grafo, tipos map[string]*TipoNodo) (*NodoGrafo, *fuenteMano, error) {
	var n *NodoGrafo
	for i := range g.Nodos {
		if t := tipos[g.Nodos[i].Tipo]; t != nil && t.Mano != nil {
			if n != nil {
				return nil, nil, fmt.Errorf("a graph can hold only one hand-written material (%s and %s)", n.ID, g.Nodos[i].ID)
			}
			n = &g.Nodos[i]
		}
	}
	if n == nil {
		return nil, nil, nil
	}
	return n, tipos[n.Tipo].Mano, nil
}

// cargarManos: los tipos "mano:…" que usa el grafo, leídos de nuevo del proyecto.
func (t *Taller) cargarManos() {
	g := t.gr.g
	if g == nil {
		return
	}
	tipos := t.tiposNodo()
	for _, n := range g.Nodos {
		if !esMano(n.Tipo) {
			continue
		}
		tp, err := leerMano(t.mod.Recursos, strings.TrimPrefix(n.Tipo, prefijoMano))
		if err != nil {
			t.anotar("ERROR " + err.Error())
			delete(tipos, n.Tipo)
			continue
		}
		tipos[n.Tipo] = tp
	}
}

// grafoDeMano: un grafo nuevo con el material a mano entero, ya conectado a la salida.
func (a *App) grafoDeMano(j3md, nombre string) error {
	t := a.tal
	tp, err := leerMano(t.mod.Recursos, j3md)
	if err != nil {
		return err
	}
	if nombre == "" {
		nombre = tp.Mano.Nombre + "Grafo"
	}
	if tp.Mano.Nombre == nombre {
		return fmt.Errorf("the graph can't be called like the hand-written material (%s): it would overwrite it on SAVE", nombre)
	}
	if _, err := os.Stat(t.archivoGrafo(nombre)); err == nil {
		return fmt.Errorf("there is already a graph «%s» (open it, or give another name)", nombre)
	}
	t.tiposNodo()[tp.ID] = tp
	t.gr.pendiente = &Grafo{Nombre: nombre,
		Nodos:  []NodoGrafo{{ID: "n1", Tipo: "output", X: 560, Y: 120}, {ID: "n2", Tipo: tp.ID, X: 40, Y: 40}},
		Cables: []Cable{{De: "n2.rgb", A: "n1.color"}, {De: "n2.alpha", A: "n1.alpha"}, {De: "n2.glow", A: "n1.glow"}},
	}
	a.recordarPantalla(nombre)
	if err := a.abrirGrafo(nombre, true); err != nil {
		return err
	}
	t.anotar(t.yo() + ": " + j3md + " → graph " + nombre + " (the hand-written material as one node; not saved yet)")
	return nil
}

// materialesAMano: los .j3md del módulo que no salieron de un grafo.
func (t *Taller) materialesAMano() []string {
	grafos := map[string]bool{}
	for _, g := range t.grafosDe() {
		grafos[g] = true
		grafos[nombreMini(g)] = true
	}
	var out []string
	for _, m := range t.mod.Mats {
		n := strings.TrimSuffix(filepath.Base(m), ".j3md")
		if !grafos[n] && strings.HasPrefix(m, "MatDefs/") {
			out = append(out, m)
		}
	}
	return out
}

// manoCambiada: el motor recargó archivos del proyecto; si alguno es del material a mano del grafo, se regenera.
func (a *App) manoCambiada(archivos string) {
	t := a.tal
	if t.gr.g == nil {
		return
	}
	_, fm, _ := manoDelGrafo(t.gr.g, t.tiposNodo())
	if fm == nil {
		return
	}
	for _, x := range []string{fm.J3md, fm.Tec.Vert, fm.Tec.Frag, glowFrag(fm)} {
		if x != "" && strings.Contains(archivos, x) {
			a.regenerar(false)
			return
		}
	}
	if strings.Contains(archivos, ".glsllib") { // un #import suyo: también
		a.regenerar(false)
	}
}

func glowFrag(fm *fuenteMano) string {
	if fm.Glow == nil {
		return ""
	}
	return fm.Glow.Frag
}
