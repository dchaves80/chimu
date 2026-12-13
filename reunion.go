package main

// Reuniones de equipo. El orquestador convoca (`chimu reunion "tema"`) y
// Chimu reparte la palabra por rondas: a cada agente le escribe en su
// consola que le toca, el agente lee el acta (así escucha a los anteriores)
// y habla con `chimu decir "…"`, que Chimu agrega al acta y pasa el turno.
// Con `--a <id>` le hace una pregunta a otro, que contesta enseguida
// (como mucho 2 repreguntas encadenadas). La persona tiene su turno en el
// panel MEETING, y el orquestador abre y cierra con las conclusiones.

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	ultraviolet "github.com/charmbracelet/ultraviolet"
	rl "github.com/gen2brain/raylib-go/raylib"
)

const (
	persona     = "persona" // id de la persona en la reunión
	maxRepreg   = 2         // repreguntas encadenadas por turno
	turnoMaximo = 12 * 60   // segundos antes de dar el turno por perdido
)

type turno struct {
	quien    string
	ronda    int
	tipo     string // abrir, ronda, respuesta, cerrar
	deQuien  string // quien preguntó (respuesta)
	pregunta string
	prof     int
	// en curso
	dado      bool
	desde     float32
	vioOcup   bool
	libreDesd float32
}

type intervencion struct {
	quien, titulo, texto string
}

type Reunion struct {
	tema    string
	abierta bool   // sin tema fijo: los temas salen en la reunión
	acta    string // ruta absoluta
	part    []string
	rondas  int
	cola    []*turno
	actual  *turno
	dichas  []intervencion
	entrada string
	desp    float32
	fin     bool
	finT    float32
}

var reSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slug(s string) string {
	s = strings.ToLower(s)
	s = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ñ", "n", "ü", "u").Replace(s)
	s = strings.Trim(reSlug.ReplaceAllString(s, "-"), "-")
	if len(s) > 40 {
		s = strings.Trim(s[:40], "-")
	}
	if s == "" {
		s = "reunion"
	}
	return s
}

// dirReuniones: al lado de la bitácora (doc/94-bitacora.md → doc/reuniones).
func (c *Config) dirReuniones(proy string) string {
	d := "reuniones"
	if c.Bitacora != "" && filepath.Dir(c.Bitacora) != "." {
		d = filepath.Join(filepath.Dir(c.Bitacora), "reuniones")
	}
	return filepath.Join(proy, d)
}

// convocar arma la reunión: args = tema, [--con a,b] [--rondas N].
func (a *App) convocar(args []string) (string, error) {
	if a.casa {
		return "", fmt.Errorf("meetings happen inside a project: open one first")
	}
	if a.reu != nil && !a.reu.fin {
		return "", fmt.Errorf("there is already a meeting going on («%s»)", a.reu.tema)
	}
	var tema []string
	con, rondas := "", 2
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--con":
			if i+1 < len(args) {
				con = args[i+1]
				i++
			}
		case "--rondas":
			if i+1 < len(args) {
				if n, err := strconv.Atoi(args[i+1]); err == nil && n >= 1 && n <= 5 {
					rondas = n
				}
				i++
			}
		default:
			tema = append(tema, args[i])
		}
	}
	t := strings.TrimSpace(strings.Join(tema, " "))
	abierta := t == ""
	if abierta {
		t = "Reunión de equipo"
	}
	var part []string
	if con != "" {
		for _, id := range strings.Split(con, ",") {
			id = strings.TrimSpace(id)
			if id == "" || id == "orquestador" {
				continue
			}
			if _, ok := a.terms[id]; !ok && id != persona && id != "david" {
				return "", fmt.Errorf("«%s» is not on the team", id)
			}
			if id == "david" {
				id = persona
			}
			part = append(part, id)
		}
	} else {
		for _, id := range a.orden {
			if id != "orquestador" {
				part = append(part, id)
			}
		}
	}
	if !contiene(part, persona) {
		if abierta { // sin tema: la persona habla primero, para plantear los temas
			part = append([]string{persona}, part...)
		} else {
			part = append(part, persona)
		}
	}
	if _, ok := a.terms["orquestador"]; !ok {
		return "", fmt.Errorf("the team has no orchestrator to chair the meeting")
	}
	dir := a.conf.dirReuniones(a.proy)
	os.MkdirAll(dir, 0o755)
	acta := filepath.Join(dir, time.Now().Format("2006-01-02")+"-"+slug(t)+".md")
	for i := 2; fileExists(acta); i++ {
		acta = filepath.Join(dir, fmt.Sprintf("%s-%s-%d.md", time.Now().Format("2006-01-02"), slug(t), i))
	}
	r := &Reunion{tema: t, abierta: abierta, acta: acta, part: part, rondas: rondas}
	var nombres []string
	for _, id := range append([]string{"orquestador"}, part...) {
		nombres = append(nombres, a.nombreReu(id))
	}
	tit := "Reunión: " + t
	if abierta {
		tit = t
	}
	cab := fmt.Sprintf("# %s\n\n- Fecha: %s\n- Participan: %s\n- Rondas: %d\n\n",
		tit, time.Now().Format("2006-01-02 15:04"), strings.Join(nombres, ", "), rondas)
	if err := os.WriteFile(acta, []byte(cab), 0o644); err != nil {
		return "", err
	}
	r.cola = append(r.cola, &turno{quien: "orquestador", tipo: "abrir"})
	for n := 1; n <= rondas; n++ {
		for _, id := range part {
			r.cola = append(r.cola, &turno{quien: id, ronda: n, tipo: "ronda"})
		}
	}
	r.cola = append(r.cola, &turno{quien: "orquestador", tipo: "cerrar"})
	a.reu = r
	a.esc.Mesa(append([]string{"orquestador"}, part...))
	rel, _ := filepath.Rel(a.proy, acta)
	if abierta {
		return fmt.Sprintf("Team meeting started (%d rounds, %d participants). Minutes: %s. You open it (Chimu tells you when): wait for your turn.", rondas, len(part)+1, rel), nil
	}
	return fmt.Sprintf("Meeting «%s» started (%d rounds, %d participants). Minutes: %s. You open it: wait for your turn.", t, rondas, len(part)+1, rel), nil
}

