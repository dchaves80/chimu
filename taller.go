package main

// El taller (⬡ SHADER LAB): el editor de shaders y materiales, una solapa de
// Chimu como la de reuniones. Etapa 0 (taller/README.md): el motor en Java
// (taller/motor) dibuja con jME fuera de pantalla y deja cada cuadro en
// memoria compartida; acá se copia a una textura y se muestra.
//
// Memoria compartida (la escribe el motor; ver Motor.java):
//   0 "CHTL" · 4 versión · 8 seq u64 (último en escribirse) · 16 slot · 20 ancho · 24 alto
//   64 slot 0 · 64+tamSlot slot 1 (RGBA8 sRGB, de abajo hacia arriba)

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	rl "github.com/gen2brain/raylib-go/raylib"
)

const (
	talAnchoMax = 3840
	talAltoMax  = 2160
	talTamSlot  = talAnchoMax * talAltoMax * 4
	talCabecera = 64
)

var talModelos = []string{"cubo", "esfera", "plano", "cilindro", "toro"}

var talLuces = []string{"estudio", "oscuro", "lampara", "antorcha", "sol"}

var talNombreLuz = map[string]string{"estudio": "STUDIO", "oscuro": "DARK", "lampara": "CAM LAMP", "antorcha": "TORCH", "sol": "SUN + SKY"}

var talNombreModelo = map[string]string{"cubo": "CUBE", "esfera": "SPHERE", "plano": "PLANE", "cilindro": "CYLINDER", "toro": "TORUS"}

// talMuestras: las perillas con las que se abre un material conocido (etapa 0:
// todavía no hay panel de perillas; en la etapa 1 salen del .j3md y del JSON del juego).
var talMuestras = map[string]map[string]string{
	"MatDefs/Gema.j3md": {"Color": "#e03828", "Brillo": "1.5", "Late": "0.35", "Ritmo": "2.4"},
}

const talLighting = "Common/MatDefs/Light/Lighting.j3md"

var talLanzados int // cada motor, su propia memoria compartida

type Taller struct {
	cmd      *exec.Cmd
	in       io.WriteCloser
	shm      string
	mem      []byte
	eventos  chan map[string]any
	estado   string // arrancando · listo · error · terminado
	msg      string
	mods     []ModuloJME  // los módulos jME del proyecto
	mod      ModuloJME    // el que está abierto
	raiz     string       // la carpeta del proyecto (el motor también carga desde ahí)
	jme      string       // la versión de jME con la que corre el motor
	mats     []string     // .j3md del módulo, más Lighting de jME
	modPop   bool         // la lista de módulos, abierta
	lm       listaModelos // la lista de modelos del proyecto
	lg       estadoLiga   // las perillas ligadas a un JSON del juego
	modX     float32
	modY     float32
	material string
	pedido   string // el material que se pidió último (si no compila, el motor muestra otro)
	codigo   string // la línea de código del último error de shader
	modelo   string
	girar    bool
	luz      string
	bloomSi  bool
	bloomF   float64
	bloomJ   BloomJME // cómo lo usa el juego
	sinLuces bool     // el material no usa las luces de jME
	pausado  bool
	// la imagen
	tex        rl.Texture2D
	texW, texH int
	mi         estadoMinis // las vistas chicas de los nodos (taller_minis.go)
	seq        uint64
	// medidas
	fpsMotor  int
	leerMs    float64
	vistas    int // cuadros nuevos mostrados en el último segundo
	fpsVista  int
	relojSeg  float32
	renderer  string
	desde     time.Time
	primerCua time.Duration
	// tamaño pedido al motor
	pedW, pedH int
	quiereW    int
	quiereH    int
	quiereDes  float32
	arrastre   *rl.Vector2
	registro   []string // quién hizo qué (etapa 0: la persona y el motor)
	errores    []string // lo último de la salida de error del motor
	per        edicionPerillas
	// los agentes invitados (taller_agentes.go)
	invitados []string
	consola   string // la que tiene el teclado ("" = el taller)
	areaCons  map[string]rl.Rectangle
	invPop    bool
	rectInv   rl.Rectangle
	// por comando (etapa 2, taller_api.go)
	actor     string // quién da la orden que se está haciendo ("" = la persona, con el mouse)
	nReg      int    // cuántas líneas se anotaron en total
	envios    int    // cuántas órdenes se le mandaron al motor
	nMarca    int64
	noGuardar bool // una perilla a prueba: no va al JSON ligado
	// el grafo de nodos abierto (taller_grafo.go) y la carpeta del shader temporal
	gr          estadoGrafo
	vs          string // chimu taller vs REV: el commit que se está mostrando («abc1234 «msg» (hace 2 días)»)
	vsDir       string // sus archivos, fuera del juego
	trabajo     string
	lz          estadoLienzo // el lienzo de nodos (taller_lienzo.go)
	pend        map[int64]*pendienteTaller
	volver      *volverGrafo   // un grafo recién abierto que todavía no compiló: si falla, la pantalla vuelve a esto
	chequeando  string         // el nodo que se está compilando solo (chimu taller node check)
	datosModelo []string       // lo que traen las mallas del modelo que se ve: Position, Normal, TexCoord, Tangent, Color…
	cam         map[string]any // la cámara, como la contó el motor
	radio       float64        // el radio del modelo que se ve (metros)
	// req003 (taller_sesion.go)
	sesionPend    *sesionTaller // la sesión anterior: lo que va por orden cuando el motor está listo
	sesionLista   bool          // ya se volvió a ella: desde ahora se guarda
	sesionCuando  time.Time
	sesionTexto   string
	camaras       map[string]map[string]any // las vistas con nombre
	luzAj         map[string]any            // la luz ajustada a mano (yaw, pitch, color…)
	lucesTxt      []string                  // qué es cada luz, como la contó el motor
	luzSigue      string
	arrBoton      rl.MouseButton    // con qué se arrastra la vista: izquierdo gira, medio corre, Ctrl+izquierdo mueve la luz (-1), Shift+izquierdo gira el entorno (-2)
	llegan        int               // cuántas luces le llegan al material
	ambiente      bool              // la luz ambiente, si está prendida ahora
	ambModo       string            // auto (apagada si el entorno le llega al material) · on · off; no cambia con la luz
	ambF          float64           // la intensidad de la ambiente de la luz puesta
	env           entornoTal        // el entorno (req005), como lo contó el motor
	envActor      string            // quien pidió el último cambio de entorno (se anota cuando el motor lo hace)
	envArr        float64           // Shift+arrastrar: el giro del entorno mientras se arrastra
	envArrT       time.Time         // cuándo se mandó el último giro (la sonda se rehace: no más de ~6 por segundo)
	modoLuz       string            // el LightMode de la técnica del material
	defines       []string          // los defines prendidos
	glsl          string            // la versión de GLSL que eligió jME
	vista         string            // una vista de control encima del material ("" = el material)
	verNodo       string            // chimu taller view node: «n3.normal» (se vuelve a pedir cuando el grafo cambia)
	guardado      map[string]string // las perillas como están en el .j3m abierto o guardado
	guardadoPend  bool              // se abrió un .j3m: sus perillas, cuando lleguen, son lo guardado
	sesionCambios map[string]string // las perillas del .j3m que la sesión anterior dejó sin guardar
	guardaActor   string            // quién pidió guardar el .j3m (la respuesta del motor llega después)
	j3m           string            // el .j3m de lo que se ve: el abierto o el último guardado
	extra         []string          // lo que el motor contestó para la orden en curso (info, código)
}

