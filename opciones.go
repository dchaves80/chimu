package main

// Opciones de la letra de las consolas: tamaño, cara, grosor, nitidez y brillo.
// Se cambian en vivo desde el panel (Alt+O o el botón de la barra) y se
// guardan en ~/.config/chimu/opciones.json.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type Opciones struct {
	Tam        int  `json:"tam"`         // vista de a una
	TamMosaico int  `json:"tam_mosaico"` // mosaico
	Letra      int  `json:"letra"`
	Negrita    bool `json:"negrita"`
	Nitida     bool `json:"nitida"`
	Brillo     int  `json:"brillo"`
	Contraste  int  `json:"contraste"`
}

// contrastes: curva sobre el borde suavizado de cada letra (como hacen kitty y
// otras terminales): <1 engorda y oscurece el borde, la letra se ve más firme.
var contrastes = []struct {
	Nombre string
	Gamma  float32
}{{"Sin refuerzo", 1}, {"Poco", 0.8}, {"Medio", 0.62}, {"Mucho", 0.45}}

const fsTexto = `#version 330
in vec2 fragTexCoord;
in vec4 fragColor;
uniform sampler2D texture0;
uniform vec4 colDiffuse;
uniform float gamma;
out vec4 finalColor;
void main() {
	vec4 t = texture(texture0, fragTexCoord);
	finalColor = vec4(t.rgb, pow(t.a, gamma)) * colDiffuse * fragColor;
}`

var (
	shaderTexto rl.Shader
	gammaLoc    int32
	hayShader   bool
)

// conContraste dibuja lo que haga f con el refuerzo de contraste elegido.
func conContraste(gamma float32, f func()) {
	if !hayShader {
		shaderTexto = rl.LoadShaderFromMemory("", fsTexto)
		gammaLoc = rl.GetShaderLocation(shaderTexto, "gamma")
		hayShader = true
	}
	if gamma >= 0.999 || !rl.IsShaderValid(shaderTexto) {
		f()
		return
	}
	rl.SetShaderValue(shaderTexto, gammaLoc, []float32{gamma}, rl.ShaderUniformFloat)
	rl.BeginShaderMode(shaderTexto)
	f()
	rl.EndShaderMode()
}

var letras = []struct{ Nombre, Normal, Negrita string }{
	{"JetBrains Mono", rutaMono, rutaMonoBold},
	{"Noto Sans Mono", "/usr/share/fonts/noto/NotoSansMono-Regular.ttf", "/usr/share/fonts/noto/NotoSansMono-Bold.ttf"},
	{"Adwaita Mono", "/usr/share/fonts/Adwaita/AdwaitaMono-Regular.ttf", "/usr/share/fonts/Adwaita/AdwaitaMono-Bold.ttf"},
	{"Liberation Mono", "/usr/share/fonts/liberation/LiberationMono-Regular.ttf", "/usr/share/fonts/liberation/LiberationMono-Bold.ttf"},
}

var brillos = []struct {
	Nombre string
	C      rl.Color
}{
	{"Tenue", rl.Color{0xc4, 0xc0, 0xd2, 255}},
	{"Normal", rl.Color{0xe4, 0xe1, 0xf0, 255}},
	{"Fuerte", rl.Color{0xf6, 0xf4, 0xfc, 255}},
	{"Blanco puro", rl.Color{0xff, 0xff, 0xff, 255}},
}

func opcionesPorDefecto() Opciones {
	return Opciones{Tam: 23, TamMosaico: 20, Letra: 0, Nitida: true, Brillo: 1, Contraste: 2}
}

func rutaOpciones() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = filepath.Join(os.Getenv("HOME"), ".config")
	}
	return filepath.Join(d, "chimu", "opciones.json")
}

func cargarOpciones() Opciones {
	o := opcionesPorDefecto()
	if b, err := os.ReadFile(rutaOpciones()); err == nil {
		json.Unmarshal(b, &o)
	}
	o.Tam = clampI(o.Tam, 12, 36)
	o.TamMosaico = clampI(o.TamMosaico, 12, 32)
	o.Letra = clampI(o.Letra, 0, len(letras)-1)
	o.Brillo = clampI(o.Brillo, 0, len(brillos)-1)
	o.Contraste = clampI(o.Contraste, 0, len(contrastes)-1)
	return o
}

