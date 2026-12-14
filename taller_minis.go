package main

// Las vistas chicas de los nodos: el motor dibuja una esfera por nodo (lo que sale de él) en una imagen aparte
// (Motor.java, armarMinis) y la deja en otra memoria compartida, "CHTM", igual a la grande; en 28 dice cuántas hay.
// Acá se sube a una textura y cada nodo muestra su cuadrito.

import (
	"encoding/binary"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"syscall"
	"unsafe"

	rl "github.com/gen2brain/raylib-go/raylib"
)

const lzMini = float32(104) // el alto de la vista chica en la caja del nodo

type estadoMinis struct {
	mem           []byte
	shm           string
	seq           uint64
	tex           rl.Texture2D
	texW, texH    int
	lado, cols, n int
	ids           map[string]int // nodo → su cuadrito
	salidas       map[string]int // «n3.normal» → su Ver en el material de las vistas chicas
	pedidas       []string       // los nodos que se pidieron al motor (se vuelven ids cuando llegan)
	activas       bool
}

// pedirMinis: después de regenerar el grafo, el shader de las vistas chicas a la carpeta de trabajo y al motor.
func (a *App) pedirMinis() {
	t := a.tal
	g := t.gr.g
	if g == nil {
		return
	}
	gen, err := generarMini(g, t.tiposNodo())
	if err != nil {
		return // el error ya lo dijo el grafo
	}
	if err := escribirGenerado(t.trabajo, nombreMini(g.Nombre), gen); err != nil {
		return
	}
	j, _, _, _ := rutasMaterial(nombreMini(g.Nombre))
	t.mi.pedidas = gen.Minis
	t.mi.salidas = gen.Salidas
	t.enviar(map[string]any{"cmd": "minis", "def": j, "n": len(gen.Minis), "fresco": true})
	if t.verNodo != "" { // chimu taller view node: sigue viendo ese nodo con el shader nuevo
		if err := a.mandarVerNodo(t.verNodo); err != nil {
			t.verNodo = ""
			t.anotar("view node: " + err.Error() + " (the view is back to the material)")
			t.enviar(map[string]any{"cmd": "vista", "modo": "off"})
		}
	}
}

// mandarVerNodo: «n3» (su primera salida) o «n3.normal»: el material de las vistas chicas sobre el modelo, con su Ver.
func (a *App) mandarVerNodo(cual string) error {
	t := a.tal
	g := t.gr.g
	if g == nil {
		return fmt.Errorf("no graph open (chimu taller graph open NAME)")
	}
	id, sal := partir(cual)
	n := g.nodo(id)
	if n == nil {
		return fmt.Errorf("the graph has no node %s (chimu taller graph)", id)
	}
	tp := t.tiposNodo()[n.Tipo]
	if tp == nil || tp.esSalida {
		return fmt.Errorf("%s is the graph's output: that is the material itself (chimu taller view off)", id)
	}
	if sal == "" {
		for _, p := range tp.Salen {
			if !esMuestreo(p.Tipo) {
				sal = p.Nombre
				break
			}
		}
	}
	ver, ok := t.mi.salidas[id+"."+sal]
	if !ok {
		var hay []string
		for _, p := range tp.Salen {
			if !esMuestreo(p.Tipo) {
				hay = append(hay, p.Nombre)
			}
		}
		if len(hay) == 0 {
			return fmt.Errorf("%s (%s) has nothing to show: a texture output is seen through the node that reads it", id, tp.Nombre)
		}
		return fmt.Errorf("%s (%s) has no output «%s»: %s", id, tp.Nombre, sal, strings.Join(hay, ", "))
	}
	j, _, _, _ := rutasMaterial(nombreMini(g.Nombre))
	t.verNodo = id + "." + sal
	t.enviar(map[string]any{"cmd": "vista", "def": j, "ver": ver, "nombre": t.verNodo})
	return nil
}

func (a *App) apagarMinis() {
	t := a.tal
	if t.mi.activas || len(t.mi.ids) > 0 {
		t.enviar(map[string]any{"cmd": "minis", "n": 0})
	}
	t.mi.ids, t.mi.pedidas, t.mi.activas = nil, nil, false
}

