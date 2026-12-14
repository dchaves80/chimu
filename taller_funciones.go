package main

// Nodos propios como funciones GLSL (req004, parte A). Un archivo Nodos/*.glsllib de los recursos de un módulo trae
// uno o más nodos, cada uno una función común de GLSL con un encabezado:
//
//	// node: Wet
//	// group: Water
//	// Wets a porous surface: darker, smoother, water in the low parts.
//	void wet(
//	    in  vec3  color,          // the dry color = (1, 1, 1)
//	    in  float wetness,        // how wet [0..1] = 0.8 · knob
//	    in  sampler2D heightMap,  // the height: 0 the lowest · linear
//	    out vec3  wetColor        // the color, wet
//	) { … }
//
// Los in son entradas y los out salidas, en el orden que quieran, con los tipos float, int, bool, vec2, vec3, vec4,
// sampler2D y samplerCube. El comentario de cada parámetro (// al final de la línea o /* … */ al lado) es su
// explicación y puede traer: el rango [a..b] (lo usa la perilla), «= valor» (el que vale si no le llega un cable),
// «· knob» (sin cable, es una perilla del material) y «· linear» (una textura de datos). Una función que devuelve
// algo suma la salida «result». El grafo trae el archivo con #import (una sola vez, aunque use varios de sus nodos) y
// llama a la función: el mismo archivo sirve en un shader a mano, que lo trae con el mismo #import.
//
// También en español: nodo, grupo, perilla, lineal.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	reCabeceraNodo = regexp.MustCompile(`^//\s*(?:node|nodo)\s*:\s*(.+)$`)
	reGrupoNodo    = regexp.MustCompile(`^//\s*(?:group|grupo)\s*:\s*(.+)$`)
	reEtapaNodo    = regexp.MustCompile(`^//\s*(?:stage|etapa)\s*:\s*(.+)$`)
	reFirma        = regexp.MustCompile(`^\s*(void|float|int|bool|vec2|vec3|vec4)\s+([A-Za-z_]\w*)\s*\(`)
	reMarcaPerilla = regexp.MustCompile(`(?i)·\s*(?:knob|perilla)\b`)
	reMarcaLineal  = regexp.MustCompile(`(?i)·\s*(?:linear|lineal)\b`)
	reValorNota    = regexp.MustCompile(`=\s*([^·=]+)`)
)

var tiposFuncion = map[string]bool{"float": true, "int": true, "bool": true, "vec2": true, "vec3": true, "vec4": true, "sampler2D": true, "samplerCube": true}

func esMuestreo(tipo string) bool { return tipo == "sampler2D" || tipo == "samplerCube" }

