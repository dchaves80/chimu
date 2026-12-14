package main

// req005 (lo pidió Shaders, de demo-shaders): un entorno en el taller, para que un material con luz tenga qué
// reflejar (un metal sin entorno sale negro). Los de fábrica los calcula el motor (Entornos.java); uno propio sale de
// una imagen equirectangular del proyecto. El motor arma la sonda de jME en el mismo cuadro en que se pide, así la
// foto siguiente ya lo tiene (fotos repetibles).

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	_ "image/jpeg"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// entornoTal: lo que el motor dice del entorno (evento «entorno»).
type entornoTal struct {
	Si     bool    `json:"on"`
	Nombre string  `json:"name"` // estudio… o la ruta de la imagen
	Auto   bool    `json:"with_light"`
	Fuerza float64 `json:"intensity"`
	Giro   float64 `json:"yaw"`
	Fondo  bool    `json:"shown"`
	Listo  bool    `json:"ready"`
	Llega  string  `json:"reaches"` // si · modo:X · no-lee · "" (sin entorno o sin material)
	DeLuz  string  `json:"light_brings"`
	Ms     int     `json:"bake_ms"`
	visto  bool
	antes  string // el texto anterior, para anotar solo lo que cambia
}

var talEntornos = []string{"estudio", "dia", "nublado", "atardecer", "interior", "noche"}

var talEntornosCLI = map[string]string{"studio": "estudio", "estudio": "estudio", "day": "dia", "dia": "dia", "día": "dia",
	"overcast": "nublado", "nublado": "nublado", "cloudy": "nublado", "sunset": "atardecer", "atardecer": "atardecer",
	"interior": "interior", "indoor": "interior", "night": "noche", "noche": "noche"}

var talNombreEntorno = map[string]string{"estudio": "STUDIO", "dia": "DAY", "nublado": "OVERCAST", "atardecer": "SUNSET",
	"interior": "INTERIOR", "noche": "NIGHT"}

var talCLIEntorno = map[string]string{"estudio": "studio", "dia": "day", "nublado": "overcast", "atardecer": "sunset",
	"interior": "interior", "noche": "night"}

// nombreEntorno: STUDIO, DAY… o la ruta de la imagen.
func nombreEntorno(n string) string {
	if x, ok := talNombreEntorno[n]; ok {
		return x
	}
	return n
}

// texto: «OVERCAST · × 1 · yaw 90° · shown» o «off».
func (e entornoTal) texto() string {
	if !e.Si {
		return "off"
	}
	s := fmt.Sprintf("%s · × %g · yaw %g°", nombreEntorno(e.Nombre), e.Fuerza, e.Giro)
	if e.Fondo {
		s += " · shown"
	} else {
		s += " · hidden (it still lights)"
	}
	return s
}

func (t *Taller) entornoDesde(ev map[string]any) {
	f := func(k string) float64 { v, _ := ev[k].(float64); return v }
	b := func(k string) bool { v, _ := ev[k].(bool); return v }
	s := func(k string) string { v, _ := ev[k].(string); return v }
	e := entornoTal{Si: b("si"), Nombre: s("nombre"), Auto: b("auto"), Fuerza: f("fuerza"), Giro: f("giro"), Fondo: b("fondo"),
		Listo: b("listo"), Llega: s("llega"), DeLuz: s("de_la_luz"), Ms: int(f("ms")), visto: true}
	txt := e.texto()
	if e.Si && e.Auto {
		txt += " (comes with the light)"
	}
	cambio := t.env.visto && txt != t.env.antes
	e.antes = txt
	t.env = e
	quien := t.envActor
	t.envActor = ""
	switch {
	case quien != "":
		t.anotar(quien + ": env → " + txt)
	case cambio:
		t.anotar("env → " + txt)
	}
}

