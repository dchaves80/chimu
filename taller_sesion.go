package main

// req003 (lo pidió Shaders, de demo-shaders): lo que falta para armar un shader desde cero.
//   1. el material guardado como .j3m, y la última sesión del taller recordada en el proyecto (taller/sesion.json)
//   2. las luces a la vista y manejables · 3. fotos de tamaño fijo y cámara con punto de mira
//   4. qué trae el modelo y vistas de control · 5. releer el proyecto · 6. el shader compilado · 7. rangos y espacio de color

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---------- 1. la sesión del taller ----------

type sesionTaller struct {
	Modulo    string                    `json:"modulo,omitempty"` // relativo a la raíz del proyecto
	Material  string                    `json:"material,omitempty"`
	Perillas  map[string]string         `json:"perillas,omitempty"` // las que no están en su valor por defecto
	Modelo    string                    `json:"modelo,omitempty"`
	Luz       string                    `json:"luz,omitempty"`
	LuzAjuste map[string]any            `json:"luz_ajuste,omitempty"`
	Bloom     *bool                     `json:"bloom,omitempty"`
	BloomF    float64                   `json:"bloom_fuerza,omitempty"`
	Girar     bool                      `json:"girar"`
	Camara    map[string]any            `json:"camara,omitempty"`
	Camaras   map[string]map[string]any `json:"camaras,omitempty"`  // las vistas con nombre (camera save NAME)
	Entorno   *sesionEntorno            `json:"entorno,omitempty"`  // req005
	Ambiente  string                    `json:"ambiente,omitempty"` // auto · on · off (auto no se escribe)
}

func rutaSesion(raiz string) string { return filepath.Join(raiz, "taller", "sesion.json") }

func leerSesion(raiz string) *sesionTaller {
	b, err := os.ReadFile(rutaSesion(raiz))
	if err != nil {
		return nil
	}
	var s sesionTaller
	if json.Unmarshal(b, &s) != nil {
		return nil
	}
	return &s
}

// sesionAhora: cómo está el taller, para volver a él.
func (t *Taller) sesionAhora() sesionTaller {
	s := sesionTaller{Modulo: filepath.ToSlash(rel(t.raiz, t.mod.Dir)), Material: t.pedido, Modelo: t.modelo, Luz: t.luz,
		LuzAjuste: t.luzAj, Girar: t.girar, Camaras: t.camaras, Entorno: t.sesionEntorno()}
	if t.ambModo != "auto" {
		s.Ambiente = t.ambModo
	}
	if t.mod.Dir == "" {
		s.Modulo = ""
	}
	if s.Material == "" {
		s.Material = t.material
	}
	b := t.bloomSi
	s.Bloom, s.BloomF = &b, t.bloomF
	if t.cam != nil {
		s.Camara = map[string]any{}
		for _, k := range []string{"yaw", "pitch", "dist", "at", "orto"} {
			if v, ok := t.cam[k]; ok && v != nil {
				s.Camara[k] = v
			}
		}
	}
	enJ3m := t.j3m != "" && t.material == t.j3m // de un .j3m solo lo que no se guardó: el archivo manda
	for _, p := range t.per.lista {
		if enJ3m && !t.sinGuardar(p) {
			continue
		}
		if p.V != "" && p.V != p.Def {
			if s.Perillas == nil {
				s.Perillas = map[string]string{}
			}
			s.Perillas[p.K] = p.V
		}
	}
	return s
}

// guardarSesion: cada cuadro, una vez por segundo como mucho, y solo si cambió algo (y ya se volvió a la sesión
// anterior). Al contestar una orden y al cerrar el taller se guarda en el acto (guardarSesionYa): si no, cerrar
// enseguida de un cambio volvía, al abrir, a como estaba antes (lo vio Shaders, de demo-shaders).
func (a *App) guardarSesion() {
	if t := a.tal; t != nil && time.Since(t.sesionCuando) >= time.Second {
		a.guardarSesionYa()
	}
}

func (a *App) guardarSesionYa() {
	t := a.tal
	if t == nil || t.estado != "listo" || !t.sesionLista || t.raiz == "" || t.vs != "" {
		return
	}
	t.sesionCuando = time.Now()
	b, _ := json.MarshalIndent(t.sesionAhora(), "", "  ")
	if string(b) == t.sesionTexto {
		return
	}
	t.sesionTexto = string(b)
	os.MkdirAll(filepath.Dir(rutaSesion(t.raiz)), 0o755)
	os.WriteFile(rutaSesion(t.raiz), append(b, '\n'), 0o644)
}

