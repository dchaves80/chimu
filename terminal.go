package main

// Terminal embebida: un programa (claude) corriendo en una pty, interpretado por
// un emulador VT y dibujado con raylib celda por celda.

import (
	"bytes"
	"image/color"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	ultraviolet "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/vt"
	"github.com/creack/pty"
	rl "github.com/gen2brain/raylib-go/raylib"
)

type Terminal struct {
	mu    sync.Mutex
	emu   *vt.Emulator
	pty   *os.File
	cmd   *exec.Cmd
	argv  []string
	dir   string
	cols  int
	rows  int
	viva  atomic.Bool
	sucia atomic.Bool
	// actividad: bytes recibidos recientes, para que el avatar "hable"
	bytes     atomic.Int64
	ultimaSal atomic.Int64
	Titulo    string
	desplaz   int // líneas hacia atrás en el historial
	rt        rl.RenderTexture2D
	rtW, rtH  int32
	cw, ch    float32
	sel       *seleccion
	salio     string
	raton     atomic.Bool // el programa pidió el mouse (DECSET 1000/1002/1003)
	enfocada  bool
	Aviso     string // si no está viva: qué mostrar en vez de "proceso detenido"
	Rol       string // id en el equipo: va en CHIMU_ROL para que `chimu decir` sepa quién habla
}

var modosRaton = [][]byte{[]byte("\x1b[?1000"), []byte("\x1b[?1002"), []byte("\x1b[?1003")}

// seguirModos mira si el programa prende o apaga el reporte del mouse.
func (t *Terminal) seguirModos(b []byte) {
	for _, m := range modosRaton {
		i := bytes.LastIndex(b, m)
		if i < 0 || i+len(m) >= len(b) {
			continue
		}
		switch b[i+len(m)] {
		case 'h':
			t.raton.Store(true)
		case 'l':
			t.raton.Store(false)
		}
	}
}

var crudo io.Writer // diagnóstico: copia de todo lo que escribe el programa

type seleccion struct{ x0, y0, x1, y1 int }

func NuevaTerminal(argv []string, dir string) *Terminal {
	return &Terminal{argv: argv, dir: dir, cols: 100, rows: 30}
}

func (t *Terminal) Arrancar() error {
	t.mu.Lock()
	t.emu = vt.NewEmulator(t.cols, t.rows)
	t.emu.SetScrollbackSize(5000)
	t.emu.SetCallbacks(vt.Callbacks{Title: func(s string) { t.Titulo = s }})
	t.mu.Unlock()
	cmd := exec.Command(t.argv[0], t.argv[1:]...)
	cmd.Dir = t.dir
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor", "TERM_PROGRAM=chimu", "CHIMU_ROL="+t.Rol)
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: uint16(t.rows), Cols: uint16(t.cols)})
	if err != nil {
		t.salio = err.Error()
		return err
	}
	t.cmd, t.pty = cmd, f
	t.viva.Store(true)
	t.salio = ""
	emu := t.emu
	// lo que el programa escribe -> emulador
	go func() {
		buf := make([]byte, 64*1024)
		var filtro filtroTitulos
		for {
			n, err := f.Read(buf)
			if n > 0 {
				if crudo != nil {
					crudo.Write(buf[:n])
				}
				t.seguirModos(buf[:n])
				limpio, tit, hay := filtro.Filtrar(buf[:n])
				t.mu.Lock()
				if hay {
					t.Titulo = tit
				}
				emu.Write(limpio)
				t.mu.Unlock()
				t.bytes.Add(int64(n))
				t.ultimaSal.Store(time.Now().UnixNano())
				t.sucia.Store(true)
			}
			if err != nil {
				break
			}
		}
		t.viva.Store(false)
		t.sucia.Store(true)
		cmd.Wait()
		if cmd.ProcessState != nil {
			t.salio = cmd.ProcessState.String()
		}
	}()
	// teclas y respuestas del emulador -> programa
	go func() { io.Copy(f, emu) }()
	return nil
}

func (t *Terminal) Cerrar() {
	if t.cmd != nil && t.cmd.Process != nil && t.viva.Load() {
		t.cmd.Process.Signal(os.Interrupt)
		time.Sleep(50 * time.Millisecond)
		t.cmd.Process.Kill()
	}
	if t.pty != nil {
		t.pty.Close()
	}
}

