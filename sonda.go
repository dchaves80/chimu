package main

// --sonda: corre un programa en una terminal sin ventana, le escribe y muestra
// la pantalla que arma el emulador, con el cursor marcado. Para diagnosticar.

import (
	"bytes"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

func sonda(dir string, argv []string, texto string) {
	var raw bytes.Buffer
	crudo = &raw
	defer func() {
		cuenta := map[string]int{}
		for _, m := range regexp.MustCompile(`\x1b\[[?>=<]?[0-9;]*[a-zA-Z]`).FindAll(raw.Bytes(), -1) {
			k := string(m[1:])
			if bytes.ContainsAny(m[2:3], "?>=<") {
				cuenta[k]++
			}
		}
		var ks []string
		for k := range cuenta {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		if b := os.Getenv("SONDA_BUSCAR"); b != "" {
			d := raw.Bytes()
			for i := 0; ; {
				j := bytes.Index(d[i:], []byte(b))
				if j < 0 {
					break
				}
				j += i
				ini, fin := max(0, j-220), min(len(d), j+len(b)+120)
				fmt.Printf("==== «%s» EN EL BYTE %d:\n%q\n", b, j, d[ini:fin])
				i = j + len(b)
			}
		}
		fmt.Println("==== MODOS PEDIDOS (secuencias CSI con ? > = <):")
		for _, k := range ks {
			fmt.Printf("  %-14s ×%d\n", k, cuenta[k])
		}
	}()
	t := NuevaTerminal(argv, dir)
	t.cols, t.rows = 110, 30
	if err := t.Arrancar(); err != nil {
		fmt.Println("error:", err)
		return
	}
	time.Sleep(9 * time.Second)
	volcar(t, "ANTES DE ESCRIBIR")
	estilos(t)
	marca := raw.Len()
	defer func() {
		fmt.Printf("==== LO QUE MANDÓ EL PROGRAMA AL ESCRIBIR (%d bytes):\n%q\n", raw.Len()-marca, raw.Bytes()[marca:])
	}()
	for _, r := range texto {
		t.Texto(string(r))
		time.Sleep(40 * time.Millisecond)
	}
	time.Sleep(1500 * time.Millisecond)
	volcar(t, "DESPUÉS DE ESCRIBIR «"+texto+"»")
	t.Cerrar()
}

func volcar(t *Terminal, titulo string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	p := t.emu.CursorPosition()
	fmt.Printf("==== %s · cursor=(%d,%d) oculto=%v alt=%v\n", titulo, p.X, p.Y, t.emu.CursorHidden(), t.emu.IsAltScreen())
	for y := 0; y < t.rows; y++ {
		var b strings.Builder
		for x := 0; x < t.cols; x++ {
			c := t.emu.CellAt(x, y)
			s := " "
			if c != nil && c.Content != "" {
				s = c.Content
			} else if c != nil && c.Width == 0 {
				s = ""
			}
			if x == p.X && y == p.Y {
				s = "▒"
			}
			b.WriteString(s)
		}
		l := strings.TrimRight(b.String(), " ")
		if l != "" {
			fmt.Printf("%2d|%s\n", y, l)
		}
	}
}

func estilos(t *Terminal) {
	t.mu.Lock()
	defer t.mu.Unlock()
	p := t.emu.CursorPosition()
	y := p.Y
	fmt.Printf("==== ESTILOS DE LA FILA %d\n", y)
	prev := ""
	for x := 0; x < t.cols; x++ {
		c := t.emu.CellAt(x, y)
		if c == nil || c.Content == "" || c.Content == " " {
			continue
		}
		k := fmt.Sprintf("fg=%v bg=%v attrs=%08b", c.Style.Fg, c.Style.Bg, c.Style.Attrs)
		if k != prev {
			fmt.Printf("  x=%d «%s» %s\n", x, c.Content, k)
			prev = k
		}
	}
}