// motorTaller: taller/motor/motor.sh, al lado del binario de Chimu (o de la carpeta actual).
func motorTaller() string {
	cands := []string{}
	if ex, err := os.Executable(); err == nil {
		if r, err := filepath.EvalSymlinks(ex); err == nil {
			ex = r
		}
		cands = append(cands, filepath.Join(filepath.Dir(ex), "taller", "motor", "motor.sh"))
	}
	if wd, err := os.Getwd(); err == nil {
		cands = append(cands, filepath.Join(wd, "taller", "motor", "motor.sh"))
	}
	for _, c := range cands {
		if fileExists(c) {
			return c
		}
	}
	return ""
}

func materialesDe(m ModuloJME) []string {
	return append(append([]string{}, m.Mats...), talLighting)
}

func nombreMaterial(m string) string {
	if m == talLighting {
		return "LIGHTING (jME)"
	}
	if strings.HasSuffix(m, ".j3m") {
		return mayus(strings.TrimSuffix(filepath.Base(m), ".j3m")) + " (.j3m)"
	}
	return mayus(strings.TrimSuffix(filepath.Base(m), ".j3md"))
}

// abrirTaller: muestra la solapa; si el motor no corre, lo lanza.
func (a *App) abrirTaller() { a.arrancarTaller(true, "") }

// arrancarTaller: lanza el motor si no corre. Con mostrar, la persona pasa a la
// solapa; sin mostrar (un agente que trabaja por comando), su pantalla no cambia.
func (a *App) arrancarTaller(mostrar bool, actor string) {
	if a.casa {
		return
	}
	if mostrar {
		a.vistaTal, a.vistaBan = true, false
	}
	if a.tal != nil && a.tal.estado != "terminado" && a.tal.estado != "error" {
		if mostrar {
			a.tal.enviar(map[string]any{"cmd": "pausa", "si": false})
		}
		return
	}
	if a.tal != nil {
		vista := a.vistaTal
		a.cerrarTaller()
		a.vistaTal = vista
	}
	t := &Taller{estado: "arrancando", modelo: "cubo", girar: true, luz: "estudio", eventos: make(chan map[string]any, 256), desde: time.Now(), actor: actor}
	defer func() { t.actor = "" }()
	a.tal = t
	t.raiz = a.proy
	if p := os.Getenv("CHIMU_TALLER_PROYECTO"); p != "" { // para probar con otro proyecto sin abrir su equipo
		t.raiz = p
	}
	t.mods = modulosJME(t.raiz)
	ses := leerSesion(t.raiz) // req003: vuelve a donde estaba
	for _, m := range t.mods {
		if m.Dir == a.talModulo || (a.talModulo == "" && ses != nil && filepath.ToSlash(rel(t.raiz, m.Dir)) == ses.Modulo) { // el que eligió la última vez
			t.mod = m
		}
	}
	if t.mod.Dir == "" && len(t.mods) > 0 {
		t.mod = t.mods[0]
	}
	t.mats = materialesDe(t.mod)
	t.material = talLighting
	defer func() { t.pedido = t.material }()
	if len(t.mod.Mats) > 0 {
		t.material = t.mod.Mats[0]
		for _, mt := range t.mod.Mats {
			if mt == "MatDefs/Gema.j3md" {
				t.material = mt
			}
		}
	}
	sesParams, conSesion := t.volverASesion(ses)
	if conSesion {
		t.sesionPend = ses
		if strings.HasSuffix(t.material, ".j3m") {
			t.sesionCambios = sesParams
		}
	}
	t.jme = t.mod.Version
	if t.jme == "" {
		t.jme = talJMEPorDefecto
	}
	sh := motorTaller()
	if sh == "" {
		t.estado, t.msg = "error", "engine not found: taller/motor/motor.sh should be next to the chimu binary"
		return
	}
	talLanzados++
	t.shm = fmt.Sprintf("/dev/shm/chimu-taller-%d-%d", os.Getpid(), talLanzados)
	t.pedW, t.pedH = 960, 600
	args := []string{"--shm", t.shm, "--ancho", fmt.Sprint(t.pedW), "--alto", fmt.Sprint(t.pedH), "--modelo", t.modelo, "--luz", t.luz}
	// el bloom, como el juego: con su intensidad y su modo; si el juego no lo usa, apagado
	t.bloomJ = bloomDe(t.mod)
	switch {
	case t.bloomJ.Usa && t.bloomJ.Fuerza != "":
		args = append(args, "--bloom", t.bloomJ.Fuerza+":"+t.bloomJ.Modo)
	case t.bloomJ.Usa:
		args = append(args, "--bloom", "2:"+t.bloomJ.Modo)
	case t.mod.Build != "":
		args = append(args, "--bloom", "no")
	}
	t.trabajo = carpetaTrabajo(t.raiz)
	os.MkdirAll(t.trabajo, 0o755)
	args = append(args, "--trabajo", t.trabajo)
	for _, r := range t.mod.Recursos {
		args = append(args, "--recursos", r)
	}
	if t.mod.Build != "" {
		args = append(args, "--raiz", t.raiz)
	}
	if t.material != talLighting {
		args = append(args, "--material", t.material)
		ps := talMuestras[t.material]
		if conSesion {
			ps = sesParams
		}
		for k, v := range ps {
			args = append(args, "--param", k+"="+v)
		}
	}
	cmd := exec.Command(sh, args...)
	cmd.Dir = a.proy
	cmd.Env = append(os.Environ(), "CHIMU_JME="+t.jme)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	in, err1 := cmd.StdinPipe()
	out, err2 := cmd.StdoutPipe()
	errp, err3 := cmd.StderrPipe()
	if err := firstErr(err1, err2, err3); err != nil {
		t.estado, t.msg = "error", err.Error()
		return
	}
	if err := cmd.Start(); err != nil {
		t.estado, t.msg = "error", "could not start the engine: "+err.Error()
		return
	}
	t.cmd, t.in = cmd, in
	t.anotar(t.yo() + " opened the lab · " + nombreMaterial(t.material) + " on " + nombreModelo(t.modelo))
	switch {
	case t.mod.Dir == "":
		t.anotar("no jME module found in this project: jME's own Lighting material")
	case t.mod.Build == "":
		t.anotar("resources: " + t.mod.Dir)
	default:
		v := t.mod.Version
		if v == "" {
			v = "not found in the build, using " + talJMEPorDefecto
		}
		t.anotar(fmt.Sprintf("project: %s (%s) · jME %s · %s", t.mod.Nombre, t.mod.Build, v, cuantos(len(t.mod.Mats), "material", "materials")))
		switch {
		case t.bloomJ.Usa && t.bloomJ.Fuerza != "":
			t.anotar(fmt.Sprintf("bloom as in the game: %s, %s (%s)", t.bloomJ.Fuerza, t.bloomJ.Modo, t.bloomJ.Donde))
		case t.bloomJ.Usa:
			t.anotar("the game uses bloom (" + t.bloomJ.Donde + ") but its strength could not be read: 2")
		default:
			t.anotar("the game has no bloom: off")
		}
	}
	go func() {
		sc := bufio.NewScanner(out)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			var ev map[string]any
			if json.Unmarshal(sc.Bytes(), &ev) != nil {
				continue
			}
			if ev["ev"] == "stats" {
				select {
				case t.eventos <- ev:
				default: // si la solapa no da abasto se pierde una estadística, no se traba el motor
				}
				continue
			}
			t.eventos <- ev // lo demás (un error, una marca) no se pierde nunca, aunque el registro del motor venga a montones
		}
		cmd.Wait()
		t.eventos <- map[string]any{"ev": "salio"}
	}()
	go func() {
		sc := bufio.NewScanner(errp)
		for sc.Scan() {
			l := sc.Text()
			select {
			case t.eventos <- map[string]any{"ev": "stderr", "l": l}:
			default:
			}
		}
	}()
}