func (o Opciones) guardar() {
	p := rutaOpciones()
	os.MkdirAll(filepath.Dir(p), 0o755)
	b, _ := json.MarshalIndent(o, "", "  ")
	os.WriteFile(p, b, 0o644)
}

// fuenteConsola arma la fuente de las consolas con la cara elegida; las
// demás caras quedan de respaldo para íconos y símbolos.
func fuenteConsola(o Opciones, tam int, negrita bool) *Fuente {
	l := letras[o.Letra]
	p := l.Normal
	if negrita || o.Negrita {
		p = l.Negrita
	}
	f := NuevaFuenteFiltro(int32(tam), !o.Nitida, p, rutaMono, rutaNotoMono, rutaSimbolos, rutaSimbolos2, rutaMath, rutaCJK)
	return f
}

// aplicarOpciones rearma las fuentes de las consolas y repinta todo.
func (a *App) aplicarOpciones() {
	for _, f := range []*Fuente{a.fT, a.fTb, a.fTm, a.fTmb} {
		if f != nil {
			f.Descargar()
		}
	}
	o := a.opc
	a.fT, a.fTb = fuenteConsola(o, o.Tam, false), fuenteConsola(o, o.Tam, true)
	a.fTm, a.fTmb = fuenteConsola(o, o.TamMosaico, false), fuenteConsola(o, o.TamMosaico, true)
	fgDef = brillos[o.Brillo].C
	gammaTexto = contrastes[o.Contraste].Gamma
	for _, t := range a.terms {
		t.sucia.Store(true)
	}
}

func (a *App) cambiarOpciones(o Opciones) {
	a.opc = o
	a.aplicarOpciones()
	o.guardar()
}

// ---------- el panel ----------

func (a *App) botonOpciones(x, y float32) float32 {
	s := "⚙ OPCIONES  ALT+O"
	w := a.fUIc.Medir(s) + 24
	r := rl.Rectangle{X: x - w, Y: y, Width: w, Height: 30}
	enc := rl.CheckCollisionPointRec(rl.GetMousePosition(), r)
	col := cianNeon
	fondo := rl.Color{0, 40, 48, 160}
	if enc || a.opcAbierta {
		fondo = rl.Color{0, 90, 110, 220}
	}
	chaflan(r.X, r.Y, r.Width, r.Height, 6, fondo, col)
	a.fUIc.Texto(s, r.X+12, r.Y+6, col)
	if enc && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
		a.opcAbierta = !a.opcAbierta
	}
	return w
}