// leerFunciones: los nodos de un archivo. asset: su ruta como la ve jME («Nodos/Agua.glsllib»); origen: como se la
// muestra (la ruta desde la raíz del proyecto).
func leerFunciones(asset, origen, texto string) ([]*TipoNodo, []error) {
	var out []*TipoNodo
	var errs []error
	ls := strings.Split(strings.ReplaceAll(texto, "\r\n", "\n"), "\n")
	fallo := func(l int, f string, x ...any) {
		errs = append(errs, fmt.Errorf("%s:%d: %s", origen, l, fmt.Sprintf(f, x...)))
	}
	for i := 0; i < len(ls); i++ {
		m := reCabeceraNodo.FindStringSubmatch(strings.TrimSpace(ls[i]))
		if m == nil {
			continue
		}
		tp := &TipoNodo{Nombre: strings.TrimSpace(m[1]), Grupo: "Mine", Archivo: asset, Linea: i + 1}
		var acerca []string
		j := i + 1
		etapa := ""
		for ; j < len(ls); j++ {
			l := strings.TrimSpace(ls[j])
			if l == "" {
				continue
			}
			if !strings.HasPrefix(l, "//") {
				break
			}
			if g := reGrupoNodo.FindStringSubmatch(l); g != nil {
				tp.Grupo = strings.TrimSpace(g[1])
			} else if e := reEtapaNodo.FindStringSubmatch(l); e != nil {
				etapa = strings.TrimSpace(e[1])
			} else {
				acerca = append(acerca, strings.TrimSpace(strings.TrimPrefix(l, "//")))
			}
		}
		if etapa != "" && etapa != "fragment" && etapa != "fragmento" {
			fallo(i+1, "node %s: «stage: %s» is not there yet (only the fragment stage)", tp.Nombre, etapa)
			continue
		}
		if j >= len(ls) || !reFirma.MatchString(ls[j]) {
			fallo(i+1, "after «// node: %s» comes its function: void name(in … , out …) { … }", tp.Nombre)
			continue
		}
		f := reFirma.FindStringSubmatch(ls[j])
		tp.ID, tp.Funcion, tp.Retorno = f[2], f[2], f[1]
		tp.Acerca = strings.Join(acerca, " ")
		tp.Origen = fmt.Sprintf("%s:%d", origen, i+1)
		ps, fin, err := leerParametros(ls, j, strings.Index(ls[j], "(")+1)
		if err != nil {
			fallo(j+1, "node %s: %v", tp.Nombre, err)
			continue
		}
		bien := true
		vistos := map[string]bool{}
		for _, p := range ps {
			if vistos[p.p.Nombre] {
				fallo(p.linea, "node %s: «%s» is there twice", tp.Nombre, p.p.Nombre)
				bien = false
			}
			vistos[p.p.Nombre] = true
			tp.Firma = append(tp.Firma, p.p.Nombre)
			if p.sale {
				tp.Salen = append(tp.Salen, p.p)
			} else {
				tp.Entran = append(tp.Entran, p.p)
			}
		}
		if tp.Retorno != "void" {
			if vistos["result"] {
				fallo(j+1, "node %s: it returns a value, which is its output «result»: no parameter can be called result", tp.Nombre)
				bien = false
			}
			tp.Salen = append(tp.Salen, Puerto{Nombre: "result", Tipo: tp.Retorno, Nota: "what the function returns"})
		}
		if len(tp.Salen) == 0 {
			fallo(j+1, "node %s: it has no output (an out parameter, or a function that returns a value)", tp.Nombre)
			bien = false
		}
		tp.LineaFin = finDeFuncion(ls, fin)
		if bien {
			out = append(out, tp)
		}
		i = tp.LineaFin - 1
	}
	return out, errs
}

type paramFuncion struct {
	p     Puerto
	sale  bool
	linea int
}

// leerParametros: desde la línea j, columna col (después del «(»), hasta el «)». Devuelve también la línea del «)».
func leerParametros(ls []string, j, col int) ([]paramFuncion, int, error) {
	var out []paramFuncion
	resto := ls[j][col:]
	for k := j; k < len(ls); k++ {
		if k > j {
			resto = ls[k]
		}
		codigo, notas, alFinal := partirComentarios(resto)
		cerro := false
		if p := strings.Index(codigo, ")"); p >= 0 {
			codigo, cerro = codigo[:p], true
		}
		hubo := false
		for _, pieza := range strings.Split(codigo, ",") {
			nota := ""
			for idx, n := range notas { // un /* … */ va con lo que tiene a la izquierda
				marca := fmt.Sprintf("\x00%d\x00", idx)
				if strings.Contains(pieza, marca) {
					nota = strings.TrimSpace(nota + " " + n)
					pieza = strings.ReplaceAll(pieza, marca, " ")
				}
			}
			if strings.TrimSpace(pieza) == "" {
				continue
			}
			p, err := leerDeclaracion(pieza)
			if err != nil {
				return nil, 0, err
			}
			p.linea = k + 1
			if nota != "" {
				ponerNota(&p.p, nota)
			}
			out = append(out, p)
			hubo = true
		}
		if alFinal != "" && len(out) > 0 { // // al final: es del último de la línea (o del anterior, si la línea es solo eso)
			if hubo || out[len(out)-1].p.Nota == "" {
				ponerNota(&out[len(out)-1].p, alFinal)
			}
		}
		if cerro {
			return out, k, nil
		}
	}
	return nil, 0, fmt.Errorf("its parameters never close with «)»")
}

