package main

// Chimu (チーム): el equipo de Claude de un proyecto, en una sola ventana.
//
//   chimu <proyecto> [--nuevo] [--orquestador NOMBRE] [--forzar]
//
// Cada rol corre su sesión de Claude adentro de la app; la escena muestra a
// cada agente como una entidad de energía que reacciona a lo que hace.

import (
	"fmt"
	"math"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	ultraviolet "github.com/charmbracelet/ultraviolet"
	rl "github.com/gen2brain/raylib-go/raylib"
)

type App struct {
	proy    string
	conf    *Config
	vig     *Vigia
	esc     *Escena
	terms   map[string]*Terminal
	orden   []string // ids de roles con terminal, en orden
	foco    int
	mosaico bool
	sel     string
	// fuentes
	fT, fTb, fTm, fTmb *Fuente // terminal (grande y de mosaico)
	fUI, fUIc, fTit    *Fuente
	// áreas de este cuadro
	areaEsc  rl.Rectangle
	areaTerm map[string]rl.Rectangle
	arrastre *struct {
		id     string
		x0, y0 int
		prog   bool
	}
	escDrag    *rl.Vector2
	escMovio   bool
	orq        Orq
	opc        Opciones
	opcAbierta bool
	orqFuera   float32 // segundos que el orquestador lleva cerrado afuera
	t          float32
	// Chimu: la casa, los proyectos y las órdenes
	casa         bool
	proyectos    []InfoProyecto
	proyListos   float32
	proyDesp     float32
	cambio       *cambioPendiente
	ordenes      chan orden
	socket       net.Listener
	reu          *Reunion
	vistaReu     bool   // la pantalla de reunión (si no, las consolas)
	gotas        []gota // lluvia de datos de la sala
	gotasEntrada []gota
	aviso        string
	avisoHasta   float32
	// la bandeja: lo que la persona tiene que verificar
	ban        []*Definicion
	vistaBan   bool
	banSel     int
	banDesp    float32
	banNota    string // clave del grupo cuya nota se está escribiendo
	visor      *visor
	espera     map[int][]chan string // def → órdenes que esperan la respuesta
	perdidas   chan int              // respuestas que no llegaron (la orden se cortó)
	resueltas  map[int]resuelta
	texs       map[string]textura
	voz        *voz // lo que suena en la bandeja (sonido.go)
	sonando    string
	recorte    rl.Rectangle // área visible para los clics de este panel
	clicTomado bool
	fotoPend   string // diagnóstico: `chimu diag foto X.png` guarda el próximo cuadro
	// el taller (⬡ SHADER LAB): el editor de shaders (taller.go)
	tal        *Taller
	vistaTal   bool
	talModulo  string // el módulo jME que se eligió en el taller
	barraCorta bool   // la barra de arriba, en corto (ventana angosta)
}

