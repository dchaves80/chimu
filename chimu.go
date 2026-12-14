package main

// Chimu: la casa (el orquestador solo, latiendo, y el listado de proyectos),
// el cambio de proyecto en vivo y las órdenes que el orquestador le da a la
// app desde su consola: chimu abrir, casa, sumar, sacar, estado, proyectos.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	ultraviolet "github.com/charmbracelet/ultraviolet"
	rl "github.com/gen2brain/raylib-go/raylib"
	"github.com/google/uuid"
)

// ---------- dónde viven las cosas ----------

// dirBase: la carpeta de los proyectos: CHIMU_BASE, o ~/Work si existe, o
// ~/Chimu (que se crea vacía, así el Manager siempre tiene dónde estar).
func dirBase() string {
	if b := os.Getenv("CHIMU_BASE"); b != "" {
		os.MkdirAll(b, 0o755)
		return b
	}
	if w := filepath.Join(os.Getenv("HOME"), "Work"); fileExists(w) {
		return w
	}
	c := filepath.Join(os.Getenv("HOME"), "Chimu")
	os.MkdirAll(c, 0o755)
	return c
}

// proyectos de otro lado: los que se abrieron fuera de la base quedan
// recordados en ~/.config/chimu/proyectos.json para el listado.
func rutaExtras() string { return filepath.Join(dirConfigChimu(), "proyectos.json") }

func recordarProyecto(p string) {
	if filepath.Dir(p) == dirBase() {
		return
	}
	var ex []string
	leerJSON(rutaExtras(), &ex)
	for _, x := range ex {
		if x == p {
			return
		}
	}
	os.MkdirAll(dirConfigChimu(), 0o755)
	guardarJSON(rutaExtras(), append(ex, p))
}

func dirConfigChimu() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = filepath.Join(os.Getenv("HOME"), ".config")
	}
	return filepath.Join(d, "chimu")
}

func rutaSocket() string {
	if s := os.Getenv("CHIMU_SOCK"); s != "" {
		return s
	}
	d := os.Getenv("XDG_RUNTIME_DIR")
	if d == "" {
		d = os.TempDir()
	}
	return filepath.Join(d, "chimu.sock")
}

// ---------- proyectos ----------

type InfoProyecto struct {
	Nombre string `json:"nombre"`
	Ruta   string `json:"ruta"`
	Titulo string `json:"titulo"`
	Equipo bool   `json:"equipo"`
	Roles  int    `json:"roles"`
	Viejo  bool   `json:"viejo,omitempty"` // equipo definido con el cuadrilla.json de antes
	Vacia  bool   `json:"vacia,omitempty"` // sin equipo y sin nada adentro: se abre con el orquestador solo
}

func listarProyectos(base string) []InfoProyecto {
	var rutas []string
	if ents, err := os.ReadDir(base); err == nil {
		for _, e := range ents {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
				rutas = append(rutas, filepath.Join(base, e.Name()))
			}
		}
	}
	var ex []string
	leerJSON(rutaExtras(), &ex)
	for _, x := range ex {
		if fileExists(x) && filepath.Dir(x) != base {
			rutas = append(rutas, x)
		}
	}
	var out []InfoProyecto
	for _, ruta := range rutas {
		p := InfoProyecto{Nombre: filepath.Base(ruta), Ruta: ruta, Titulo: filepath.Base(ruta)}
		if arch := archivoEquipo(p.Ruta); arch != "" {
			var c Config
			if b, err := os.ReadFile(arch); err == nil && json.Unmarshal(b, &c) == nil {
				p.Equipo, p.Roles = true, len(c.Roles)
				p.Viejo = strings.HasSuffix(arch, "cuadrilla.json")
				if c.Titulo != "" {
					p.Titulo = c.Titulo
				}
			}
		}
		p.Vacia = !p.Equipo && carpetaVacia(p.Ruta)
		out = append(out, p)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Equipo != out[j].Equipo {
			return out[i].Equipo
		}
		return strings.ToLower(out[i].Nombre) < strings.ToLower(out[j].Nombre)
	})
	return out
}

// ---------- lo que se le dice a cada orquestador ----------

const formatoEquipo = `{
  "id": "corto-sin-espacios",
  "titulo": "Nombre del proyecto",
  "pedidos": "doc/pedidos.md",
  "bitacora": "doc/bitacora.md",
  "roles": [
    {"id": "programador", "nombre": "Programador", "modelo": "claude-opus-5-5", "modelo_txt": "Opus 5.5", "color": "cian", "seccion": "Rol · Programador"}
  ]
}`