func firstErr(es ...error) error {
	for _, e := range es {
		if e != nil {
			return e
		}
	}
	return nil
}

func (t *Taller) enviar(o map[string]any) {
	if t == nil || t.in == nil {
		return
	}
	if o["cmd"] != "marca" {
		t.envios++
	}
	b, _ := json.Marshal(o)
	t.in.Write(append(b, '\n'))
}

func (t *Taller) anotar(s string) {
	t.registro = append(t.registro, time.Now().Format("15:04:05")+"  "+s)
	t.nReg++
	if len(t.registro) > 200 {
		t.registro = t.registro[len(t.registro)-200:]
	}
}

// cerrarTaller: apaga el motor y suelta la memoria y la textura.
func (a *App) cerrarTaller() {
	t := a.tal
	if t == nil {
		return
	}
	a.guardarSesionYa() // lo último que se cambió, aunque haya sido recién
	a.tal, a.vistaTal = nil, false
	a.vencerEsperas(t, "the lab was closed")
	if t.vsDir != "" {
		os.RemoveAll(t.vsDir)
	}
	t.enviar(map[string]any{"cmd": "salir"})
	if t.in != nil {
		t.in.Close()
	}
	if t.mem != nil {
		syscall.Munmap(t.mem)
		t.mem = nil
	}
	if t.texW > 0 {
		rl.UnloadTexture(t.tex)
	}
	t.soltarMinis()
	if t.cmd != nil && t.cmd.Process != nil {
		pid := t.cmd.Process.Pid
		go func() {
			time.Sleep(1500 * time.Millisecond)
			syscall.Kill(-pid, syscall.SIGKILL) // si no se fue solo
		}()
	}
	if t.shm != "" {
		go func() { time.Sleep(2 * time.Second); os.Remove(t.shm) }()
	}
}

func (a *App) alternarTaller() {
	if a.vistaTal {
		a.vistaTal = false
		a.tal.enviar(map[string]any{"cmd": "pausa", "si": true}) // sin solapa, el motor no dibuja
		return
	}
	a.abrirTaller()
}

// pasoTaller: cada cuadro, haya solapa o no: los eventos del motor y el cuadro nuevo.
func (a *App) pasoTaller(dt float32) {
	t := a.tal
	if t == nil {
		return
	}
	defer a.guardarSesion()
	a.vigilarNodos()
	for {
		var ev map[string]any
		select {
		case ev = <-t.eventos:
		default:
			ev = nil
		}
		if ev == nil {
			break
		}
		a.eventoTaller(t, ev)
	}
	t.relojSeg += dt
	if t.relojSeg >= 1 {
		t.fpsVista, t.vistas, t.relojSeg = t.vistas, 0, t.relojSeg-1
	}
	a.pasoLiga(dt)
	if len(t.pend) > 0 && t.relojSeg < dt { // una vez por segundo
		a.vencerEsperas(t, "")
	}
	if t.mem != nil && a.vistaTal {
		t.leerCuadro()
		if t.lz.modo == "graph" {
			t.leerMinis()
		}
	}
}

