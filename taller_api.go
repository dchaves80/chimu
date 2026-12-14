package main

// El taller por comando (etapa 2): `chimu taller …` desde la consola de un
// agente. Es el mismo taller que ve la persona (una sola cosa viva): cada orden
// pasa por el Chimu abierto, mueve lo mismo que el mouse y queda en el registro
// con el nombre de quien la dio. Si la solapa está cerrada, el motor corre igual,
// sin mostrar nada (y sin dibujar más que lo que se le pide).
//
// Cada orden que cambia algo se contesta cuando el motor ya la hizo: Chimu le
// manda una marca detrás, y la respuesta es lo que pasó entre la orden y la
// marca (lo mismo que dice el registro), con los errores a la vista.

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const ayudaTaller = `chimu taller — the shader lab, by command (the same lab the person sees)

  chimu taller [state] [--json]   what is open: project, material, model, light, knobs, errors
  chimu taller open               start the lab in the background (the person's screen does not change)
  chimu taller show               show the lab to the person (switches their screen to it); your console joins it
  chimu taller invite ROLE        put a role's console in the lab (it is told so) · leave [ROLE]: take it out
  chimu taller close              stop the lab's engine

  chimu taller modules            the project's jME modules · module NAME: open another one
                                  No module yet? Any folder with this pom.xml is one (its materials go in
                                  src/main/resources/MatDefs, its shaders in src/main/resources/Shaders):
                                    <project xmlns="http://maven.apache.org/POM/4.0.0"><modelVersion>4.0.0</modelVersion>
                                      <groupId>demo</groupId><artifactId>shaders</artifactId><version>0.1</version>
                                      <dependencies><dependency><groupId>org.jmonkeyengine</groupId>
                                        <artifactId>jme3-core</artifactId><version>3.10.0-stable</version></dependency></dependencies>
                                    </project>
                                  The lab never compiles your project: it only reads the pom (jME version) and the assets.
  chimu taller materials          the module's materials · material M.j3md: put it on
  chimu taller models [FILTER]    the project's models · model cube|sphere|plane|cylinder|torus|PATH.glb
  chimu taller knob K [VALUE] [--try]   set a knob (no VALUE: its default). Colors as #rrggbb (sRGB).
                                  A knob bound to the game's JSON is saved there, unless --try
  chimu taller knob TEX [PATH] [--wrap repeat|clamp|mirror|U/V] [--filter nearest|linear|trilinear] [--aniso 1-16]
                                  how a texture is read (default: jME's, clamp · trilinear). Without PATH it changes
                                  only that; a new PATH keeps it. Same words as a .j3m (WrapRepeat MinTrilinear PATH)
  chimu taller light studio|dark|lamp|torch|sun     bloom on|off     rotate on|off
  chimu taller camera YAW PITCH [DIST]              degrees and meters, around the model
  chimu taller bind [on|off]      bind the material's knobs to the game's JSON (the proposed one)
  chimu taller variant V          with a bound JSON that has variants (gems: ruby, gold…)
  chimu taller photo FILE.png     what the lab shows right now (the same frame the person sees)

Node graphs (a material made of nodes, like Unity's Shader Graph; the game gets a plain .j3md):
  chimu taller nodes              the palette: every node type, its inputs and outputs, what it does
  chimu taller graphs             the graphs of the module · graph new NAME · graph open NAME
  chimu taller graph from MatDefs/X.j3md [NAME]   a hand-written material as ONE node of a new graph (NAME:
                                  XGrafo): its knobs, vertex code, defines and Glow; then wire nodes around it
  chimu taller graph              the open graph: its nodes, values, wires (← from) and knobs
  chimu taller node add TYPE [--knob NAME] [--at X Y]     prints its id (n2, n3…)
  chimu taller wire n2.result n5.a                        (a bare node: its first output / first free input)
  chimu taller unwire n5.a · node rm ID · node set ID INPUT VALUE · node knob ID NAME
  chimu taller node code ID [--file F | --reset]          see or replace a node's own GLSL code
  chimu taller graph code         the generated shader (the live one, outside the game)
  chimu taller graph save         write the graph and its material into the game
  Every change regenerates the shader and recompiles it at once; an error names its node.

  chimu taller variants K V1 V2 [V3…] [--dir DIR]   one photo per value of knob K (the knob goes back),
                                  and an opciones.json ready for «chimu elegir» (run that in the background)
  chimu taller measure FILE.png [X Y W H]           mean color of a zone (fractions 0–1 or pixels)
  chimu taller compare A.png B.png [X Y W H]        ΔE between the zones' mean colors, and how many pixels changed

Each order that changes something answers when the engine has done it, with what happened
(the same lines the lab's log shows). An error (a shader that does not compile, a knob that
does not exist) makes the command fail, with the file and line when there is one.`