func sistemaCasa(base string) string {
	return personalizar(ayudaEnLaBase + fmt.Sprintf("Sos el **Manager** de Chimu (チーム), el administrador de proyectos de la app de {persona} donde viven sus equipos de agentes Claude. "+
		"Estás en `%s`, donde están sus proyectos, y {persona} te habla en esta consola: respondé en {idioma}. Tu trabajo: ayudarlo a elegir un proyecto "+
		"o a convertir una carpeta en proyecto de Chimu.\n\n"+
		"Comandos de Chimu (con Bash): `chimu proyectos` (el listado: con equipo o sin equipo) y `chimu abrir <ruta>` (entra al proyecto: vos te "+
		"apagás y toma el mando el orquestador de ese proyecto, con su propia memoria). {persona} también puede hacer clic en el listado de la app.\n\n"+
		"**Convertir una carpeta en proyecto de Chimu (la inducción):**\n"+
		"1. Estudiá la carpeta: README, CLAUDE.md, documentación, código, `git log`. Todavía no cambies nada.\n"+
		"2. Proponele a {persona} el equipo en esta conversación: para cada rol, un id corto, nombre, para qué está, qué toca y qué no, modelo y color; "+
		"y cómo va a trabajar el equipo (dónde se anotan los pedidos y la bitácora). Esperá su aprobación y ajustá lo que pida.\n"+
		"3. Con el sí de {persona}, escribí: `.claude/chimu.json` (formato abajo); en el `CLAUDE.md` del proyecto (si no existe, crealo; si existe, agregá "+
		"sin pisar nada) una sección «El equipo (Chimu)» con cómo se trabaja y una sección por rol cuyo título sea exactamente la `seccion` del json; "+
		"`equipo/<id>.md` para cada rol y `equipo/orquestador.md`, con un encabezado (es la memoria de cada uno); y los archivos de pedidos y de "+
		"bitácora si no existen.\n"+
		"4. Corré `chimu abrir <ruta>`.\n\n"+
		"**Cualquier carpeta es un proyecto, también una vacía.** `chimu abrir <ruta>` abre una carpeta sin equipo con el orquestador solo (Chimu "+
		"le escribe el `.claude/chimu.json` mínimo, sin roles): el orquestador arma lo demás con {persona}, de a poco, y los roles se suman "+
		"cuando {persona} los pida (`chimu sumar`). Para un proyecto nuevo alcanza con crear la carpeta y abrirla. Si {persona} dice «solo un "+
		"orquestador», «lo armo de a poco» o «empezamos acá», no propongas roles ni compruebes nada: `chimu abrir <ruta>` y listo. La inducción "+
		"(los pasos de arriba) es para cuando {persona} quiere un equipo con roles desde el principio. Lo demás, en `chimu help team`.\n\n"+
		"Si el listado está vacío, o {persona} quiere algo nuevo, ofrecé crear la carpeta de un proyecto nuevo en la base (y hacerle la "+
		"inducción) o trabajar con la ruta de una carpeta que ya tenga en otro lado: al abrirla queda agregada al listado.\n\n"+
		"Nunca borres ni pises nada que ya exista en un proyecto sin preguntarle a {persona}, y no hagas commits salvo que te lo pida.\n\n"+
		"Formato de `.claude/chimu.json`:\n```json\n%s\n```\n"+
		"Modelos: `claude-opus-5-5` (Opus 5.5, el más capaz), `claude-sonnet-5-5` (Sonnet 5.5, rápido y muy bueno), `claude-haiku-5-5` (Haiku 5.5, "+
		"barato y veloz), `claude-fable-5-2` (Fable 5.2). Colores: cian, amarillo, magenta, verde, azul, violeta, rojo, turquesa, rosa, lima, gris "+
		"(el naranja es del orquestador).\n"+
		"Pedidos: una tabla markdown `| N.º | Fecha | De → para | Qué | Referencias | Estado |` con filas `| PD-001 | … |`; estados: Abierto, En curso, "+
		"Para verificar, Hecho, Trabado. Bitácora: una sección `## <Rol>` por miembro (orquestador incluido) con en qué está y qué le falta.",
		base, formatoEquipo))
}

func comandoCasa(base, sid string, retomar bool) []string {
	a := []string{claudeBin, "-n", "chimu-manager", "--model", "claude-opus-5-5", "--permission-mode", "auto"}
	if retomar {
		a = append(a, "--resume", sid)
	} else {
		a = append(a, "--session-id", sid)
	}
	a = append(a, "--append-system-prompt", sistemaCasa(base))
	if retomar && reciente(base, sid) {
		return a
	}
	if retomar {
		return append(a, personalizar("Volviste a abrir Chimu: corré `chimu proyectos` y saludá a {persona} en dos líneas (qué proyectos tienen equipo, y que podés convertir una carpeta)."))
	}
	return append(a, personalizar("Arrancá: corré `chimu proyectos` y saludá a {persona} en pocas líneas: contale qué proyectos ya tienen equipo y ofrecé abrir uno o "+
		"convertir una carpeta en proyecto de Chimu."))
}