// partirComentarios: el código de una línea, con cada /* … */ cambiado por una marca, y el // del final aparte.
func partirComentarios(l string) (codigo string, notas []string, alFinal string) {
	var b strings.Builder
	for {
		i := strings.Index(l, "/*")
		c := strings.Index(l, "//")
		if c >= 0 && (i < 0 || c < i) {
			b.WriteString(l[:c])
			alFinal = strings.TrimSpace(l[c+2:])
			break
		}
		if i < 0 {
			b.WriteString(l)
			break
		}
		f := strings.Index(l[i+2:], "*/")
		if f < 0 {
			b.WriteString(l[:i])
			alFinal = strings.TrimSpace(l[i+2:])
			break
		}
		b.WriteString(l[:i])
		fmt.Fprintf(&b, "\x00%d\x00", len(notas))
		notas = append(notas, strings.TrimSpace(l[i+2:i+2+f]))
		l = l[i+2+f+2:]
	}
	return b.String(), notas, alFinal
}

func leerDeclaracion(s string) (paramFuncion, error) {
	f := strings.Fields(s)
	sale := false
	var resto []string
	for _, x := range f {
		switch x {
		case "in", "const", "lowp", "mediump", "highp":
		case "out":
			sale = true
		case "inout":
			return paramFuncion{}, fmt.Errorf("«%s»: an inout is not a socket (use an in and an out)", strings.TrimSpace(s))
		default:
			resto = append(resto, x)
		}
	}
	if len(resto) != 2 {
		return paramFuncion{}, fmt.Errorf("«%s»: expected «in|out TYPE NAME»", strings.TrimSpace(s))
	}
	tipo, nombre := resto[0], resto[1]
	if !tiposFuncion[tipo] {
		return paramFuncion{}, fmt.Errorf("«%s»: the type of a socket is float, int, bool, vec2, vec3, vec4, sampler2D or samplerCube", strings.TrimSpace(s))
	}
	if !reIdent.MatchString(nombre) {
		return paramFuncion{}, fmt.Errorf("«%s»: «%s» can't be a socket name (an array is not a socket)", strings.TrimSpace(s), nombre)
	}
	if sale && esMuestreo(tipo) {
		return paramFuncion{}, fmt.Errorf("«%s»: a texture can come in, but not go out", strings.TrimSpace(s))
	}
	return paramFuncion{p: Puerto{Nombre: nombre, Tipo: tipo}, sale: sale}, nil
}

// ponerNota: el comentario de un parámetro → su explicación (con el rango), su valor, si es perilla, si es lineal.
func ponerNota(p *Puerto, c string) {
	if reMarcaPerilla.MatchString(c) {
		p.Perilla = true
		c = reMarcaPerilla.ReplaceAllString(c, "")
	}
	if reMarcaLineal.MatchString(c) {
		p.Marcas = "-LINEAR"
		c = reMarcaLineal.ReplaceAllString(c, "")
	}
	if ms := reValorNota.FindAllStringSubmatchIndex(c, -1); ms != nil { // el último «=»: el de antes puede ser de la explicación
		m := ms[len(ms)-1]
		v := strings.TrimSpace(c[m[2]:m[3]])
		v = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(v, "("), ")"))
		p.Def = v
		c = c[:m[0]] + c[m[1]:]
	}
	c = strings.Join(strings.Fields(c), " ")
	p.Nota = strings.TrimSpace(strings.Trim(c, "·- "))
}

// finDeFuncion: la línea (1…) donde cierra el cuerpo que empieza después de la línea k (0…).
func finDeFuncion(ls []string, k int) int {
	prof, abrio := 0, false
	for i := k; i < len(ls); i++ {
		codigo, _, _ := partirComentarios(ls[i])
		if i == k {
			if p := strings.Index(codigo, ")"); p >= 0 {
				codigo = codigo[p+1:]
			}
		}
		for _, r := range codigo {
			switch r {
			case '{':
				prof++
				abrio = true
			case '}':
				prof--
			}
		}
		if abrio && prof <= 0 {
			return i + 1
		}
	}
	return len(ls)
}