func (a *App) panelOpciones(W, H float32) {
	rl.DrawRectangle(0, 0, int32(W), int32(H), rl.Color{0, 0, 0, 150})
	pw, ph := float32(860), float32(700)
	x, y := float32(int(W/2-pw/2)), float32(int(H/2-ph/2))
	in := panel(a.fUI, x, y, pw, ph, "OPCIONES // CONSOLAS", cianNeon, a.t)
	f := a.fUI
	o := a.opc
	cambio := false
	fila := func(i int, etiqueta, valor string, menos, mas func()) {
		fy := in.Y + 14 + float32(i)*52
		f.Texto(etiqueta, in.X+20, fy+8, textoUI)
		vx := in.X + in.Width - 380
		if a.flecha(vx, fy, "◀") {
			menos()
			cambio = true
		}
		vw := float32(260)
		rl.DrawRectangle(int32(vx+46), int32(fy), int32(vw), 36, rl.Color{20, 8, 30, 255})
		rl.DrawRectangleLines(int32(vx+46), int32(fy), int32(vw), 36, rl.Color{0, 240, 255, 90})
		f.Texto(valor, vx+46+vw/2-f.Medir(valor)/2, fy+8, cianNeon)
		if a.flecha(vx+46+vw+8, fy, "▶") {
			mas()
			cambio = true
		}
	}
	sino := func(b bool, si, no string) string {
		if b {
			return si
		}
		return no
	}
	fila(0, "Tamaño de letra · de a una", fmt.Sprint(o.Tam), func() { o.Tam = clampI(o.Tam-1, 12, 36) }, func() { o.Tam = clampI(o.Tam+1, 12, 36) })
	fila(1, "Tamaño de letra · mosaico", fmt.Sprint(o.TamMosaico), func() { o.TamMosaico = clampI(o.TamMosaico-1, 12, 32) }, func() { o.TamMosaico = clampI(o.TamMosaico+1, 12, 32) })
	fila(2, "Letra", letras[o.Letra].Nombre, func() { o.Letra = (o.Letra + len(letras) - 1) % len(letras) }, func() { o.Letra = (o.Letra + 1) % len(letras) })
	fila(3, "Grosor", sino(o.Negrita, "Negrita", "Normal"), func() { o.Negrita = !o.Negrita }, func() { o.Negrita = !o.Negrita })
	fila(4, "Bordes de la letra", sino(o.Nitida, "Nítidos", "Suaves"), func() { o.Nitida = !o.Nitida }, func() { o.Nitida = !o.Nitida })
	fila(5, "Brillo del texto", brillos[o.Brillo].Nombre, func() { o.Brillo = clampI(o.Brillo-1, 0, len(brillos)-1) }, func() { o.Brillo = clampI(o.Brillo+1, 0, len(brillos)-1) })
	fila(6, "Contraste del borde", contrastes[o.Contraste].Nombre, func() { o.Contraste = clampI(o.Contraste-1, 0, len(contrastes)-1) }, func() { o.Contraste = clampI(o.Contraste+1, 0, len(contrastes)-1) })

	// muestra, con la fuente de la vista de a una
	my := in.Y + 14 + 7*52 + 10
	mh := in.Y + in.Height - my - 50
	rl.DrawRectangle(int32(in.X+16), int32(my), int32(in.Width-32), int32(mh), bgDef)
	rl.DrawRectangleLines(int32(in.X+16), int32(my), int32(in.Width-32), int32(mh), rl.Color{255, 0, 64, 120})
	ft := a.fT
	_, ch := medidas(ft)
	lx, ly := in.X+30, my+12
	lx, ly = float32(int(lx)), float32(int(ly))
	conContraste(gammaTexto, func() {
		ft.Texto("● Así se ven las consolas: ¿cómo va el POC 6? ñandú ✓", lx, ly, fgDef)
		ft.Texto("❯ ", lx, ly+float32(int(ch*1.4)), fgDef)
		sug := rl.Color{uint8((int(fgDef.R)*4 + int(bgDef.R)*6) / 10), uint8((int(fgDef.G)*4 + int(bgDef.G)*6) / 10), uint8((int(fgDef.B)*4 + int(bgDef.B)*6) / 10), 255}
		ft.Texto("abrime los sonidos del POC 6 (sugerencia)", lx+ft.Medir("❯ "), ly+float32(int(ch*1.4)), sug)
		ft.Texto("✻ Cogitated for 2s · done 7:37 PM", lx, ly+float32(int(ch*2.8)), rl.Color{0xff, 0x9b, 0xec, 255})
		ft.Texto("⏵⏵ auto mode on (shift+tab to cycle)", lx, ly+float32(int(ch*4.2)), rl.Color{0xff, 0xe7, 0x8a, 255})
	})

	a.fUIc.Texto("SE GUARDA SOLO  ·  ALT+O O ESC PARA CERRAR", in.X+20, in.Y+in.Height-34, tenue)
	if a.flecha(in.X+in.Width-60, in.Y+in.Height-44, "✕") {
		a.opcAbierta = false
	}
	if cambio {
		a.cambiarOpciones(o)
	}
}

// flecha: botoncito cuadrado; true si se hizo clic.
func (a *App) flecha(x, y float32, s string) bool {
	r := rl.Rectangle{X: x, Y: y, Width: 38, Height: 36}
	enc := rl.CheckCollisionPointRec(rl.GetMousePosition(), r)
	fondo := rl.Color{40, 0, 16, 220}
	if enc {
		fondo = rl.Color{110, 0, 36, 240}
	}
	chaflan(r.X, r.Y, r.Width, r.Height, 6, fondo, rojoNeon)
	a.fUI.Texto(s, x+19-a.fUI.Medir(s)/2, y+7, textoUI)
	return enc && rl.IsMouseButtonPressed(rl.MouseButtonLeft)
}