func valor(args []string, flag string) string {
	for i, a := range args {
		if a == flag && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func tiene(args []string, flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

func main() {
	args := os.Args[1:]
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Println("usage: chimu                       opens home: the Manager and your projects")
		fmt.Println("       chimu <project> [--nuevo]   opens a project directly")
		fmt.Println("       chimu proyectos | estado | abrir <path> | casa | sumar <role> | sacar <role>")
		fmt.Println("       chimu meet [\"topic\"] [--con id,id] [--rondas N]   team meeting, right away (same as: reunion, junta, sala, planning)")
		fmt.Println("       chimu decir \"…\" [--a id]  |  chimu pasar          speak, or pass, in the meeting when you have the floor")
		fmt.Println("       chimu elegir <opciones.json> | preguntar \"…\" | verificar \"…\"   ask the person (waits for the answer; chimu elegir --help)")
		fmt.Println("       chimu esperar <N> | bandeja                                 wait again for def N · what is waiting in the inbox")
		fmt.Println("       chimu taller [orden …]                                      the shader lab by command (chimu taller --help)")
		return
	}
	if len(args) > 0 && args[0] == "--sonda" { // diagnóstico: chimu --sonda <dir> <texto> <programa...>
		sonda(args[1], args[3:], args[2])
		return
	}
	if len(args) > 0 && ordenesCliente[args[0]] {
		os.Exit(cliente(args))
	}
	proy := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		p, err := carpetaProyecto(args[0])
		if err == nil {
			_, err = leerConfig(p)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		proy = p
	}
	prueba := tiene(args, "--autoprueba")
	foto := valor(args, "--foto-reunion")

	a := &App{terms: map[string]*Terminal{}, areaTerm: map[string]rl.Rectangle{}, ordenes: make(chan orden, 8),
		espera: map[int][]chan string{}, perdidas: make(chan int, 16), resueltas: map[int]resuelta{}, texs: map[string]textura{}}
	rl.SetConfigFlags(rl.FlagWindowResizable | rl.FlagMsaa4xHint | rl.FlagVsyncHint | rl.FlagWindowHighdpi)
	rl.SetTraceLogLevel(rl.LogError)
	rl.InitWindow(1600, 960, "Chimu")
	rl.SetExitKey(0)
	rl.MaximizeWindow()
	rl.SetTargetFPS(60)

	a.opc = cargarOpciones()
	a.aplicarOpciones()
	a.fUI, a.fUIc, a.fTit = fuenteMono(20, true), fuenteMono(18, false), fuenteMono(30, true)
	// en pantallas anchas arranca en mosaico: un Claude de 250 columnas no se lee
	a.mosaico = rl.GetMonitorWidth(rl.GetCurrentMonitor()) >= 2560
	a.esc = NuevaEscena(nil)
	if proy == "" {
		a.cargarCasa()
	} else if err := a.cargarProyecto(proy, tiene(args, "--nuevo"), valor(args, "--orquestador")); err != nil {
		fmt.Fprintln(os.Stderr, err)
		rl.CloseWindow()
		os.Exit(1)
	}
	if tiene(args, "--simular") {
		go a.vig.Simular()
	}
	if !prueba { // la autoprueba no toma el socket de órdenes
		go a.escuchar()
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	salir := false
	go func() { <-sig; salir = true }()

	inicio := time.Now()
	cuadros := 0
	for !rl.WindowShouldClose() && !salir {
		a.cuadro()
		cuadros++
		if prueba && a.autoprueba(time.Since(inicio), cuadros) {
			break
		}
		if foto != "" && a.fotoReunion(time.Since(inicio), foto) {
			break
		}
	}
	a.interrumpirReunion("se cerró Chimu")
	a.cerrarBandeja("Chimu closed")
	a.cerrarTaller()
	if a.socket != nil {
		a.socket.Close()
		os.Remove(rutaSocket())
	}
	for _, t := range a.terms {
		if t.cmd != nil && t.cmd.Process != nil && t.viva.Load() {
			t.cmd.Process.Signal(syscall.SIGHUP)
		}
	}
	time.Sleep(600 * time.Millisecond)
	for _, t := range a.terms {
		t.Cerrar()
	}
	rl.CloseWindow()
}

func (a *App) termFoco() *Terminal {
	if a.foco < 0 || a.foco >= len(a.orden) {
		return nil
	}
	return a.terms[a.orden[a.foco]]
}

func (a *App) enfocar(id string) {
	for i, x := range a.orden {
		if x == id {
			a.foco = i
		}
	}
	a.sel = id
}

func (a *App) cuadro() {
	dt := rl.GetFrameTime()
	a.t += dt
	a.atenderOrdenes()
	a.atenderPerdidas()
	a.pasoSonido()
	a.pasoReunion()
	a.pasoTaller(dt)
	for _, f := range []*Fuente{a.fT, a.fTb, a.fTm, a.fTmb, a.fUI, a.fUIc, a.fTit} {
		f.Actualizar()
	}
	W, H := float32(rl.GetScreenWidth()), float32(rl.GetScreenHeight())

	// estado del equipo
	a.vig.mu.Lock()
	evs := append([]Evento(nil), a.vig.Eventos...)
	peds := append([]Pedido(nil), a.vig.Pedidos...)
	git := append([]string(nil), a.vig.Git...)
	for _, m := range a.vig.Miembros {
		if t, ok := a.terms[m.ID]; ok && m.Estado == "apagado" && t.viva.Load() && !a.vig.sim {
			m.Estado = "idle"
		}
	}
	a.vig.mu.Unlock()
	a.vigilarOrquestador(dt)
	for _, e := range a.vig.Nuevos() {
		a.esc.Reaccionar(e)
	}
	habla := map[string]float32{}
	for id, t := range a.terms {
		b := t.Actividad()
		if b > 0 {
			habla[id] = float32(math.Min(1, float64(b)/600))
		}
	}
	a.esc.Actualizar(dt, habla)

	// disposición
	top, pie := float32(52), float32(30)
	izq := float32(math.Max(480, math.Min(float64(W)*0.36, 760)))
	m := float32(14)
	altoCuerpo := H - top - pie
	altoEsc := float32(math.Floor(float64(altoCuerpo * 0.56)))
	a.areaEsc = rl.Rectangle{X: m, Y: top + m, Width: izq - m, Height: altoEsc - m}
	restoY := top + altoEsc + m
	restoH := H - pie - restoY - m
	areaResto := rl.Rectangle{X: m, Y: restoY, Width: izq - m, Height: restoH}
	areaSen := rl.Rectangle{X: m, Y: restoY, Width: izq - m, Height: restoH*0.58 - m/2}
	areaPed := rl.Rectangle{X: m, Y: restoY + restoH*0.58 + m/2, Width: izq - m, Height: restoH*0.42 - m/2}
	areaDer := rl.Rectangle{X: izq + m, Y: top + m, Width: W - izq - 2*m, Height: altoCuerpo - m*2}

	if a.vistaBan && !a.casa {
		a.entradaBandeja()
	}
	if a.vistaBan && !a.casa {
		rl.BeginDrawing()
		fondo(int32(W), int32(H), a.t)
		a.barraSuperior(W, top, evs)
		a.cuadroBandeja(W, H, top, pie)
		a.pie(W, H, pie, git)
		if a.visor != nil {
			a.dibujarVisor(W, H)
		}
		if a.aviso != "" && a.t < a.avisoHasta && a.visor == nil {
			w := a.fUI.Medir(a.aviso) + 40
			chaflan(W/2-w/2, top+20, w, 40, 8, rl.Color{40, 0, 12, 240}, rojoNeon)
			a.fUI.Texto(a.aviso, W/2-w/2+20, top+30, textoUI)
		}
		a.finCuadro()
		return
	}

	if a.vistaTal && !a.casa {
		a.entradaTaller()
	}
	if a.vistaTal && !a.casa {
		rl.BeginDrawing()
		fondo(int32(W), int32(H), a.t)
		a.barraSuperior(W, top, evs)
		a.cuadroTaller(W, H, top, pie)
		a.pie(W, H, pie, git)
		if a.aviso != "" && a.t < a.avisoHasta {
			w := a.fUI.Medir(a.aviso) + 40
			chaflan(W/2-w/2, top+20, w, 40, 8, rl.Color{40, 0, 12, 240}, rojoNeon)
			a.fUI.Texto(a.aviso, W/2-w/2+20, top+30, textoUI)
		}
		a.finCuadro()
		return
	}

	enReunion := a.reu != nil && a.vistaReu
	if enReunion {
		a.entradaReunion()
	} else {
		a.entrada(areaDer)
	}

	rl.BeginDrawing()
	fondo(int32(W), int32(H), a.t)
	a.barraSuperior(W, top, evs)
	if enReunion {
		a.cuadroReunion(W, H, top, pie)
		a.pie(W, H, pie, git)
		if a.aviso != "" && a.t < a.avisoHasta {
			w := a.fUI.Medir(a.aviso) + 40
			chaflan(W/2-w/2, top+20, w, 40, 8, rl.Color{40, 0, 12, 240}, rojoNeon)
			a.fUI.Texto(a.aviso, W/2-w/2+20, top+30, textoUI)
		}
		if a.opcAbierta {
			a.panelOpciones(W, H)
		}
		a.finCuadro()
		return
	}

	// escena
	tituloNucleo := "CORE // " + mayus(a.conf.Titulo)
	if a.casa {
		tituloNucleo = "CORE // HOME"
	}
	in := panel(a.fUI, a.areaEsc.X, a.areaEsc.Y, a.areaEsc.Width, a.areaEsc.Height, tituloNucleo, rojoNeon, a.t)
	tex := a.esc.Dibujar(int32(in.Width), int32(in.Height+10), a.sel, a.fUI, a.fUIc)
	rl.DrawTexturePro(tex, rl.Rectangle{Width: float32(tex.Width), Height: -float32(tex.Height)},
		rl.Rectangle{X: in.X, Y: in.Y - 4, Width: in.Width, Height: in.Height + 10}, rl.Vector2{}, 0, rl.White)
	a.areaEsc = rl.Rectangle{X: in.X, Y: in.Y - 4, Width: in.Width, Height: in.Height + 10}

	if a.casa {
		a.panelProyectos(areaResto)
	} else {
		a.senales(areaSen, evs)
		a.pedidos(areaPed, peds)
	}
	a.terminales(areaDer)
	a.pie(W, H, pie, git)
	if a.aviso != "" && a.t < a.avisoHasta {
		w := a.fUI.Medir(a.aviso) + 40
		chaflan(W/2-w/2, top+20, w, 40, 8, rl.Color{40, 0, 12, 240}, rojoNeon)
		a.fUI.Texto(a.aviso, W/2-w/2+20, top+30, textoUI)
	}
	if a.opcAbierta {
		a.panelOpciones(W, H)
	}
	a.finCuadro()
}

func (a *App) barraSuperior(W, h float32, evs []Evento) {
	rl.DrawRectangle(0, 0, int32(W), int32(h), rl.Color{8, 0, 6, 255})
	rl.DrawRectangle(0, int32(h-2), int32(W), 2, rojoNeon)
	rl.DrawRectangleGradientH(0, int32(h-2), int32(W/2), 2, cianNeon, rojoNeon)
	x := float32(18)
	a.barraCorta = W < 1280 // ventana angosta (p. ej. media pantalla): todo en corto
	logo := "◢◤ CHIMU チーム"
	if a.barraCorta {
		logo = "◢◤ CHIMU"
	}
	// logo con glitch
	g := float32(0)
	if math.Mod(float64(a.t), 4.2) < 0.12 {
		g = 3
	}
	a.fTit.Texto(logo, x+g, 13, rl.Color{0, 240, 255, 160})
	x += a.fTit.Texto(logo, x, 13, rojoNeon) + 18
	if a.casa {
		a.fUI.Texto("//  HOME", x, 19, textoUI)
	} else {
		x += a.botonCasa(x, 11) + 16
		if !a.barraCorta {
			x += a.fUI.Texto("//  "+mayus(a.conf.Titulo), x, 19, textoUI) + 24
		}
		x += a.botonReunion(x, 11) + 12
		x += a.botonBandeja(x, 11) + 12
		x += a.botonTaller(x, 11) + 24
	}
	// contadores
	trab, linea := 0, 0
	for _, m := range a.vig.Miembros {
		if m.Estado == "busy" {
			trab++
		}
		if m.Estado != "apagado" && m.Estado != "" {
			linea++
		}
	}
	s := fmt.Sprintf("%d ONLINE  ·  %d WORKING", linea, trab)
	hora := time.Now().Format("15:04:05")
	hx := W - a.fTit.Medir(hora) - 20
	a.fTit.Texto(hora, hx, 13, textoUI)
	ox := hx - 24 - a.botonOpciones(hx-24, 11)
	cx := float32(math.Max(float64(W/2-a.fUI.Medir(s)/2), float64(x))) // sin pisar los botones
	if cx+a.fUI.Medir(s) < ox-16 {
		a.fUI.Texto(s, cx, 19, cianNeon)
	}
}

func (a *App) pie(W, H, h float32, git []string) {
	y := H - h
	rl.DrawRectangle(0, int32(y), int32(W), int32(h), rl.Color{8, 0, 6, 255})
	rl.DrawRectangle(0, int32(y), int32(W), 1, rl.Color{255, 0, 64, 120})
	ay := "ALT+1…9 AGENT   ALT+G GRID   ALT+T SHADER LAB   CTRL+SHIFT+V PASTE   DRAG: COPY   WHEEL: SCROLLBACK   ALT+O OPTIONS   F11 FULLSCREEN"
	libre := W - 16 - a.fUIc.Texto(ay, 16, y+8, tenue) - 40
	if len(git) > 0 {
		s := "⎇ " + git[0]
		if a.fUIc.Medir(s) > libre { // que no pise la ayuda: se corta con «…»
			r := []rune(s)
			for len(r) > 4 && a.fUIc.Medir(string(r)+"…") > libre {
				r = r[:len(r)-1]
			}
			s = string(r) + "…"
		}
		a.fUIc.Texto(s, W-a.fUIc.Medir(s)-16, y+8, rl.Color{255, 159, 67, 220})
	}
}

func (a *App) nombreDe(id string) (string, rl.Color) {
	for _, m := range a.vig.Miembros {
		if m.ID == id {
			return mayus(m.Nombre), colorDe(m.Color, 255)
		}
	}
	return mayus(id), textoUI
}

func (a *App) senales(r rl.Rectangle, evs []Evento) {
	in := panel(a.fUI, r.X, r.Y, r.Width, r.Height, "SIGNALS", cianNeon, a.t)
	f := a.fUIc
	lh := float32(f.Tam) + 4
	y := in.Y + in.Height
	rl.BeginScissorMode(int32(in.X), int32(in.Y), int32(in.Width), int32(in.Height))
	for i := len(evs) - 1; i >= 0 && y > in.Y; i-- {
		e := evs[i]
		if e.Tipo == "texto" && e.Quien != "orquestador" {
			// los textos de los roles hacen ruido: se muestran solo herramientas y mensajes
		}
		nom, col := a.nombreDe(e.Quien)
		cab := e.Cuando.Local().Format("15:04") + " " + nom
		cuerpo := ""
		switch e.Tipo {
		case "mensaje":
			dn, _ := a.nombreDe(e.Para)
			if e.Para == "" {
				dn = "?"
			}
			cuerpo = "✉ → " + dn + ": " + e.Detalle
		case "herramienta":
			cuerpo = iconoHerr(e.Herr) + " " + e.Herr
			if e.Detalle != "" {
				cuerpo += ": " + e.Detalle
			}
		default:
			cuerpo = "› " + e.Detalle
		}
		ancho := in.Width - f.Medir(cab) - 10
		lineas := acomodar(f, cuerpo, ancho)
		if len(lineas) > 4 {
			lineas = append(lineas[:3], lineas[3]+" …")
		}
		alto := lh * float32(len(lineas))
		y -= alto + 3
		f.Texto(e.Cuando.Local().Format("15:04"), in.X, y, tenue)
		f.Texto(nom, in.X+f.Medir("00:00 "), y, col)
		cc := textoUI
		if e.Tipo == "mensaje" {
			cc = rl.Color{255, 230, 150, 255}
		}
		for k, l := range lineas {
			f.Texto(l, in.X+f.Medir(cab)+10, y+float32(k)*lh, cc)
		}
	}
	rl.EndScissorMode()
}

func estadoUltimo(e string) string {
	l := strings.ToLower(e)
	claves := []string{"abierto", "en curso", "para verificar", "verificado", "con errores", "hecho", "trabado", "suspendido"}
	mejor, pos := "", -1
	for _, k := range claves {
		if i := strings.LastIndex(l, k); i > pos {
			// "para verificar" contiene "verificar", no "verificado": sin choque
			mejor, pos = k, i
		}
	}
	if mejor == "" {
		return e
	}
	return mejor
}

func (a *App) pedidos(r rl.Rectangle, ps []Pedido) {
	in := panel(a.fUI, r.X, r.Y, r.Width, r.Height, "REQUESTS", rl.Color{255, 159, 67, 255}, a.t)
	f := a.fUIc
	lh := float32(f.Tam) + 4
	y := in.Y
	rl.BeginScissorMode(int32(in.X), int32(in.Y), int32(in.Width), int32(in.Height))
	// los abiertos primero, después los últimos hechos
	var orden []Pedido
	for i := len(ps) - 1; i >= 0; i-- {
		if estadoUltimo(ps[i].Estado) != "hecho" {
			orden = append(orden, ps[i])
		}
	}
	for i := len(ps) - 1; i >= 0; i-- {
		if estadoUltimo(ps[i].Estado) == "hecho" {
			orden = append(orden, ps[i])
		}
	}
	for _, p := range orden {
		if y > in.Y+in.Height {
			break
		}
		est := estadoUltimo(p.Estado)
		col, ic := colorEstadoPedido(est)
		cab := ic + " " + p.N + " "
		f.Texto(cab, in.X, y, col)
		que := strings.ReplaceAll(strings.ReplaceAll(p.Que, "**", ""), "`", "")
		lineas := acomodar(f, que+"  ["+mayus(est)+"]", in.Width-f.Medir(cab))
		if len(lineas) > 3 {
			lineas = append(lineas[:2], lineas[2]+" …")
		}
		for k, l := range lineas {
			c := textoUI
			if est == "hecho" {
				c = tenue
			}
			f.Texto(l, in.X+f.Medir(cab), y+float32(k)*lh, c)
		}
		y += lh*float32(len(lineas)) + 4
	}
	rl.EndScissorMode()
}

func (a *App) colorRolID(id string) rl.Color {
	_, c := a.nombreDe(id)
	return c
}

func (a *App) terminales(r rl.Rectangle) {
	a.areaTerm = map[string]rl.Rectangle{}
	if len(a.orden) == 0 {
		return
	}
	// pestañas
	x := r.X
	for i, id := range a.orden {
		nom, col := a.nombreDe(id)
		est := ""
		for _, m := range a.vig.Miembros {
			if m.ID == id {
				est = m.Estado
			}
		}
		punto := "○"
		if est == "busy" {
			punto = string("◐◓◑◒"[int(a.t*6)%4*3 : int(a.t*6)%4*3+3])
		} else if est == "idle" {
			punto = "●"
		}
		s := fmt.Sprintf("%d %s %s", i+1, punto, nom)
		w := a.fUI.Medir(s) + 28
		activa := i == a.foco
		fondo := rl.Color{col.R / 8, col.G / 8, col.B / 8, 255}
		borde := rl.Color{col.R, col.G, col.B, 110}
		if activa {
			fondo = rl.Color{col.R / 3, col.G / 3, col.B / 3, 255}
			borde = col
		}
		chaflan(x, r.Y, w, 30, 8, fondo, borde)
		c := col
		if !activa {
			c = rl.Color{col.R, col.G, col.B, 170}
		}
		a.fUI.Texto(s, x+14, r.Y+5, c)
		if rl.IsMouseButtonPressed(rl.MouseButtonLeft) && rl.CheckCollisionPointRec(rl.GetMousePosition(), rl.Rectangle{X: x, Y: r.Y, Width: w, Height: 30}) {
			a.enfocar(id)
		}
		x += w + 8
	}
	modo := "◫ GRID"
	if a.mosaico {
		modo = "▣ SINGLE"
	}
	mw := a.fUI.Medir(modo) + 24
	mr := rl.Rectangle{X: r.X + r.Width - mw, Y: r.Y, Width: mw, Height: 30}
	chaflan(mr.X, mr.Y, mr.Width, mr.Height, 8, rl.Color{0, 30, 36, 255}, cianNeon)
	a.fUI.Texto(modo, mr.X+12, r.Y+5, cianNeon)
	if rl.IsMouseButtonPressed(rl.MouseButtonLeft) && rl.CheckCollisionPointRec(rl.GetMousePosition(), mr) {
		a.mosaico = !a.mosaico
	}

	area := rl.Rectangle{X: r.X, Y: r.Y + 44, Width: r.Width, Height: r.Height - 44}
	if !a.mosaico {
		a.dibujarTerm(a.orden[a.foco], area, a.fT, a.fTb, true)
		return
	}
	n := len(a.orden)
	cols := int(math.Ceil(math.Sqrt(float64(n))))
	filas := (n + cols - 1) / cols
	gw := (area.Width - float32(cols-1)*12) / float32(cols)
	gh := (area.Height - float32(filas-1)*16) / float32(filas)
	for i, id := range a.orden {
		cx := area.X + float32(i%cols)*(gw+12)
		cy := area.Y + float32(i/cols)*(gh+16)
		a.dibujarTerm(id, rl.Rectangle{X: cx, Y: cy, Width: gw, Height: gh}, a.fTm, a.fTmb, i == a.foco)
	}
}

func (a *App) dibujarTerm(id string, r rl.Rectangle, f, fb *Fuente, foco bool) {
	t := a.terms[id]
	nom, col := a.nombreDe(id)
	tit := nom // solo el puesto: el título de la sesión («zerocore-orquestador») era largo y repetía el proyecto
	ac := col
	if !foco {
		ac = rl.Color{col.R, col.G, col.B, 120}
	}
	in := panel(a.fUI, r.X, r.Y, r.Width, r.Height, tit, ac, a.t)
	t.Ajustar(f, in.Width, in.Height)
	a.areaTerm[id] = in
	t.Dibujar(f, fb, in.X, in.Y, foco, col)
}

// ---------- entrada ----------

var teclasEspeciales = map[int32]rune{
	rl.KeyEnter: ultraviolet.KeyEnter, rl.KeyKpEnter: ultraviolet.KeyEnter, rl.KeyBackspace: ultraviolet.KeyBackspace,
	rl.KeyTab: ultraviolet.KeyTab, rl.KeyEscape: ultraviolet.KeyEscape, rl.KeyUp: ultraviolet.KeyUp,
	rl.KeyDown: ultraviolet.KeyDown, rl.KeyLeft: ultraviolet.KeyLeft, rl.KeyRight: ultraviolet.KeyRight,
	rl.KeyHome: ultraviolet.KeyHome, rl.KeyEnd: ultraviolet.KeyEnd, rl.KeyPageUp: ultraviolet.KeyPgUp,
	rl.KeyPageDown: ultraviolet.KeyPgDown, rl.KeyDelete: ultraviolet.KeyDelete, rl.KeyInsert: ultraviolet.KeyInsert,
	rl.KeyF1: ultraviolet.KeyF1, rl.KeyF2: ultraviolet.KeyF2, rl.KeyF3: ultraviolet.KeyF3, rl.KeyF4: ultraviolet.KeyF4,
	rl.KeyF5: ultraviolet.KeyF5, rl.KeyF6: ultraviolet.KeyF6, rl.KeyF7: ultraviolet.KeyF7, rl.KeyF8: ultraviolet.KeyF8,
	rl.KeyF9: ultraviolet.KeyF9, rl.KeyF10: ultraviolet.KeyF10, rl.KeyF12: ultraviolet.KeyF12,
}

// pulsada: la tecla recién apretada, o mantenida (repite sola: 0,4 s de
// espera y después 30 por segundo), sin depender de la repetición del sistema.
var teclaDesde = map[int32]float64{}

func pulsada(k int32) bool {
	ahora := rl.GetTime()
	if rl.IsKeyPressed(k) {
		teclaDesde[k] = ahora
		return true
	}
	if !rl.IsKeyDown(k) {
		delete(teclaDesde, k)
		return false
	}
	t0, ok := teclaDesde[k]
	if !ok {
		return false
	}
	if ahora-t0 < 0.4 {
		return false
	}
	teclaDesde[k] = ahora - 0.4 + 1.0/30 // la próxima, en 1/30 s
	return true
}

// entradaReunion: en la pantalla de reunión, el teclado es del chat.
func (a *App) entradaReunion() {
	alt := rl.IsKeyDown(rl.KeyLeftAlt) // solo el Alt izquierdo: AltGr (derecho) escribe @, #, [, ] según el teclado
	if rl.IsKeyPressed(rl.KeyF11) {
		rl.ToggleBorderlessWindowed()
	}
	if alt && rl.IsKeyPressed(rl.KeyO) {
		a.opcAbierta = !a.opcAbierta
	}
	if a.opcAbierta {
		if rl.IsKeyPressed(rl.KeyEscape) {
			a.opcAbierta = false
		}
		for rl.GetCharPressed() != 0 {
		}
		return
	}
	if alt {
		if rl.IsKeyPressed(rl.KeyM) {
			a.vistaReu = false
		}
		if rl.IsKeyPressed(rl.KeyI) {
			a.alternarBandeja()
		}
		if rl.IsKeyPressed(rl.KeyT) {
			a.alternarTaller()
		}
		for rl.GetCharPressed() != 0 {
		}
		return
	}
	if !a.teclearChat() {
		for rl.GetCharPressed() != 0 {
		}
	}
}

func (a *App) entrada(areaDer rl.Rectangle) {
	ctrl := rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl)
	shift := rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift)
	alt := rl.IsKeyDown(rl.KeyLeftAlt) // solo el Alt izquierdo: AltGr (derecho) escribe @, #, [, ] según el teclado
	t := a.termFoco()

	// atajos de la app
	if rl.IsKeyPressed(rl.KeyF11) {
		rl.ToggleBorderlessWindowed()
	}
	if alt && rl.IsKeyPressed(rl.KeyO) {
		a.opcAbierta = !a.opcAbierta
	}
	if a.opcAbierta { // con el panel abierto, nada va a las consolas
		if rl.IsKeyPressed(rl.KeyEscape) {
			a.opcAbierta = false
		}
		for rl.GetCharPressed() != 0 {
		}
		return
	}
	if alt {
		for i := 0; i < 9 && i < len(a.orden); i++ {
			if rl.IsKeyPressed(rl.KeyOne + int32(i)) {
				a.enfocar(a.orden[i])
			}
		}
		if rl.IsKeyPressed(rl.KeyG) {
			a.mosaico = !a.mosaico
		}
	}
	if a.reu != nil && alt && rl.IsKeyPressed(rl.KeyM) {
		a.vistaReu = true
	}
	if alt && rl.IsKeyPressed(rl.KeyI) {
		a.alternarBandeja()
	}
	if alt && rl.IsKeyPressed(rl.KeyT) && !a.casa {
		a.alternarTaller()
	}
	if a.teclearChat() { // turno de la persona en la reunión: el teclado va a su chat
		return
	}
	a.teclearTerminal(t, alt, ctrl, shift)

	// foco: solo la terminal elegida, y solo si la ventana tiene el foco
	vent := rl.IsWindowFocused()
	for i, id := range a.orden {
		a.terms[id].Enfocar(vent && i == a.foco)
	}

	mp := rl.GetMousePosition()
	rueda := rl.GetMouseWheelMove()
	a.ratonTerminales(a.areaTerm, mp, rueda, shift)

	// escena: arrastrar gira, rueda acerca, clic elige
	if rl.CheckCollisionPointRec(mp, a.areaEsc) {
		if rueda != 0 {
			a.esc.dist = float32(math.Max(6, math.Min(20, float64(a.esc.dist-rueda*0.8))))
		}
		if rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
			a.escDrag = &rl.Vector2{X: mp.X, Y: mp.Y}
			a.escMovio = false
		}
	}
	if a.escDrag != nil {
		d := rl.GetMouseDelta()
		if math.Abs(float64(mp.X-a.escDrag.X))+math.Abs(float64(mp.Y-a.escDrag.Y)) > 4 {
			a.escMovio = true
			a.esc.arrastre = true
			a.esc.angulo += d.X * 0.006
			a.esc.alto = float32(math.Max(1.5, math.Min(12, float64(a.esc.alto+d.Y*0.03))))
		}
		if rl.IsMouseButtonReleased(rl.MouseButtonLeft) {
			if !a.escMovio {
				lx, ly := mp.X-a.areaEsc.X, mp.Y-a.areaEsc.Y
				for _, en := range a.esc.Ents {
					dx, dy := lx-en.Pantalla.X, ly-en.Pantalla.Y
					if dx*dx+dy*dy < (en.RadioPant*1.3)*(en.RadioPant*1.3) {
						a.sel = en.M.ID
						if _, ok := a.terms[en.M.ID]; ok {
							a.enfocar(en.M.ID)
						}
					}
				}
			}
			a.escDrag = nil
			a.esc.arrastre = false
		}
	}
}

