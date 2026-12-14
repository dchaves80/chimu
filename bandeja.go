package main

// La bandeja (◆ INBOX): todo lo que la persona tiene que verificar. Un agente
// pide una definición con `chimu elegir opciones.json` (opciones con
// imágenes y sonidos), `chimu preguntar "…"` o `chimu verificar "…"`; la
// orden queda esperando (el agente la corre en segundo plano) hasta que la
// persona responde en la pantalla de la bandeja y aprieta GO.
//
// La respuesta vuelve por el socket a quien espera y queda en
// <proyecto>/<rol>/elecciones/def<N>.json (N corre por proyecto). Si ya nadie
// la espera (el agente cortó la orden, o Chimu se cerró en el medio), Chimu
// se la escribe en su consola. Lo pendiente se guarda en el estado del equipo
// y vuelve a la bandeja al reabrir el proyecto.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	_ "image/gif"
	_ "image/jpeg"

	ultraviolet "github.com/charmbracelet/ultraviolet"
	rl "github.com/gen2brain/raylib-go/raylib"
	_ "golang.org/x/image/webp"
)

// esperarMarca: la respuesta de ejecutar que le dice al socket «quedate
// esperando la definición».
const esperarMarca = "\x00esperar"

var ambarUI = rl.Color{0xfe, 0xca, 0x57, 255}

type Boton struct {
	Rotulo string `json:"rotulo"`
	Bucle  bool   `json:"bucle,omitempty"`
	Final  string `json:"final,omitempty"`
}

// Adjunto: un archivo para mirar o escuchar. En el manifiesto va como texto
// ("ahora.ogg") o, para un sonido que se repite, {"archivo": "ahora.ogg", "bucle": true}.
type Adjunto struct {
	Archivo string `json:"archivo"`
	Bucle   bool   `json:"bucle,omitempty"`
}

func (j *Adjunto) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		*j = Adjunto{Archivo: s}
		return nil
	}
	type crudo Adjunto
	return json.Unmarshal(b, (*crudo)(j))
}

// MarshalJSON: sin bucle se guarda como texto, igual que antes.
func (j Adjunto) MarshalJSON() ([]byte, error) {
	if !j.Bucle {
		return json.Marshal(j.Archivo)
	}
	type crudo Adjunto
	return json.Marshal(crudo(j))
}

type Opcion struct {
	Letra      string   `json:"letra"`
	Nombre     string   `json:"nombre"`
	Desc       string   `json:"desc,omitempty"`
	Origen     string   `json:"origen,omitempty"`
	Provisoria bool     `json:"provisoria,omitempty"`
	Archivos   []string `json:"archivos,omitempty"` // sonidos (uno por botón)
	Imagenes   []string `json:"imagenes,omitempty"`
}

type Grupo struct {
	Clave    string    `json:"clave"`
	Titulo   string    `json:"titulo,omitempty"`
	Que      string    `json:"que,omitempty"`
	Lamina   string    `json:"lamina,omitempty"`
	Adjuntos []Adjunto `json:"adjuntos,omitempty"` // para mirar o escuchar, sin elegir
	Botones  []Boton   `json:"botones,omitempty"`
	Opciones []Opcion  `json:"opciones,omitempty"`
	Libre    bool      `json:"libre,omitempty"`    // se contesta escribiendo
	SinOtra  bool      `json:"sin_otra,omitempty"` // sin «ninguna, otra vuelta»
}

type Manifiesto struct {
	Pedido string  `json:"pedido,omitempty"`
	Titulo string  `json:"titulo,omitempty"`
	Grupos []Grupo `json:"grupos"`
}

type Definicion struct {
	N          int        `json:"def"`
	Tipo       string     `json:"tipo"` // elegir, preguntar, verificar
	Rol        string     `json:"rol"`
	Fecha      time.Time  `json:"fecha"`
	Dir        string     `json:"dir"` // de dónde se leen los archivos relativos
	Manifiesto string     `json:"manifiesto,omitempty"`
	M          Manifiesto `json:"m"`

	marcas map[string]string // clave del grupo → letra (o "ninguna")
	notas  map[string]string
}

func (d *Definicion) titulo() string {
	if d.M.Titulo != "" {
		return d.M.Titulo
	}
	if len(d.M.Grupos) > 0 && d.M.Grupos[0].Titulo != "" {
		return d.M.Grupos[0].Titulo
	}
	return d.M.Pedido
}

func (d *Definicion) ruta(p string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(d.Dir, p)
}

func (d *Definicion) archivoRel() string {
	return filepath.Join(d.Rol, "elecciones", fmt.Sprintf("def%d.json", d.N))
}

func (d *Definicion) completa() bool {
	for _, g := range d.M.Grupos {
		if g.Libre && len(g.Opciones) == 0 {
			if strings.TrimSpace(d.notas[g.Clave]) == "" {
				return false
			}
		} else if d.marcas[g.Clave] == "" {
			return false
		}
	}
	return true
}

func (d *Definicion) marcadas() int {
	n := 0
	for _, g := range d.M.Grupos {
		if d.marcas[g.Clave] != "" || (g.Libre && len(g.Opciones) == 0 && strings.TrimSpace(d.notas[g.Clave]) != "") {
			n++
		}
	}
	return n
}

// ---------- archivos ----------

var (
	extImagen = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true}
	extSonido = map[string]bool{".ogg": true, ".wav": true, ".mp3": true, ".qoa": true}
	reVersion = regexp.MustCompile(`_v(\d+)$`)
	reDef     = regexp.MustCompile(`^def(\d+)\.json$`)
)

func esImagen(p string) bool { return extImagen[strings.ToLower(filepath.Ext(p))] }
func esSonido(p string) bool { return extSonido[strings.ToLower(filepath.Ext(p))] }