// eventoMinis: {"ev":"minis","n":…,"shm":…,"lado":…,"cols":…,"w":…,"h":…} o, si no compiló, n 0 y msg.
func (t *Taller) eventoMinis(ev map[string]any) {
	f := func(k string) int { v, _ := ev[k].(float64); return int(v) }
	m := &t.mi
	m.n = f("n")
	if m.n == 0 {
		m.ids, m.activas = nil, false
		if s, _ := ev["msg"].(string); s != "" {
			if len(s) > 160 {
				s = s[:160] + "…"
			}
			t.anotar("small views off: " + s)
		}
		return
	}
	if m.mem == nil {
		p, _ := ev["shm"].(string)
		mm, err := mapearCon(p, "CHTM", int64(talCabecera+2*f("w")*f("h")*4))
		if err != nil {
			t.anotar("ERROR small views: " + err.Error())
			return
		}
		m.mem, m.shm = mm, p
	}
	m.lado, m.cols, m.activas = f("lado"), f("cols"), true
	m.ids = map[string]int{}
	for i, id := range m.pedidas {
		if i < m.n {
			m.ids[id] = i
		}
	}
}

// leerMinis: como leerCuadro, para la imagen de las vistas chicas.
func (t *Taller) leerMinis() {
	m := &t.mi
	if m.mem == nil || !m.activas {
		return
	}
	seqp := (*uint64)(unsafe.Pointer(&m.mem[8]))
	s1 := atomic.LoadUint64(seqp)
	if s1 == m.seq || s1 == 0 {
		return
	}
	le := binary.LittleEndian
	slot, w, h := int(le.Uint32(m.mem[16:])), int(le.Uint32(m.mem[20:])), int(le.Uint32(m.mem[24:]))
	if atomic.LoadUint64(seqp) != s1 || w <= 0 || h <= 0 || slot > 1 || talCabecera+2*w*h*4 > len(m.mem) {
		return
	}
	if w != m.texW || h != m.texH {
		if m.texW > 0 {
			rl.UnloadTexture(m.tex)
		}
		img := rl.GenImageColor(w, h, rl.Black)
		m.tex = rl.LoadTextureFromImage(img)
		rl.UnloadImage(img)
		rl.SetTextureFilter(m.tex, rl.FilterBilinear)
		m.texW, m.texH = w, h
	}
	off := talCabecera + slot*w*h*4
	rl.UpdateTexture(m.tex, m.mem[off:off+w*h*4])
	m.seq = s1
}

func (t *Taller) soltarMinis() {
	m := &t.mi
	if m.mem != nil {
		syscall.Munmap(m.mem)
		m.mem = nil
	}
	if m.texW > 0 {
		rl.UnloadTexture(m.tex)
		m.texW = 0
	}
	if m.shm != "" {
		p := m.shm
		go func() { os.Remove(p) }()
	}
}

// tieneMini: los nodos con salida (la de Output no: lo suyo es la vista grande).
func tieneMini(tp *TipoNodo) bool { return tp != nil && !tp.esSalida && len(tp.Salen) > 0 }

// dibujarMini: el cuadrito del nodo, abajo en su caja.
func (a *App) dibujarMini(n *NodoGrafo, tp *TipoNodo, b rl.Rectangle) {
	t := a.tal
	m := &t.mi
	if !tieneMini(tp) {
		return
	}
	lado := lzMini - 12
	x, y := b.X+(b.Width-lado)/2, b.Y+b.Height-lzMini+2
	rl.DrawRectangle(int32(b.X+8), int32(y-4), int32(b.Width-16), 1, rl.Color{255, 255, 255, 18})
	k, ok := m.ids[n.ID]
	if !ok || m.texW == 0 {
		a.fUIc.Texto("…", x+lado/2-4, y+lado/2-8, tenue)
		return
	}
	col, fila := k%m.cols, k/m.cols
	src := rl.Rectangle{X: float32(col * m.lado), Y: float32(fila * m.lado), Width: float32(m.lado), Height: -float32(m.lado)} // alto negativo: se da vuelta (OpenGL la da de abajo hacia arriba)
	rl.DrawTexturePro(m.tex, src, rl.Rectangle{X: x, Y: y, Width: lado, Height: lado}, rl.Vector2{}, 0, rl.White)
}

// mapearCon: una memoria compartida del motor, de solo lectura, con su marca y su tamaño mínimo.
func mapearCon(p, marca string, min int64) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if st.Size() < min {
		return nil, fmt.Errorf("%s is too small", p)
	}
	m, err := syscall.Mmap(int(f.Fd()), 0, int(st.Size()), syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		return nil, err
	}
	if string(m[:4]) != marca {
		syscall.Munmap(m)
		return nil, fmt.Errorf("%s is not a lab frame buffer", p)
	}
	return m, nil
}