func (a *App) eventoTaller(t *Taller, ev map[string]any) {
	s := func(k string) string { v, _ := ev[k].(string); return v }
	f := func(k string) float64 { v, _ := ev[k].(float64); return v }
	switch s("ev") {
	case "minis":
		t.eventoMinis(ev)
	case "listo":
		m, err := mapear(s("shm"))
		if err != nil {
			t.estado, t.msg = "error", "shared memory: "+err.Error()
			return
		}
		t.mem, t.estado, t.renderer = m, "listo", s("renderer")
		if v := s("jme"); v != "" {
			t.jme = v
		}
		t.anotar(fmt.Sprintf("engine ready (%s, jME %s) in %.1f s", strings.ToUpper(t.renderer), t.jme, time.Since(t.desde).Seconds()))
		a.sesionAlEstarListo()
		if !a.vistaTal {
			t.enviar(map[string]any{"cmd": "pausa", "si": true})
		}
	case "stats":
		t.fpsMotor, t.leerMs = int(f("fps")), f("leer_ms")
	case "modelo":
		t.modelo = s("nombre")
		t.radio, _ = ev["radio"].(float64)
		if ds, ok := ev["datos"].([]any); ok {
			t.datosModelo = t.datosModelo[:0]
			for _, d := range ds {
				if x, ok := d.(string); ok {
					t.datosModelo = append(t.datosModelo, x)
				}
			}
			t.avisarDatos()
		}
		if l := t.lg.liga; l != nil && l.Grupo != "" { // gema_oro.glb → la variante oro
			for _, v := range t.lg.variantes {
				if v != t.lg.variante && strings.Contains(normal(filepath.Base(t.modelo)), normal(v)) {
					a.elegirVariante(v, true)
					break
				}
			}
		}
	case "luz":
		t.luz = s("nombre")
	case "marca":
		a.marcaTaller(t, int64(f("id")))
	case "camara":
		t.cam = map[string]any{"yaw": ev["yaw"], "pitch": ev["pitch"], "dist": ev["dist"], "at": ev["at"], "orto": ev["orto"]}
		if g, ok := ev["girar"].(bool); ok {
			t.girar = g
		}
	case "luces":
		t.lucesDesde(ev)
	case "entorno":
		t.entornoDesde(ev)
	case "defines":
		t.defines = nil
		for _, x := range listaDe(ev["lista"]) {
			t.defines = append(t.defines, fmt.Sprint(x))
		}
		t.glsl = s("glsl")
	case "vista":
		t.vista = s("modo")
		if !strings.HasPrefix(t.vista, "node ") {
			t.verNodo = ""
		}
		if t.vista == "off" {
			t.vista = ""
		}
		if strings.HasPrefix(t.vista, "tex ") {
			t.anotar("the view shows " + strings.TrimPrefix(t.vista, "tex ") + " flat, UV −0.5 to 1.5 (its edge reading shows around it), " +
				"as the numbers the shader gets: an sRGB knob gets them linearized, so a color texture looks darker than its file")
		} else if strings.HasPrefix(t.vista, "node ") {
			t.anotar("the view shows what comes out of " + strings.TrimPrefix(t.vista, "node ") + " on the model, like its small view, " +
				"no light: a number as grey, a vec2 as red-green, a vec3 as rgb (below 0 is black); it follows the graph and the knobs")
		} else if t.vista != "" {
			t.anotar("the view shows the mesh's " + t.vista + " as color (values as they are; −1..1 vectors as 0..1)")
		}
	case "info", "codigo":
		t.extra = append(t.extra, s("texto"))
	case "guardado":
		quien := t.guardaActor
		if quien == "" {
			quien = t.yo()
		}
		t.anotar(quien + ": saved " + rel(t.raiz, s("archivo")))
		for _, r := range t.mod.Recursos {
			if x := rel(r, s("archivo")); !strings.HasPrefix(x, "..") {
				t.j3m = filepath.ToSlash(x)
			}
		}
		if n := s("nota"); n != "" {
			t.anotar("WARNING " + n)
		}
		t.marcarGuardado()
		t.releerProyecto()
	case "bloom":
		t.bloomSi, _ = ev["si"].(bool)
		t.bloomF = f("fuerza")
	case "material":
		if d := s("def"); strings.HasSuffix(d, ".j3m") && (d != t.j3m || t.guardado == nil) {
			t.j3m, t.guardadoPend = d, true // un .j3m recién abierto: lo que traen sus perillas (que llegan ahora) es lo guardado
		} else if d != t.material && !strings.HasSuffix(d, ".j3m") { // otro material: lo guardado era del anterior
			t.guardado, t.j3m = nil, ""
		}
		t.material = s("def")
		if t.volver != nil && t.volver.def == t.material {
			t.volver = nil // el grafo nuevo compiló: se queda
		}
		usa, _ := ev["luces"].(bool)
		t.sinLuces = !usa
		if m := s("modo_luz"); m != "" {
			t.modoLuz = m
		}
		if t.material == t.pedido { // si es el de luces porque el pedido no compiló, el error sigue a la vista
			t.msg, t.codigo = "", ""
		}
		t.anotar("material compiled: " + nombreMaterial(t.material))
	case "releido": // el .j3m cambió en el disco: lo que trae es lo guardado
		t.marcarGuardado()
		t.anotar("the .j3m changed on disk: back to what it says")
	case "perillas":
		t.perillasDesde(ev)
		if t.guardadoPend {
			t.guardadoPend = false
			t.marcarGuardado()
			for k := range t.sesionCambios { // lo que la sesión trajo sin guardar sigue sin guardar
				delete(t.guardado, k)
			}
			t.sesionCambios = nil
		}
		if s("def") == t.material {
			a.ligarMaterial()
			t.texturasDelGrafo()
		}
	case "param":
		k := s("k")
		e := &t.per
		ocupada := e.arrK == k || (e.popK == k && e.popArr != 0) // mientras se arrastra manda lo local
		if p := t.perilla(k); p != nil && !ocupada {
			p.V = s("v")
		}
		if t.msg != "" && strings.HasPrefix(t.msg, k+":") {
			t.msg = ""
		}
	case "error":
		if s("modelo") != "" || strings.HasPrefix(s("msg"), "environment «") { // un modelo o un entorno que no carga: queda el anterior, sin cartel
			t.anotar("ERROR " + s("msg"))
			return
		}
		t.msg, t.codigo = s("msg"), ""
		if arch := s("archivo"); arch != "" && f("linea") > 0 { // un shader que no compila: el archivo y la línea
			t.msg = fmt.Sprintf("%s:%d  %s", arch, int(f("linea")), s("detalle"))
			if nodo := t.errorDeGrafo(arch, int(f("linea"))); nodo != "" {
				t.msg = nodo + ": " + s("detalle") + "  (" + t.msg + ")"
			}
			t.codigo = s("texto")
		}
		t.anotar("ERROR " + t.msg)
		if v := t.volver; v != nil && s("material") == v.def {
			a.volverDeGrafo()
		}
		if b, _ := ev["fatal"].(bool); b {
			t.estado = "error"
		}
	case "recargado":
		t.msg, t.codigo = "", ""
		t.anotar("reloaded: " + s("archivos"))
		a.manoCambiada(s("archivos"))
	case "aviso":
		t.anotar(s("msg"))
	case "chequeo": // chimu taller node check: el nodo solo, compilado aparte (lo que se ve no cambia)
		quien := t.chequeando
		t.chequeando = ""
		if b, _ := ev["ok"].(bool); b {
			t.anotar("node check " + quien + ": it compiles")
			break
		}
		m := s("msg")
		if arch := s("archivo"); arch != "" && f("linea") > 0 {
			m = fmt.Sprintf("%s:%d  %s", arch, int(f("linea")), s("detalle"))
		}
		t.anotar("ERROR node check " + quien + ": " + m)
		if x := s("texto"); x != "" {
			t.anotar("  › " + x)
		}
	case "stderr":
		l := s("l")
		t.errores = append(t.errores, l)
		if len(t.errores) > 40 {
			t.errores = t.errores[1:]
		}
		if strings.HasPrefix(l, "motor: compilando") {
			t.anotar("building the engine (first time only)…")
		}
	case "salio":
		a.vencerEsperas(t, "the lab's engine stopped"+talMsg(t))
		if t.estado != "error" {
			t.estado = "terminado"
		}
		if t.msg == "" && len(t.errores) > 0 {
			t.msg = t.errores[len(t.errores)-1]
		}
		t.anotar("engine stopped")
	}
}