func contiene(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

func (a *App) nombreReu(id string) string {
	if id == persona {
		return perfil.Nombre
	}
	if id == "orquestador" { // el acta va en el idioma de los agentes, no en el de la interfaz
		return "Orquestador"
	}
	for _, m := range a.vig.Miembros {
		if m.ID == id {
			return m.Nombre
		}
	}
	return id
}

func (a *App) estadoDe(id string) string {
	a.vig.mu.Lock()
	defer a.vig.mu.Unlock()
	for _, m := range a.vig.Miembros {
		if m.ID == id {
			return m.Estado
		}
	}
	return ""
}

// decir: lo que dice quien tiene la palabra. args: texto… [--a id].
func (a *App) decir(quien string, args []string) (string, error) {
	r := a.reu
	if r == nil || r.fin || r.actual == nil {
		return "", fmt.Errorf("there is no meeting going on")
	}
	if quien == "" || quien == "david" {
		quien = persona
	}
	if r.actual.quien != quien {
		return "", fmt.Errorf("it is not your turn: %s has the floor", a.nombreReu(r.actual.quien))
	}
	var txt []string
	para := ""
	for i := 0; i < len(args); i++ {
		if args[i] == "--a" && i+1 < len(args) {
			para = strings.TrimPrefix(args[i+1], "@")
			i++
			continue
		}
		txt = append(txt, args[i])
	}
	texto := strings.TrimSpace(strings.Join(txt, " "))
	if texto == "" && quien != persona {
		return "", fmt.Errorf("say something: chimu decir \"…\" [--a id]")
	}
	if para == "david" {
		para = persona
	}
	if para != "" && para != persona && !contiene(r.part, para) && para != "orquestador" {
		return "", fmt.Errorf("«%s» is not in this meeting", para)
	}
	a.anotar(r.actual, texto, para)
	return "Noted in the minutes. Your turn is over: wait, do nothing else.", nil
}

// anotar escribe la intervención en el acta y avanza.
func (a *App) anotar(t *turno, texto, para string) {
	r := a.reu
	nom := a.nombreReu(t.quien)
	var tit string
	switch t.tipo {
	case "abrir":
		tit = nom + " · apertura"
	case "cerrar":
		tit = "Conclusiones"
	case "respuesta":
		tit = nom + " · responde a " + a.nombreReu(t.deQuien)
	default:
		tit = fmt.Sprintf("%s · ronda %d", nom, t.ronda)
	}
	if texto == "" {
		texto = "_(pasa)_"
	}
	cuerpo := texto
	if para != "" {
		cuerpo += "\n\n→ **Pregunta a " + a.nombreReu(para) + "**"
	}
	nivel := "###"
	if t.tipo == "cerrar" {
		nivel = "##"
	}
	if f, err := os.OpenFile(r.acta, os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		fmt.Fprintf(f, "%s %s\n\n%s\n\n", nivel, tit, cuerpo)
		f.Close()
	}
	r.dichas = append(r.dichas, intervencion{quien: t.quien, titulo: tit, texto: cuerpo})
	r.desp = 0
	if en := a.esc.Entidad(t.quien); en != nil {
		en.destello = 1
	}
	r.actual = nil
	if para != "" && para != t.quien && t.prof < maxRepreg && t.tipo != "cerrar" {
		resp := &turno{quien: para, tipo: "respuesta", deQuien: t.quien, pregunta: texto, prof: t.prof + 1, ronda: t.ronda}
		r.cola = append([]*turno{resp}, r.cola...)
		if de, dst := a.esc.Entidad(t.quien), a.esc.Entidad(para); de != nil && dst != nil {
			a.esc.rayos = append(a.esc.rayos, Rayo{de: de, a: dst, color: colorDe(de.M.Color, 255)})
		}
	}
	if t.tipo == "cerrar" {
		a.terminarReunion("")
	}
}

func (a *App) terminarReunion(nota string) {
	r := a.reu
	if r == nil || r.fin {
		return
	}
	if nota != "" {
		if f, err := os.OpenFile(r.acta, os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
			fmt.Fprintf(f, "_%s_\n", nota)
			f.Close()
		}
	}
	r.fin, r.finT, r.actual, r.cola = true, a.t, nil, nil
	a.esc.Mesa(nil)
}

// cortar: el botón END. Primero salta al cierre del orquestador; si ya se
// está cerrando, termina en el acto.
func (a *App) cortar() {
	r := a.reu
	if r == nil || r.fin {
		return
	}
	if (r.actual != nil && r.actual.tipo == "cerrar") || (len(r.cola) > 0 && r.cola[0].tipo == "cerrar" && r.actual == nil) {
		a.terminarReunion("Reunión terminada por " + perfil.Nombre + ".")
		return
	}
	if f, err := os.OpenFile(r.acta, os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		fmt.Fprintf(f, "_%s cortó la reunión: pasamos al cierre._\n\n", perfil.Nombre)
		f.Close()
	}
	if r.actual != nil && r.actual.quien != persona {
		if t := a.terms[r.actual.quien]; t != nil && t.viva.Load() {
			t.enviar(ultraviolet.KeyPressEvent{Code: ultraviolet.KeyEscape})
		}
	}
	r.actual = nil
	r.cola = []*turno{{quien: "orquestador", tipo: "cerrar"}}
}

// consigna: lo que Chimu le escribe al agente cuando le toca.
func (a *App) consigna(t *turno) string {
	r := a.reu
	rel, _ := filepath.Rel(a.proy, r.acta)
	var ids []string
	for _, id := range append([]string{"orquestador"}, r.part...) {
		if id == persona {
			id = "david"
		}
		ids = append(ids, id)
	}
	como := "Respondé con `chimu decir \"…\"` (con Bash; para varias líneas: `chimu decir <<'EOF'` … `EOF`). Hablá breve, como en una reunión, en {idioma}. " +
		"Si querés preguntarle algo a alguien, agregá `--a <id>` (" + strings.Join(ids, ", ") + ") y te contesta enseguida. " +
		"En este turno no hagas otra cosa: ni código ni archivos; lo que haya que hacer sale en las conclusiones."
	cab := fmt.Sprintf("[Reunión de equipo · «%s»] ", r.tema)
	if r.abierta {
		cab = "[Reunión de equipo] "
	}
	var s string
	switch {
	case t.tipo == "abrir" && r.abierta:
		s = cab + fmt.Sprintf("{persona} convocó una reunión de equipo sin tema fijo: los temas se plantean en la reunión. Abrila vos: saludá y contá en pocas "+
			"líneas en qué está el equipo (lo hecho, lo que está en curso, lo trabado), para que todos arranquen sabiendo lo mismo. Después habla {persona}. "+
			"El acta es `%s`. ", rel) + como
	case t.tipo == "abrir":
		s = cab + fmt.Sprintf("Convocaste esta reunión y la abrís vos: presentá el tema, el contexto y qué hay que decidir. El acta es `%s`. ", rel) + como
	case t.tipo == "cerrar":
		s = cab + fmt.Sprintf("Terminaron las rondas. Releé el acta `%s` y cerrá la reunión con `chimu decir`: qué se decidió, qué quedó abierto y qué pedidos salen (para quién). "+
			"Después de cerrar, anotá esos pedidos y repartilos como siempre.", rel)
	case t.tipo == "respuesta":
		s = cab + fmt.Sprintf("%s te pregunta: «%s». Leé el acta `%s` si necesitás contexto y respondé. ", a.nombreReu(t.deQuien), unaLinea(t.pregunta), rel) + como
	default:
		s = cab + fmt.Sprintf("Ronda %d de %d: te toca hablar. Leé el acta `%s` (lo que dijeron los demás) y aportá desde tu rol. ", t.ronda, r.rondas, rel) + como
	}
	return personalizar(s)
}

// pasoReunion: en cada cuadro, reparte la palabra.
func (a *App) pasoReunion() {
	r := a.reu
	if r == nil {
		return
	}
	if r.fin {
		if a.t-r.finT > 8 {
			a.reu = nil
		}
		a.esc.habla = ""
		return
	}
	if r.actual == nil {
		if len(r.cola) == 0 {
			a.terminarReunion("")
			return
		}
		r.actual, r.cola = r.cola[0], r.cola[1:]
		r.actual.desde = a.t
	}
	t := r.actual
	a.esc.habla = t.quien
	if t.quien == persona {
		return // espera lo que escriba en el panel
	}
	term := a.terms[t.quien]
	if term == nil || !term.viva.Load() {
		a.anotar(t, "_(no está: su consola está cerrada)_", "")
		return
	}
	est := a.estadoDe(t.quien)
	if !t.dado {
		// se le da la palabra cuando está libre (si está trabajando, espera)
		if est == "busy" && a.t-t.desde < turnoMaximo {
			return
		}
		term.Pegar(a.consigna(t))
		term.enviar(ultraviolet.KeyPressEvent{Code: ultraviolet.KeyEnter})
		t.dado, t.desde = true, a.t
		return
	}
	switch {
	case est == "busy":
		t.vioOcup, t.libreDesd = true, 0
	case t.vioOcup && t.libreDesd == 0:
		t.libreDesd = a.t
	case t.vioOcup && a.t-t.libreDesd > 6:
		a.anotar(t, "_(terminó su turno sin hablar)_", "")
		return
	case !t.vioOcup && a.t-t.desde > 120:
		a.anotar(t, "_(no respondió)_", "")
		return
	}
	if a.t-t.desde > turnoMaximo {
		a.anotar(t, "_(se pasó del tiempo)_", "")
	}
}

// ---------- el panel MEETING ----------

// reunionTeclado: en el turno de la persona, lo que escribe va al panel.
// Devuelve true si se quedó con el teclado.
func (a *App) reunionTeclado() bool {
	r := a.reu
	if r == nil || r.fin || r.actual == nil || r.actual.quien != persona {
		return false
	}
	for {
		c := rl.GetCharPressed()
		if c == 0 {
			break
		}
		r.entrada += string(rune(c))
	}
	if pulsada(rl.KeyBackspace) && r.entrada != "" {
		rs := []rune(r.entrada)
		r.entrada = string(rs[:len(rs)-1])
	}
	ctrl := rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl)
	shift := rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift)
	if ctrl && shift && rl.IsKeyPressed(rl.KeyV) {
		r.entrada += strings.ReplaceAll(rl.GetClipboardText(), "\n", " ")
	}
	if rl.IsKeyPressed(rl.KeyEnter) || rl.IsKeyPressed(rl.KeyKpEnter) {
		txt, para := strings.TrimSpace(r.entrada), ""
		if strings.HasPrefix(txt, "@") {
			sp := strings.IndexAny(txt, " ,:")
			if sp > 1 {
				para, txt = strings.ToLower(txt[1:sp]), strings.TrimSpace(txt[sp+1:])
			}
			if para != "orquestador" && !contiene(r.part, para) {
				para = ""
			}
		}
		r.entrada = ""
		a.anotar(r.actual, txt, para)
	}
	return true
}