// volverASesion: al arrancar, lo que va por argumento (material, perillas, modelo, luz).
func (t *Taller) volverASesion(s *sesionTaller) (params map[string]string, ok bool) {
	if s == nil || filepath.ToSlash(rel(t.raiz, t.mod.Dir)) != s.Modulo {
		return nil, false
	}
	if s.Material != "" && (s.Material == talLighting || contiene(t.mats, s.Material) || strings.HasPrefix(s.Material, "Common/")) {
		t.material = s.Material
	}
	if s.Modelo != "" {
		t.modelo = s.Modelo
	}
	if s.Luz != "" {
		t.luz = s.Luz
	}
	t.camaras = s.Camaras
	return s.Perillas, true
}

// alEstarListo: lo de la sesión que va por orden (luz ajustada, bloom, giro, cámara).
func (a *App) sesionAlEstarListo() {
	t := a.tal
	defer func() { t.sesionLista = true }()
	s := t.sesionPend
	t.sesionPend = nil
	if s == nil {
		return
	}
	for _, k := range []string{"entorno", "ambiente"} { // antes, la ambiente iba con la luz («entorno»: antes de req005)
		if v, ok := s.LuzAjuste[k]; ok {
			delete(s.LuzAjuste, k)
			if si, ok := v.(bool); ok && !si && s.Ambiente == "" {
				s.Ambiente = "off"
			}
		}
	}
	if s.Ambiente != "" && s.Ambiente != "auto" {
		t.enviar(map[string]any{"cmd": "luz_ajuste", "ambiente": s.Ambiente})
	}
	if len(s.LuzAjuste) > 0 {
		o := map[string]any{"cmd": "luz_ajuste"}
		for k, v := range s.LuzAjuste {
			o[k] = v
		}
		t.luzAj = s.LuzAjuste
		t.enviar(o)
	}
	if s.Bloom != nil {
		t.bloomSi = *s.Bloom
		o := map[string]any{"cmd": "bloom", "si": *s.Bloom}
		if s.BloomF > 0 {
			o["fuerza"] = s.BloomF
		}
		t.enviar(o)
	}
	if s.Entorno != nil {
		if s.Entorno.Nombre != "off" && !s.Entorno.Auto && !talEsEntornoDeFabrica(s.Entorno.Nombre) {
			p := s.Entorno.Nombre
			if !filepath.IsAbs(p) {
				p = filepath.Join(t.raiz, p)
			}
			if _, err := os.Stat(p); err != nil {
				t.anotar("WARNING the session's environment «" + s.Entorno.Nombre + "» is gone: the light's one is on")
				s.Entorno.Nombre, s.Entorno.Auto = "auto", true
			}
		}
		t.enviar(s.Entorno.orden())
	}
	if s.Camara != nil {
		o := map[string]any{"cmd": "camara"}
		for k, v := range s.Camara {
			o[k] = v
		}
		t.enviar(o)
	}
	t.girar = s.Girar
	t.enviar(map[string]any{"cmd": "girar", "si": s.Girar})
	t.anotar("back where it was: " + nombreMaterial(t.material) + " on " + nombreModelo(t.modelo) + " (taller/sesion.json)")
}

// ---------- 1. el .j3m ----------

// guardarJ3m: «material save Materials/Pared.j3m»: relativo a la carpeta de recursos del módulo.
func (a *App) guardarJ3m(ruta string) (string, error) {
	t := a.tal
	if !strings.HasSuffix(strings.ToLower(ruta), ".j3m") {
		return "", fmt.Errorf("material save PATH.j3m (relative to the module's resources, like Materials/Pared.j3m)")
	}
	if t.material == talLighting || t.material == "" {
		return "", fmt.Errorf("put a material of the project first (chimu taller materials)")
	}
	abs := ruta
	if !filepath.IsAbs(ruta) {
		if len(t.mod.Recursos) == 0 {
			return "", fmt.Errorf("the module has no resources folder (src/main/resources)")
		}
		abs = filepath.Join(t.mod.Recursos[0], ruta)
	}
	nombre := strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs))
	t.guardaActor = t.yo()
	t.enviar(map[string]any{"cmd": "guardar", "archivo": abs, "nombre": nombre})
	return abs, nil
}