func mapear(p string) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if st.Size() < talCabecera+2*talTamSlot {
		return nil, fmt.Errorf("%s is too small", p)
	}
	m, err := syscall.Mmap(int(f.Fd()), 0, int(st.Size()), syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		return nil, err
	}
	if string(m[:4]) != "CHTL" {
		syscall.Munmap(m)
		return nil, fmt.Errorf("%s is not a lab frame buffer", p)
	}
	return m, nil
}

// leerCuadro: si el motor dejó un cuadro nuevo, lo sube a la textura.
func (t *Taller) leerCuadro() {
	seqp := (*uint64)(unsafe.Pointer(&t.mem[8]))
	s1 := atomic.LoadUint64(seqp)
	if s1 == t.seq || s1 == 0 {
		return
	}
	le := binary.LittleEndian
	slot, w, h := int(le.Uint32(t.mem[16:])), int(le.Uint32(t.mem[20:])), int(le.Uint32(t.mem[24:]))
	if atomic.LoadUint64(seqp) != s1 || w <= 0 || h <= 0 || w > talAnchoMax || h > talAltoMax || slot > 1 {
		return // se está escribiendo la cabecera: el cuadro que viene
	}
	if w != t.texW || h != t.texH {
		if t.texW > 0 {
			rl.UnloadTexture(t.tex)
		}
		img := rl.GenImageColor(w, h, rl.Black)
		t.tex = rl.LoadTextureFromImage(img)
		rl.UnloadImage(img)
		rl.SetTextureFilter(t.tex, rl.FilterBilinear)
		t.texW, t.texH = w, h
	}
	off := talCabecera + slot*talTamSlot
	rl.UpdateTexture(t.tex, t.mem[off:off+w*h*4])
	if atomic.LoadUint64(seqp)-s1 > 1 {
		return // el motor dio dos vueltas mientras se copiaba: se pudo pisar; se vuelve a leer el que viene
	}
	if t.seq == 0 {
		t.primerCua = time.Since(t.desde)
	}
	t.seq = s1
	t.vistas++
}

// ---------- la solapa ----------

func (a *App) botonTaller(x, y float32) float32 {
	s := "⬡ SHADER LAB"
	if a.barraCorta {
		s = "⬡ LAB"
	}
	col := rl.Color{0xb0, 0x6c, 0xff, 255}
	w := a.fUI.Medir(s) + 24
	b := rl.Rectangle{X: x, Y: y, Width: w, Height: 30}
	enc := rl.CheckCollisionPointRec(rl.GetMousePosition(), b)
	fondo := rl.Color{col.R / 7, col.G / 7, col.B / 7, 230}
	if enc || a.vistaTal {
		fondo = rl.Color{col.R / 3, col.G / 3, col.B / 3, 240}
	}
	borde := col
	if a.tal != nil && !a.vistaTal {
		borde.A = uint8(150 + 105*math.Sin(float64(a.t*4))) // el motor sigue abierto
	}
	chaflan(b.X, b.Y, b.Width, b.Height, 6, fondo, borde)
	a.fUI.Texto(s, b.X+12, b.Y+5, col)
	if enc && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
		a.alternarTaller()
	}
	return w
}

// entradaTaller: el teclado en la solapa del taller.
func (a *App) entradaTaller() {
	alt := rl.IsKeyDown(rl.KeyLeftAlt)
	if rl.IsKeyPressed(rl.KeyF11) {
		rl.ToggleBorderlessWindowed()
	}
	defer func() {
		for rl.GetCharPressed() != 0 {
		}
	}()
	if alt && rl.IsKeyPressed(rl.KeyT) {
		a.alternarTaller()
		return
	}
	if a.entradaConsolaTaller() { // una consola del taller tiene el teclado (Esc también es suyo)
		return
	}
	if !alt && a.teclearListaModelos() {
		return
	}
	if !alt && a.teclearLienzo() { // un valor, un código, un nombre, la paleta
		return
	}
	if !alt && a.teclearPerilla() { // escribiendo un valor, o con un selector abierto
		return
	}
	if rl.IsKeyPressed(rl.KeyEscape) {
		a.alternarTaller()
		return
	}
	if alt && rl.IsKeyPressed(rl.KeyI) {
		a.vistaTal = false
		a.tal.enviar(map[string]any{"cmd": "pausa", "si": true})
		a.alternarBandeja()
		return
	}
	t := a.tal
	if t == nil || alt {
		return
	}
	if rl.IsKeyPressed(rl.KeyR) {
		a.tallerGirar(!t.girar)
	}
	if rl.IsKeyPressed(rl.KeyL) { // la luz siguiente
		for i, l := range talLuces {
			if l == t.luz {
				a.tallerLuz(talLuces[(i+1)%len(talLuces)])
				break
			}
		}
	}
	if rl.IsKeyPressed(rl.KeyB) {
		a.tallerBloom(!t.bloomSi)
	}
	if rl.IsKeyPressed(rl.KeyE) { // el entorno siguiente
		a.tallerEntornoSiguiente()
	}
	for i, m := range talModelos {
		if rl.IsKeyPressed(rl.KeyOne + int32(i)) {
			a.tallerModelo(m)
		}
	}
}

func (a *App) tallerModelo(m string) {
	t := a.tal
	if t == nil || m == t.modelo {
		return
	}
	t.enviar(map[string]any{"cmd": "modelo", "nombre": m})
	t.anotar(t.yo() + ": model → " + nombreModelo(m))
}