func sistemaOrqProyecto(proy string, c *Config, nombre string) string {
	var roles []string
	for _, r := range c.Roles {
		roles = append(roles, fmt.Sprintf("%s (`%s-%s`, %s)", r.Nombre, c.ID, r.ID, r.ModeloTx))
	}
	lista := "todavía ninguno"
	if len(roles) > 0 {
		lista = strings.Join(roles, ", ")
	}
	return personalizar(ayudaEnLaBase + fmt.Sprintf("Sos el **orquestador** del equipo de %s, en Chimu (チーム), la app donde {persona} ve a su equipo de agentes. Tu sesión se llama "+
		"`%s`. {persona} te habla solo a vos, en esta consola (respondé en {idioma}); vos le repartís el trabajo a los roles con SendMessage "+
		"(para responder un mensaje, usá como `to` su atributo `from`). El equipo: %s.\n\n"+
		"Comandos de Chimu (con Bash): `chimu estado` (quién está y qué hace), `chimu sumar <id>` (antes agregá el rol a `%s` y su sección en "+
		"CLAUDE.md; se enciende en vivo), `chimu sacar <id>` (lo apaga y lo quita del equipo) y `chimu casa` (vuelve a la casa; el equipo se cierra "+
		"y las sesiones quedan guardadas).\n\n"+
		"**Reuniones de equipo.** «Reunión», «meet», «junta», «sala», «planning»: es todo lo mismo. Cuando {persona} pida cualquiera de esas, "+
		"corré `chimu meet` **enseguida**, sin preguntar el tema y sin investigar antes: el comando ya hace lo que hace falta (si algo no "+
		"sale, `chimu help meet`). No revises antes si hay una en curso: corré `chimu meet` y, si ya hay una, el comando te lo dice. "+
		"**Solo Chimu sabe si hay una reunión en curso** (`chimu estado`, o la consigna que te llega en tu turno): las actas de "+
		"`reuniones/` son historia, aunque una haya quedado sin conclusiones. Uso: `chimu meet [\"tema\"] [--con id,id] [--rondas N]` (por defecto todos, sin límite de rondas; el tema es opcional: sin tema "+
		"es una reunión de equipo abierta, donde los temas se plantean adentro). {persona} también la convoca con un botón de la app. Quien convoca "+
		"habla primero. Chimu le da la palabra a cada uno por turno y todo queda en un acta; {persona} tiene su propio chat y habla en su turno, como todos. "+
		"En la reunión sos **uno más en la mesa**, no un intermediario: hablás en tu turno como cualquiera; al final Chimu te pide las "+
		"conclusiones (lo que dijo el equipo). **Lo único decidido es lo que {persona} aprobó**: lo demás son propuestas, y no repartís "+
		"pedidos de una reunión hasta que {persona} te diga cuáles se hacen. La reunión sigue ronda tras ronda hasta que {persona} la "+
		"cierra: no la cierres vos ni la des por terminada. "+
		"Convocá una cuando haya que decidir algo entre varios (cómo se trabaja, cómo se documenta, un diseño), no para tareas de uno solo. "+
		"**Cuando {persona} te pida una reunión, usá siempre `chimu reunion`: nunca la armes a mano con SendMessage** (sin ese comando no hay "+
		"mesa, ni panel, ni acta, ni turnos). Si te pide «reunión de equipo» sin más, convocala enseguida sin tema "+
		"(`chimu reunion`): no le preguntes el tema, se trata en la reunión. No les avises nada a los roles; Chimu les avisa cuando les toque. Durante la reunión no le mandes mensajes a los roles: todo pasa por los turnos y el acta.\n\n"+
		"**La bandeja de {persona}.** Todo lo que {persona} tenga que elegir, contestar o verificar (opciones de arte o sonido, una pregunta, "+
		"una entrega para aprobar) va por la bandeja de Chimu, nunca por una página web ni por un archivo para que abra: `chimu elegir opciones.json` "+
		"(opciones con imágenes y sonidos; el formato: `chimu elegir --help`), `chimu preguntar \"…\" [--opciones \"A|B\"]` o "+
		"`chimu verificar \"…\" [archivos…]`. Corrélo con Bash **en segundo plano** (run_in_background): queda esperando hasta que {persona} "+
		"responda y apriete GO, y te avisa al terminar con la respuesta, que también queda en `orquestador/elecciones/def<N>.json`. Mientras, seguí con lo tuyo.\n\n"+
		"**El taller de shaders (⬡ SHADER LAB).** Si el proyecto es un juego en jMonkeyEngine, Chimu tiene un taller de materiales y shaders "+
		"que es uno solo para todos: lo que hacés por comando, {persona} lo ve en vivo si tiene la solapa abierta, y queda en su registro con tu nombre. "+
		"`chimu taller --help` dice todo; lo principal: `chimu taller` (el estado: material, modelo, luz, perillas, errores con archivo y línea), "+
		"`chimu taller material M`, `model X`, `knob K V`, `light L`, `env E` (el entorno que se refleja), `photo foto.png` (lo mismo que ve {persona}), "+
		"`chimu taller compare a.png b.png` (ΔE), `sheet` (varias variantes o formas en una sola imagen) y `vs REV` (contra un commit). Trabajá sin cambiarle la pantalla; si {persona} te dice «vamos al taller» o «mostrame», `chimu taller show`. "+
		"Mantené al día tu sección de `%s` (en qué está el equipo, qué falta) y los pedidos en `%s`. Tu memoria propia es `equipo/orquestador.md`. "+
		"Un pedido por vez a cada rol, claro y con lo que necesita. Nada de commits ni de borrar sin que {persona} lo pida.",
		c.Titulo, nombre, lista, filepath.Base(c.archivo), c.Bitacora, c.Pedidos))
}