var talSubordenes = map[string]string{
	"": "estado", "estado": "estado", "state": "estado", "status": "estado",
	"abrir": "abrir", "open": "abrir", "mostrar": "mostrar", "show": "mostrar", "cerrar": "cerrar", "close": "cerrar",
	"modulos": "modulos", "modules": "modulos", "modulo": "modulo", "module": "modulo",
	"materiales": "materiales", "materials": "materiales", "material": "material",
	"modelos": "modelos", "models": "modelos", "modelo": "modelo", "model": "modelo",
	"perilla": "perilla", "knob": "perilla", "param": "perilla", "perillas": "estado", "knobs": "estado",
	"luz": "luz", "light": "luz", "bloom": "bloom", "girar": "girar", "rotate": "girar",
	"camara": "camara", "camera": "camara", "ligar": "ligar", "bind": "ligar", "variante": "variante", "variant": "variante",
	"grafo": "grafo", "graph": "grafo", "grafos": "grafos", "graphs": "grafos", "nodos": "nodos", "nodes": "nodos",
	"nodo": "nodo", "node": "nodo", "cable": "cable", "wire": "cable", "soltar": "soltar", "unwire": "soltar",
	"foto": "foto", "photo": "foto", "invitar": "invitar", "invite": "invitar", "sacar": "sacar", "leave": "sacar", "uninvite": "sacar",
}

var talLucesCLI = map[string]string{"studio": "estudio", "estudio": "estudio", "dark": "oscuro", "oscuro": "oscuro", "lamp": "lampara",
	"lampara": "lampara", "torch": "antorcha", "antorcha": "antorcha", "sun": "sol", "sol": "sol"}

var talModelosCLI = map[string]string{"cube": "cubo", "cubo": "cubo", "sphere": "esfera", "esfera": "esfera", "plane": "plano", "plano": "plano",
	"cylinder": "cilindro", "cilindro": "cilindro", "torus": "toro", "toro": "toro"}

func siNo(s string) (bool, bool) {
	switch strings.ToLower(s) {
	case "si", "sí", "on", "yes", "true", "1":
		return true, true
	case "no", "off", "false", "0":
		return false, true
	}
	return false, false
}

type pendienteTaller struct {
	fin    chan string
	desde  int // t.nReg cuando llegó la orden: la respuesta son las líneas del registro desde ahí
	envios int // t.envios cuando se pidió la marca: si después se mandó algo más, se pide otra
	foto   string
	cuando time.Time
}

// yo: quién hace lo que se anota (la persona, o el agente que dio la orden).
func (t *Taller) yo() string {
	if t.actor != "" {
		return t.actor
	}
	return "you"
}

func (a *App) actorDe(quien string) string {
	if quien == "" {
		return "terminal"
	}
	n, _ := a.nombreDe(quien)
	return n
}