func (a *App) tallerMaterial(m string) {
	t := a.tal
	if t == nil || m == t.material {
		return
	}
	o := map[string]any{"cmd": "material", "def": m}
	if m == talLighting {
		o["def"] = ""
	}
	if ps := talMuestras[m]; ps != nil {
		o["params"] = ps
	}
	t.pedido = m
	t.enviar(o)
	t.anotar(t.yo() + ": material → " + nombreMaterial(m))
}

func (a *App) tallerLuz(l string) {
	t := a.tal
	if t == nil {
		return
	}
	misma := l == t.luz
	t.luz, t.luzAj = l, nil
	t.enviar(map[string]any{"cmd": "luz", "nombre": l}) // la misma otra vez: vuelve a como viene (dirección, color, fuerza)
	if misma {
		t.anotar(t.yo() + ": light → " + talNombreLuz[l] + " (again: back to how it comes)")
	} else {
		t.anotar(t.yo() + ": light → " + talNombreLuz[l])
	}
}

func (a *App) tallerBloom(si bool) {
	t := a.tal
	if t == nil {
		return
	}
	t.bloomSi = si
	t.enviar(map[string]any{"cmd": "bloom", "si": si})
	if si {
		t.anotar(t.yo() + ": bloom on")
	} else {
		t.anotar(t.yo() + ": bloom off")
	}
}

func (a *App) tallerGirar(si bool) {
	if a.tal == nil {
		return
	}
	a.tal.girar = si
	a.tal.enviar(map[string]any{"cmd": "girar", "si": si})
}

// cuadroTaller: la solapa (a1): a la izquierda material y modelo, al centro la
// vista, a la derecha los agentes invitados (etapa 2) y abajo el registro.
func (a *App) cuadroTaller(W, H, top, pie float32) {
	t := a.tal
	m := float32(14)
	izqW := float32(400)
	derW := a.anchoAgentes(W)
	if W < 1400 { // angosta: la izquierda más chica, y el panel de agentes solo si hay alguno
		izqW = float32(math.Max(300, math.Min(400, float64(W)*0.36)))
		if t == nil || len(t.invitados) == 0 {
			derW = 0
		}
	}
	regH := float32(170)
	cuerpoY := top + m
	cuerpoH := H - pie - top - 2*m
	vistaH := cuerpoH - regH - m
	acento := rl.Color{0xb0, 0x6c, 0xff, 255}

	a.antesDelPanel()
	a.antesDelLienzo()
	a.antesDeAgentes()
	a.antesDeModulos()
	a.antesDeListaModelos()
	vx0, vy0 := m+izqW+20, cuerpoY+330 // la lista de variantes, al lado del panel
	a.antesDeVariantes(vx0, vy0)
	defer a.dibujarVariantes(vx0, vy0)
	defer a.dibujarModulos()
	defer a.dibujarListaModelos()
	defer a.dibujarSelector() // encima de todo
	defer a.dibujarPaleta()

	// ---- izquierda: material, modelo y perillas
	in := panel(a.fUI, m, cuerpoY, izqW, cuerpoH, "MATERIAL", acento, a.t)
	y := in.Y + 4
	if t != nil {
		// el módulo del proyecto (clic: elegir otro)
		if a.chipTaller(in.X, y, in.Width, t.textoModulo()+"  ▾", t.modPop, cianNeon) && len(t.mods) > 1 {
			t.modPop = !t.modPop
			t.modX, t.modY = in.X+in.Width+20, y
		}
		y += 40
		// los materiales, en dos columnas
		cw := (in.Width - 8) / 2
		for i, mt := range t.mats {
			x := in.X + float32(i%2)*(cw+8)
			if a.chipTaller(x, y+float32(i/2)*30, cw, nombreMaterial(mt), mt == t.material, acento) {
				a.tallerMaterial(mt)
			}
		}
		y += float32((len(t.mats)+1)/2)*30 + 10
		// el modelo, en tres columnas, y el giro
		cw = (in.Width - 16) / 3
		for i, md := range talModelos {
			x := in.X + float32(i%3)*(cw+8)
			if a.chipTaller(x, y+float32(i/3)*30, cw, fmt.Sprintf("%d %s", i+1, talNombreModelo[md]), md == t.modelo, cianNeon) {
				a.tallerModelo(md)
			}
		}
		if a.chipTaller(in.X+2*(cw+8), y+30, cw, "R ROTATE", t.girar, cianNeon) {
			a.tallerGirar(!t.girar)
		}
		a.chipModeloProyecto(in.X, y+60, in.Width)
		a.filaLiga(in.X, y+100, in.Width)
		y += 140
		rl.DrawRectangle(int32(in.X), int32(y), int32(in.Width), 1, rl.Color{0xb0, 0x6c, 0xff, 70})
		y += 10
		a.fUIc.Texto("KNOBS", in.X, y, tenue)
		ay := "drag · click: type · right-click: reset"
		a.fUIc.Texto(ay, in.X+in.Width-a.fUIc.Medir(ay), y, rl.Color{0x7a, 0x70, 0x8c, 140})
		y += 28
		a.panelPerillas(rl.Rectangle{X: in.X, Y: y, Width: in.Width - 8, Height: in.Y + in.Height - y})
	}

	// ---- centro: la vista
	vx := m + izqW + m
	vw := W - vx - m - derW - m
	if derW == 0 {
		vw = W - vx - m
	}
	vin := panel(a.fUI, vx, cuerpoY, vw, vistaH, "VIEW // "+a.tituloVista(), acento, a.t)
	vin = a.pestañasVista(vin)
	switch {
	case t != nil && t.lz.modo == "graph":
		a.lienzo(vin)
		defer a.dibujarEditorCodigo(vin)
	case t != nil && t.lz.modo == "code":
		a.vistaCodigo(vin)
	default:
		vin = a.barraVista(vin)
		a.vistaTaller(vin)
	}

	// ---- derecha: los agentes (etapa 2)
	if derW > 0 {
		dx := vx + vw + m
		din := panel(a.fUI, dx, cuerpoY, derW, vistaH, "AGENTS", cianNeon, a.t)
		if t != nil {
			a.panelAgentes(din)
		}
	}

	// ---- abajo: el registro
	rin := panel(a.fUI, vx, cuerpoY+vistaH+m, W-vx-m, regH, "LOG // WHO DID WHAT", acento, a.t)
	if t != nil {
		n := int(rin.Height / 22)
		desde := len(t.registro) - n
		if desde < 0 {
			desde = 0
		}
		for i, l := range t.registro[desde:] {
			c := textoUI
			if strings.Contains(l, "ERROR") {
				c = rojoNeon
			}
			a.fUIc.Texto(l, rin.X, rin.Y+float32(i)*22, c)
		}
	}
}