func clampI(x, a, b int) int {
	if x < a {
		return a
	}
	if x > b {
		return b
	}
	return x
}

// vigilarOrquestador: si el orquestador sigue abierto en otra terminal, su
// pestaña lo avisa; cuando se cierra, se retoma su sesión acá.
func (a *App) vigilarOrquestador(dt float32) {
	t, ok := a.terms["orquestador"]
	if !ok || t.viva.Load() {
		return
	}
	a.vig.mu.Lock()
	est := ""
	if m := a.vig.miembro("orquestador"); m != nil {
		est = m.Estado
	}
	a.vig.mu.Unlock()
	if est != "apagado" && est != "" {
		a.orqFuera = 0
		t.Aviso = "◢ THE ORCHESTRATOR IS OPEN IN ANOTHER TERMINAL — CLOSE IT AND IT SHOWS UP HERE"
		return
	}
	a.orqFuera += dt
	t.Aviso = "◢ BRINGING THE ORCHESTRATOR IN…"
	if a.orqFuera > 5 { // cerrado hace 5 s: se retoma su sesión
		t.Aviso = ""
		t.Arrancar()
	}
}

// teclearTerminal: el teclado va a la consola t (el texto, Ctrl+letra, las teclas especiales).
func (a *App) teclearTerminal(t *Terminal, alt, ctrl, shift bool) {
	// el texto (se descarta si hay Alt o Ctrl: son atajos)
	for {
		r := rl.GetCharPressed()
		if r == 0 {
			break
		}
		if t != nil && !alt && !ctrl {
			t.Texto(string(rune(r)))
		}
	}
	if t == nil {
		return
	}
	if ctrl && shift && rl.IsKeyPressed(rl.KeyV) {
		t.Pegar(rl.GetClipboardText())
	} else if ctrl && shift && rl.IsKeyPressed(rl.KeyC) {
		if s := t.TextoSeleccion(); s != "" {
			rl.SetClipboardText(s)
		}
	} else if ctrl && !alt {
		for k := rl.KeyA; k <= rl.KeyZ; k++ {
			if pulsada(int32(k)) && !(shift && (k == rl.KeyV || k == rl.KeyC)) {
				t.enviar(ultraviolet.KeyPressEvent{Code: rune('a' + (k - rl.KeyA)), Mod: ultraviolet.ModCtrl})
			}
		}
	}
	if shift && pulsada(rl.KeyPageUp) {
		t.Desplazar(t.rows / 2)
	} else if shift && pulsada(rl.KeyPageDown) {
		t.Desplazar(-t.rows / 2)
	} else {
		for k, code := range teclasEspeciales {
			if pulsada(k) {
				if !t.viva.Load() && code == ultraviolet.KeyEnter {
					if t.Aviso == "" { // el orquestador no se reabre a mano: lo trae vigilarOrquestador
						t.Arrancar()
					}
					continue
				}
				var mod ultraviolet.KeyMod
				if shift {
					mod |= ultraviolet.ModShift
				}
				if ctrl {
					mod |= ultraviolet.ModCtrl
				}
				if alt {
					mod |= ultraviolet.ModAlt
				}
				t.enviar(ultraviolet.KeyPressEvent{Code: code, Mod: mod})
			}
		}
	}

}