// ordenTaller: `chimu taller …`, en el hilo principal.
func (a *App) ordenTaller(o orden) string {
	if a.casa || a.conf == nil {
		return "error: open a project first: the lab works on the project's jME game"
	}
	args := o.Args
	comoJSON := false
	for i := 0; i < len(args); i++ {
		if args[i] == "--json" {
			comoJSON = true
			args = append(args[:i:i], args[i+1:]...)
			i--
		}
	}
	sub, arg := "", ""
	if len(args) > 0 {
		sub = strings.ToLower(args[0])
	}
	if len(args) > 1 {
		arg = args[1]
	}
	que, ok := talSubordenes[sub]
	if !ok {
		return "error: unknown «chimu taller " + sub + "» (chimu taller --help)"
	}
	actor := a.actorDe(o.Quien)
	vivo := a.tal != nil && a.tal.estado != "terminado" && a.tal.estado != "error"
	switch que {
	case "estado":
		if !vivo {
			if comoJSON {
				return `{"abierto": false}`
			}
			return "lab: closed. «chimu taller open» starts it in the background; «chimu taller show» opens it on the person's screen."
		}
		if comoJSON {
			return a.estadoTallerJSON()
		}
		return a.estadoTaller()
	case "cerrar":
		if a.tal == nil {
			return "The lab was not open."
		}
		a.cerrarTaller()
		return "Lab closed (engine stopped)."
	case "modulos", "materiales", "modelos", "grafos", "nodos":
		if !vivo {
			a.arrancarTaller(false, actor)
		}
		return a.listaTaller(que, strings.Join(args[1:], " "))
	}
	// lo que cambia algo: con el motor andando (si no, se lo arranca sin mostrarlo)
	if !vivo {
		a.arrancarTaller(que == "mostrar", actor)
	}
	t := a.tal
	if t == nil || t.estado == "error" {
		return "error: the lab's engine could not start" + talMsg(t)
	}
	desde := t.nReg
	if !vivo {
		desde = 0 // la respuesta también cuenta cómo arrancó
	}
	t.actor = actor
	defer func() { t.actor = "" }()
	foto := ""
	switch que {
	case "grafo", "nodo", "cable", "soltar":
		r, esperar := a.ordenGrafo(que, args, o)
		if !esperar {
			return r
		}
	case "abrir":
	case "mostrar":
		if !a.vistaTal {
			a.abrirTaller()
			t.anotar(actor + " showed the lab")
		}
		if a.terms[o.Quien] != nil { // «vamos al taller»: el que lo muestra queda en la solapa, con su consola
			a.invitarAlTaller(o.Quien, false)
		}
	case "invitar":
		id := strings.ToLower(arg)
		for _, x := range a.orden {
			if n, _ := a.nombreDe(x); strings.EqualFold(n, arg) {
				id = x
			}
		}
		if err := a.invitarAlTaller(id, true); err != nil {
			return "error: " + err.Error()
		}
	case "sacar":
		id := strings.ToLower(arg)
		if arg == "" && o.Quien != "" {
			id = o.Quien
		}
		a.sacarDelTaller(id)
	case "modulo":
		var m *ModuloJME
		for i := range t.mods {
			if t.mods[i].Nombre == arg || filepath.Base(t.mods[i].Dir) == arg {
				m = &t.mods[i]
			}
		}
		if m == nil {
			return "error: no module «" + arg + "» (chimu taller modules)"
		}
		mostrar := a.vistaTal
		a.tallerModulo(*m)
		if !mostrar && a.vistaTal { // cambiar de módulo no le cambia la pantalla a la persona
			a.vistaTal = false
		}
		t = a.tal
		desde = 0
		t.actor = actor
	case "material":
		if arg == "" {
			return "error: which material? (chimu taller materials)"
		}
		mt := ""
		for _, x := range t.mats {
			if x == arg || strings.EqualFold(nombreMaterial(x), arg) || strings.EqualFold(strings.TrimSuffix(filepath.Base(x), ".j3md"), arg) {
				mt = x
			}
		}
		if mt == "" && strings.HasSuffix(arg, ".j3md") {
			mt = arg // uno de jME (Common/MatDefs/…) u otro que el motor sepa encontrar
		}
		if mt == "" {
			return "error: no material «" + arg + "» (chimu taller materials)"
		}
		if mt == t.material {
			t.anotar(actor + ": material → " + nombreMaterial(mt) + " (it was already)")
		}
		a.tallerMaterial(mt)
	case "modelo":
		if arg == "" {
			return "error: which model? cube, sphere, plane, cylinder, torus or a path (chimu taller models)"
		}
		m := arg
		if p, ok := talModelosCLI[strings.ToLower(arg)]; ok {
			m = p
		}
		a.tallerModelo(m)
	case "perilla":
		p := t.perilla(arg)
		if p == nil {
			return "error: the material has no knob «" + arg + "» (chimu taller state)"
		}
		var vs []string
		probar := false
		op := map[string]string{} // --wrap, --filter, --aniso: cómo se lee una textura
		for i := 2; i < len(args); i++ {
			x := args[i]
			switch {
			case x == "--try" || x == "--probar":
				probar = true
			case x == "--wrap" || x == "--filter" || x == "--aniso":
				if i+1 >= len(args) {
					return "error: " + x + " needs a value (chimu taller --help)"
				}
				op[x], i = args[i+1], i+1
			default:
				vs = append(vs, x)
			}
		}
		v := strings.Join(vs, " ")
		if len(vs) == 0 {
			v = p.Def
		}
		if p.Tipo == "Texture2D" {
			l := leerLectura(p.V) // la textura nueva se lee como la anterior, salvo lo que se pida
			if len(vs) > 0 {
				if n := leerLectura(v); n.Valor() != n.Ruta { // vino con sus palabras (WrapRepeat …)
					l = n
				} else {
					l.Ruta = n.Ruta
				}
			} else if len(op) == 0 {
				l = leerLectura(p.Def)
			}
			if err := l.conOpciones(op["--wrap"], op["--filter"], op["--aniso"]); err != nil {
				return "error: " + err.Error()
			}
			if l.Ruta == "" && len(op) > 0 {
				return "error: «" + p.K + "» has no texture yet: give its path too"
			}
			v = l.Valor()
		} else if len(op) > 0 {
			return "error: --wrap, --filter and --aniso are for texture knobs"
		}
		if probar { // a prueba: no se guarda en el JSON ligado
			t.noGuardar = true
			defer func() { t.noGuardar = false }()
		}
		if p.Tipo == "Vector4" && p.Texto == "Color" && strings.HasPrefix(v, "#") && len(v) == 7 {
			v += "ff"
		}
		a.tallerParam(p.K, v, true)
	case "luz":
		l, ok := talLucesCLI[strings.ToLower(arg)]
		if !ok {
			return "error: light is studio, dark, lamp, torch or sun"
		}
		if l == t.luz {
			t.anotar(actor + ": light → " + talNombreLuz[l] + " (it was already)")
		}
		a.tallerLuz(l)
	case "bloom":
		si, ok := siNo(arg)
		if !ok {
			return "error: bloom on or off"
		}
		a.tallerBloom(si)
	case "girar":
		si, ok := siNo(arg)
		if !ok {
			return "error: rotate on or off"
		}
		a.tallerGirar(si)
		t.anotar(fmt.Sprintf("%s: rotate %s", actor, map[bool]string{true: "on", false: "off"}[si]))
	case "camara":
		c := map[string]any{"cmd": "camara"}
		for i, k := range []string{"yaw", "pitch", "dist"} {
			if len(args) > i+1 {
				f, err := strconv.ParseFloat(args[i+1], 64)
				if err != nil {
					return "error: camera YAW PITCH [DIST]: degrees and meters"
				}
				c[k] = f
			}
		}
		if len(c) == 1 {
			return "error: camera YAW PITCH [DIST]: degrees and meters"
		}
		a.tallerGirar(false) // una cámara puesta a mano no gira sola
		t.enviar(c)
		t.anotar(fmt.Sprintf("%s: camera → %s", actor, strings.Join(args[1:], " ")))
	case "ligar":
		si := true
		if arg != "" {
			var ok bool
			if si, ok = siNo(arg); !ok {
				return "error: bind on or off"
			}
		}
		if !si {
			if t.lg.liga == nil {
				return "error: the material is not bound to a JSON"
			}
			a.desligar()
		} else {
			if t.lg.liga != nil {
				return "error: already bound to " + t.lg.liga.Archivo
			}
			if len(t.lg.prop) == 0 {
				return "error: no JSON of the game matches this material's knobs"
			}
			a.ligar(t.lg.prop[0])
		}
	case "variante":
		if t.lg.liga == nil || t.lg.liga.Grupo == "" {
			return "error: the material is not bound to a JSON with variants"
		}
		esta := false
		for _, v := range t.lg.variantes {
			esta = esta || v == arg
		}
		if !esta {
			return "error: no variant «" + arg + "»: " + strings.Join(t.lg.variantes, ", ")
		}
		a.elegirVariante(arg, false)
	case "foto":
		if arg == "" || !strings.HasSuffix(strings.ToLower(arg), ".png") {
			return "error: photo FILE.png"
		}
		foto = arg
		if !filepath.IsAbs(foto) {
			foto = filepath.Join(o.Cwd, foto)
		}
	}
	a.esperarMotor(o.fin, desde, foto)
	return esperarMarca
}