func (a *App) tituloVista() string {
	t := a.tal
	if t == nil {
		return ""
	}
	return nombreMaterial(t.material) + " ON " + nombreModelo(t.modelo)
}

func (a *App) chipTaller(x, y, w float32, s string, activo bool, col rl.Color) bool {
	b := rl.Rectangle{X: x, Y: y, Width: w, Height: 26}
	enc := rl.CheckCollisionPointRec(rl.GetMousePosition(), b)
	fondo, borde, tc := rl.Color{col.R / 10, col.G / 10, col.B / 10, 255}, rl.Color{col.R, col.G, col.B, 60}, tenue
	if activo {
		fondo, borde, tc = rl.Color{col.R / 4, col.G / 4, col.B / 4, 255}, col, textoUI
	} else if enc {
		fondo, tc = rl.Color{col.R / 6, col.G / 6, col.B / 6, 255}, textoUI
	}
	chaflan(b.X, b.Y, b.Width, b.Height, 5, fondo, borde)
	a.fUIc.Texto(recortar(a.fUIc, s, b.Width-16), b.X+10, b.Y+3, tc)
	return enc && rl.IsMouseButtonPressed(rl.MouseButtonLeft) && (a.tal == nil || !a.tal.per.bloqueo)
}

// vistaTaller: la imagen del motor, ajustada al panel; arrastrar gira, la rueda acerca.
func (a *App) vistaTaller(r rl.Rectangle) {
	t := a.tal
	rl.DrawRectangleRec(r, rl.Color{3, 3, 5, 255})
	if t == nil {
		return
	}
	// el tamaño que el motor tiene que dibujar: el del panel, en píxeles reales; se pide cuando deja de cambiar
	esc := rl.GetWindowScaleDPI()
	qw, qh := int(r.Width*esc.X), int(r.Height*esc.Y)
	if qw != t.quiereW || qh != t.quiereH {
		t.quiereW, t.quiereH, t.quiereDes = qw, qh, a.t
	}
	if t.estado == "listo" && (qw != t.pedW || qh != t.pedH) && a.t-t.quiereDes > 0.2 {
		t.pedW, t.pedH = qw, qh
		t.enviar(map[string]any{"cmd": "tam", "ancho": qw, "alto": qh})
	}
	defer func() { // las medidas del motor, chicas, abajo a la izquierda de la vista
		if t.estado == "listo" && t.texW > 0 {
			s := fmt.Sprintf("%s · engine %d fps · on screen %d fps · readback %.1f ms · %d×%d", strings.ToUpper(t.renderer), t.fpsMotor, t.fpsVista, t.leerMs, t.texW, t.texH)
			a.fUIc.Texto(recortar(a.fUIc, s, r.Width-20), r.X+10, r.Y+r.Height-26, rl.Color{0x7a, 0x70, 0x8c, 170})
		}
	}()
	if t.texW > 0 {
		// el cuadro viene de abajo hacia arriba (OpenGL): se lo da vuelta al dibujarlo
		src := rl.Rectangle{Width: float32(t.texW), Height: -float32(t.texH)}
		s := float32(math.Min(float64(r.Width)/float64(t.texW), float64(r.Height)/float64(t.texH)))
		dw, dh := float32(t.texW)*s, float32(t.texH)*s
		dst := rl.Rectangle{X: r.X + (r.Width-dw)/2, Y: r.Y + (r.Height-dh)/2, Width: dw, Height: dh}
		rl.DrawTexturePro(t.tex, src, dst, rl.Vector2{}, 0, rl.White)
	}
	if t.estado != "listo" || t.texW == 0 {
		s := "STARTING THE ENGINE" + strings.Repeat(".", int(a.t*2)%4)
		c := textoUI
		if t.estado == "error" || t.estado == "terminado" {
			s, c = "ENGINE "+mayus(t.estado), rojoNeon
		}
		a.fUI.Texto(s, r.X+r.Width/2-a.fUI.Medir(s)/2, r.Y+r.Height/2-20, c)
		if t.msg != "" {
			for i, l := range acomodar(a.fUIc, t.msg, r.Width-60) {
				a.fUIc.Texto(l, r.X+30, r.Y+r.Height/2+14+float32(i)*22, tenue)
			}
		}
	} else if t.vs != "" {
		// mostrando otro commit: que no se confunda con el de ahora
		rl.DrawRectangleRec(rl.Rectangle{X: r.X, Y: r.Y, Width: r.Width, Height: 34}, rl.Color{40, 26, 0, 235})
		rl.DrawRectangle(int32(r.X), int32(r.Y+32), int32(r.Width), 2, ambarUI)
		a.fUIc.Texto(recortar(a.fUIc, "THEN · "+t.vs+" · chimu taller vs off", r.Width-40), r.X+20, r.Y+7, ambarUI)
	}
	if t.msg != "" && t.vs == "" {
		// arriba de la vista: qué no compila, y que se sigue viendo el último que andaba
		ls := acomodar(a.fUIc, t.msg, r.Width-40)
		cod := []string{}
		if t.codigo != "" {
			cod = acomodar(a.fUIc, "› "+t.codigo, r.Width-40)
		}
		h := float32(len(ls)+len(cod))*22 + 46
		rl.DrawRectangleRec(rl.Rectangle{X: r.X, Y: r.Y, Width: r.Width, Height: h}, rl.Color{40, 0, 12, 235})
		rl.DrawRectangle(int32(r.X), int32(r.Y+h-2), int32(r.Width), 2, rojoNeon)
		tit := "DOES NOT COMPILE · showing the last version that worked"
		if t.material != t.pedido && t.pedido != "" {
			tit = "DOES NOT COMPILE · showing " + nombreMaterial(t.material) + " until it does"
		}
		a.fUI.Texto(tit, r.X+20, r.Y+8, rojoNeon)
		y := r.Y + 38
		for _, l := range ls {
			a.fUIc.Texto(l, r.X+20, y, textoUI)
			y += 22
		}
		for _, l := range cod {
			a.fUIc.Texto(l, r.X+20, y, ambarUI)
			y += 22
		}
	}
	// el mouse
	p := rl.GetMousePosition()
	if rl.CheckCollisionPointRec(p, r) && !t.per.bloqueo && t.per.popK == "" {
		if rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
			t.arrastre, t.arrBoton = &p, rl.MouseButtonLeft
			if rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl) { // Ctrl+arrastrar: la luz
				t.arrBoton = -1
			} else if (rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift)) && t.env.Si { // Shift+arrastrar: el entorno
				t.arrBoton, t.envArr = -2, t.env.Giro
			}
		}
		if rl.IsMouseButtonPressed(rl.MouseButtonMiddle) { // el botón del medio: corre el punto de mira
			t.arrastre, t.arrBoton = &p, rl.MouseButtonMiddle
		}
		if w := rl.GetMouseWheelMove(); w != 0 {
			t.enviar(map[string]any{"cmd": "zoom", "f": math.Pow(0.9, float64(w))})
		}
	}
	if t.arrastre != nil {
		boton := t.arrBoton
		if boton < 0 {
			boton = rl.MouseButtonLeft
		}
		if !rl.IsMouseButtonDown(boton) {
			t.arrastre = nil
			if t.arrBoton == -1 && t.luzAj != nil {
				t.anotar(fmt.Sprintf("%s: light → yaw %.0f° pitch %.0f°", t.yo(), t.luzAj["yaw"], t.luzAj["pitch"]))
			}
			if t.arrBoton == -2 { // el último giro, con su nombre en el registro
				t.envActor = t.yo()
				t.enviar(map[string]any{"cmd": "entorno", "giro": t.envArr})
			}
		} else if d := rl.Vector2Subtract(p, *t.arrastre); d.X != 0 || d.Y != 0 {
			if t.girar {
				a.tallerGirar(false) // agarrarlo lo frena
			}
			switch t.arrBoton {
			case rl.MouseButtonMiddle:
				t.enviar(map[string]any{"cmd": "paneo", "dx": d.X, "dy": d.Y})
			case -2: // el entorno: su giro, en grados
				t.envArr = math.Mod(math.Mod(t.envArr+float64(d.X)*0.5, 360)+360, 360)
				if time.Since(t.envArrT) > 160*time.Millisecond {
					t.envArrT = time.Now()
					t.enviar(map[string]any{"cmd": "entorno", "giro": t.envArr})
				}
			case -1: // la luz: de dónde viene, en grados
				if t.luzAj == nil {
					t.luzAj = map[string]any{}
				}
				yaw, _ := t.luzAj["yaw"].(float64)
				pitch, ok := t.luzAj["pitch"].(float64)
				if !ok {
					yaw, pitch = 40, 45
				}
				yaw = math.Mod(yaw-float64(d.X)*0.5, 360)
				pitch = math.Max(-89, math.Min(89, pitch+float64(d.Y)*0.5))
				t.luzAj["yaw"], t.luzAj["pitch"] = yaw, pitch
				t.enviar(map[string]any{"cmd": "luz_ajuste", "yaw": yaw, "pitch": pitch})
			default:
				t.enviar(map[string]any{"cmd": "orbita", "dx": -d.X * 0.008, "dy": d.Y * 0.008})
			}
			t.arrastre = &p
		}
	}
}