// marcarGuardado: lo que tienen las perillas ahora es lo guardado (al abrir o guardar un .j3m).
func (t *Taller) marcarGuardado() {
	t.guardado = map[string]string{}
	for _, p := range t.per.lista {
		t.guardado[p.K] = p.V
	}
}

// sinGuardar: si la perilla cambió desde que se guardó (o abrió) el .j3m.
func (t *Taller) sinGuardar(p *Perilla) bool {
	if t.guardado == nil {
		return false
	}
	v, ok := t.guardado[p.K]
	return !ok || v != p.V
}

// ---------- 2. las luces ----------

type luzInfo struct {
	Tipo, Color string
	Dir, Pos    any
	Intensidad  float64
	Encendida   bool
}

func (t *Taller) lucesDesde(ev map[string]any) {
	t.lucesTxt = nil
	ls, _ := ev["lista"].([]any)
	for _, x := range ls {
		o, _ := x.(map[string]any)
		s := fmt.Sprintf("%v", o["tipo"])
		if d, ok := o["dir"]; ok {
			s += " · direction " + vec3Texto(d)
		}
		if p, ok := o["pos"]; ok {
			s += " · at " + vec3Texto(p)
		}
		s += fmt.Sprintf(" · %v × %v", o["color"], o["intensidad"])
		if e, ok := o["encendida"].(bool); ok && !e {
			s += " (off)"
		}
		t.lucesTxt = append(t.lucesTxt, s)
	}
	t.luzSigue, _ = ev["sigue"].(string)
	if n, ok := ev["llegan"].(float64); ok {
		t.llegan = int(n)
	}
	t.ambiente, _ = ev["ambiente"].(bool)
	t.ambModo, _ = ev["ambiente_modo"].(string)
	t.ambF, _ = ev["ambiente_f"].(float64)
}

// textoLuces: qué luces hay y cuántas le llegan al material, para el estado.
func (t *Taller) textoLuces() string {
	var b strings.Builder
	for i, l := range t.lucesTxt {
		fmt.Fprintf(&b, "  light %d: %s\n", i+1, l)
	}
	if len(t.lucesTxt) == 0 {
		b.WriteString("  no lights\n")
	}
	modo := t.modoLuz
	switch {
	case t.sinLuces:
		fmt.Fprintf(&b, "  the material does not use jME lights (LightMode %s): it gets 0; it lights itself with its knobs\n", modo)
	default:
		fmt.Fprintf(&b, "  the material takes jME lights (LightMode %s): %d reach it\n", modo, t.llegan)
		b.WriteString(t.textoAmbiente())
	}
	sig := "the model (still when the camera turns)"
	if t.luzSigue == "camara" {
		sig = "the camera (turns with it)"
	}
	fmt.Fprintf(&b, "  the light is fixed to %s\n", sig)
	b.WriteString(t.textoEntorno())
	return b.String()
}

func vec3Texto(v any) string {
	if l, ok := v.([]any); ok && len(l) == 3 {
		return fmt.Sprintf("%v %v %v", l[0], l[1], l[2])
	}
	return fmt.Sprint(v)
}

// ajusteDeLuz: --yaw --pitch --color --intensity --at X Y Z --follow model|camera --ambient on|off.
func ajusteDeLuz(args []string) (map[string]any, error) {
	o := map[string]any{}
	for i := 0; i < len(args); i++ {
		x := args[i]
		sig := func() (string, error) {
			if i+1 >= len(args) {
				return "", fmt.Errorf("%s needs a value", x)
			}
			i++
			return args[i], nil
		}
		num := func(k string) error {
			v, err := sig()
			if err != nil {
				return err
			}
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return fmt.Errorf("%s is a number", x)
			}
			o[k] = f
			return nil
		}
		var err error
		switch x {
		case "--yaw":
			err = num("yaw")
		case "--pitch":
			err = num("pitch")
		case "--intensity", "--intensidad":
			err = num("fuerza")
		case "--color":
			var v string
			if v, err = sig(); err == nil {
				if !regexp.MustCompile(`^#[0-9a-fA-F]{6}$`).MatchString(v) {
					return nil, fmt.Errorf("--color is #rrggbb (sRGB)")
				}
				o["color"] = v + "ff"
			}
		case "--at":
			if i+3 >= len(args) {
				return nil, fmt.Errorf("--at X Y Z (meters)")
			}
			var p []float64
			for k := 1; k <= 3; k++ {
				f, e := strconv.ParseFloat(args[i+k], 64)
				if e != nil {
					return nil, fmt.Errorf("--at X Y Z (meters)")
				}
				p = append(p, f)
			}
			i += 3
			o["at"] = p
		case "--follow":
			var v string
			if v, err = sig(); err == nil {
				m := map[string]string{"model": "modelo", "modelo": "modelo", "camera": "camara", "camara": "camara"}[strings.ToLower(v)]
				if m == "" {
					return nil, fmt.Errorf("--follow model|camera")
				}
				o["sigue"] = m
			}
		case "--ambient", "--ambiente":
			var v string
			if v, err = sig(); err == nil {
				m := strings.ToLower(v)
				if si, ok := siNo(m); ok {
					m = map[bool]string{true: "on", false: "off"}[si]
				}
				if m != "auto" && m != "on" && m != "off" {
					return nil, fmt.Errorf("--ambient auto|on|off")
				}
				o["ambiente"] = m
			}
		case "--env":
			return nil, fmt.Errorf("--env is now --ambient on|off (the ambient light); the environment is «chimu taller env»")
		default:
			return nil, fmt.Errorf("unknown «%s» (chimu taller --help)", x)
		}
		if err != nil {
			return nil, err
		}
	}
	return o, nil
}