func (t *Terminal) Redimensionar(cols, rows int) {
	if cols < 20 {
		cols = 20
	}
	if rows < 5 {
		rows = 5
	}
	if cols == t.cols && rows == t.rows {
		return
	}
	t.cols, t.rows = cols, rows
	t.mu.Lock()
	if t.emu != nil {
		t.emu.Resize(cols, rows)
	}
	t.mu.Unlock()
	if t.pty != nil {
		pty.Setsize(t.pty, &pty.Winsize{Rows: uint16(rows), Cols: uint16(cols)})
	}
	t.sucia.Store(true)
}

// Actividad devuelve cuánto habló el programa desde la última consulta.
func (t *Terminal) Actividad() int64 { return t.bytes.Swap(0) }

func (t *Terminal) enviar(k ultraviolet.KeyPressEvent) {
	if t.emu == nil || !t.viva.Load() {
		return
	}
	t.desplaz = 0
	t.sel = nil
	t.mu.Lock()
	t.emu.SendKey(k)
	t.mu.Unlock()
}

func (t *Terminal) Texto(s string) {
	if t.emu == nil || !t.viva.Load() {
		return
	}
	t.desplaz = 0
	t.sel = nil
	t.mu.Lock()
	t.emu.SendText(s)
	t.mu.Unlock()
}

func (t *Terminal) Pegar(s string) {
	if t.emu == nil || !t.viva.Load() {
		return
	}
	t.desplaz = 0
	t.mu.Lock()
	t.emu.Paste(s)
	t.mu.Unlock()
}

// ---------- colores ----------

var paleta = [16]rl.Color{
	{0x1a, 0x12, 0x22, 255}, {0xff, 0x2a, 0x55, 255}, {0x2b, 0xff, 0x9c, 255}, {0xff, 0xd0, 0x3a, 255},
	{0x4d, 0x8d, 0xff, 255}, {0xff, 0x4f, 0xd8, 255}, {0x00, 0xe5, 0xff, 255}, {0xc9, 0xc6, 0xd8, 255},
	{0x5a, 0x50, 0x6a, 255}, {0xff, 0x6b, 0x8a, 255}, {0x8c, 0xff, 0xc6, 255}, {0xff, 0xe7, 0x8a, 255},
	{0x8d, 0xb6, 0xff, 255}, {0xff, 0x9b, 0xec, 255}, {0x7d, 0xf6, 0xff, 255}, {0xf4, 0xf2, 0xff, 255},
}

var (
	gammaTexto = float32(0.62)
	fgDef      = rl.Color{0xe4, 0xe1, 0xf0, 255}
	bgDef      = rl.Color{0x06, 0x03, 0x0b, 255}
)

func aColor(c color.Color, def rl.Color) rl.Color {
	switch v := c.(type) {
	case nil:
		return def
	case ansi.BasicColor:
		return paleta[int(v)&15]
	case ansi.IndexedColor:
		if v < 16 {
			return paleta[v]
		}
	}
	r, g, b, _ := c.RGBA()
	return rl.Color{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 255}
}

// ---------- dibujo ----------

func (t *Terminal) celda(x, y int) *ultraviolet.Cell {
	if t.desplaz == 0 {
		return t.emu.CellAt(x, y)
	}
	sb := t.emu.ScrollbackLen()
	linea := sb - t.desplaz + y
	if linea < 0 {
		return nil
	}
	if linea < sb {
		return t.emu.ScrollbackCellAt(x, linea)
	}
	return t.emu.CellAt(x, linea-sb)
}

// Medidas de celda para una fuente.
func medidas(f *Fuente) (float32, float32) {
	cw := float32(int(f.AnchoCelda + 0.5))
	ch := float32(int(float32(f.Tam)*1.06 + 0.5))
	return cw, ch
}

// Ajustar calcula columnas y filas para un área.
func (t *Terminal) Ajustar(f *Fuente, w, h float32) {
	cw, ch := medidas(f)
	t.Redimensionar(int(w/cw), int(h/ch))
}