func cuantos(n int, uno, varios string) string {
	if n == 1 {
		return "1 " + uno
	}
	return fmt.Sprintf("%d %s", n, varios)
}

// barraVista: arriba de la imagen, la luz de prueba y el bloom. Devuelve lo que queda para la imagen.
func (a *App) barraVista(r rl.Rectangle) rl.Rectangle {
	t := a.tal
	if t == nil {
		return r
	}
	ambar := rl.Color{0xff, 0xb3, 0x47, 255}
	x := r.X
	a.fUIc.Texto("L LIGHT", x, r.Y+4, tenue)
	x += a.fUIc.Medir("L LIGHT") + 12
	for _, l := range talLuces {
		w := a.fUIc.Medir(talNombreLuz[l]) + 24
		if a.chipTaller(x, r.Y, w, talNombreLuz[l], t.luz == l, ambar) {
			a.tallerLuz(l)
		}
		x += w + 6
	}
	x += 18
	b := "B BLOOM OFF"
	if t.bloomSi {
		b = fmt.Sprintf("B BLOOM %.3g", t.bloomF)
	}
	w := a.fUIc.Medir(b) + 24
	if a.chipTaller(x, r.Y, w, b, t.bloomSi, ambar) {
		a.tallerBloom(!t.bloomSi)
	}
	x += w + 10
	// el entorno (req005): clic el siguiente, clic derecho apagado / el de la luz
	en := "E ENV OFF"
	if t.env.Si {
		en = "E ENV " + nombreEntorno(t.env.Nombre)
		if !talEsEntornoDeFabrica(t.env.Nombre) {
			en = "E ENV " + mayus(strings.TrimSuffix(filepath.Base(t.env.Nombre), filepath.Ext(t.env.Nombre)))
		}
	}
	w = a.fUIc.Medir(en) + 24
	if a.chipTaller(x, r.Y, w, en, t.env.Si, ambar) {
		a.tallerEntornoSiguiente()
	}
	if p := rl.GetMousePosition(); rl.IsMouseButtonPressed(rl.MouseButtonRight) && rl.CheckCollisionPointRec(p, rl.Rectangle{X: x, Y: r.Y, Width: w, Height: 30}) {
		n := "off"
		if !t.env.Si {
			n = "auto"
		}
		t.envActor = t.yo()
		t.enviar(map[string]any{"cmd": "entorno", "nombre": n})
	}
	x += w + 10
	nota := "game has no bloom"
	if t.bloomJ.Usa {
		nota = "as in game · " + t.bloomJ.Donde
	}
	if t.mod.Build == "" {
		nota = ""
	}
	if t.sinLuces && t.material != "" {
		nota = "no jME lights: lit by its knobs"
	}
	if x+a.fUIc.Medir(nota) < r.X+r.Width {
		a.fUIc.Texto(nota, x, r.Y+4, tenue)
	}
	return rl.Rectangle{X: r.X, Y: r.Y + 38, Width: r.Width, Height: r.Height - 38}
}

// nombreModelo: CUBE, SPHERE… o el nombre del archivo de un modelo del proyecto.
func nombreModelo(m string) string {
	if n, ok := talNombreModelo[m]; ok {
		return n
	}
	return mayus(strings.TrimSuffix(filepath.Base(m), filepath.Ext(m)))
}