func talMsg(t *Taller) string {
	if t != nil && t.msg != "" {
		return ": " + t.msg
	}
	return ""
}

// esperarMotor: pide una marca; la respuesta sale cuando el motor la contesta.
func (a *App) esperarMotor(fin chan string, desde int, foto string) {
	t := a.tal
	if t.pend == nil {
		t.pend = map[int64]*pendienteTaller{}
	}
	t.nMarca++
	t.pend[t.nMarca] = &pendienteTaller{fin: fin, desde: desde, foto: foto, cuando: time.Now()}
	t.enviar(map[string]any{"cmd": "marca", "id": t.nMarca})
	t.pend[t.nMarca].envios = t.envios
}

// marcaTaller: el motor ya hizo todo lo anterior a la marca.
func (a *App) marcaTaller(t *Taller, id int64) {
	p := t.pend[id]
	if p == nil {
		return
	}
	delete(t.pend, id)
	if t.envios != p.envios { // después de la orden se mandó algo más (las perillas de un JSON): otra vuelta
		t.nMarca++
		t.pend[t.nMarca] = p
		t.enviar(map[string]any{"cmd": "marca", "id": t.nMarca})
		p.envios = t.envios
		return
	}
	lineas := t.lineasDesde(p.desde)
	if p.foto != "" {
		if w, h, err := t.guardarFoto(p.foto); err != nil {
			lineas = append(lineas, "ERROR photo: "+err.Error())
		} else {
			lineas = append(lineas, fmt.Sprintf("photo: %s (%d×%d)", p.foto, w, h))
		}
	}
	p.fin <- respuestaTaller(lineas, t)
}