func (a *App) panelReunion(rr rl.Rectangle) {
	r := a.reu
	ambar := rl.Color{255, 196, 0, 255}
	titulo := "MEETING // " + mayus(r.tema)
	if r.abierta {
		titulo = "TEAM MEETING"
	}
	in := panel(a.fUI, rr.X, rr.Y, rr.Width, rr.Height, titulo, ambar, a.t)
	f := a.fUIc
	lh := float32(f.Tam) + 6

	// estado y botón END
	var est string
	col := textoUI
	switch {
	case r.fin:
		est, col = "MEETING ENDED · MINUTES SAVED", tenue
	case r.actual == nil:
		est = "…"
	case r.actual.quien == persona:
		est, col = "▶ YOUR TURN · TYPE AND PRESS ENTER (EMPTY = PASS · @ID ASKS SOMEONE)", ambar
	default:
		rondaTxt := ""
		switch r.actual.tipo {
		case "abrir":
			rondaTxt = "OPENING"
		case "cerrar":
			rondaTxt = "CLOSING"
		case "respuesta":
			rondaTxt = "ANSWERING " + mayus(a.nombreReu(r.actual.deQuien))
		default:
			rondaTxt = fmt.Sprintf("ROUND %d/%d", r.actual.ronda, r.rondas)
		}
		quien := mayus(a.nombreReu(r.actual.quien))
		if !r.actual.dado {
			est = rondaTxt + " · WAITING FOR " + quien + " TO BE FREE"
		} else {
			est = rondaTxt + " · SPEAKING: " + quien
		}
		col = a.colorRolID(r.actual.quien)
	}
	f.Texto(est, in.X+6, in.Y+2, col)
	if !r.fin {
		b := "■ END"
		if r.actual != nil && r.actual.tipo == "cerrar" {
			b = "■ END NOW"
		}
		bw := f.Medir(b) + 20
		br := rl.Rectangle{X: in.X + in.Width - bw, Y: in.Y - 2, Width: bw, Height: lh + 4}
		chaflan(br.X, br.Y, br.Width, br.Height, 5, rl.Color{50, 0, 14, 255}, rojoNeon)
		f.Texto(b, br.X+10, br.Y+3, rojoNeon)
		if rl.IsMouseButtonPressed(rl.MouseButtonLeft) && rl.CheckCollisionPointRec(rl.GetMousePosition(), br) {
			a.cortar()
		}
	}

	// el acta, pegada abajo (lo último a la vista); la rueda sube
	top := in.Y + lh + 10
	bottom := in.Y + in.Height
	if r.actual != nil && r.actual.quien == persona {
		bottom -= lh + 18
	}
	var lineas []struct {
		s string
		c rl.Color
	}
	for _, d := range r.dichas {
		lineas = append(lineas, struct {
			s string
			c rl.Color
		}{"▸ " + mayus(d.titulo), a.colorRolID(d.quien)})
		for _, l := range acomodar(f, d.texto, in.Width-16) {
			lineas = append(lineas, struct {
				s string
				c rl.Color
			}{l, textoUI})
		}
		lineas = append(lineas, struct {
			s string
			c rl.Color
		}{"", textoUI})
	}
	if len(r.dichas) == 0 {
		lineas = append(lineas, struct {
			s string
			c rl.Color
		}{"The orchestrator is opening the meeting…", tenue})
	}
	if rl.CheckCollisionPointRec(rl.GetMousePosition(), in) {
		r.desp += rl.GetMouseWheelMove() * lh * 3
	}
	alto := float32(len(lineas)) * lh
	maxD := float32(math.Max(0, float64(alto-(bottom-top))))
	r.desp = float32(clampF(float64(r.desp), 0, float64(maxD)))
	y := bottom - alto + r.desp
	if alto < bottom-top {
		y = top
	}
	rl.BeginScissorMode(int32(in.X), int32(top), int32(in.Width), int32(bottom-top))
	for _, l := range lineas {
		if y+lh > top && y < bottom {
			f.Texto(l.s, in.X+8, y, l.c)
		}
		y += lh
	}
	rl.EndScissorMode()

	// la entrada de la persona
	if r.actual != nil && r.actual.quien == persona {
		ey := in.Y + in.Height - lh - 10
		chaflan(in.X, ey, in.Width, lh+10, 5, rl.Color{30, 22, 0, 255}, ambar)
		cur := ""
		if int(a.t*2)%2 == 0 {
			cur = "▌"
		}
		s := "❯ " + r.entrada + cur
		for f.Medir(s) > in.Width-20 && len([]rune(s)) > 4 {
			s = "…" + string([]rune(s)[2:])
		}
		f.Texto(s, in.X+10, ey+4, textoUI)
	}
}