// ratonTerminales: el mouse sobre las consolas de areas: clic enfoca, rueda
// desplaza, arrastrar selecciona y copia (o va al programa, si lo pidió).
func (a *App) ratonTerminales(areas map[string]rl.Rectangle, mp rl.Vector2, rueda float32, shift bool) {
	// ratón: si el programa pidió el mouse se lo mandamos (Shift lo saltea
	// para seleccionar y copiar acá); si no, selección e historial propios.
	for id, ar := range areas {
		if !rl.CheckCollisionPointRec(mp, ar) {
			continue
		}
		tt := a.terms[id]
		cw, ch := tt.cw, tt.ch
		if cw == 0 {
			continue
		}
		cx, cy := int((mp.X-ar.X)/cw), int((mp.Y-ar.Y)/ch)
		alPrograma := tt.raton.Load() && !shift && tt.desplaz == 0
		if rueda != 0 {
			if alPrograma {
				b := ultraviolet.MouseWheelUp
				if rueda < 0 {
					b = ultraviolet.MouseWheelDown
				}
				for k := 0; k < int(math.Ceil(math.Abs(float64(rueda)))); k++ {
					tt.Raton(ultraviolet.MouseWheelEvent{X: cx, Y: cy, Button: b})
				}
			} else {
				tt.Desplazar(int(rueda * 3))
			}
		}
		if rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
			a.enfocar(id)
			a.arrastre = &struct {
				id     string
				x0, y0 int
				prog   bool
			}{id, cx, cy, alPrograma}
			if alPrograma {
				tt.Raton(ultraviolet.MouseClickEvent{X: cx, Y: cy, Button: ultraviolet.MouseLeft})
			} else {
				tt.sel = nil
				tt.sucia.Store(true)
			}
		}
	}
	if a.arrastre != nil {
		tt := a.terms[a.arrastre.id]
		ar := areas[a.arrastre.id]
		suelto := rl.IsMouseButtonReleased(rl.MouseButtonLeft)
		if tt.cw > 0 {
			cx := clampI(int((mp.X-ar.X)/tt.cw), 0, tt.cols-1)
			cy := clampI(int((mp.Y-ar.Y)/tt.ch), 0, tt.rows-1)
			if a.arrastre.prog {
				if d := rl.GetMouseDelta(); d.X != 0 || d.Y != 0 {
					tt.Raton(ultraviolet.MouseMotionEvent{X: cx, Y: cy, Button: ultraviolet.MouseLeft})
				}
				if suelto {
					tt.Raton(ultraviolet.MouseReleaseEvent{X: cx, Y: cy, Button: ultraviolet.MouseLeft})
				}
			} else {
				if cx != a.arrastre.x0 || cy != a.arrastre.y0 || tt.sel != nil {
					tt.sel = &seleccion{a.arrastre.x0, a.arrastre.y0, cx, cy}
					tt.sucia.Store(true)
				}
				if suelto {
					if s := tt.TextoSeleccion(); s != "" {
						rl.SetClipboardText(s)
					}
				}
			}
		}
		if suelto {
			a.arrastre = nil
		}
	}

}