func respuestaTaller(lineas []string, t *Taller) string {
	var errs []string
	for _, l := range lineas {
		if strings.HasPrefix(l, "ERROR") {
			errs = append(errs, l)
		}
	}
	cuerpo := strings.Join(lineas, "\n")
	if cuerpo == "" {
		cuerpo = "(nothing changed)"
	}
	if len(errs) > 0 {
		s := "error: " + strings.TrimPrefix(errs[len(errs)-1], "ERROR ")
		if t.codigo != "" {
			s += "\n  › " + t.codigo
		}
		return s + "\n" + cuerpo
	}
	return cuerpo
}

// lineasDesde: lo que se anotó en el registro desde la orden (sin la hora).
func (t *Taller) lineasDesde(desde int) []string {
	n := t.nReg - desde
	if n > len(t.registro) {
		n = len(t.registro)
	}
	var out []string
	for _, l := range t.registro[len(t.registro)-n:] {
		if i := strings.Index(l, "  "); i >= 0 {
			l = l[i+2:]
		}
		out = append(out, l)
	}
	return out
}

// vencerEsperas: si el motor se fue o no contesta, a quien espera se le dice.
func (a *App) vencerEsperas(t *Taller, motivo string) {
	for id, p := range t.pend {
		if motivo != "" || time.Since(p.cuando) > 90*time.Second {
			m := motivo
			if m == "" {
				m = "the lab's engine did not answer in 90 s"
			}
			p.fin <- "error: " + m + "\n" + strings.Join(t.lineasDesde(p.desde), "\n")
			delete(t.pend, id)
		}
	}
}