// textoEntorno: para el estado.
func (t *Taller) textoEntorno() string {
	e := t.env
	if !e.visto {
		return ""
	}
	var b strings.Builder
	if !e.Si {
		b.WriteString("  environment: off (no probe: metals and mirrors reflect nothing) · «chimu taller env auto» turns it on\n")
		return b.String()
	}
	de := "chosen by hand (it stays until another light is chosen)"
	if e.Auto {
		de = "the one the light brings"
	}
	estado := "ready"
	if !e.Listo {
		estado = "preparing…"
	}
	fmt.Fprintf(&b, "  environment: %s · %s · %s\n", e.texto(), de, estado)
	switch {
	case t.material == "":
	case e.Llega == "si":
		b.WriteString("  the environment reaches the material (its probe: reflections and the light from around)\n")
	case e.Llega == "no-lee":
		b.WriteString("  the environment does NOT reach the material: it takes jME's probe (SinglePassAndImageBased) but its shader\n" +
			"  does not read it (no g_PrefEnvMap): it only shows in the background\n")
	case strings.HasPrefix(e.Llega, "modo:"):
		m := strings.TrimPrefix(e.Llega, "modo:")
		if t.sinLuces {
			fmt.Fprintf(&b, "  the environment does NOT reach the material: it uses no jME lights (LightMode %s)\n", m)
		} else {
			fmt.Fprintf(&b, "  the environment does NOT reach the material: LightMode %s gets no probe (only SinglePassAndImageBased does)\n", m)
		}
	}
	return b.String()
}

// entornosDelProyecto: las imágenes de entorno del proyecto (.hdr), relativas a la raíz.
func (t *Taller) entornosDelProyecto() []string {
	var out []string
	if t.raiz == "" {
		return nil
	}
	filepath.WalkDir(t.raiz, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			n := d.Name()
			if p != t.raiz && (strings.HasPrefix(n, ".") || n == "target" || n == "build" || n == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		switch strings.ToLower(filepath.Ext(p)) {
		case ".hdr":
			out = append(out, filepath.ToSlash(rel(t.raiz, p)))
		case ".png", ".jpg", ".jpeg": // las que tienen forma de entorno: el doble de anchas que de altas
			if f, err := os.Open(p); err == nil {
				c, _, err := image.DecodeConfig(f)
				f.Close()
				if err == nil && c.Width >= 256 && abs(c.Width-2*c.Height) <= 2 {
					out = append(out, filepath.ToSlash(rel(t.raiz, p)))
				}
			}
		}
		return nil
	})
	sort.Strings(out)
	return out
}

// listaEntornos: «chimu taller env» sin nada: los que hay y el puesto.
func (t *Taller) listaEntornos() string {
	var b strings.Builder
	e := t.env
	if e.visto {
		fmt.Fprintf(&b, "environment: %s", e.texto())
		if e.Si {
			if e.Auto {
				b.WriteString(" · comes with the light")
			} else {
				b.WriteString(" · chosen by hand")
			}
			if e.Listo {
				fmt.Fprintf(&b, " · ready (probe baked in %d ms)", e.Ms)
			} else {
				b.WriteString(" · preparing…")
			}
		}
		b.WriteString("\n\n")
	}
	b.WriteString("Chimu's (made by the engine, always identical):\n")
	desc := map[string]string{
		"estudio":   "neutral gray, light above, dark below, two softboxes · comes with light studio",
		"dia":       "clear blue sky, the sun where light sun comes from, brown ground · comes with light sun",
		"nublado":   "even bright gray sky, no sun",
		"atardecer": "orange horizon, low sun, dark blue above",
		"interior":  "a warm room: a window on one side, a lamp above, dark floor",
		"noche":     "almost black, a moon and stars · comes with dark, lamp and torch",
	}
	for _, n := range talEntornos {
		m := " "
		if e.Si && e.Nombre == n {
			m = "●"
		}
		fmt.Fprintf(&b, "  %s %-9s %s\n", m, talCLIEntorno[n], desc[n])
	}
	ps := t.entornosDelProyecto()
	b.WriteString("\nThe project's (.hdr, and .png/.jpg twice as wide as tall — a texture of that shape shows too):\n")
	if len(ps) == 0 {
		b.WriteString("  (none: put an equirectangular image in the project, twice as wide as tall)\n")
	}
	for _, p := range ps {
		m := " "
		if e.Si && e.Nombre == p {
			m = "●"
		}
		fmt.Fprintf(&b, "  %s %s\n", m, p)
	}
	b.WriteString("\nchimu taller env NAME|PATH|off|auto [--intensity N] [--yaw DEG] [--show on|off] [--reset] · env --help")
	return b.String()
}