// funcionesDelModulo: los nodos de Nodos/*.glsllib en cada carpeta de recursos.
func funcionesDelModulo(raiz string, recursos []string) ([]*TipoNodo, []error) {
	var out []*TipoNodo
	var errs []error
	for _, r := range recursos {
		ps, _ := filepath.Glob(filepath.Join(r, "Nodos", "*.glsllib"))
		sort.Strings(ps)
		for _, p := range ps {
			b, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			rel := p
			if raiz != "" {
				if x, err := filepath.Rel(raiz, p); err == nil {
					rel = x
				}
			}
			ns, es := leerFunciones("Nodos/"+filepath.Base(p), rel, string(b))
			out = append(out, ns...)
			errs = append(errs, es...)
		}
	}
	return out, errs
}

// firmaNodos: cambia cuando cambia (o aparece, o se va) un archivo de nodos del proyecto.
func firmaNodos(raiz string, recursos []string) string {
	var ps []string
	for _, r := range recursos {
		x, _ := filepath.Glob(filepath.Join(r, "Nodos", "*.glsllib"))
		ps = append(ps, x...)
	}
	if raiz != "" {
		x, _ := filepath.Glob(filepath.Join(raiz, "taller", "nodos", "*.nodo"))
		ps = append(ps, x...)
	}
	sort.Strings(ps)
	var b strings.Builder
	for _, p := range ps {
		if st, err := os.Stat(p); err == nil {
			fmt.Fprintf(&b, "%s %d %d\n", p, st.ModTime().UnixNano(), st.Size())
		}
	}
	return b.String()
}

// vigilarNodos: una vez por segundo, si un archivo de nodos cambió, se leen de nuevo y el grafo abierto se rearma
// (sus enchufes pueden haber cambiado). El motor ya recompila solo lo que importa el archivo; esto rearma las llamadas.
func (a *App) vigilarNodos() {
	t := a.tal
	if time.Since(t.gr.nodosVisto) < time.Second {
		return
	}
	t.gr.nodosVisto = time.Now()
	f := firmaNodos(t.raiz, t.mod.Recursos)
	if f == t.gr.firmaNodos {
		return
	}
	antes := t.gr.firmaNodos
	t.gr.firmaNodos = f
	if antes == "" {
		return // la primera vez: solo se toma nota
	}
	t.gr.tipos = nil
	if t.gr.g != nil {
		t.anotar("node files changed: read again")
		a.regenerar(false)
	}
}