// guardarFoto: el último cuadro de la memoria compartida, a PNG (dado vuelta: viene de abajo hacia arriba).
func (t *Taller) guardarFoto(ruta string) (int, int, error) {
	if t.mem == nil {
		return 0, 0, fmt.Errorf("the engine has not drawn anything yet")
	}
	le := func(o int) uint32 {
		return uint32(t.mem[o]) | uint32(t.mem[o+1])<<8 | uint32(t.mem[o+2])<<16 | uint32(t.mem[o+3])<<24
	}
	slot, w, h := int(le(16)), int(le(20)), int(le(24))
	if w <= 0 || h <= 0 || w > talAnchoMax || h > talAltoMax {
		return 0, 0, fmt.Errorf("no frame")
	}
	base := talCabecera + slot*talTamSlot
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	fila := w * 4
	for y := 0; y < h; y++ {
		copy(img.Pix[y*fila:(y+1)*fila], t.mem[base+(h-1-y)*fila:base+(h-y)*fila])
	}
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255 // el alfa del cuadro no es transparencia: es lo que dejó el shader
	}
	os.MkdirAll(filepath.Dir(ruta), 0o755)
	f, err := os.Create(ruta)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	return w, h, png.Encode(f, img)
}

// ---------- estado y listas ----------

func (a *App) estadoTaller() string {
	t := a.tal
	var b strings.Builder
	donde := "in the background (the person does not see it)"
	if a.vistaTal {
		donde = "on the person's screen"
	}
	fmt.Fprintf(&b, "lab: %s · jME %s · %s\n", map[string]string{"listo": "ready", "arrancando": "starting"}[t.estado], t.jme, donde)
	if t.mod.Dir != "" {
		fmt.Fprintf(&b, "project: %s", t.mod.Nombre)
		if t.mod.Build != "" {
			fmt.Fprintf(&b, " (%s)", t.mod.Build)
		}
		fmt.Fprintf(&b, " · %s\n", cuantos(len(t.mod.Mats), "material", "materials"))
	}
	fmt.Fprintf(&b, "material: %s", t.material)
	if t.pedido != "" && t.pedido != t.material {
		fmt.Fprintf(&b, " (asked for %s, which does not compile)", t.pedido)
	}
	b.WriteString("\n")
	if t.msg != "" {
		fmt.Fprintf(&b, "ERROR: %s\n", t.msg)
		if t.codigo != "" {
			fmt.Fprintf(&b, "  › %s\n", t.codigo)
		}
	}
	fmt.Fprintf(&b, "model: %s\n", modeloCLI(t.modelo))
	bl := "off"
	if t.bloomSi {
		bl = fmt.Sprintf("%.3g", t.bloomF)
	}
	fmt.Fprintf(&b, "light: %s · bloom %s", talNombreLuz[t.luz], bl)
	if c := t.cam; c != nil {
		fmt.Fprintf(&b, " · camera yaw %v° pitch %v° dist %v m", c["yaw"], c["pitch"], c["dist"])
	}
	if t.girar {
		b.WriteString(" · rotating")
	}
	b.WriteString("\n")
	if l := t.lg.liga; l != nil {
		fmt.Fprintf(&b, "json: %s", l.Archivo)
		if l.Grupo != "" {
			fmt.Fprintf(&b, " · %s → %s (of %s)", l.Grupo, t.lg.variante, strings.Join(t.lg.variantes, ", "))
		}
		b.WriteString("\n")
	} else if len(t.lg.prop) > 0 {
		fmt.Fprintf(&b, "json: not bound; «chimu taller bind» would bind %d knobs to %s\n", len(t.lg.prop[0].Params), t.lg.prop[0].Archivo)
	}
	if len(t.invitados) > 0 {
		fmt.Fprintf(&b, "agents in the lab: %s\n", invitadosTexto(a))
	}
	b.WriteString("knobs:\n")
	for _, p := range t.per.lista {
		v := p.V
		if v == "" {
			v = "—"
		}
		extra := ""
		if l := t.lg.liga; l != nil && l.Params[p.K] != "" {
			extra = "  ← " + l.Params[p.K]
		}
		if p.Def != "" && p.Def != p.V {
			extra += "  (default " + p.Def + ")"
		}
		if p.Tipo == "Texture2D" && p.V != "" {
			v = textoTextura(p.V)
		}
		fmt.Fprintf(&b, "  %-18s %-10s %s%s\n", p.K, strings.ToLower(p.Texto), v, extra)
	}
	return strings.TrimRight(b.String(), "\n")
}