// ordenEntorno: env [NAME|PATH|off|on|auto] [--intensity N] [--yaw DEG] [--show on|off] [--reset].
// Devuelve la orden para el motor; nil si no hay nada que cambiar.
func (t *Taller) ordenEntorno(args []string) (map[string]any, error) {
	o := map[string]any{"cmd": "entorno"}
	for i := 0; i < len(args); i++ {
		x := args[i]
		sig := func() (string, error) {
			if i+1 >= len(args) {
				return "", fmt.Errorf("%s needs a value (chimu taller env --help)", x)
			}
			i++
			return args[i], nil
		}
		switch strings.ToLower(x) {
		case "--intensity", "--intensidad", "--fuerza":
			v, err := sig()
			if err != nil {
				return nil, err
			}
			f, err := strconv.ParseFloat(v, 64)
			if err != nil || f < 0 || f > 8 {
				return nil, fmt.Errorf("--intensity goes from 0 to 8 (1 = as made; 0 = it lights nothing)")
			}
			o["fuerza"] = f
		case "--yaw", "--giro":
			v, err := sig()
			if err != nil {
				return nil, err
			}
			f, err := strconv.ParseFloat(v, 64)
			if err != nil || f < -360 || f > 360 {
				return nil, fmt.Errorf("--yaw is degrees around the vertical, from -360 to 360 (-90 is the same as 270)")
			}
			o["giro"] = f
		case "--show", "--fondo", "--mostrar":
			v, err := sig()
			if err != nil {
				return nil, err
			}
			si, ok := siNo(v)
			if !ok {
				return nil, fmt.Errorf("--show on|off")
			}
			o["fondo"] = si
		case "--reset":
			o["reset"] = true
		default:
			if strings.HasPrefix(x, "--") {
				return nil, fmt.Errorf("unknown «%s» (chimu taller env --help)", x)
			}
			if _, ya := o["nombre"]; ya {
				return nil, fmt.Errorf("one environment at a time («%s»?)", x)
			}
			n, err := t.nombreDeEntorno(x)
			if err != nil {
				return nil, err
			}
			o["nombre"] = n
		}
	}
	if len(o) == 1 {
		return nil, nil
	}
	return o, nil
}

// nombreDeEntorno: el nombre interno, off, auto o la ruta de una imagen del proyecto (relativa a la raíz).
func (t *Taller) nombreDeEntorno(x string) (string, error) {
	l := strings.ToLower(x)
	switch l {
	case "off", "no", "apagado":
		return "off", nil
	case "auto", "on", "si", "sí":
		return "auto", nil
	}
	if n, ok := talEntornosCLI[l]; ok {
		return n, nil
	}
	ext := strings.ToLower(filepath.Ext(x))
	if ext == "" {
		return "", fmt.Errorf("no environment «%s»: studio, day, overcast, sunset, interior, night, off, auto, or an image of the project (chimu taller env)", x)
	}
	if ext == ".exr" {
		return "", fmt.Errorf("jME does not read .exr: convert «%s» to an equirectangular .hdr (Radiance)", x)
	}
	if ext != ".hdr" && ext != ".png" && ext != ".jpg" && ext != ".jpeg" {
		return "", fmt.Errorf("an environment image is an equirectangular .hdr, .png or .jpg (twice as wide as tall), not %s", ext)
	}
	p := x
	if !filepath.IsAbs(p) {
		p = filepath.Join(t.raiz, x)
	}
	if _, err := os.Stat(p); err != nil {
		return "", fmt.Errorf("no file «%s» (a path relative to the project's folder: %s)", x, t.raiz)
	}
	if filepath.IsAbs(x) {
		if r := rel(t.raiz, x); !strings.HasPrefix(r, "..") {
			return filepath.ToSlash(r), nil
		}
		return x, nil
	}
	return filepath.ToSlash(filepath.Clean(x)), nil
}

// La sesión: el entorno vuelve como estaba.
type sesionEntorno struct {
	Nombre string  `json:"nombre"` // estudio… · ruta · off
	Auto   bool    `json:"con_la_luz"`
	Fuerza float64 `json:"fuerza"`
	Giro   float64 `json:"giro"`
	Fondo  bool    `json:"fondo"`
}

func (t *Taller) sesionEntorno() *sesionEntorno {
	e := t.env
	if !e.visto {
		return nil
	}
	s := &sesionEntorno{Nombre: e.Nombre, Auto: e.Auto, Fuerza: e.Fuerza, Giro: e.Giro, Fondo: e.Fondo}
	if !e.Si {
		s.Nombre = "off"
	}
	return s
}