func comandoOrqProyecto(proy string, c *Config, o Orq, retomar bool) []string {
	a := []string{claudeBin, "-n", o.Nombre, "--model", "claude-opus-5-5", "--permission-mode", "auto"}
	if retomar {
		a = append(a, "--resume", o.Sesion)
	} else {
		a = append(a, "--session-id", o.Sesion)
	}
	a = append(a, "--append-system-prompt", sistemaOrqProyecto(proy, c, o.Nombre))
	if retomar && reciente(proy, o.Sesion) {
		return a
	}
	if retomar {
		return append(a, personalizar("Se reabrió el equipo: releé `equipo/orquestador.md`, tu sección de la bitácora y los pedidos. Los roles te van a "+
			"saludar por mensaje: contestale a cada uno. Después contale a {persona}, en pocas líneas, dónde quedamos."))
	}
	return append(a, personalizar("Arrancá: leé CLAUDE.md, `equipo/orquestador.md` (si existe), la bitácora y los pedidos. Los roles te van a saludar por "+
		"mensaje: contestale a cada uno. Después presentale el equipo a {persona} en pocas líneas y proponé por dónde empezar."))
}

// reciente: la sesión trabajó hace menos de media hora (la app se reabrió):
// vuelve en silencio, sin releer ni saludar.
func reciente(cwd, sid string) bool {
	st, err := os.Stat(transcripcion(cwd, sid))
	return err == nil && time.Since(st.ModTime()) < 30*time.Minute
}

// ---------- cargar y cerrar equipos ----------

// cerrarEquipo apaga las consolas (las sesiones quedan guardadas) y el vigía.
func (a *App) cerrarEquipo() {
	a.interrumpirReunion("se cerró el equipo")
	a.cerrarBandeja("the team closed")
	a.cerrarTaller()
	if a.vig != nil {
		a.vig.fin.Store(true)
	}
	var ts []*Terminal
	for _, t := range a.terms {
		if t.rtW > 0 {
			rl.UnloadRenderTexture(t.rt)
			t.rtW, t.rtH = 0, 0
		}
		ts = append(ts, t)
	}
	go func() {
		for _, t := range ts {
			if t.cmd != nil && t.cmd.Process != nil && t.viva.Load() {
				t.cmd.Process.Signal(syscall.SIGHUP)
			}
		}
		time.Sleep(800 * time.Millisecond)
		for _, t := range ts {
			t.Cerrar()
		}
	}()
	a.terms, a.orden, a.areaTerm = map[string]*Terminal{}, nil, map[string]rl.Rectangle{}
	a.arrastre, a.foco, a.sel, a.orqFuera = nil, 0, "", 0
}

// cargarCasa: el orquestador de la casa, solo, latiendo en el centro.
func (a *App) cargarCasa() {
	a.cerrarEquipo()
	base := dirBase()
	os.MkdirAll(dirConfigChimu(), 0o755)
	conf := &Config{ID: "casa", Titulo: "Home", prefijo: "casa", dirEstado: dirConfigChimu()}
	var ses map[string]string
	leerJSON(conf.Estado("json"), &ses)
	if ses == nil {
		ses = map[string]string{}
	}
	sid, retomar := ses["sesion"], false
	if sid != "" && fileExists(transcripcion(base, sid)) {
		retomar = true
	} else {
		sid = uuid.NewString()
	}
	ses["sesion"] = sid
	guardarJSON(conf.Estado("json"), ses)

	a.casa, a.proy, a.conf = true, base, conf
	confiarCarpeta(base)
	a.orq = Orq{Nombre: "chimu-manager", Sesion: sid, Cwd: base, Propio: true}
	a.terms["orquestador"] = NuevaTerminal(comandoCasa(base, sid, retomar), base)
	a.terms["orquestador"].Rol = "orquestador"
	a.orden = []string{"orquestador"}
	a.vig = NuevoVigia(base, conf, "chimu-manager")
	a.vig.Miembros[0].Nombre = "Manager"
	go a.vig.Correr()
	a.esc.Rearmar(a.vig.Miembros, false)
	a.sel = "orquestador"
	a.terms["orquestador"].Arrancar()
	a.proyectos, a.proyListos = listarProyectos(base), a.t
	rl.SetWindowTitle("Chimu · Home")
}