func (a *App) estadoTallerJSON() string {
	t := a.tal
	ps := []map[string]any{}
	for _, p := range t.per.lista {
		m := map[string]any{"k": p.K, "tipo": p.Texto, "v": p.V, "def": p.Def}
		if l := t.lg.liga; l != nil && l.Params[p.K] != "" {
			m["json"] = l.Params[p.K]
		}
		ps = append(ps, m)
	}
	o := map[string]any{"abierto": true, "estado": t.estado, "jme": t.jme, "visible": a.vistaTal, "modulo": t.mod.Nombre,
		"material": t.material, "pedido": t.pedido, "error": t.msg, "codigo": t.codigo, "modelo": t.modelo,
		"luz": t.luz, "bloom": t.bloomSi, "bloom_fuerza": t.bloomF, "girar": t.girar, "camara": t.cam, "perillas": ps}
	if l := t.lg.liga; l != nil {
		o["json"] = map[string]any{"archivo": l.Archivo, "grupo": l.Grupo, "variante": t.lg.variante, "variantes": t.lg.variantes}
	}
	bs, _ := json.MarshalIndent(o, "", "  ")
	return string(bs)
}

func (a *App) listaTaller(que, filtro string) string {
	t := a.tal
	var b strings.Builder
	switch que {
	case "modulos":
		for _, m := range t.mods {
			marca := "  "
			if m.Dir == t.mod.Dir {
				marca = "● "
			}
			v := m.Version
			if v == "" {
				v = "?"
			}
			fmt.Fprintf(&b, "%s%-24s %-7s jME %-14s %s\n", marca, m.Nombre, m.Build, v, cuantos(len(m.Mats), "material", "materials"))
		}
		if len(t.mods) == 0 {
			b.WriteString("No jME module in this project (no pom.xml or build.gradle with jme3-core).")
		}
	case "materiales":
		for _, m := range t.mats {
			marca := "  "
			if m == t.material {
				marca = "● "
			}
			fmt.Fprintf(&b, "%s%s\n", marca, m)
		}
	case "grafos":
		gs := t.grafosDe()
		if len(gs) == 0 {
			b.WriteString("No graphs in this module yet: chimu taller graph new NAME\n")
		}

		for _, g := range gs {
			marca := "  "
			if t.gr.g != nil && t.gr.g.Nombre == g {
				marca = "● "
			}
			fmt.Fprintf(&b, "%s%s\n", marca, g)
		}
		fmt.Fprintf(&b, "examples from Chimu (graph open NAME brings one in): %s\n", strings.Join(ejemplosDeGrafo(), ", "))
		if ms := t.materialesAMano(); len(ms) > 0 {
			fmt.Fprintf(&b, "hand-written materials (graph from J3MD makes one a node): %s\n", strings.Join(ms, ", "))
		}
	case "nodos":
		b.WriteString(t.textoNodos())
	case "modelos":
		if !t.lm.leidos {
			t.lm.todos, t.lm.leidos = modelosDe(t.mod, t.raiz), true
		}
		b.WriteString("primitives: cube sphere plane cylinder torus\n")
		l := filtrar(t.lm.todos, filtro)
		sort.Strings(l)
		for _, m := range l {
			marca := "  "
			if m == t.modelo {
				marca = "● "
			}
			fmt.Fprintf(&b, "%s%s\n", marca, m)
		}
		if len(l) == 0 {
			b.WriteString("(no project model matches)\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// modeloCLI: el nombre de una primitiva como se la pide por comando (cube…); un modelo, con su ruta.
func modeloCLI(m string) string {
	for k, v := range talModelosCLI {
		if v == m && k != v {
			return k
		}
	}
	return m
}