// ordenDeSesion: lo que hay que mandarle al motor para volver al entorno guardado.
func (s *sesionEntorno) orden() map[string]any {
	o := map[string]any{"cmd": "entorno", "fuerza": s.Fuerza, "giro": s.Giro, "fondo": s.Fondo}
	switch {
	case s.Nombre == "off":
		o["nombre"] = "off"
	case s.Auto:
		o["nombre"] = "auto"
	default:
		o["nombre"] = s.Nombre
	}
	return o
}

const ayudaEntorno = `chimu taller env — the environment: what is around the model, for the material to reflect   (new, req005)

A lit material is seen by two things: the direct light (chimu taller light) and the light that comes from all
around (the sky, the floor, the walls). Without an environment a metal is black (it has almost no color of its own:
what you see is what it reflects) and wet or polished things go darker instead of shinier. The lab always opens
with one: the one the light brings.

  chimu taller env                     list them (Chimu's, the project's .hdr and its .png/.jpg twice as wide as
                                       tall — a texture of that shape shows too), mark the one on, and say its
                                       intensity, yaw, if it shows in the background and if it came with the light
  chimu taller env NAME                put one: studio, day, overcast, sunset, interior, night (Spanish names too:
                                       estudio, dia, nublado, atardecer, noche). Example: chimu taller env overcast
  chimu taller env PATH                an image of the project, relative to its folder: an equirectangular .hdr
                                       (Radiance), or .png/.jpg (read as sRGB), twice as wide as tall.
                                       Example: chimu taller env cielos/patio.hdr     (.exr: jME does not read it;
                                       six cube faces: not supported, join them into one equirectangular image)
  chimu taller env off                 no environment: exactly the lab as it was before req005 (flat background,
                                       no probe). It stays off when you change the light
  chimu taller env auto                back to the one the light brings (also: env on)
  chimu taller env --intensity N       how much light it gives: 0 to 8, default 1 (it scales the background too)
  chimu taller env --yaw DEG           turn it around the vertical, in degrees from -360 to 360 (default 0;
                                       -90 is 270): the reflections move, the model, the camera and the light do not
  chimu taller env --show on|off       see it as the background or not (default on). Off: the flat background of the
                                       light, but it still lights and reflects
  chimu taller env --reset             intensity 1, yaw 0, shown
  The options go alone or with a name, in one command: chimu taller env sunset --yaw 90 --intensity 0.7

What each light brings: studio → studio · sun → day · dark, lamp and torch → night. Choosing a light puts its
environment; «env NAME» after it changes only the environment, and it stays until another light is chosen.
Intensity, yaw and show stay when the environment changes.

The ambient light: each light brings a faint flat one (studio × 0.26…), and jME multiplies everything the
environment gives by it. So with «chimu taller ambient auto» (the default) it is off while the environment
reaches the material, and on when it does not (those materials still need it). «ambient on» keeps it on: the
state then warns that it lowers the environment, and to how much (studio: 26 %). It stays when the light changes.

What it answers: what was set, like «SHADERS: env → OVERCAST · × 1 · yaw 90° · shown». The state («chimu taller»)
says which one is on, if it is ready, and IF IT REACHES THE MATERIAL:
  - jME's PBRLighting and graphs with the Surface output get it (reflections and light from around).
  - a hand-written shader with LightMode SinglePassAndImageBased gets jME's probe only if it reads it
    (g_PrefEnvMap, g_ShCoeffs: PBRLightingUtils' computeProbesContribution does); if not, the state says so.
  - Lighting.j3md (Phong), unlit materials and graphs with the Output node do not: it only shows behind them.
«chimu taller state --json» has it under "environment" (name, on, with_light, intensity, yaw, shown, ready,
reaches, light_brings, bake_ms).

Repeatable photos: the built-in environments are still images computed by the lab (no moving clouds, no sun that
goes by), identical every time and at any --size. The probe is baked in the same frame the command arrives
(a few hundred ms at most), so «env …» answers when it is ready and the next photo already has it. The environment
is fixed to the world like the light: with «rotate on» the camera goes around, so the background passes behind.
It is saved with the session (taller/sesion.json) and comes back when the lab opens; a project image that is gone
is said, and the light's one is put. Saved cameras do not change it; «sheet» leaves it as it was and writes it in
its header. «chimu taller compare» says when two photos were taken with different environments.

In the view: the ENV chip in the bar (click: the next one; right click: off / back to the light's), the E key (the
next one), Shift+drag turns it (its yaw).`