// Dibujar pinta la terminal en (x, y). Usa una textura que se rehace solo si cambió algo.
func (t *Terminal) Dibujar(f, fb *Fuente, x, y float32, enfocada bool, acento rl.Color) {
	cw, ch := medidas(f)
	W, H := int32(float32(t.cols)*cw), int32(float32(t.rows)*ch)
	if W != t.rtW || H != t.rtH || cw != t.cw || ch != t.ch {
		if t.rtW > 0 {
			rl.UnloadRenderTexture(t.rt)
		}
		t.rt = rl.LoadRenderTexture(W, H)
		t.rtW, t.rtH, t.cw, t.ch = W, H, cw, ch
		t.sucia.Store(true)
	}
	if t.sucia.Swap(false) && t.emu != nil {
		rl.BeginTextureMode(t.rt)
		rl.ClearBackground(bgDef) // fondo opaco: con transparencia el borde de cada letra se mezclaba dos veces y quedaba lavado
		t.mu.Lock()
		conContraste(gammaTexto, func() { t.pintar(f, fb, cw, ch) })
		t.mu.Unlock()
		rl.EndTextureMode()
		if f.pendiente || fb.pendiente {
			t.sucia.Store(true) // aparecieron letras nuevas: se repinta con el atlas nuevo
		}
	}
	src := rl.Rectangle{X: 0, Y: 0, Width: float32(W), Height: -float32(H)}
	x, y = float32(int(x)), float32(int(y))
	rl.DrawTexturePro(t.rt.Texture, src, rl.Rectangle{X: x, Y: y, Width: float32(W), Height: float32(H)}, rl.Vector2{}, 0, rl.White)

	// cursor
	if enfocada && t.emu != nil && t.desplaz == 0 && t.viva.Load() {
		t.mu.Lock()
		p := t.emu.CursorPosition()
		oculto := t.emu.CursorHidden()
		t.mu.Unlock()
		if !oculto {
			parp := (time.Now().UnixMilli()/530)%2 == 0
			c := acento
			c.A = 200
			if !parp {
				c.A = 90
			}
			rl.DrawRectangle(int32(x+float32(p.X)*cw), int32(y+float32(p.Y)*ch), int32(cw), int32(ch), c)
		}
	}
	if t.desplaz > 0 {
		s := "▲ SCROLLBACK −" + itoa(t.desplaz)
		w := f.Medir(s) + 16
		rl.DrawRectangle(int32(x+float32(W)-w-8), int32(y+4), int32(w), int32(ch+4), rl.Color{acento.R, acento.G, acento.B, 50})
		f.Texto(s, x+float32(W)-w, y+6, acento)
	}
	if !t.viva.Load() {
		msg := "◢ PROCESS STOPPED — PRESS ENTER TO RESTART"
		if t.salio != "" {
			msg += "  (" + t.salio + ")"
		}
		if t.Aviso != "" {
			msg = t.Aviso
		}
		w := f.Medir(msg) + 24
		cx := x + float32(W)/2 - w/2
		cy := y + float32(H)/2 - ch
		rl.DrawRectangle(int32(cx), int32(cy), int32(w), int32(ch*2), rl.Color{40, 0, 12, 230})
		rl.DrawRectangleLines(int32(cx), int32(cy), int32(w), int32(ch*2), rojoNeon)
		f.Texto(msg, cx+12, cy+ch/2, rojoNeon)
	}
}

func (t *Terminal) enSeleccion(x, y int) bool {
	s := t.sel
	if s == nil {
		return false
	}
	a, b := s.y0*10000+s.x0, s.y1*10000+s.x1
	if a > b {
		a, b = b, a
	}
	v := y*10000 + x
	return v >= a && v <= b
}

func (t *Terminal) pintar(f, fb *Fuente, cw, ch float32) {
	ty := float32(int((ch - float32(f.Tam)) / 2)) // en píxel entero: si no, la letra queda borrosa
	for y := 0; y < t.rows; y++ {
		py := float32(y) * ch
		for x := 0; x < t.cols; x++ {
			c := t.celda(x, y)
			if c == nil || c.Width == 0 && c.Content == "" {
				continue
			}
			fg := aColor(c.Style.Fg, fgDef)
			bg := aColor(c.Style.Bg, bgDef)
			hayBg := c.Style.Bg != nil
			at := c.Style.Attrs
			if at&ultraviolet.AttrReverse != 0 {
				fg, bg = bg, fg
				hayBg = true
			}
			if t.enSeleccion(x, y) {
				bg = rl.Color{0x00, 0x6a, 0x80, 255}
				hayBg = true
			}
			if at&ultraviolet.AttrFaint != 0 {
				// atenuado (las sugerencias de Claude): 40 % del color, mezclado con el fondo
				fg = rl.Color{uint8((int(fg.R)*4 + int(bg.R)*6) / 10), uint8((int(fg.G)*4 + int(bg.G)*6) / 10), uint8((int(fg.B)*4 + int(bg.B)*6) / 10), 255}
			}
			px := float32(x) * cw
			ancho := cw
			if c.Width == 2 {
				ancho = cw * 2
			}
			if hayBg {
				rl.DrawRectangle(int32(px), int32(py), int32(ancho+0.5), int32(ch), bg)
			}
			if c.Content == "" || c.Content == " " || at&ultraviolet.AttrConceal != 0 {
				continue
			}
			r := []rune(c.Content)[0]
			if !cajaDibujar(r, px, py, cw, ch, fg) {
				fu := f
				if at&ultraviolet.AttrBold != 0 {
					fu = fb
				}
				if !fu.Letra(r, px, py+ty, fg) && fu != f {
					f.Letra(r, px, py+ty, fg)
				}
			}
			if c.Style.Underline != ultraviolet.UnderlineNone {
				rl.DrawRectangle(int32(px), int32(py+ch-2), int32(ancho), 1, fg)
			}
			if at&ultraviolet.AttrStrikethrough != 0 {
				rl.DrawRectangle(int32(px), int32(py+ch/2), int32(ancho), 1, fg)
			}
		}
	}
}