// validar: que estén todos los archivos, de un tipo que la bandeja muestra.
func (d *Definicion) validar() error {
	if len(d.M.Grupos) == 0 {
		return fmt.Errorf("the manifest has no groups («grupos»)")
	}
	claves := map[string]bool{}
	chequear := func(p, que string, img, son bool) error {
		r := d.ruta(p)
		if _, err := os.Stat(r); err != nil {
			return fmt.Errorf("%s: %s does not exist", que, r)
		}
		if img && !son && !esImagen(r) {
			return fmt.Errorf("%s: %s is not an image Chimu shows (png, jpg, gif, webp)", que, r)
		}
		if son && !img && !esSonido(r) {
			return fmt.Errorf("%s: %s is not a sound Chimu plays (ogg, wav, mp3)", que, r)
		}
		return nil
	}
	for gi, g := range d.M.Grupos {
		if g.Clave == "" {
			return fmt.Errorf("group %d has no «clave»", gi+1)
		}
		if claves[g.Clave] {
			return fmt.Errorf("two groups share the clave «%s»", g.Clave)
		}
		claves[g.Clave] = true
		if len(g.Opciones) == 0 && !g.Libre {
			return fmt.Errorf("group «%s» has no options (use \"libre\": true for a written answer)", g.Clave)
		}
		if g.Lamina != "" {
			if err := chequear(g.Lamina, g.Clave+" lamina", true, false); err != nil {
				return err
			}
		}
		for _, j := range g.Adjuntos {
			if err := chequear(j.Archivo, g.Clave+" attachment", true, true); err != nil {
				return err
			}
		}
		letras := map[string]bool{}
		for _, o := range g.Opciones {
			l := strings.ToLower(o.Letra)
			if l == "" || l == "ninguna" || letras[l] {
				return fmt.Errorf("group «%s»: option letters must be present and different («%s»)", g.Clave, o.Letra)
			}
			letras[l] = true
			for _, p := range o.Imagenes {
				if err := chequear(p, g.Clave+"/"+o.Letra, true, false); err != nil {
					return err
				}
			}
			for _, p := range o.Archivos {
				if err := chequear(p, g.Clave+"/"+o.Letra, false, true); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// siguienteDef: el número que sigue en el proyecto (las def ya guardadas en
// cualquier <rol>/elecciones/ y las pendientes).
func (a *App) siguienteDef() int {
	n := 0
	ms, _ := filepath.Glob(filepath.Join(a.proy, "*", "elecciones", "def*.json"))
	for _, m := range ms {
		if s := reDef.FindStringSubmatch(filepath.Base(m)); s != nil {
			if k, _ := strconv.Atoi(s[1]); k > n {
				n = k
			}
		}
	}
	for _, d := range a.ban {
		if d.N > n {
			n = d.N
		}
	}
	return n + 1
}

func (a *App) guardarBandeja() {
	if a.conf == nil || a.casa {
		return
	}
	p := a.conf.Estado("bandeja.json")
	if len(a.ban) == 0 {
		os.Remove(p)
		return
	}
	b, _ := json.MarshalIndent(a.ban, "", " ")
	tmp := p + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, p)
	}
}

func (a *App) cargarBandeja() {
	a.ban, a.banSel, a.banDesp, a.banNota, a.visor = nil, 0, 0, "", nil
	if a.casa {
		return
	}
	leerJSON(a.conf.Estado("bandeja.json"), &a.ban)
	for _, d := range a.ban {
		d.marcas, d.notas = map[string]string{}, map[string]string{}
	}
}

// cerrarBandeja: el equipo se cierra (o Chimu): a los que esperan se les
// avisa; lo pendiente queda guardado para la próxima.
func (a *App) cerrarBandeja(motivo string) {
	for n, chs := range a.espera {
		for _, ch := range chs {
			ch <- fmt.Sprintf("error: %s before %s answered def %d. It is still pending in the inbox: wait again with «chimu esperar %d» once the project is open.", motivo, perfil.Nombre, n, n)
		}
	}
	a.espera = map[int][]chan string{}
	a.guardarBandeja()
	a.pararSonido()
	a.liberarTexturas()
	a.ban, a.vistaBan, a.visor = nil, false, nil
}

// ---------- las órdenes ----------

func absDesde(cwd, p string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(cwd, p)
}

// nuevaDefinicion arma lo que se le pide a la persona a partir de la orden.
func (a *App) nuevaDefinicion(o orden) (*Definicion, error) {
	if a.casa || a.conf == nil {
		return nil, fmt.Errorf("open a project first: the inbox belongs to a project")
	}
	rol := o.Quien
	var pos []string
	que, opciones := "", ""
	for i := 0; i < len(o.Args); i++ {
		switch o.Args[i] {
		case "--rol", "--que", "--opciones":
			if i+1 >= len(o.Args) {
				return nil, fmt.Errorf("%s needs a value", o.Args[i])
			}
			v := o.Args[i+1]
			switch o.Args[i] {
			case "--rol":
				rol = v
			case "--que":
				que = v
			case "--opciones":
				opciones = v
			}
			i++
		default:
			pos = append(pos, o.Args[i])
		}
	}
	if rol == "" {
		return nil, fmt.Errorf("run it from an agent's console in Chimu (or say who asks with --rol <id>)")
	}
	if rol == persona || strings.ContainsAny(rol, "/\\.") {
		return nil, fmt.Errorf("«%s» is not a role", rol)
	}
	d := &Definicion{Rol: rol, Fecha: time.Now(), Dir: o.Cwd, marcas: map[string]string{}, notas: map[string]string{}}
	switch o.Cmd {
	case "elegir", "pick":
		d.Tipo = "elegir"
		if len(pos) != 1 {
			return nil, fmt.Errorf("usage: chimu elegir <opciones.json>   (the format: chimu elegir --help)")
		}
		p := absDesde(o.Cwd, pos[0])
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(b, &d.M); err != nil {
			return nil, fmt.Errorf("%s: %v", p, err)
		}
		d.Manifiesto, d.Dir = p, filepath.Dir(p)
		if d.M.Pedido == "" {
			d.M.Pedido = filepath.Base(filepath.Dir(p))
		}
	case "preguntar", "ask":
		d.Tipo = "preguntar"
		if len(pos) == 0 || strings.TrimSpace(pos[0]) == "" {
			return nil, fmt.Errorf("usage: chimu preguntar \"question\" [--opciones \"A|B|C\"] [--que \"context\"] [files…]")
		}
		g := Grupo{Clave: "respuesta", Titulo: pos[0], Que: que, SinOtra: true}
		for i, op := range strings.Split(opciones, "|") {
			if op = strings.TrimSpace(op); op != "" {
				g.Opciones = append(g.Opciones, Opcion{Letra: string(rune('A' + i)), Nombre: op})
			}
		}
		g.Libre = len(g.Opciones) == 0
		for _, p := range pos[1:] {
			g.Adjuntos = append(g.Adjuntos, Adjunto{Archivo: absDesde(o.Cwd, p)})
		}
		d.M.Grupos = []Grupo{g}
	case "verificar", "verify":
		d.Tipo = "verificar"
		if len(pos) == 0 || strings.TrimSpace(pos[0]) == "" {
			return nil, fmt.Errorf("usage: chimu verificar \"what to check\" [--que \"how to try it\"] [files…]")
		}
		g := Grupo{Clave: "verificacion", Titulo: pos[0], Que: que, SinOtra: true,
			Opciones: []Opcion{{Letra: "aprobado", Nombre: "✓ APPROVED", Desc: "It is right as it is."},
				{Letra: "rechazado", Nombre: "✗ NOT YET", Desc: "Something is missing or wrong: say what in the note."}}}
		for _, p := range pos[1:] {
			g.Adjuntos = append(g.Adjuntos, Adjunto{Archivo: absDesde(o.Cwd, p)})
		}
		d.M.Grupos = []Grupo{g}
	}
	if err := d.validar(); err != nil {
		return nil, err
	}
	d.N = a.siguienteDef()
	a.ban = append(a.ban, d)
	a.guardarBandeja()
	nombre, _ := a.nombreDe(rol)
	a.aviso, a.avisoHasta = fmt.Sprintf("◆ %s needs you: «%s»  (ALT+I)", nombre, d.titulo()), a.t+8
	return d, nil
}

func (a *App) esperarDef(o orden) string {
	if len(o.Args) == 0 {
		return "error: usage: chimu esperar <N>"
	}
	n, err := strconv.Atoi(strings.TrimPrefix(strings.ToLower(o.Args[0]), "def"))
	if err != nil {
		return "error: usage: chimu esperar <N>"
	}
	for _, d := range a.ban {
		if d.N == n {
			a.espera[n] = append(a.espera[n], o.fin)
			return esperarMarca
		}
	}
	if a.casa {
		return "error: open the project first"
	}
	ms, _ := filepath.Glob(filepath.Join(a.proy, "*", "elecciones", fmt.Sprintf("def%d.json", n)))
	if len(ms) == 1 {
		b, _ := os.ReadFile(ms[0])
		rel, _ := filepath.Rel(a.proy, ms[0])
		return fmt.Sprintf("def %d was already answered (%s):\n%s", n, rel, b)
	}
	return fmt.Sprintf("error: there is no def %d in this project", n)
}

func (a *App) listarBandeja() string {
	if len(a.ban) == 0 {
		return "Nothing waiting for " + perfil.Nombre + "."
	}
	var b strings.Builder
	for _, d := range a.ban {
		fmt.Fprintf(&b, "def %-4d %-10s %-12s %s · waiting %s\n", d.N, d.Tipo, d.Rol, d.titulo(), hace(d.Fecha))
	}
	return strings.TrimRight(b.String(), "\n")
}

// ---------- la respuesta ----------

func (a *App) resolver(d *Definicion) {
	eleccion := map[string]string{}
	notas := map[string]string{}
	elegidas := map[string]any{}
	var otra []string
	var resumen []string
	for _, g := range d.M.Grupos {
		m := d.marcas[g.Clave]
		nota := strings.TrimSpace(d.notas[g.Clave])
		if nota != "" {
			notas[g.Clave] = nota
		}
		linea := g.Clave + ": "
		switch {
		case g.Libre && len(g.Opciones) == 0:
			eleccion[g.Clave] = "escrita"
			linea += "«" + nota + "»"
		case m == "ninguna":
			eleccion[g.Clave] = "ninguna"
			otra = append(otra, g.Clave)
			linea += "none, another round"
		default:
			eleccion[g.Clave] = m
			for _, o := range g.Opciones {
				if strings.ToLower(o.Letra) == m {
					var arch, imgs []string
					for _, p := range o.Archivos {
						arch = append(arch, d.ruta(p))
					}
					for _, p := range o.Imagenes {
						imgs = append(imgs, d.ruta(p))
					}
					el := map[string]any{"letra": o.Letra, "nombre": o.Nombre}
					if len(arch) > 0 {
						el["archivos"] = arch
					}
					if len(imgs) > 0 {
						el["imagenes"] = imgs
					}
					elegidas[g.Clave] = el
					linea += o.Letra + " · " + o.Nombre
					if d.Tipo == "verificar" {
						linea = g.Clave + ": " + m
					}
				}
			}
		}
		if nota != "" && !(g.Libre && len(g.Opciones) == 0) {
			linea += " — note: «" + nota + "»"
		}
		resumen = append(resumen, linea)
	}
	version := ""
	if d.Manifiesto != "" {
		if s := reVersion.FindStringSubmatch(filepath.Base(filepath.Dir(d.Manifiesto))); s != nil {
			version = "v" + s[1]
		}
	}
	res := map[string]any{"def": d.N, "tipo": d.Tipo, "rol": d.Rol, "titulo": d.titulo(),
		"fecha": time.Now().Format(time.RFC3339), "pedida": d.Fecha.Format(time.RFC3339),
		"eleccion": eleccion}
	if d.M.Pedido != "" {
		res["pedido"] = d.M.Pedido
	}
	if version != "" {
		res["version"] = version
	}
	if d.Manifiesto != "" {
		if rel, err := filepath.Rel(a.proy, d.Manifiesto); err == nil && !strings.HasPrefix(rel, "..") {
			res["manifiesto"] = rel
		} else {
			res["manifiesto"] = d.Manifiesto
		}
	}
	if len(otra) > 0 {
		res["otra_vuelta"] = otra
	}
	if len(notas) > 0 {
		res["notas"] = notas
	}
	if len(elegidas) > 0 {
		res["elegidas"] = elegidas
	}
	b, _ := json.MarshalIndent(res, "", " ")
	dest := filepath.Join(a.proy, d.archivoRel())
	os.MkdirAll(filepath.Dir(dest), 0o755)
	if fileExists(dest) { // no se pisa: no debería pasar, el número sale de los que hay
		a.aviso, a.avisoHasta = dest+" already exists: not overwritten", a.t+8
		return
	}
	if err := os.WriteFile(dest, append(b, '\n'), 0o644); err != nil {
		a.aviso, a.avisoHasta = "could not save "+dest+": "+err.Error(), a.t+8
		return
	}
	msg := fmt.Sprintf("%s answered def %d («%s»), saved in %s:\n  %s\n%s", perfil.Nombre, d.N, d.titulo(), d.archivoRel(),
		strings.Join(resumen, "\n  "), b)
	es := strings.NewReplacer("none, another round", "ninguna, otra vuelta", " — note: ", " — nota: ").Replace(strings.Join(resumen, "; "))
	consola := personalizar(fmt.Sprintf("[Bandeja de Chimu] {persona} respondió la def %d («%s»): %s. El detalle está en `%s`.",
		d.N, d.titulo(), es, d.archivoRel()))
	a.resueltas[d.N] = resuelta{rol: d.Rol, consola: consola}
	if chs := a.espera[d.N]; len(chs) > 0 {
		for _, ch := range chs {
			ch <- msg
		}
		delete(a.espera, d.N)
	} else {
		a.avisarConsola(d.N)
	}
	// fuera de la bandeja
	for i, x := range a.ban {
		if x == d {
			a.ban = append(a.ban[:i], a.ban[i+1:]...)
			break
		}
	}
	a.guardarBandeja()
	a.pararSonido()
	a.liberarTexturas()
	a.visor, a.banNota, a.banDesp = nil, "", 0
	if a.banSel >= len(a.ban) {
		a.banSel = max(0, len(a.ban)-1)
	}
	a.aviso, a.avisoHasta = fmt.Sprintf("◆ def %d → %s", d.N, d.archivoRel()), a.t+5
	if len(a.ban) == 0 {
		a.vistaBan = false
	}
}

type resuelta struct{ rol, consola string }

// avisarConsola: nadie esperaba la respuesta: se le escribe al agente.
func (a *App) avisarConsola(n int) {
	r, ok := a.resueltas[n]
	if !ok {
		return
	}
	if t := a.terms[r.rol]; t != nil && t.viva.Load() {
		t.Pegar(r.consola)
		t.enviar(ultraviolet.KeyPressEvent{Code: ultraviolet.KeyEnter})
	}
}

// atenderPerdidas: respuestas que no llegaron a quien esperaba (cortó la orden).
func (a *App) atenderPerdidas() {
	for {
		select {
		case n := <-a.perdidas:
			a.avisarConsola(n)
		default:
			return
		}
	}
}

// ---------- imágenes y sonidos ----------

type textura struct {
	tex rl.Texture2D
	ok  bool
}

func (a *App) textura(p string) (rl.Texture2D, bool) {
	if t, ok := a.texs[p]; ok {
		return t.tex, t.ok
	}
	t := textura{}
	if b, err := os.ReadFile(p); err == nil {
		ext := strings.ToLower(filepath.Ext(p))
		if ext == ".webp" { // raylib no lee webp: se pasa a png
			if img, _, err := image.Decode(bytes.NewReader(b)); err == nil {
				var buf bytes.Buffer
				png.Encode(&buf, img)
				b, ext = buf.Bytes(), ".png"
			}
		}
		if ext == ".jpeg" {
			ext = ".jpg"
		}
		im := rl.LoadImageFromMemory(ext, b, int32(len(b)))
		if im != nil && im.Width > 0 {
			t.tex = rl.LoadTextureFromImage(im)
			rl.UnloadImage(im)
			rl.SetTextureFilter(t.tex, rl.FilterPoint) // pixel art: sin suavizar
			t.ok = t.tex.ID > 0
		}
	}
	a.texs[p] = t
	return t.tex, t.ok
}

func (a *App) liberarTexturas() {
	for _, t := range a.texs {
		if t.ok {
			rl.UnloadTexture(t.tex)
		}
	}
	a.texs = map[string]textura{}
}

// escalaEntera: la mayor escala entera que entra (o ½, ⅓… si no entra ni a ×1).
func escalaEntera(w, h int32, mw, mh float32) float32 {
	if w <= 0 || h <= 0 {
		return 1
	}
	k := float32(math.Floor(math.Min(float64(mw)/float64(w), float64(mh)/float64(h))))
	if k >= 1 {
		return k
	}
	for j := float32(2); j < 64; j++ {
		if float32(w)/j <= mw && float32(h)/j <= mh {
			return 1 / j
		}
	}
	return 1.0 / 64
}

func (a *App) tocar(p string, bucle bool) {
	if a.sonando == p {
		a.pararSonido()
		return
	}
	a.tocarCon(p, bucle, 1)
}

// tocarCon: corta lo que suena (con fundido) y arranca p. Suena en el hilo
// de audio (sonido.go), sin depender de los cuadros.
func (a *App) tocarCon(p string, bucle bool, vol float32) {
	a.pararSonido()
	if !mezcla.iniciar() {
		a.aviso, a.avisoHasta = "no audio device", a.t+5
		return
	}
	v := cargarVoz(p)
	if v == nil {
		a.aviso, a.avisoHasta = "could not play "+filepath.Base(p), a.t+5
		return
	}
	v.bucle, v.vol = bucle, vol
	mezcla.sonar(v)
	a.voz, a.sonando = v, p
}

func (a *App) pararSonido() {
	if a.sonando == "" {
		return
	}
	mezcla.apagar(a.voz)
	a.voz, a.sonando = nil, ""
}

// pasoSonido: solo se entera de que un sonido sin bucle terminó.
func (a *App) pasoSonido() {
	if a.sonando != "" && !mezcla.sigue(a.voz) {
		a.voz, a.sonando = nil, ""
	}
}

// ---------- la pantalla ----------

// clic: un clic en r dentro del área visible, que ningún control de
// adentro tomó antes en este cuadro.
func (a *App) clic(r rl.Rectangle) bool {
	if a.clicTomado || a.visor != nil || !rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
		return false
	}
	if !a.encima(r) {
		return false
	}
	a.clicTomado = true
	return true
}

func (a *App) encima(r rl.Rectangle) bool {
	p := rl.GetMousePosition()
	return a.visor == nil && rl.CheckCollisionPointRec(p, r) && rl.CheckCollisionPointRec(p, a.recorte)
}

func (a *App) chip(s string, x, y float32, col rl.Color, activo bool) (float32, bool) {
	f := a.fUIc
	w := f.Medir(s) + 22
	r := rl.Rectangle{X: x, Y: y, Width: w, Height: float32(f.Tam) + 14}
	fondo := rl.Color{col.R / 8, col.G / 8, col.B / 8, 255}
	if activo {
		fondo = rl.Color{col.R / 3, col.G / 3, col.B / 3, 255}
	} else if a.encima(r) {
		fondo = rl.Color{col.R / 5, col.G / 5, col.B / 5, 255}
	}
	borde := rl.Color{col.R, col.G, col.B, 140}
	if activo {
		borde = col
	}
	chaflan(r.X, r.Y, r.Width, r.Height, 5, fondo, borde)
	f.Texto(s, r.X+11, r.Y+6, col)
	return w, a.clic(r)
}

func (a *App) botonBandeja(x, y float32) float32 {
	n := len(a.ban)
	s := "◆ INBOX"
	if n > 0 {
		s = fmt.Sprintf("◆ INBOX · %d", n)
		if a.barraCorta {
			s = fmt.Sprintf("◆ %d", n)
		}
	}
	w := a.fUI.Medir(s) + 24
	b := rl.Rectangle{X: x, Y: y, Width: w, Height: 30}
	enc := rl.CheckCollisionPointRec(rl.GetMousePosition(), b)
	col := tenue
	if n > 0 {
		col = ambarUI
	}
	fondo := rl.Color{col.R / 7, col.G / 7, col.B / 7, 230}
	if enc {
		fondo = rl.Color{col.R / 3, col.G / 3, col.B / 3, 240}
	}
	borde := col
	if n > 0 && !a.vistaBan {
		borde.A = uint8(150 + 105*math.Sin(float64(a.t*4)))
	}
	chaflan(b.X, b.Y, b.Width, b.Height, 6, fondo, borde)
	a.fUI.Texto(s, b.X+12, b.Y+5, col)
	if enc && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
		a.alternarBandeja()
	}
	return w
}

