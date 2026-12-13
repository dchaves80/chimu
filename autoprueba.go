package main

// Autoprueba corta: escribe en la primera terminal, comprueba que el programa
// la reciba y la dibuje, mide cuadros por segundo y letras sin cara. ~6 s.

import (
	"fmt"
	"math"
	"os"
	"strconv"

	rl "github.com/gen2brain/raylib-go/raylib"
	"strings"
	"time"
)

var pruebaEnviada bool

func (a *App) autoprueba(d time.Duration, cuadros int) bool {
	t := a.terms[a.orden[0]]
	if d > 2*time.Second && !pruebaEnviada {
		t.Texto("printf '\\e[1;35mCUADRILLA\\e[0m %s ╭─╮ ñ ✻ ⏺\\n' OK\r")
		pruebaEnviada = true
	}
	if d < 6*time.Second {
		return false
	}
	t.mu.Lock()
	txt := t.emu.String()
	t.mu.Unlock()
	ok := strings.Contains(txt, "CUADRILLA OK")
	faltan := 0
	for _, f := range []*Fuente{a.fT, a.fTb} {
		for _, i := range f.quien {
			if i < 0 {
				faltan++
			}
		}
	}
	fps := float64(cuadros) / d.Seconds()
	jp := false
	if i := a.fTit.quien['チ']; i > 0 {
		g := rl.GetGlyphInfo(a.fTit.rl[i], 'チ')
		jp = g.Value == 'チ' && g.Image.Width > 4
	}
	fmt.Printf("AUTOPRUEBA logo_japones=%v\n", jp)
	vivas := 0
	for _, x := range a.terms {
		if x.viva.Load() {
			vivas++
		}
	}
	fmt.Printf("AUTOPRUEBA bloom_ok=%v nucleo_ok=%v terminal_recibe_y_muestra=%v cuadros_por_seg=%.1f terminales_vivas=%d/%d letras_sin_cara=%d tamano=%dx%d\n",
		a.esc.bloom.Valido(), rl.IsShaderValid(a.esc.nucleo), ok, fps, vivas, len(a.terms), faltan, t.cols, t.rows)
	if !ok {
		fmt.Println("---- pantalla de la terminal ----\n" + txt)
	}
	// CUADRILLA_MUESTRA=<archivo.png>: guarda un recorte de la primera consola
	// tal como quedó en la ventana de la app (solo la app, no el escritorio).
	if dst := os.Getenv("CUADRILLA_MUESTRA"); dst != "" {
		ar := a.areaTerm[a.orden[0]]
		img := rl.LoadImageFromScreen()
		rl.ImageCrop(img, rl.Rectangle{X: ar.X, Y: ar.Y, Width: float32(math.Min(float64(ar.Width), 1100)), Height: float32(math.Min(float64(ar.Height), 260))})
		rl.ExportImage(*img, dst)
		rl.UnloadImage(img)
		bar := rl.LoadImageFromScreen()
		rl.ImageCrop(bar, rl.Rectangle{Width: 520, Height: 52})
		rl.ExportImage(*bar, strings.TrimSuffix(dst, ".png")+"-barra.png")
		rl.UnloadImage(bar)
	}
	return true
}

// --foto-reunion <archivo.png>: convoca una reunión de equipo (como la
// persona), contesta su turno sola y guarda una foto de la ventana de Chimu
// (solo la app, no el escritorio) a los 13 s. Para probar con agentes falsos.
var (
	fotoPaso      int
	fotoIntervino bool
)

func (a *App) fotoReunion(d time.Duration, dst string) bool {
	switch {
	case fotoPaso == 0 && d > time.Second:
		if _, err := a.convocar(persona, nil); err != nil {
			fmt.Println("FOTO error:", err)
			return true
		}
		fotoPaso = 1
	case fotoPaso >= 1 && a.reu != nil && a.reu.actual != nil && a.reu.actual.quien == persona:
		if fotoPaso == 1 {
			a.reu.entrada = "Quiero que hablemos de cómo documentamos el proyecto y de quién revisa qué."
		} else {
			a.reu.entrada = ""
		}
		a.enviarChat()
		fotoPaso++
	case !fotoIntervino && d > 5*time.Second && a.reu != nil && a.reu.actual != nil && a.reu.actual.quien != persona:
		a.reu.entrada = "@artista ¿llegás con los modelos para el viernes?"
		a.enviarChat()
		fotoIntervino = true
	case d > time.Duration(segFoto())*time.Second:
		img := rl.LoadImageFromScreen()
		rl.ExportImage(*img, dst)
		rl.UnloadImage(img)
		fmt.Println("FOTO guardada:", dst)
		return true
	}
	return false
}

func segFoto() int {
	if n, err := strconv.Atoi(os.Getenv("CHIMU_FOTO_SEG")); err == nil {
		return n
	}
	return 13
}