// mayuscula: «wetness» → «Wetness» (el nombre de una perilla).
func mayuscula(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// nombrePerillaEntrada: la perilla de una entrada sin cable de un nodo función. Se llama como la entrada
// (Wetness); con «knob» en el nodo, ese nombre adelante (WallWetness); si otro nodo ya la usa, con el número del nodo.
func nombrePerillaEntrada(n *NodoGrafo, p Puerto, usadas map[string]string) string {
	base := mayuscula(p.Nombre)
	if n.Perilla != "" {
		base = n.Perilla + base
	}
	if otro, ok := usadas[base]; ok && otro != n.ID {
		return base + strings.TrimLeft(n.ID, "n")
	}
	return base
}

// ---------- node new | check | show ----------

const plantillaNodo = `// node: %s
// group: %s
// What it does, in one line: the box and the palette show it.
void %s(
    in  vec3  color,      // the color that comes in = (1, 1, 1)
    in  float amount,     // how much [0..1] = 0.5 · knob
    out vec3  result      // the color that goes out
) {
    result = color * amount;
}
`

// nodoNuevo: un archivo de nodos con la plantilla (o la plantilla al final del archivo del grupo, si ya existe).
func (a *App) nodoNuevo(nombre, grupo string) (string, error) {
	t := a.tal
	if !reIdent.MatchString(nombre) {
		return "", fmt.Errorf("«%s» can't be a node name (letters, digits and _, starting with a letter)", nombre)
	}
	fn := strings.ToLower(nombre[:1]) + nombre[1:]
	if palabraGLSL[fn] {
		return "", fmt.Errorf("«%s» is a word of GLSL: choose another name", fn)
	}
	for id, tp := range t.tiposNodo() {
		if id == fn || strings.EqualFold(tp.Nombre, nombre) {
			return "", fmt.Errorf("there is already a node «%s» (%s)", tp.Nombre, tp.Origen)
		}
	}
	if len(t.mod.Recursos) == 0 {
		return "", fmt.Errorf("the module %s has no resources folder", t.mod.Nombre)
	}
	if grupo == "" {
		grupo = "Mine"
	}
	archivo := grupo
	if !reIdent.MatchString(archivo) {
		archivo = nombre
	}
	ruta := filepath.Join(t.mod.Recursos[0], "Nodos", archivo+".glsllib")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return "", err
	}
	txt := fmt.Sprintf(plantillaNodo, nombre, grupo, fn)
	linea := 1
	if viejo, err := os.ReadFile(ruta); err == nil {
		s := strings.TrimRight(string(viejo), "\n") + "\n\n"
		linea = strings.Count(s, "\n") + 1
		txt = s + txt
	}
	if err := os.WriteFile(ruta, []byte(txt), 0o644); err != nil {
		return "", err
	}
	t.gr.tipos = nil
	rel, _ := filepath.Rel(t.raiz, ruta)
	t.anotar(t.yo() + ": new node " + nombre + " in " + rel)
	return fmt.Sprintf("%s:%d", rel, linea), nil
}

// tipoPorNombre: un tipo de nodo por su id o su nombre.
func (t *Taller) tipoPorNombre(s string) *TipoNodo {
	tipos := t.tiposNodo()
	if tp := tipos[s]; tp != nil {
		return tp
	}
	for _, tp := range tipos {
		if strings.EqualFold(tp.Nombre, s) || strings.EqualFold(tp.ID, s) {
			return tp
		}
	}
	return nil
}

// primeraSalida: la salida que se ve (la elegida, o la primera que no es una textura).
func primeraSalida(tp *TipoNodo, cual string) (string, error) {
	if cual != "" {
		if puerto(tp.Salen, cual) == nil {
			return "", fmt.Errorf("%s has no output «%s»: %s", tp.Nombre, cual, nombresPuertos(tp.Salen))
		}
		return cual, nil
	}
	for _, p := range tp.Salen {
		if !esMuestreo(p.Tipo) {
			return p.Nombre, nil
		}
	}
	return "", fmt.Errorf("%s has no output to look at", tp.Nombre)
}

// nodoChequeo: compila el nodo solo, con sus valores por defecto, sin tocar lo que se ve. El motor contesta «chequeo».
func (a *App) nodoChequeo(nombre string) error {
	t := a.tal
	tp := t.tipoPorNombre(nombre)
	if tp == nil {
		return fmt.Errorf("there is no node «%s» (chimu taller nodes)", nombre)
	}
	if tp.esSalida {
		return fmt.Errorf("the Output node is not checked alone")
	}
	sal, err := primeraSalida(tp, "")
	if err != nil {
		return err
	}
	g := &Grafo{Nombre: "ChimuCheck_" + strings.ReplaceAll(tp.ID, prefijoMano, "Mano"),
		Nodos:  []NodoGrafo{{ID: "n1", Tipo: "output"}, {ID: "n2", Tipo: tp.ID}},
		Cables: []Cable{{De: "n2." + sal, A: "n1.color"}}}
	if !reIdent.MatchString(g.Nombre) {
		g.Nombre = "ChimuCheck_Node"
	}
	gen, err := generar(g, t.tiposNodo())
	if err != nil {
		return err
	}
	if err := escribirGenerado(t.trabajo, g.Nombre, gen); err != nil {
		return err
	}
	j, _, _, _ := rutasMaterial(g.Nombre)
	t.chequeando = tp.Nombre
	t.enviar(map[string]any{"cmd": "compilar", "def": j})
	return nil
}