func (a *App) alternarBandeja() {
	if a.casa {
		return
	}
	a.vistaBan = !a.vistaBan
	a.visor, a.banNota = nil, ""
	if !a.vistaBan {
		a.pararSonido()
	}
}

// entradaBandeja: el teclado en la pantalla de la bandeja.
func (a *App) entradaBandeja() {
	alt := rl.IsKeyDown(rl.KeyLeftAlt)
	if rl.IsKeyPressed(rl.KeyF11) {
		rl.ToggleBorderlessWindowed()
	}
	if a.visor != nil {
		a.entradaVisor()
		for rl.GetCharPressed() != 0 {
		}
		return
	}
	if alt && rl.IsKeyPressed(rl.KeyI) || (a.banNota == "" && rl.IsKeyPressed(rl.KeyEscape)) {
		a.alternarBandeja()
		for rl.GetCharPressed() != 0 {
		}
		return
	}
	d := a.defSel()
	if d == nil || a.banNota == "" {
		for rl.GetCharPressed() != 0 {
		}
		return
	}
	// escribiendo la nota de un grupo
	for {
		c := rl.GetCharPressed()
		if c == 0 {
			break
		}
		d.notas[a.banNota] += string(rune(c))
	}
	if pulsada(rl.KeyBackspace) && d.notas[a.banNota] != "" {
		rs := []rune(d.notas[a.banNota])
		d.notas[a.banNota] = string(rs[:len(rs)-1])
	}
	ctrl := rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl)
	if ctrl && rl.IsKeyPressed(rl.KeyV) {
		d.notas[a.banNota] += strings.ReplaceAll(rl.GetClipboardText(), "\n", " ")
	}
	if ctrl && rl.IsKeyPressed(rl.KeyU) {
		d.notas[a.banNota] = ""
	}
	if rl.IsKeyPressed(rl.KeyEnter) || rl.IsKeyPressed(rl.KeyKpEnter) || rl.IsKeyPressed(rl.KeyEscape) || rl.IsKeyPressed(rl.KeyTab) {
		a.banNota = ""
	}
}