// cargarProyecto: entra a un proyecto; su orquestador toma el mando y los
// roles se encienden uno por uno.
func (a *App) cargarProyecto(proy string, nuevo bool, orqFlag string) error {
	conf, err := leerConfig(proy)
	if err != nil {
		return err
	}
	if exec.Command("tmux", "has-session", "-t", "cuadrilla-"+conf.ID).Run() == nil {
		return fmt.Errorf("the %s team is open in tmux (cuadrilla-%s): close it first with «cuadrilla %s --parar»", conf.Titulo, conf.ID, conf.ID)
	}
	a.cerrarEquipo()
	a.casa, a.proy, a.conf = false, proy, conf
	a.cargarBandeja()
	recordarProyecto(proy)
	confiarCarpeta(proy) // elegir el proyecto en Chimu cuenta como «sí, confío»

	// el orquestador: el que ya tenía el proyecto, o uno propio nuevo
	ag := agentesVivos()
	var o Orq
	leerJSON(conf.Estado("orquestador.json"), &o)
	if orqFlag != "" && orqFlag != "ninguno" {
		if x := buscarAgente(ag, orqFlag); x != nil {
			o = Orq{Nombre: orqFlag, Sesion: x.SessionID, Cwd: x.Cwd}
		}
	}
	nuevoOrq := false
	if o.Sesion == "" && orqFlag != "ninguno" {
		o = Orq{Nombre: conf.ID + "-orquestador", Sesion: uuid.NewString(), Cwd: proy, Propio: true}
		nuevoOrq = true
	}
	if orqFlag == "ninguno" {
		o = Orq{}
	}
	if o.Sesion != "" {
		confiarCarpeta(o.Cwd)
		guardarJSON(conf.Estado("orquestador.json"), o)
		os.WriteFile(conf.Estado("orquestador"), []byte(o.Nombre+"\n"), 0o644)
		var argv []string
		if o.Propio {
			argv = comandoOrqProyecto(proy, conf, o, !nuevoOrq && fileExists(transcripcion(o.Cwd, o.Sesion)))
		} else {
			argv = comandoOrquestador(o)
		}
		a.terms["orquestador"] = NuevaTerminal(argv, o.Cwd)
		a.terms["orquestador"].Rol = "orquestador"
		a.orden = append(a.orden, "orquestador")
	}
	a.orq = o

	ses := map[string]string{}
	leerJSON(conf.Estado("sesiones.json"), &ses)
	for _, r := range conf.Roles {
		sid, ret := prepararSesion(proy, ses, r, nuevo)
		a.terms[r.ID] = NuevaTerminal(comandoRol(proy, conf, r, o.Nombre, sid, ret), proy)
		a.terms[r.ID].Rol = r.ID
		a.orden = append(a.orden, r.ID)
	}
	guardarJSON(conf.Estado("sesiones.json"), ses)

	a.vig = NuevoVigia(proy, conf, o.Nombre)
	go a.vig.Correr()
	a.esc.Rearmar(a.vig.Miembros, true)
	if len(a.orden) > 0 {
		a.sel = a.orden[0]
	}
	// el orquestador arranca ya, salvo que su sesión siga abierta en otra
	// terminal (entonces lo trae vigilarOrquestador cuando se cierre)
	for _, id := range a.orden {
		if id == "orquestador" && !o.Propio && buscarAgente(ag, o.Nombre) != nil {
			continue
		}
		a.terms[id].Arrancar()
	}
	rl.SetWindowTitle("Chimu · " + conf.Titulo)
	return nil
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// sumarRol enciende en vivo un rol que el orquestador ya agregó al json.
func (a *App) sumarRol(id string) error {
	if a.casa {
		return fmt.Errorf("there is no team at home: open a project first")
	}
	if _, ok := a.terms[id]; ok {
		return fmt.Errorf("«%s» is already on the team", id)
	}
	conf, err := leerConfig(a.proy)
	if err != nil {
		return err
	}
	var r *Rol
	for i := range conf.Roles {
		if conf.Roles[i].ID == id {
			r = &conf.Roles[i]
		}
	}
	if r == nil {
		return fmt.Errorf("«%s» is not in %s: add it there first", id, conf.archivo)
	}
	ses := map[string]string{}
	leerJSON(conf.Estado("sesiones.json"), &ses)
	sid, ret := prepararSesion(a.proy, ses, *r, false)
	guardarJSON(conf.Estado("sesiones.json"), ses)
	a.conf.Roles = conf.Roles
	t := NuevaTerminal(comandoRol(a.proy, conf, *r, a.orq.Nombre, sid, ret), a.proy)
	t.Rol = id
	a.terms[id] = t
	a.orden = append(a.orden, id)
	m := &Miembro{ID: r.ID, Nombre: r.Nombre, ModeloTx: r.ModeloTx, Color: colorRol(r.Color), Sesion: conf.ID + "-" + r.ID}
	a.vig.mu.Lock()
	a.vig.Miembros = append(a.vig.Miembros, m)
	a.vig.mu.Unlock()
	a.esc.Sumar(m)
	return t.Arrancar()
}

// sacarRol apaga un rol y lo quita del equipo (también del json).
func (a *App) sacarRol(id string) error {
	if id == "orquestador" {
		return fmt.Errorf("the orchestrator cannot be removed")
	}
	t, ok := a.terms[id]
	if !ok {
		return fmt.Errorf("«%s» is not on the team", id)
	}
	if t.rtW > 0 {
		rl.UnloadRenderTexture(t.rt)
	}
	go func() {
		if t.cmd != nil && t.cmd.Process != nil && t.viva.Load() {
			t.cmd.Process.Signal(syscall.SIGHUP)
		}
		time.Sleep(800 * time.Millisecond)
		t.Cerrar()
	}()
	delete(a.terms, id)
	var orden []string
	for _, x := range a.orden {
		if x != id {
			orden = append(orden, x)
		}
	}
	a.orden = orden
	if a.foco >= len(a.orden) {
		a.foco = 0
	}
	a.vig.mu.Lock()
	var ms []*Miembro
	for _, m := range a.vig.Miembros {
		if m.ID != id {
			ms = append(ms, m)
		}
	}
	a.vig.Miembros = ms
	a.vig.mu.Unlock()
	a.esc.Sacar(id)
	// fuera del json
	conf, err := leerConfig(a.proy)
	if err != nil {
		return err
	}
	var roles []Rol
	for _, r := range conf.Roles {
		if r.ID != id {
			roles = append(roles, r)
		}
	}
	conf.Roles = roles
	a.conf.Roles = roles
	b, _ := json.MarshalIndent(conf, "", "  ")
	return os.WriteFile(conf.archivo, append(b, '\n'), 0o644)
}

// ---------- órdenes desde la consola (chimu abrir, …) ----------

type orden struct {
	Cmd   string   `json:"cmd"`
	Args  []string `json:"args"`
	Quien string   `json:"quien,omitempty"` // CHIMU_ROL de la consola que dio la orden
	Cwd   string   `json:"cwd,omitempty"`   // carpeta de quien la dio: las rutas relativas salen de ahí
	resp  chan string
	fin   chan string // la respuesta de una definición (la bandeja), cuando llegue
}

// escuchar atiende el socket de control; cada orden se resuelve en el hilo
// principal (raylib) y la respuesta vuelve por el mismo socket.
func (a *App) escuchar() {
	p := rutaSocket()
	if c, err := net.Dial("unix", p); err == nil { // ¿otro Chimu abierto?
		c.Close()
		fmt.Fprintln(os.Stderr, "warning: another Chimu is already listening for commands; this one will not receive them")
		return
	}
	os.Remove(p)
	l, err := net.Listen("unix", p)
	if err != nil {
		fmt.Fprintln(os.Stderr, "could not open the command socket:", err)
		return
	}
	a.socket = l
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		go func(c net.Conn) {
			defer c.Close()
			var o orden
			if err := json.NewDecoder(bufio.NewReader(c)).Decode(&o); err != nil {
				return
			}
			o.resp = make(chan string, 1)
			o.fin = make(chan string, 1)
			a.ordenes <- o
			select {
			case r := <-o.resp:
				if r == esperarMarca { // una definición: se espera hasta que la persona responda
					r = <-o.fin
					if _, err := c.Write([]byte(r)); err != nil && !strings.HasPrefix(r, "error") {
						if n := numDef(r); n > 0 { // quien esperaba ya no está: se le escribe en la consola
							a.perdidas <- n
						}
					}
					return
				}
				c.Write([]byte(r))
			case <-time.After(15 * time.Second):
				c.Write([]byte("error: Chimu did not answer"))
			}
		}(c)
	}
}