func talEsEntornoDeFabrica(n string) bool { _, ok := talNombreEntorno[n]; return ok }

// tallerEntornoSiguiente: la tecla E y el clic en el botón: el siguiente de fábrica (apagado: el de la luz).
func (a *App) tallerEntornoSiguiente() {
	t := a.tal
	if t == nil {
		return
	}
	n := "auto"
	if t.env.Si {
		n = talEntornos[0]
		for i, x := range talEntornos {
			if x == t.env.Nombre {
				n = talEntornos[(i+1)%len(talEntornos)]
			}
		}
	}
	t.envActor = t.yo()
	t.enviar(map[string]any{"cmd": "entorno", "nombre": n})
}

// envJSON: el entorno para «state --json» (nil si el motor todavía no lo contó).
func (t *Taller) envJSON() any {
	if !t.env.visto {
		return nil
	}
	return t.env
}

// ---------- con qué se sacó cada foto ----------

// La nota va dentro del PNG (un bloque tEXt «chimu-taller»): «material=…; model=…; light=…; env=…».
// Así «compare» puede avisar si dos fotos se sacaron con entornos distintos.
const notaClave = "chimu-taller"

// notaFoto: con qué se saca una foto ahora.
func (t *Taller) notaFoto() string {
	return fmt.Sprintf("material=%s; model=%s; light=%s; env=%s", nombreMaterial(t.material), nombreModelo(t.modelo),
		talNombreLuz[t.luz], t.env.texto())
}

// pngConNota: el PNG con la nota adentro, después de la cabecera (IHDR).
func pngConNota(img image.Image, nota string) ([]byte, error) {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return nil, err
	}
	raw := b.Bytes()
	if nota == "" || len(raw) < 33 {
		return raw, nil
	}
	dato := append([]byte(notaClave+"\x00"), []byte(nota)...)
	var ch bytes.Buffer
	binary.Write(&ch, binary.BigEndian, uint32(len(dato)))
	ch.WriteString("tEXt")
	ch.Write(dato)
	crc := crc32.NewIEEE()
	crc.Write([]byte("tEXt"))
	crc.Write(dato)
	binary.Write(&ch, binary.BigEndian, crc.Sum32())
	out := make([]byte, 0, len(raw)+ch.Len())
	out = append(out, raw[:33]...) // la firma (8) y el IHDR (25)
	out = append(out, ch.Bytes()...)
	return append(out, raw[33:]...), nil
}

// notaDePNG: la nota de una foto del taller ("" si no tiene).
func notaDePNG(ruta string) string {
	raw, err := os.ReadFile(ruta)
	if err != nil || len(raw) < 8 {
		return ""
	}
	for i := 8; i+8 <= len(raw); {
		n := int(binary.BigEndian.Uint32(raw[i:]))
		tipo := string(raw[i+4 : i+8])
		if i+12+n > len(raw) || tipo == "IDAT" {
			return ""
		}
		if tipo == "tEXt" {
			d := raw[i+8 : i+8+n]
			if k, v, ok := bytes.Cut(d, []byte{0}); ok && string(k) == notaClave {
				return string(v)
			}
		}
		i += 12 + n
	}
	return ""
}

// campoNota: «env» de «material=…; env=…».
func campoNota(nota, k string) string {
	for _, p := range strings.Split(nota, "; ") {
		if a, b, ok := strings.Cut(p, "="); ok && a == k {
			return b
		}
	}
	return ""
}

// textoAmbiente: la luz ambiente para el estado; si le está bajando la fuerza al entorno, cuánto.
func (t *Taller) textoAmbiente() string {
	modo := t.ambModo
	if modo == "" {
		modo = "auto"
	}
	llega := t.env.Si && t.env.Llega == "si"
	switch {
	case t.ambiente && llega:
		return fmt.Sprintf("  WARNING ambient light on (ambient %s, × %g): jME multiplies the environment's light by it, so on this\n"+
			"  material the reflections and the light from around are at %.0f %%. «chimu taller ambient auto» turns it off\n"+
			"  while the environment reaches the material\n", modo, t.ambF, t.ambF*100)
	case t.ambiente:
		return fmt.Sprintf("  ambient light on (ambient %s, × %g)\n", modo, t.ambF)
	case modo == "auto" && llega:
		return "  ambient light off (ambient auto): the environment gives the light from around on this material\n"
	default:
		return fmt.Sprintf("  ambient light off (ambient %s)\n", modo)
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