func (a *App) defSel() *Definicion {
	if len(a.ban) == 0 {
		return nil
	}
	a.banSel = clampI(a.banSel, 0, len(a.ban)-1)
	return a.ban[a.banSel]
}

func (a *App) cuadroBandeja(W, H, top, pie float32) {
	m := float32(14)
	a.clicTomado = false
	cuerpoY := top + m
	cuerpoH := H - pie - cuerpoY - m
	lw := float32(math.Max(320, math.Min(float64(W)*0.22, 420)))
	lista := rl.Rectangle{X: m, Y: cuerpoY, Width: lw, Height: cuerpoH}
	det := rl.Rectangle{X: m*2 + lw, Y: cuerpoY, Width: W - lw - 3*m, Height: cuerpoH}

	// la lista de lo pendiente
	in := panel(a.fUI, lista.X, lista.Y, lista.Width, lista.Height, "INBOX // FOR YOU", ambarUI, a.t)
	a.recorte = in
	y := in.Y + 6
	f := a.fUIc
	if len(a.ban) == 0 {
		a.fUI.Texto("Nothing waiting for you.", in.X+8, y+10, tenue)
	}
	for i, d := range a.ban {
		h := float32(f.Tam)*3 + 30
		r := rl.Rectangle{X: in.X, Y: y, Width: in.Width, Height: h}
		col := a.colorRolID(d.Rol)
		sel := i == a.banSel
		fondo, borde := rl.Color{col.R / 10, col.G / 10, col.B / 10, 255}, rl.Color{col.R, col.G, col.B, 70}
		if sel {
			fondo, borde = rl.Color{col.R / 4, col.G / 4, col.B / 4, 255}, col
		} else if a.encima(r) {
			fondo = rl.Color{col.R / 6, col.G / 6, col.B / 6, 255}
		}
		chaflan(r.X, r.Y, r.Width, r.Height, 8, fondo, borde)
		nombre, _ := a.nombreDe(d.Rol)
		f.Texto(fmt.Sprintf("◆ DEF %d · %s", d.N, mayus(nombre)), r.X+12, r.Y+8, col)
		tipo := map[string]string{"elegir": "PICK", "preguntar": "QUESTION", "verificar": "VERIFY"}[d.Tipo]
		f.Texto(tipo, r.X+r.Width-f.Medir(tipo)-12, r.Y+8, tenue)
		t := d.titulo()
		for f.Medir(t) > r.Width-24 && len([]rune(t)) > 2 {
			rs := []rune(t)
			t = string(rs[:len(rs)-2]) + "…"
		}
		f.Texto(t, r.X+12, r.Y+12+float32(f.Tam), textoUI)
		est := fmt.Sprintf("%d/%d marked · %s ago", d.marcadas(), len(d.M.Grupos), hace(d.Fecha))
		f.Texto(est, r.X+12, r.Y+16+float32(f.Tam)*2, tenue)
		if a.clic(r) && a.banSel != i {
			a.banSel, a.banDesp, a.banNota, a.visor = i, 0, "", nil
			a.pararSonido()
		}
		y += h + 8
	}
	// volver
	vb := "▤ CONSOLES  ESC"
	vw := a.fUI.Medir(vb) + 24
	vr := rl.Rectangle{X: in.X, Y: in.Y + in.Height - 34, Width: vw, Height: 32}
	chaflan(vr.X, vr.Y, vr.Width, vr.Height, 6, rl.Color{0, 20, 26, 255}, cianNeon)
	a.fUI.Texto(vb, vr.X+12, vr.Y+6, cianNeon)
	a.recorte = rl.Rectangle{X: 0, Y: 0, Width: W, Height: H}
	if a.clic(vr) {
		a.alternarBandeja()
	}

	d := a.defSel()
	if d == nil {
		panel(a.fUI, det.X, det.Y, det.Width, det.Height, "DEFINITION", ambarUI, a.t)
		return
	}
	a.detalle(d, det)
}