// ---------- 3. la cámara ----------

var camarasRapidas = map[string][2]float64{"front": {0, 0}, "back": {180, 0}, "left": {-90, 0}, "right": {90, 0}, "top": {0, 89}}

// ordenCamara: camera YAW PITCH [DIST] [--at X Y Z] [--ortho|--persp] · front|back|left|right|top · save NAME · NAME.
func (a *App) ordenCamara(args []string) (string, error) {
	t := a.tal
	c := map[string]any{"cmd": "camara"}
	var nums []float64
	for i := 0; i < len(args); i++ {
		x := args[i]
		switch {
		case x == "--at":
			if i+3 >= len(args) {
				return "", fmt.Errorf("--at X Y Z (meters, in the model file's coordinates)")
			}
			var p []float64
			for k := 1; k <= 3; k++ {
				f, err := strconv.ParseFloat(args[i+k], 64)
				if err != nil {
					return "", fmt.Errorf("--at X Y Z (meters, in the model file's coordinates)")
				}
				p = append(p, f)
			}
			c["at"], i = p, i+3
		case x == "--ortho":
			c["orto"] = true
		case x == "--persp" || x == "--perspective":
			c["orto"] = false
		case x == "rm" || x == "delete" || x == "forget" || x == "borrar":
			if i+1 >= len(args) {
				return "", fmt.Errorf("camera rm NAME")
			}
			n := args[i+1]
			if _, ok := t.camaras[n]; !ok {
				nombres := []string{}
				for k := range t.camaras {
					nombres = append(nombres, k)
				}
				sort.Strings(nombres)
				return "", fmt.Errorf("no saved camera «%s» (saved: %s)", n, strings.Join(nombres, ", "))
			}
			delete(t.camaras, n)
			t.anotar(t.yo() + ": camera «" + n + "» deleted")
			return "", nil
		case x == "save" || x == "guardar":
			if i+1 >= len(args) {
				return "", fmt.Errorf("camera save NAME")
			}
			if t.camaras == nil {
				t.camaras = map[string]map[string]any{}
			}
			v := map[string]any{}
			for _, k := range []string{"yaw", "pitch", "dist", "at", "orto"} {
				if t.cam != nil && t.cam[k] != nil {
					v[k] = t.cam[k]
				}
			}
			t.camaras[args[i+1]] = v
			t.anotar(t.yo() + ": camera saved as «" + args[i+1] + "»")
			return "", nil
		default:
			if r, ok := camarasRapidas[strings.ToLower(x)]; ok {
				c["yaw"], c["pitch"] = r[0], r[1]
				continue
			}
			if v, ok := t.camaras[x]; ok {
				for k, y := range v {
					c[k] = y
				}
				continue
			}
			f, err := strconv.ParseFloat(x, 64)
			if err != nil {
				nombres := []string{}
				for k := range t.camaras {
					nombres = append(nombres, k)
				}
				sort.Strings(nombres)
				return "", fmt.Errorf("camera YAW PITCH [DIST] [--at X Y Z] [--ortho] · front|back|left|right|top · save NAME · rm NAME · a saved one (%s)", strings.Join(nombres, ", "))
			}
			nums = append(nums, f)
		}
	}
	ks := []string{"yaw", "pitch", "dist"}
	if _, rapida := c["yaw"]; rapida { // front 3: el número es la distancia
		ks = []string{"dist"}
	}
	for i, k := range ks {
		if len(nums) > i {
			c[k] = nums[i]
		}
	}
	if len(c) == 1 {
		return "", fmt.Errorf("camera YAW PITCH [DIST] [--at X Y Z] [--ortho] · front|back|left|right|top · save NAME")
	}
	t.enviar(c)
	if _, ok := c["yaw"]; ok {
		t.girar = false // una cámara pedida se queda quieta
	}
	d := []string{}
	for _, k := range []string{"yaw", "pitch", "dist"} {
		if v, ok := c[k]; ok {
			d = append(d, fmt.Sprint(v))
		}
	}
	s := strings.Join(d, " ")
	if p, ok := c["at"]; ok {
		s += fmt.Sprintf(" at %v", p)
	}
	if o, ok := c["orto"].(bool); ok {
		s += map[bool]string{true: " · no perspective", false: " · perspective"}[o]
	}
	t.anotar(t.yo() + ": camera → " + strings.TrimSpace(s))
	return "", nil
}

