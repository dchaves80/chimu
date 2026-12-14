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
var fotoPaso int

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

// finCuadro: cierra el cuadro; si se pidió una foto (`chimu diag foto`), la guarda.
func (a *App) finCuadro() {
	if a.fotoPend != "" {
		rl.DrawRenderBatchActive() // lo último del cuadro todavía no se dibujó
		img := rl.LoadImageFromScreen()
		rl.ExportImage(*img, a.fotoPend)
		rl.UnloadImage(img)
		a.fotoPend = ""
	}
	rl.EndDrawing()
}

// diag: órdenes de diagnóstico, para probar la interfaz sin mouse.
//
//	chimu diag foto X.png         guarda el próximo cuadro
//	chimu diag bandeja            abre o cierra la bandeja
//	chimu diag sel N              elige la definición N de la lista (desde 0)
//	chimu diag marcar CLAVE L     marca la opción L del grupo CLAVE
//	chimu diag nota CLAVE TEXTO   escribe la nota de un grupo
//	chimu diag visor G I          abre el visor en la imagen I del grupo G
//	chimu diag tocar X.ogg [bucle] [oir]   prueba el audio: en silencio salvo con «oir»
//	chimu diag parar              corta lo que suena
//	chimu diag taller [modelo X | material M.j3md | girar si|no | param K [V] | selector K]   la solapa del taller
//	chimu diag scroll PX          baja el detalle
//	chimu diag go                 aprieta GO
func (a *App) diag(args []string) string {
	if len(args) == 0 {
		return "error: diag what?"
	}
	d := a.defSel()
	switch args[0] {
	case "foto":
		if len(args) < 2 {
			return "error: diag foto X.png"
		}
		a.fotoPend = args[1]
		return "ok"
	case "bandeja":
		a.alternarBandeja()
		return fmt.Sprintf("inbox view: %v", a.vistaBan)
	case "sel":
		if len(args) > 1 {
			a.banSel, _ = strconv.Atoi(args[1])
			a.banDesp, a.visor = 0, nil
		}
		return "ok"
	case "tocar": // prueba el audio; en silencio salvo con «oir» (solo esa voz: el resto suena igual)
		if len(args) < 2 {
			return "error: diag tocar X.ogg [bucle] [oir]"
		}
		bucle, vol := tiene(args[2:], "bucle"), float32(0)
		if tiene(args[2:], "oir") {
			vol = 1
		}
		a.tocarCon(args[1], bucle, vol)
		if a.sonando == "" {
			return "error: did not play"
		}
		return fmt.Sprintf("playing: %v (loop %v, %d frames)", mezcla.sigue(a.voz), bucle, len(a.voz.m)/a.voz.canales)
	case "parar":
		a.pararSonido()
		return "ok"
	case "taller": // diag taller [modelo X | material M.j3md | girar si|no | …]: la solapa del taller
		if len(args) == 1 {
			a.alternarTaller()
			return fmt.Sprintf("lab view: %v", a.vistaTal)
		}
		if a.tal == nil {
			return "error: the lab is not open"
		}
		if len(args) < 3 {
			return "error: diag taller modelo X | material M | girar si|no"
		}
		switch args[1] {
		case "modelo":
			a.tallerModelo(args[2])
		case "material":
			a.tallerMaterial(args[2])
		case "girar":
			a.tallerGirar(args[2] == "si")
		case "param": // diag taller param K [V…]: sin V, vuelve al de por defecto
			v := strings.Join(args[3:], " ")
			if len(args) == 3 {
				if p := a.tal.perilla(args[2]); p != nil {
					v = p.Def
				}
			}
			a.tallerParam(args[2], v, true)
		case "lienzo": // diag taller lienzo graph|code|view|paleta|codigo N|sel N: el lienzo de nodos
			lz := &a.tal.lz
			switch args[2] {
			case "paleta":
				a.abrirPaleta(700, 200, rl.Vector2{X: 300, Y: 300})
			case "codigo":
				if len(args) > 3 {
					a.abrirEditorCodigo(args[3])
				}
			case "sel":
				if len(args) > 3 {
					lz.sel = args[3]
				}
			case "cerrar":
				lz.pal, lz.cod = false, nil
			case "encuadrar":
				lz.encuadrar = true
			case "zoom":
				if len(args) > 3 {
					z, _ := strconv.ParseFloat(args[3], 32)
					lz.zoom = float32(z)
				}
			default:
				lz.modo = args[2]
			}
		case "selector": // diag taller selector K: abre el selector de color o textura de K
			if p := a.tal.perilla(args[2]); p != nil {
				a.tal.per.popK, a.tal.per.popX, a.tal.per.popY = p.K, 440, 300
				if c, ok := hexAColor(p.valor()); ok {
					a.tal.per.popHSV, a.tal.per.popA = rl.ColorToHSV(rl.Color{R: c.R, G: c.G, B: c.B, A: 255}), c.A
				}
				if a.tal.per.texturas == nil {
					a.tal.per.texturas = imagenesDe(a.tal.mod, a.tal.raiz)
				}
				a.tal.per.antes[p.K] = p.V
				a.tal.per.popFiltro = strings.Join(args[3:], " ") // diag taller selector K [filtro]
			}
		case "modelos": // diag taller modelos [filtro]: abre la lista de modelos del proyecto
			a.abrirListaModelos(440, 280)
			a.tal.lm.filtro = strings.Join(args[2:], " ")
		case "ligar": // diag taller ligar si|no: liga el material a la mejor propuesta, o lo desliga
			if args[2] == "no" {
				a.desligar()
			} else if len(a.tal.lg.prop) > 0 {
				a.ligar(a.tal.lg.prop[0])
			} else {
				return "error: nothing to bind"
			}
		case "variante": // diag taller variante V
			a.elegirVariante(args[2], false)
		case "luz": // diag taller luz estudio|oscuro|lampara|antorcha|sol
			a.tallerLuz(args[2])
		case "bloom": // diag taller bloom si|no
			a.tallerBloom(args[2] == "si")
		case "modulo": // diag taller modulo NOMBRE|lista: abre otro módulo del proyecto
			if args[2] == "lista" {
				a.tal.modPop, a.tal.modX, a.tal.modY = true, 440, 120
				return "ok"
			}
			for _, m := range a.tal.mods {
				if m.Nombre == args[2] {
					a.tallerModulo(m)
					return "ok"
				}
			}
			return "error: no module " + args[2]
		default:
			return "error: diag taller modelo X | material M | girar si|no | param K [V] | selector K [filtro] | modulo NOMBRE|lista | luz L | bloom si|no | modelos [filtro] | ligar si|no | variante V"
		}
		return "ok"
	case "scroll":
		if len(args) > 1 {
			v, _ := strconv.Atoi(args[1])
			a.banDesp = float32(v)
		}
		return "ok"
	}
	if d == nil {
		return "error: the inbox is empty"
	}
	switch args[0] {
	case "marcar":
		if len(args) < 3 {
			return "error: diag marcar CLAVE L"
		}
		d.marcas[args[1]] = strings.ToLower(args[2])
	case "nota":
		if len(args) < 3 {
			return "error: diag nota CLAVE TEXTO"
		}
		d.notas[args[1]] = strings.Join(args[2:], " ")
	case "visor":
		g, i := 0, 0
		if len(args) > 2 {
			g, _ = strconv.Atoi(args[1])
			i, _ = strconv.Atoi(args[2])
		}
		a.abrirVisor(d, g, i)
	case "go":
		if !d.completa() {
			return "error: not complete"
		}
		a.resolver(d)
	default:
		return "error: unknown diag"
	}
	return "ok"
}