// nodoAVer: un grafo nuevo (sin guardar) con el nodo solo sobre el modelo: una perilla por cada número y cada color
// que entra, y la salida elegida (o la primera) a la vista.
func (a *App) nodoAVer(nombre, salida string, forzar bool) (string, error) {
	t := a.tal
	tp := t.tipoPorNombre(nombre)
	if tp == nil {
		return "", fmt.Errorf("there is no node «%s» (chimu taller nodes)", nombre)
	}
	if tp.esSalida || tp.Mano != nil {
		return "", fmt.Errorf("«%s» is not shown alone: open its graph", tp.Nombre)
	}
	sal, err := primeraSalida(tp, salida)
	if err != nil {
		return "", err
	}
	if t.gr.g != nil && t.gr.sucio && !forzar {
		return "", fmt.Errorf("the open graph %s has changes not saved: «chimu taller graph save» first, or add --force to drop them", t.gr.g.Nombre)
	}
	nom := "Show" + mayuscula(strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' {
			return r
		}
		return -1
	}, tp.ID))
	g := &Grafo{Nombre: nom, Nodos: []NodoGrafo{{ID: "n1", Tipo: "output", X: 760, Y: 220}, {ID: "n2", Tipo: tp.ID, X: 420, Y: 160}}}
	g.Cables = append(g.Cables, Cable{De: "n2." + sal, A: "n1.color"})
	y := float32(20)
	for _, p := range tp.Entran {
		if p.Perilla || esMuestreo(p.Tipo) {
			continue // ya son perillas
		}
		var n NodoGrafo
		switch p.Tipo {
		case "float":
			n = NodoGrafo{Tipo: "number", Perilla: mayuscula(p.Nombre), Valores: map[string]string{"value": valorONumero(p.Def, "0")}}
		case "vec3", "vec4":
			if hex, ok := numerosAHex(p.Def); ok {
				n = NodoGrafo{Tipo: "color", Perilla: mayuscula(p.Nombre), Valores: map[string]string{"value": hex}}
			} else {
				continue // UV, NORMAL…: tal cual
			}
		default:
			continue
		}
		n.ID, n.X, n.Y = g.nuevoID(), 60, y
		y += 170
		g.Nodos = append(g.Nodos, n)
		out := "result"
		if n.Tipo == "color" {
			out = "rgb"
		}
		g.Cables = append(g.Cables, Cable{De: n.ID + "." + out, A: "n2." + p.Nombre})
	}
	for _, m := range t.mats {
		if strings.TrimSuffix(filepath.Base(m), ".j3md") == nom {
			return "", fmt.Errorf("there is already a material %s in the project", nom)
		}
	}
	t.gr.pendiente = g
	if err := a.abrirGrafo(nom, true); err != nil {
		return "", err
	}
	return nom, nil
}

func valorONumero(v, def string) string {
	if _, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
		return strings.TrimSpace(v)
	}
	return def
}

// numerosAHex: «1, 0.5, 0» (lineal, como lo escribe el código) → «#ffbc00» (sRGB, como lo muestra una perilla de color).
func numerosAHex(v string) (string, bool) {
	f := strings.Fields(strings.ReplaceAll(v, ",", " "))
	if len(f) == 1 {
		f = []string{f[0], f[0], f[0]}
	}
	if len(f) < 3 {
		return "", false
	}
	var s strings.Builder
	s.WriteString("#")
	for _, x := range f[:3] {
		n, err := strconv.ParseFloat(x, 64)
		if err != nil {
			return "", false
		}
		if n < 0 {
			n = 0
		}
		if n > 1 {
			n = 1
		}
		fmt.Fprintf(&s, "%02x", int(aSRGB(n)*255+0.5))
	}
	return s.String(), true
}