// atenderOrdenes: se llama en cada cuadro, en el hilo principal.
func (a *App) atenderOrdenes() {
	for {
		select {
		case o := <-a.ordenes:
			o.resp <- a.ejecutar(o)
		default:
			// cambios de proyecto pedidos: un segundo después de responder,
			// para que el que dio la orden reciba la respuesta antes de apagarse
			if a.cambio != nil && a.t >= a.cambio.cuando {
				c := a.cambio
				a.cambio = nil
				if c.casa {
					a.cargarCasa()
				} else if err := a.cargarProyecto(c.proy, false, ""); err != nil {
					a.aviso, a.avisoHasta = err.Error(), a.t+8
				}
			}
			return
		}
	}
}

type cambioPendiente struct {
	casa   bool
	proy   string
	cuando float32
}

func (a *App) ejecutar(o orden) string {
	arg := ""
	if len(o.Args) > 0 {
		arg = o.Args[0]
	}
	switch o.Cmd {
	case "abrir":
		if arg == "" {
			return "error: missing the project path"
		}
		p, err := carpetaProyecto(arg)
		if err != nil {
			return "error: " + err.Error()
		}
		c, err := asegurarEquipo(p) // una carpeta sin equipo (o vacía) se abre con el orquestador solo
		if err != nil {
			return "error: " + err.Error()
		}
		a.cambio = &cambioPendiente{proy: p, cuando: a.t + 1}
		return fmt.Sprintf("Opening %s (%d roles): its orchestrator takes over.", c.Titulo, len(c.Roles))
	case "casa":
		if a.casa {
			return "Already home."
		}
		a.cambio = &cambioPendiente{casa: true, cuando: a.t + 1}
		return "Going home: the team closes and its sessions are kept."
	case "sumar":
		if err := a.sumarRol(arg); err != nil {
			return "error: " + err.Error()
		}
		return fmt.Sprintf("«%s» joins the team and starts its onboarding.", arg)
	case "sacar":
		if err := a.sacarRol(arg); err != nil {
			return "error: " + err.Error()
		}
		return fmt.Sprintf("«%s» left the team (its session is kept).", arg)
	case "reunion", "meet", "junta", "sala", "planning":
		s, err := a.convocar(o.Quien, o.Args)
		if err != nil {
			return "error: " + err.Error()
		}
		return s
	case "terminar":
		if o.Quien != "" {
			return "error: only " + perfil.Nombre + " ends the meeting (■ END)"
		}
		if a.reu == nil || a.reu.fin {
			return "error: there is no meeting going on"
		}
		a.cortar()
		return "Closing the meeting: the orchestrator writes the conclusions."
	case "pasar":
		s, err := a.decir(o.Quien, []string{"--pasa"})
		if err != nil {
			return "error: " + err.Error()
		}
		return s
	case "decir":
		s, err := a.decir(o.Quien, o.Args)
		if err != nil {
			return "error: " + err.Error()
		}
		return s
	case "elegir", "pick", "preguntar", "ask", "verificar", "verify":
		d, err := a.nuevaDefinicion(o)
		if err != nil {
			return "error: " + err.Error()
		}
		a.espera[d.N] = append(a.espera[d.N], o.fin)
		return esperarMarca
	case "esperar", "wait":
		return a.esperarDef(o)
	case "bandeja", "inbox":
		return a.listarBandeja()
	case "diag":
		return a.diag(o.Args)
	case "taller", "lab":
		return a.ordenTaller(o)
	case "estado":
		var b strings.Builder
		if a.casa {
			fmt.Fprintf(&b, "Chimu · home (%s)\n", a.proy)
		} else {
			fmt.Fprintf(&b, "Chimu · %s (%s)\n", a.conf.Titulo, a.proy)
		}
		a.vig.mu.Lock()
		for _, m := range a.vig.Miembros {
			est := map[string]string{"busy": "working", "idle": "waiting", "apagado": "off", "": "off"}[m.Estado]
			if est == "" {
				est = m.Estado
			}
			fmt.Fprintf(&b, "  %-12s %-11s %s\n", m.ID, est, m.ModeloTx)
		}
		a.vig.mu.Unlock()
		if r := a.reu; r != nil && !r.fin {
			turno := "…"
			if r.actual != nil {
				turno = r.actual.quien
			}
			fmt.Fprintf(&b, "meeting «%s»: floor: %s\n", r.tema, turno)
		} else if !a.casa {
			b.WriteString("no meeting in progress (old minutes are history; `chimu meet` starts one)\n")
		}
		if len(a.ban) > 0 {
			fmt.Fprintf(&b, "inbox: %d waiting for %s (chimu bandeja)\n", len(a.ban), perfil.Nombre)
		}
		return b.String()
	}
	return "error: unknown command «" + o.Cmd + "»"
}