// TextoSeleccion arma el texto de la selección actual.
func (t *Terminal) TextoSeleccion() string {
	s := t.sel
	if s == nil || t.emu == nil {
		return ""
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	y0, x0, y1, x1 := s.y0, s.x0, s.y1, s.x1
	if y0*10000+x0 > y1*10000+x1 {
		y0, x0, y1, x1 = y1, x1, y0, x0
	}
	var b strings.Builder
	for y := y0; y <= y1; y++ {
		a, z := 0, t.cols-1
		if y == y0 {
			a = x0
		}
		if y == y1 {
			z = x1
		}
		var l strings.Builder
		for x := a; x <= z; x++ {
			c := t.celda(x, y)
			if c == nil || c.Content == "" {
				if c != nil && c.Width == 0 {
					continue
				}
				l.WriteByte(' ')
				continue
			}
			l.WriteString(c.Content)
		}
		b.WriteString(strings.TrimRight(l.String(), " "))
		if y != y1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func (t *Terminal) Desplazar(n int) {
	if t.emu == nil {
		return
	}
	t.mu.Lock()
	max := t.emu.ScrollbackLen()
	t.mu.Unlock()
	t.desplaz += n
	if t.desplaz < 0 {
		t.desplaz = 0
	}
	if t.desplaz > max {
		t.desplaz = max
	}
	t.sucia.Store(true)
}

// ---------- cajas y bloques, dibujados a mano para que empalmen ----------

// brazos: arriba, abajo, izquierda, derecha; 1 fino, 2 grueso, 3 doble
var cajas = map[rune][4]uint8{
	'─': {0, 0, 1, 1}, '━': {0, 0, 2, 2}, '│': {1, 1, 0, 0}, '┃': {2, 2, 0, 0},
	'┌': {0, 1, 0, 1}, '┐': {0, 1, 1, 0}, '└': {1, 0, 0, 1}, '┘': {1, 0, 1, 0},
	'╭': {0, 1, 0, 1}, '╮': {0, 1, 1, 0}, '╰': {1, 0, 0, 1}, '╯': {1, 0, 1, 0},
	'├': {1, 1, 0, 1}, '┤': {1, 1, 1, 0}, '┬': {0, 1, 1, 1}, '┴': {1, 0, 1, 1}, '┼': {1, 1, 1, 1},
	'┏': {0, 2, 0, 2}, '┓': {0, 2, 2, 0}, '┗': {2, 0, 0, 2}, '┛': {2, 0, 2, 0},
	'┣': {2, 2, 0, 2}, '┫': {2, 2, 2, 0}, '┳': {0, 2, 2, 2}, '┻': {2, 0, 2, 2}, '╋': {2, 2, 2, 2},
	'═': {0, 0, 3, 3}, '║': {3, 3, 0, 0}, '╔': {0, 3, 0, 3}, '╗': {0, 3, 3, 0}, '╚': {3, 0, 0, 3}, '╝': {3, 0, 3, 0},
	'╠': {3, 3, 0, 3}, '╣': {3, 3, 3, 0}, '╦': {0, 3, 3, 3}, '╩': {3, 0, 3, 3}, '╬': {3, 3, 3, 3},
	'╴': {0, 0, 1, 0}, '╶': {0, 0, 0, 1}, '╵': {1, 0, 0, 0}, '╷': {0, 1, 0, 0},
}

func cajaDibujar(r rune, x, y, w, h float32, c rl.Color) bool {
	if r >= 0x2580 && r <= 0x259f {
		return bloque(r, x, y, w, h, c)
	}
	b, ok := cajas[r]
	if !ok {
		return false
	}
	cx, cy := float32(int(x+w/2)), float32(int(y+h/2))
	grosor := func(t uint8) float32 {
		if t == 2 {
			return 3
		}
		return 1
	}
	linea := func(x0, y0, x1, y1 float32, t uint8) {
		if t == 0 {
			return
		}
		g := grosor(t)
		if t == 3 {
			if x0 == x1 {
				rl.DrawRectangleRec(rl.Rectangle{X: x0 - 2, Y: y0, Width: 1, Height: y1 - y0}, c)
				rl.DrawRectangleRec(rl.Rectangle{X: x0 + 2, Y: y0, Width: 1, Height: y1 - y0}, c)
			} else {
				rl.DrawRectangleRec(rl.Rectangle{X: x0, Y: y0 - 2, Width: x1 - x0, Height: 1}, c)
				rl.DrawRectangleRec(rl.Rectangle{X: x0, Y: y0 + 2, Width: x1 - x0, Height: 1}, c)
			}
			return
		}
		if x0 == x1 {
			rl.DrawRectangleRec(rl.Rectangle{X: x0 - float32(int(g/2)), Y: y0, Width: g, Height: y1 - y0}, c)
		} else {
			rl.DrawRectangleRec(rl.Rectangle{X: x0, Y: y0 - float32(int(g/2)), Width: x1 - x0, Height: g}, c)
		}
	}
	ext := func(t uint8) float32 { // los brazos llegan al centro y lo cubren
		if t == 2 {
			return 2
		}
		if t == 3 {
			return 3
		}
		return 1
	}
	linea(cx, y, cx, cy+ext(b[2]|b[3]), b[0])
	linea(cx, cy-ext(b[2]|b[3])+1, cx, y+h, b[1])
	linea(x, cy, cx+ext(b[0]|b[1]), cy, b[2])
	linea(cx-ext(b[0]|b[1])+1, cy, x+w, cy, b[3])
	return true
}

func bloque(r rune, x, y, w, h float32, c rl.Color) bool {
	re := func(fx, fy, fw, fh float32) {
		rl.DrawRectangleRec(rl.Rectangle{X: x + fx*w, Y: y + fy*h, Width: fw*w + 0.5, Height: fh*h + 0.5}, c)
	}
	switch {
	case r == '█':
		re(0, 0, 1, 1)
	case r == '▀':
		re(0, 0, 1, .5)
	case r >= '▁' && r <= '▇': // octavos de abajo
		n := float32(r-'▁'+1) / 8
		re(0, 1-n, 1, n)
	case r >= '▉' && r <= '▏': // octavos de la izquierda
		n := float32('▏'-r+1) / 8
		re(0, 0, n, 1)
	case r == '▐':
		re(.5, 0, .5, 1)
	case r == '▔':
		re(0, 0, 1, .125)
	case r == '▕':
		re(.875, 0, .125, 1)
	case r == '░' || r == '▒' || r == '▓':
		a := map[rune]uint8{'░': 64, '▒': 128, '▓': 192}[r]
		c.A = uint8(int(c.A) * int(a) / 255)
		re(0, 0, 1, 1)
	case r == '▖':
		re(0, .5, .5, .5)
	case r == '▗':
		re(.5, .5, .5, .5)
	case r == '▘':
		re(0, 0, .5, .5)
	case r == '▝':
		re(.5, 0, .5, .5)
	default:
		return false
	}
	return true
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// ---------- mouse y foco hacia el programa ----------

// Raton manda un evento de mouse al programa; x, y en celdas.
func (t *Terminal) Raton(ev ultraviolet.MouseEvent) {
	if t.emu == nil || !t.viva.Load() {
		return
	}
	t.mu.Lock()
	t.emu.SendMouse(ev)
	t.mu.Unlock()
}

// Enfocar avisa al programa que la terminal ganó o perdió el foco.
func (t *Terminal) Enfocar(si bool) {
	if t.emu == nil || si == t.enfocada {
		return
	}
	t.enfocada = si
	t.mu.Lock()
	if si {
		t.emu.Focus()
	} else {
		t.emu.Blur()
	}
	t.mu.Unlock()
}