// ---------- 3. la foto de tamaño fijo ----------

func tamFoto(s string) (int, int, error) {
	m := regexp.MustCompile(`^(\d+)x(\d+)$`).FindStringSubmatch(strings.ToLower(s))
	if m == nil {
		return 0, 0, fmt.Errorf("--size WxH, like 1280x720")
	}
	w, _ := strconv.Atoi(m[1])
	h, _ := strconv.Atoi(m[2])
	if w < 16 || h < 16 || w > talAnchoMax || h > talAltoMax {
		return 0, 0, fmt.Errorf("--size between 16x16 and %dx%d", talAnchoMax, talAltoMax)
	}
	return w, h, nil
}

// ---------- 5. releer el proyecto ----------

// releerProyecto: los módulos, sus materiales (.j3md y .j3m), los modelos y las imágenes, de nuevo.
func (t *Taller) releerProyecto() {
	t.mods = modulosJME(t.raiz)
	for _, m := range t.mods {
		if m.Dir == t.mod.Dir {
			t.mod = m
		}
	}
	if t.mod.Dir == "" && len(t.mods) > 0 {
		t.anotar("found a jME module: " + t.mods[0].Nombre + " (chimu taller module " + t.mods[0].Nombre + " opens it)")
	}
	t.mats = materialesDe(t.mod)
	t.lm.todos, t.lm.leidos = nil, false
	t.per.texturas = nil
}

// ---------- 7. rangos y espacio de color ----------

// reRango: «[0..1]», «[0..0.05 step 0.001]» en el comentario de la perilla en el .j3md.
var reRango = regexp.MustCompile(`\[\s*(-?[\d.]+)\s*\.\.\s*(-?[\d.]+)\s*(?:step\s+([\d.]+))?\s*\]`)

func rangoDeNota(nota string) (lo, hi, paso float64, ok bool) {
	m := reRango.FindStringSubmatch(nota)
	if m == nil {
		return 0, 0, 0, false
	}
	lo, e1 := strconv.ParseFloat(m[1], 64)
	hi, e2 := strconv.ParseFloat(m[2], 64)
	if e1 != nil || e2 != nil || hi <= lo {
		return 0, 0, 0, false
	}
	if m[3] != "" {
		paso, _ = strconv.ParseFloat(m[3], 64)
	}
	return lo, hi, paso, true
}

var reDatos = regexp.MustCompile(`(?i)normal|rugosidad|roughness|metal|\bao\b|_ao|ao_|occlusion|oclusion|mascara|mask|altura|height|disp|\bid\b|_id`)

// avisoEspacioDeColor: una textura de datos (normal, rugosidad, máscara…) en una perilla sRGB se lee mal.
func avisoEspacioDeColor(p *Perilla, ruta string) string {
	if p.Tipo != "Texture2D" || p.Lineal || ruta == "" || !reDatos.MatchString(filepath.Base(ruta)) {
		return ""
	}
	return fmt.Sprintf("WARNING %s looks like data (%s) but «%s» reads it as sRGB: add -LINEAR to it in the .j3md", filepath.Base(ruta), reDatos.FindString(filepath.Base(ruta)), p.K)
}

func listaDe(v any) []any {
	l, _ := v.([]any)
	return l
}