// cliente: `chimu <orden> …` desde una consola habla con el Chimu abierto.
func cliente(args []string) int {
	if args[0] == "proyectos" {
		ps := listarProyectos(dirBase())
		if len(ps) == 0 {
			fmt.Printf("No projects in %s yet. Create a folder there, or give the Manager the path of an existing one.\n", dirBase())
			return 0
		}
		for _, p := range ps {
			if p.Equipo {
				nota := ""
				if p.Viejo {
					nota = " (old team format, cuadrilla.json)"
				}
				fmt.Printf("● %-24s %s — team of %d roles%s\n", p.Nombre, p.Ruta, p.Roles, nota)
			} else {
				fmt.Printf("○ %-24s %s — no team\n", p.Nombre, p.Ruta)
			}
		}
		return 0
	}
	if (args[0] == "taller" || args[0] == "lab") && len(args) > 1 && (args[1] == "env" || args[1] == "entorno") &&
		(tiene(args[2:], "--help") || tiene(args[2:], "-h")) { // el entorno tiene su propia ayuda, detallada
		fmt.Println(ayudaEntorno)
		return 0
	}
	if args[0] != "decir" && (tiene(args[1:], "--help") || tiene(args[1:], "-h")) { // chimu <comando> --help (decir: puede ser su texto)
		return imprimirAyuda(args[0])
	}
	if args[0] == "taller" || args[0] == "lab" { // la ayuda y las medidas sobre fotos no necesitan a Chimu
		if tiene(args[1:], "--help") || tiene(args[1:], "-h") || (len(args) > 1 && args[1] == "help") {
			fmt.Println(ayudaTaller)
			return 0
		}
		if len(args) > 1 && (args[1] == "measure" || args[1] == "medir" || args[1] == "compare" || args[1] == "comparar") {
			return medirCLI(args[1:])
		}
		if len(args) > 1 && (args[1] == "variants" || args[1] == "variantes") {
			return variantesCLI(args[2:])
		}
		if len(args) > 1 && (args[1] == "sheet" || args[1] == "hoja") {
			return hojaCLI(args[2:])
		}
	}
	c, err := net.DialTimeout("unix", rutaSocket(), 2*time.Second)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Chimu is not open (start it with «chimu»).")
		return 1
	}
	defer c.Close()
	cwd, _ := os.Getwd()
	o := orden{Cmd: args[0], Args: args[1:], Quien: os.Getenv("CHIMU_ROL"), Cwd: cwd}
	if o.Cmd == "decir" && soloBanderas(o.Args) { // el texto viene por la entrada estándar
		if st, _ := os.Stdin.Stat(); st.Mode()&os.ModeCharDevice == 0 {
			b, _ := io.ReadAll(os.Stdin)
			o.Args = append([]string{strings.TrimSpace(string(b))}, o.Args...)
		}
	}
	json.NewEncoder(c).Encode(o)
	c.(*net.UnixConn).CloseWrite()
	b, _ := bufio.NewReader(c).ReadString(0)
	if b == "" && (ordenesBandeja[o.Cmd] || o.Cmd == "esperar" || o.Cmd == "wait") {
		b = "error: Chimu closed the connection before the answer. Check with «chimu bandeja» and wait again with «chimu esperar <N>»."
	}
	fmt.Println(strings.TrimRight(b, "\n"))
	if strings.HasPrefix(b, "error") {
		return 1
	}
	return 0
}

var ordenesCliente = map[string]bool{"abrir": true, "casa": true, "sumar": true, "sacar": true, "estado": true, "proyectos": true, "reunion": true, "meet": true, "junta": true, "sala": true, "planning": true, "decir": true, "pasar": true, "terminar": true,
	"elegir": true, "pick": true, "preguntar": true, "ask": true, "verificar": true, "verify": true, "esperar": true, "wait": true, "bandeja": true, "inbox": true, "diag": true, "taller": true, "lab": true}