func hace(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

// detalle: la definición elegida, con scroll, y el GO abajo.
func (a *App) detalle(d *Definicion, rr rl.Rectangle) {
	nombre, col := a.nombreDe(d.Rol)
	in := panel(a.fUI, rr.X, rr.Y, rr.Width, rr.Height, fmt.Sprintf("DEF %d // %s", d.N, mayus(nombre)), col, a.t)
	pieH := float32(58)
	area := rl.Rectangle{X: in.X, Y: in.Y, Width: in.Width, Height: in.Height - pieH}
	a.recorte = area
	if rl.CheckCollisionPointRec(rl.GetMousePosition(), area) && a.visor == nil {
		a.banDesp -= rl.GetMouseWheelMove() * 90
	}
	rl.BeginScissorMode(int32(area.X), int32(area.Y), int32(area.Width), int32(area.Height))
	x, w := area.X+8, area.Width-16
	y0 := area.Y + 6 - a.banDesp
	y := y0
	// encabezado
	tit := d.titulo()
	if d.M.Pedido != "" && d.Tipo == "elegir" {
		tit = d.M.Pedido + " · " + tit
	}
	for _, l := range acomodar(a.fTit, tit, w) {
		a.fTit.Texto(l, x, y, textoUI)
		y += float32(a.fTit.Tam) + 6
	}
	que := map[string]string{"elegir": "picks", "preguntar": "a question", "verificar": "to verify"}[d.Tipo]
	sub := fmt.Sprintf("%s · %s · asked %s ago · the answer goes to %s", nombre, que, hace(d.Fecha), d.archivoRel())
	a.fUIc.Texto(sub, x, y, tenue)
	y += float32(a.fUIc.Tam) + 22
	for gi := range d.M.Grupos {
		y = a.grupo(d, gi, x, y, w, area)
		y += 30
	}
	alto := y - y0
	rl.EndScissorMode()
	maxD := float32(math.Max(0, float64(alto-area.Height+20)))
	a.banDesp = float32(clampF(float64(a.banDesp), 0, float64(maxD)))
	if maxD > 0 { // barra de scroll
		bh := area.Height * area.Height / (alto + 20)
		by := area.Y + (area.Height-bh)*a.banDesp/maxD
		rl.DrawRectangle(int32(area.X+area.Width+4), int32(by), 3, int32(bh), rl.Color{col.R, col.G, col.B, 120})
	}

	// el pie: estado y GO
	a.recorte = rl.Rectangle{X: rr.X, Y: in.Y + in.Height - pieH, Width: rr.Width, Height: pieH + 20}
	py := in.Y + in.Height - pieH + 12
	rl.DrawRectangle(int32(in.X), int32(py-12), int32(in.Width), 1, rl.Color{col.R, col.G, col.B, 60})
	listo := d.completa()
	est := fmt.Sprintf("%d of %d answered", d.marcadas(), len(d.M.Grupos))
	if !listo {
		est += " · GO lights up when everything has an answer"
	}
	a.fUI.Texto(est, in.X+8, py+8, tenue)
	g := "GO ▶"
	gw := a.fTit.Medir(g) + 50
	gr := rl.Rectangle{X: in.X + in.Width - gw, Y: py, Width: gw, Height: 42}
	gc := rl.Color{60, 60, 70, 255}
	fondo := rl.Color{10, 10, 14, 255}
	if listo {
		gc = verdeUI
		fondo = rl.Color{0, 40, 16, 255}
		if a.encima(gr) {
			fondo = rl.Color{0, 90, 36, 255}
		}
		gc.A = uint8(190 + 65*math.Sin(float64(a.t*4)))
	}
	chaflan(gr.X, gr.Y, gr.Width, gr.Height, 8, fondo, gc)
	a.fTit.Texto(g, gr.X+25, gr.Y+5, gc)
	if listo && a.clic(gr) {
		a.resolver(d)
	}
	a.recorte = rl.Rectangle{}
}

// grupo dibuja una pregunta: su texto, la lámina, los adjuntos, las
// opciones y la nota. Devuelve dónde termina.
func (a *App) grupo(d *Definicion, gi int, x, y, w float32, area rl.Rectangle) float32 {
	g := d.M.Grupos[gi]
	f, fu := a.fUIc, a.fUI
	marca := d.marcas[g.Clave]
	titulo := g.Titulo
	if titulo == "" {
		titulo = g.Clave
	}
	if len(d.M.Grupos) > 1 {
		titulo = fmt.Sprintf("%d · %s", gi+1, titulo)
	}
	estado := "—"
	switch {
	case marca == "ninguna":
		estado = "∅ ANOTHER ROUND"
	case marca != "":
		estado = "✓ " + mayus(marca)
	}
	ew := fu.Medir(estado)
	for _, l := range acomodar(fu, titulo, w-ew-30) {
		fu.Texto(l, x, y, ambarUI)
		y += float32(fu.Tam) + 6
	}
	fu.Texto(estado, x+w-ew, y-float32(fu.Tam)-6, map[bool]rl.Color{true: verdeUI, false: tenue}[marca != ""])
	rl.DrawRectangle(int32(x), int32(y+2), int32(w), 1, rl.Color{ambarUI.R, ambarUI.G, ambarUI.B, 60})
	y += 12
	if g.Que != "" {
		for _, l := range acomodar(f, g.Que, w) {
			f.Texto(l, x, y, textoUI)
			y += float32(f.Tam) + 5
		}
		y += 10
	}
	imgs := imagenesGrupo(d, gi)
	// la lámina, entera
	if g.Lamina != "" {
		p := d.ruta(g.Lamina)
		if tex, ok := a.textura(p); ok {
			k := escalaEntera(tex.Width, tex.Height, w, float32(math.Max(300, float64(area.Height)*0.8)))
			iw, ih := float32(tex.Width)*k, float32(tex.Height)*k
			r := rl.Rectangle{X: x, Y: y, Width: iw, Height: ih}
			rl.DrawTexturePro(tex, rl.Rectangle{Width: float32(tex.Width), Height: float32(tex.Height)}, r, rl.Vector2{}, 0, rl.White)
			if a.encima(r) {
				rl.DrawRectangleLinesEx(r, 1, ambarUI)
			}
			if a.clic(r) {
				a.abrirVisor(d, gi, indiceImg(imgs, p))
			}
			y += ih + 14
		}
	}
	// adjuntos: para mirar o escuchar
	if len(g.Adjuntos) > 0 {
		ax := x
		fila := float32(0)
		for _, j := range g.Adjuntos {
			p := d.ruta(j.Archivo)
			switch {
			case esImagen(p):
				tex, ok := a.textura(p)
				if !ok {
					continue
				}
				k := escalaEntera(tex.Width, tex.Height, float32(math.Min(float64(w), 520)), 360)
				iw, ih := float32(tex.Width)*k, float32(tex.Height)*k
				if ax > x && ax+iw > x+w {
					ax, y, fila = x, y+fila+10, 0
				}
				r := rl.Rectangle{X: ax, Y: y, Width: iw, Height: ih}
				rl.DrawTexturePro(tex, rl.Rectangle{Width: float32(tex.Width), Height: float32(tex.Height)}, r, rl.Vector2{}, 0, rl.White)
				if a.clic(r) {
					a.abrirVisor(d, gi, indiceImg(imgs, p))
				}
				ax += iw + 10
				fila = float32(math.Max(float64(fila), float64(ih)))
			case esSonido(p):
				s := "▶ " + filepath.Base(p)
				if j.Bucle {
					s = "⟳ " + filepath.Base(p)
				}
				if a.sonando == p {
					s = "■ " + filepath.Base(p)
				}
				cw := f.Medir(s) + 22
				if ax > x && ax+cw > x+w {
					ax, y, fila = x, y+fila+10, 0
				}
				_, c := a.chip(s, ax, y, cianNeon, a.sonando == p)
				if c {
					a.tocar(p, j.Bucle)
				}
				ax += cw + 8
				fila = float32(math.Max(float64(fila), float64(f.Tam+14)))
			default:
				if ax > x {
					ax, y, fila = x, y+fila+10, 0
				}
				f.Texto("▸ "+p, ax, y, tenue)
				y += float32(f.Tam) + 6
			}
		}
		y += fila + 16
	}
	// las opciones, en tarjetas
	if len(g.Opciones) > 0 {
		cols := int(math.Max(1, math.Floor(float64(w+12)/430)))
		if len(g.Opciones) < cols {
			cols = len(g.Opciones)
		}
		cw := (w - float32(cols-1)*12) / float32(cols)
		for i := 0; i < len(g.Opciones); i += cols {
			h := float32(0)
			for j := i; j < i+cols && j < len(g.Opciones); j++ {
				h = float32(math.Max(float64(h), float64(a.tarjeta(d, gi, j, 0, 0, cw, 0, false))))
			}
			for j := i; j < i+cols && j < len(g.Opciones); j++ {
				a.tarjeta(d, gi, j, x+float32(j-i)*(cw+12), y, cw, h, true)
			}
			y += h + 12
		}
	}
	// «ninguna, otra vuelta» y la nota
	nx := x
	if len(g.Opciones) > 0 && !g.SinOtra {
		cw, c := a.chip("∅ NONE · ANOTHER ROUND", x, y, rojoNeon, marca == "ninguna")
		if c {
			if marca == "ninguna" {
				delete(d.marcas, g.Clave)
			} else {
				d.marcas[g.Clave] = "ninguna"
			}
		}
		nx += cw + 12
	}
	rot := "NOTE"
	if g.Libre && len(g.Opciones) == 0 {
		rot = "ANSWER"
	}
	nr := rl.Rectangle{X: nx, Y: y, Width: x + w - nx, Height: float32(f.Tam) + 14}
	foco := a.banNota == g.Clave && a.defSel() == d
	nota := d.notas[g.Clave]
	lineas := acomodar(f, rot+" ▸ "+nota+map[bool]string{true: "▌", false: ""}[foco && int(a.t*2)%2 == 0], nr.Width-22)
	if nota == "" && !foco {
		lineas = []string{rot + " ▸ " + map[bool]string{true: "write your answer (click here)", false: "optional, click to write"}[rot == "ANSWER"]}
	}
	nr.Height = float32(len(lineas))*(float32(f.Tam)+5) + 9
	borde := rl.Color{cianNeon.R, cianNeon.G, cianNeon.B, 70}
	if foco {
		borde = cianNeon
	}
	chaflan(nr.X, nr.Y, nr.Width, nr.Height, 5, rl.Color{0, 10, 14, 255}, borde)
	for i, l := range lineas {
		c := textoUI
		if nota == "" && !foco {
			c = tenue
		}
		f.Texto(l, nr.X+11, nr.Y+6+float32(i)*(float32(f.Tam)+5), c)
	}
	if a.clic(nr) {
		a.banNota = g.Clave
	} else if foco && rl.IsMouseButtonPressed(rl.MouseButtonLeft) && !rl.CheckCollisionPointRec(rl.GetMousePosition(), nr) {
		a.banNota = ""
	}
	return y + nr.Height
}

// tarjeta de una opción. Con dibujar=false solo mide (devuelve el alto).
func (a *App) tarjeta(d *Definicion, gi, oi int, x, y, w, h float32, dibujar bool) float32 {
	g := d.M.Grupos[gi]
	o := g.Opciones[oi]
	f, fu, ft := a.fUIc, a.fUI, a.fTit
	letra := strings.ToLower(o.Letra)
	marcada := d.marcas[g.Clave] == letra
	pad := float32(14)
	r := rl.Rectangle{X: x, Y: y, Width: w, Height: h}
	if dibujar {
		fondo, borde := rl.Color{14, 6, 20, 255}, rl.Color{ambarUI.R, ambarUI.G, ambarUI.B, 60}
		if marcada {
			fondo, borde = rl.Color{0, 36, 16, 255}, verdeUI
		} else if a.encima(r) {
			fondo, borde = rl.Color{24, 12, 32, 255}, rl.Color{ambarUI.R, ambarUI.G, ambarUI.B, 140}
		}
		chaflan(x, y, w, h, 10, fondo, borde)
		if marcada {
			chaflan(x+2, y+2, w-4, h-4, 9, rl.Color{}, rl.Color{0, 255, 102, 90})
		}
	}
	cy := y + pad
	cx := x + pad
	// letra y nombre
	if len([]rune(o.Letra)) <= 2 {
		lc := ambarUI
		if marcada {
			lc = verdeUI
		}
		if dibujar {
			ft.Texto(o.Letra, cx, cy-2, lc)
		}
		cx += ft.Medir(o.Letra) + 14
	}
	nombre := o.Nombre
	if marcada {
		nombre = "✓ " + nombre
	}
	tag := ""
	if o.Provisoria {
		tag = "CURRENT"
	}
	tw := float32(0)
	if tag != "" {
		tw = f.Medir(tag) + 16
	}
	ny := cy
	for _, l := range acomodar(fu, nombre, x+w-pad-cx-tw) {
		if dibujar {
			fu.Texto(l, cx, ny+2, textoUI)
		}
		ny += float32(fu.Tam) + 5
	}
	if tag != "" && dibujar {
		chaflan(x+w-pad-tw+6, cy+2, tw-6, float32(f.Tam)+8, 4, rl.Color{0, 20, 26, 255}, cianNeon)
		f.Texto(tag, x+w-pad-tw+11, cy+5, cianNeon)
	}
	cy = float32(math.Max(float64(ny), float64(cy+float32(ft.Tam)))) + 8
	iw := w - 2*pad
	if o.Desc != "" {
		for _, l := range acomodar(f, o.Desc, iw) {
			if dibujar {
				f.Texto(l, x+pad, cy, rl.Color{0xb8, 0xb2, 0xcc, 255})
			}
			cy += float32(f.Tam) + 4
		}
		cy += 6
	}
	if o.Origen != "" {
		for _, l := range acomodar(f, "↳ "+o.Origen, iw) {
			if dibujar {
				f.Texto(l, x+pad, cy, tenue)
			}
			cy += float32(f.Tam) + 4
		}
		cy += 6
	}
	// imágenes: miniaturas a escala entera
	if len(o.Imagenes) > 0 {
		imgs := imagenesGrupo(d, gi)
		caja := float32(math.Min(float64(iw), 260))
		if len(o.Imagenes) == 1 {
			caja = iw
		}
		ix, fila := x+pad, float32(0)
		for _, p := range o.Imagenes {
			p = d.ruta(p)
			tex, ok := a.textura(p)
			if !ok {
				continue
			}
			k := escalaEntera(tex.Width, tex.Height, caja, 220)
			tw, th := float32(tex.Width)*k, float32(tex.Height)*k
			if ix > x+pad && ix+tw > x+w-pad {
				ix, cy, fila = x+pad, cy+fila+8, 0
			}
			ri := rl.Rectangle{X: ix, Y: cy, Width: tw, Height: th}
			if dibujar {
				rl.DrawTexturePro(tex, rl.Rectangle{Width: float32(tex.Width), Height: float32(tex.Height)}, ri, rl.Vector2{}, 0, rl.White)
				if a.encima(ri) {
					rl.DrawRectangleLinesEx(ri, 1, ambarUI)
				}
				if a.clic(ri) {
					a.abrirVisor(d, gi, indiceImg(imgs, p))
				}
			}
			ix += tw + 8
			fila = float32(math.Max(float64(fila), float64(th)))
		}
		cy += fila + 10
	}
	// sonidos: un botón por archivo
	if len(o.Archivos) > 0 {
		bx := x + pad
		alto := float32(f.Tam) + 14
		for i, p := range o.Archivos {
			p = d.ruta(p)
			rot := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
			bucle := false
			if i < len(g.Botones) {
				rot, bucle = g.Botones[i].Rotulo, g.Botones[i].Bucle
			}
			s := "▶ " + rot
			if bucle {
				s = "⟳ " + rot
			}
			if a.sonando == p {
				s = "■ " + rot
			}
			bw := f.Medir(s) + 22
			if bx > x+pad && bx+bw > x+w-pad {
				bx, cy = x+pad, cy+alto+6
			}
			if dibujar {
				if _, c := a.chip(s, bx, cy, cianNeon, a.sonando == p); c {
					a.tocar(p, bucle)
				}
			}
			bx += bw + 8
		}
		cy += alto + 10
	}
	alto := cy - y + pad - 6
	if dibujar && a.clic(r) {
		if marcada {
			delete(d.marcas, g.Clave)
		} else {
			d.marcas[g.Clave] = letra
		}
	}
	return alto
}

// ---------- el visor: una imagen grande ----------

type imgRef struct {
	ruta   string
	opcion int // -1: la lámina o un adjunto
	pie    string
}

type visor struct {
	d      *Definicion
	g, i   int
	real   bool
	dx, dy float32 // desplazamiento en tamaño real (rueda; con Shift, de costado)
}

func imagenesGrupo(d *Definicion, gi int) []imgRef {
	g := d.M.Grupos[gi]
	var out []imgRef
	if g.Lamina != "" {
		out = append(out, imgRef{d.ruta(g.Lamina), -1, "the full sheet"})
	}
	for _, j := range g.Adjuntos {
		if p := j.Archivo; esImagen(p) {
			out = append(out, imgRef{d.ruta(p), -1, filepath.Base(p)})
		}
	}
	for oi, o := range g.Opciones {
		for _, p := range o.Imagenes {
			out = append(out, imgRef{d.ruta(p), oi, o.Letra + " · " + o.Nombre})
		}
	}
	return out
}

func indiceImg(imgs []imgRef, p string) int {
	for i, r := range imgs {
		if r.ruta == p {
			return i
		}
	}
	return 0
}

func (a *App) abrirVisor(d *Definicion, gi, i int) {
	a.visor = &visor{d: d, g: gi, i: i}
	a.banNota = ""
}

func (a *App) entradaVisor() {
	v := a.visor
	imgs := imagenesGrupo(v.d, v.g)
	if len(imgs) == 0 || rl.IsKeyPressed(rl.KeyEscape) {
		a.visor = nil
		return
	}
	if pulsada(rl.KeyRight) || pulsada(rl.KeyDown) {
		v.i, v.dx, v.dy = (v.i+1)%len(imgs), 0, 0
	}
	if pulsada(rl.KeyLeft) || pulsada(rl.KeyUp) {
		v.i, v.dx, v.dy = (v.i-1+len(imgs))%len(imgs), 0, 0
	}
	if rl.IsKeyPressed(rl.KeyOne) || rl.IsKeyPressed(rl.KeyR) {
		v.real = !v.real
	}
	if rl.IsKeyPressed(rl.KeyEnter) || rl.IsKeyPressed(rl.KeyKpEnter) {
		a.elegirDesdeVisor()
	}
}

func (a *App) elegirDesdeVisor() {
	v := a.visor
	imgs := imagenesGrupo(v.d, v.g)
	if oi := imgs[v.i].opcion; oi >= 0 {
		g := v.d.M.Grupos[v.g]
		v.d.marcas[g.Clave] = strings.ToLower(g.Opciones[oi].Letra)
		a.visor = nil
	}
}

func (a *App) dibujarVisor(W, H float32) {
	v := a.visor
	imgs := imagenesGrupo(v.d, v.g)
	if len(imgs) == 0 {
		a.visor = nil
		return
	}
	v.i = clampI(v.i, 0, len(imgs)-1)
	ref := imgs[v.i]
	rl.DrawRectangle(0, 0, int32(W), int32(H), rl.Color{2, 0, 4, 245})
	g := v.d.M.Grupos[v.g]
	cab := fmt.Sprintf("%s   ·   %s   ·   %d / %d", g.Titulo, ref.pie, v.i+1, len(imgs))
	if ref.opcion >= 0 && v.d.marcas[g.Clave] == strings.ToLower(g.Opciones[ref.opcion].Letra) {
		cab += "   ✓ PICKED"
	}
	a.fUI.Texto(cab, 30, 22, ambarUI)
	tex, ok := a.textura(ref.ruta)
	if ok {
		k := escalaEntera(tex.Width, tex.Height, W-60, H-140)
		if v.real {
			k = 1
		}
		iw, ih := float32(tex.Width)*k, float32(tex.Height)*k
		r := rl.Rectangle{X: float32(math.Floor(float64(W/2 - iw/2))), Y: float32(math.Floor(float64(64 + (H-140)/2 - ih/2))), Width: iw, Height: ih}
		if v.real { // más grande que la pantalla: se recorre con la rueda
			rueda := rl.GetMouseWheelMove() * 140
			if rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift) {
				v.dx -= rueda
			} else {
				v.dy -= rueda
			}
			if iw > W-60 {
				v.dx = float32(clampF(float64(v.dx), 0, float64(iw-(W-60))))
				r.X = 30 - v.dx
			}
			if ih > H-140 {
				v.dy = float32(clampF(float64(v.dy), 0, float64(ih-(H-140))))
				r.Y = 64 - v.dy
			}
			rl.BeginScissorMode(30, 64, int32(W-60), int32(H-140))
		}
		rl.DrawTexturePro(tex, rl.Rectangle{Width: float32(tex.Width), Height: float32(tex.Height)}, r, rl.Vector2{}, 0, rl.White)
		if v.real {
			rl.EndScissorMode()
		}
		esc := fmt.Sprintf("×%g", k)
		if v.real && (iw > W-60 || ih > H-140) {
			esc += " · wheel scrolls (shift: sideways)"
		}
		if k < 1 {
			esc = fmt.Sprintf("1/%d", int(math.Round(float64(1/k))))
		}
		a.fUIc.Texto(fmt.Sprintf("%d × %d px · %s", tex.Width, tex.Height, esc), 30, H-40, tenue)
	} else {
		a.fUI.Texto("✕ could not load "+ref.ruta, 30, H/2, rojoNeon)
	}
	// los botones de abajo
	a.recorte = rl.Rectangle{X: 0, Y: 0, Width: W, Height: H}
	vis := a.visor
	a.visor = nil // los chips solo responden sin visor: se apaga un momento
	bx := W - 30
	boton := func(s string, col rl.Color) bool {
		bx -= a.fUIc.Medir(s) + 22
		_, c := a.chip(s, bx, H-50, col, false)
		bx -= 10
		return c
	}
	cerrar := boton("ESC CLOSE", tenue)
	if ref.opcion >= 0 && boton("ENTER PICK THIS", verdeUI) {
		a.visor = vis
		a.elegirDesdeVisor()
		vis = a.visor
	}
	real := boton(map[bool]string{true: "R FIT", false: "R REAL SIZE"}[v.real], cianNeon)
	sig := boton("→", cianNeon)
	ant := boton("←", cianNeon)
	a.visor = vis
	switch {
	case cerrar:
		a.visor = nil
	case vis == nil:
	case real:
		v.real = !v.real
	case sig:
		v.i, v.dx, v.dy = (v.i+1)%len(imgs), 0, 0
	case ant:
		v.i, v.dx, v.dy = (v.i-1+len(imgs))%len(imgs), 0, 0
	}
}