// numDef: el número de def de una respuesta («… answered def 7 …»).
func numDef(r string) int {
	if i := strings.Index(r, " def "); i >= 0 {
		n, _ := strconv.Atoi(strings.Fields(r[i+5:])[0])
		return n
	}
	return 0
}

// soloBanderas: decir sin texto (solo "--a id" o "-"): se lee de la entrada.
func soloBanderas(args []string) bool {
	for i := 0; i < len(args); i++ {
		if args[i] == "--a" {
			i++
			continue
		}
		if args[i] != "-" {
			return false
		}
	}
	return true
}

// ---------- la casa en pantalla ----------

// panelProyectos: el listado; clic en uno con equipo entra, en uno sin
// equipo le pide al orquestador de la casa que haga la inducción.
func (a *App) panelProyectos(r rl.Rectangle) {
	if a.t-a.proyListos > 3 {
		a.proyectos, a.proyListos = listarProyectos(dirBase()), a.t
	}
	in := panel(a.fUI, r.X, r.Y, r.Width, r.Height, "PROJECTS // "+mayus(dirBase()), rl.Color{255, 159, 67, 255}, a.t)
	f := a.fUIc
	lh := float32(f.Tam) + 10
	mp := rl.GetMousePosition()
	clic := rl.IsMouseButtonPressed(rl.MouseButtonLeft) && rl.CheckCollisionPointRec(mp, in)
	if rl.CheckCollisionPointRec(mp, in) {
		a.proyDesp -= rl.GetMouseWheelMove() * lh * 2
	}
	alto := float32(len(a.proyectos)) * lh
	a.proyDesp = float32(clampF(float64(a.proyDesp), 0, float64(max(0, alto-in.Height))))
	if len(a.proyectos) == 0 {
		for i, l := range []string{"No projects yet.", "Ask the Manager to create one,", "or give it the path of an existing folder."} {
			f.Texto(l, in.X+in.Width/2-f.Medir(l)/2, in.Y+in.Height/2-lh+float32(i)*lh, tenue)
		}
		return
	}
	rl.BeginScissorMode(int32(in.X), int32(in.Y), int32(in.Width), int32(in.Height))
	y := in.Y - a.proyDesp
	for _, p := range a.proyectos {
		fila := rl.Rectangle{X: in.X, Y: y, Width: in.Width, Height: lh - 2}
		enc := rl.CheckCollisionPointRec(mp, fila) && rl.CheckCollisionPointRec(mp, in)
		if enc {
			rl.DrawRectangleRec(fila, rl.Color{255, 0, 64, 40})
		}
		ic, col := "○", tenue
		det := "no team · click: set up"
		if p.Vacia {
			det = "empty · click: open"
		}
		if p.Equipo {
			ic, col = "●", rl.Color{255, 159, 67, 255}
			det = fmt.Sprintf("%d roles · click: open", p.Roles)
		}
		f.Texto(ic+" "+p.Nombre, in.X+8, y+5, map[bool]rl.Color{true: textoUI, false: col}[p.Equipo])
		dw := f.Medir(det)
		f.Texto(det, in.X+in.Width-dw-8, y+5, col)
		if enc && clic {
			a.elegirProyecto(p)
		}
		y += lh
	}
	rl.EndScissorMode()
}

func clampF(x, lo, hi float64) float64 {
	if x < lo {
		return lo
	}
	if x > hi {
		return hi
	}
	return x
}

func (a *App) elegirProyecto(p InfoProyecto) {
	if p.Vacia { // una carpeta vacía ya es un proyecto: el orquestador solo
		if _, err := asegurarEquipo(p.Ruta); err == nil {
			p.Equipo = true
		}
	}
	if p.Equipo {
		a.cambio = &cambioPendiente{proy: p.Ruta, cuando: a.t}
		return
	}
	t := a.terms["orquestador"]
	if t == nil || !t.viva.Load() {
		return
	}
	t.Pegar(personalizar(fmt.Sprintf("Quiero convertir «%s» en proyecto de Chimu: hacé la inducción.", p.Ruta)))
	t.enviar(ultraviolet.KeyPressEvent{Code: ultraviolet.KeyEnter})
	a.enfocar("orquestador")
}

// botonCasa: en un proyecto, vuelve a la casa.
func (a *App) botonCasa(x, y float32) float32 {
	s := "◀ HOME"
	w := a.fUI.Medir(s) + 24
	r := rl.Rectangle{X: x, Y: y, Width: w, Height: 30}
	enc := rl.CheckCollisionPointRec(rl.GetMousePosition(), r)
	fondo := rl.Color{40, 0, 16, 220}
	if enc {
		fondo = rl.Color{110, 0, 36, 240}
	}
	chaflan(r.X, r.Y, r.Width, r.Height, 6, fondo, rojoNeon)
	a.fUI.Texto(s, r.X+12, r.Y+5, textoUI)
	if enc && rl.IsMouseButtonPressed(rl.MouseButtonLeft) && a.cambio == nil {
		a.cambio = &cambioPendiente{casa: true, cuando: a.t}
	}
	return w
}