// ayudaElegir: el formato del manifiesto, para `chimu elegir --help`.
const ayudaElegir = `chimu elegir <opciones.json>     (also: pick)
chimu preguntar "question" [--opciones "A|B|C"] [--que "context"] [files…]     (also: ask)
chimu verificar "what to check" [--que "how to try it"] [files…]               (also: verify)
chimu esperar <N>       wait again for def N (if your command was cut)
chimu bandeja           what is waiting for the person (also: inbox)
--rol ID                on elegir, preguntar or verificar: on behalf of that role (when it is not
                        run from the role's own terminal)

Everything the person has to pick, answer or verify goes through Chimu's
inbox (◆ INBOX). The command waits until they answer and press GO: run it in
the background (Bash with run_in_background) and you are told when it ends.
The answer is printed (a summary and the JSON) and saved in
<project>/<role>/elecciones/def<N>.json. Files can be images (png, jpg, gif,
webp: shown sharp, at whole-number scales) or sounds (ogg, wav, mp3).

The options manifest (paths relative to the manifest):
{"pedido": "PD-029", "titulo": "Interaction sounds",
 "grupos": [
   {"clave": "cart", "titulo": "Add to and remove from the cart",
    "que": "what is being decided (optional)",
    "lamina": "sheet.png",                       (optional: the whole sheet above)
    "adjuntos": ["reference.png", "now.ogg"],    (optional: to look at or listen to;
                {"archivo": "now.ogg", "bucle": true} plays a sound in a loop)
    "botones": [{"rotulo": "add", "bucle": false}, {"rotulo": "remove"}],   ("bucle": true loops it)
    "opciones": [
      {"letra": "A", "nombre": "…", "desc": "…", "origen": "…", "provisoria": true,
       "archivos": ["add_a.ogg", "remove_a.ogg"],  (one per button)
       "imagenes": ["a.png"]},
      {"letra": "B", …}]},
   {"clave": "name", "titulo": "What do we call it?", "libre": true}]}

One group per question. "provisoria" marks what is in use today. Every group
also offers «none, another round» (unless "sin_otra": true), and a note.
"libre": true without options is a written answer.

The saved answer:
{"def": 7, "tipo": "elegir", "rol": "sonidista", "pedido": "PD-029", "version": "v2",
 "eleccion": {"cart": "b", "name": "escrita"}, "otra_vuelta": [],
 "notas": {"cart": "lower", "name": "the pick"},
 "elegidas": {"cart": {"letra": "B", "nombre": "…", "archivos": [abs…], "imagenes": [abs…]}}}
For verificar, eleccion is {"verificacion": "aprobado" | "rechazado"}; for
preguntar, {"respuesta": "a" | "b" | … | "escrita"} (the text is in notas).`

var ordenesBandeja = map[string]bool{"elegir": true, "pick": true, "preguntar": true, "ask": true, "verificar": true, "verify": true}
