package main

// Reuniones de equipo. Las convoca la persona (botón ◉ TEAM MEETING) o un
// agente (`chimu reunion`); el que convoca habla primero. Chimu reparte la
// palabra por rondas: a cada agente le escribe en su consola que le toca, el
// agente lee el acta (así escucha a los demás) y habla con `chimu decir "…"`,
// que Chimu agrega al acta y pasa el turno. Con `--a <id>` le pregunta algo a
// otro, que contesta enseguida (como mucho 2 repreguntas encadenadas).
//
// El orquestador es uno más en la mesa: no abre ni hace de intermediario;
// solo escribe las conclusiones al final, porque después reparte los
// pedidos. La persona tiene su propio chat: se habilita en su turno (Enter
// habla, vacío pasa, @id pregunta) y está bloqueado mientras habla otro.
//
// Mientras dura, Chimu cambia a la pantalla de reunión: la sala (la mesa
// holográfica, con lluvia de datos) a la izquierda y el acta en vivo, como
// chat, a la derecha. ▤ CONSOLES (o Alt+M) vuelve a las consolas un rato.

import (
	"fmt"
	"math"
	"math/rand"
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
	tipo     string // ronda, respuesta, cerrar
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
	quien, etiqueta, texto, para string
	cuando                       time.Time
}

type Reunion struct {
	tema    string
	abierta bool   // sin tema fijo: los temas salen en la reunión
	convoca string // quien la convocó: habla primero
	acta    string // ruta absoluta
	part    []string
	rondas  int // 0: sin límite, sigue hasta que la persona la cierra
	ronda   int // la última ronda puesta en la cola
	cola    []*turno
	actual  *turno
	dichas  []intervencion
	entrada string
	aviso   string
	avisoT  float32
	desp    float32
	inicio  time.Time
	inicioT float32
	fin     bool
	finT    float32
	jev     chan string // la respuesta de JEV (a quién le habla la persona) mientras se espera
	jevTxt  string      // lo que dijo la persona, retenido hasta que JEV contesta
	comp    chan compartir
}

// compartir: un intercambio de la persona con uno, que se les pasa (sin que
// contesten) a los demás a los que JEV dice que les sirve.
type compartir struct {
	ids         []string
	intercambio string
}

var verdeUI = rl.Color{0, 255, 102, 255}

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

// convocar arma la reunión. quien: el que convoca (un id del equipo, o la
// persona). args: [tema…] [--con a,b] [--rondas N].
func (a *App) convocar(quien string, args []string) (string, error) {
	if a.casa {
		return "", fmt.Errorf("meetings happen inside a project: open one first")
	}
	if a.reu != nil && !a.reu.fin {
		return "", fmt.Errorf("there is already a meeting going on")
	}
	if quien == "" || quien == "david" {
		quien = persona
	}
	var tema []string
	con, rondas := "", 0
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
	// participantes: el que convoca primero, después la persona y el equipo
	var todos []string
	if con != "" {
		for _, id := range strings.Split(con, ",") {
			id = strings.TrimSpace(strings.TrimPrefix(id, "@"))
			if id == "david" {
				id = persona
			}
			if id == "" {
				continue
			}
			if _, ok := a.terms[id]; !ok && id != persona {
				return "", fmt.Errorf("«%s» is not on the team", id)
			}
			todos = append(todos, id)
		}
	} else {
		todos = append(todos, a.orden...)
	}
	part := []string{quien}
	if quien != persona {
		part = append(part, persona)
	}
	for _, id := range todos {
		if !contiene(part, id) {
			part = append(part, id)
		}
	}
	dir := a.conf.dirReuniones(a.proy)
	os.MkdirAll(dir, 0o755)
	hoy := time.Now().Format("2006-01-02")
	acta := filepath.Join(dir, hoy+"-"+slug(t)+".md")
	for i := 2; fileExists(acta); i++ {
		acta = filepath.Join(dir, fmt.Sprintf("%s-%s-%d.md", hoy, slug(t), i))
	}
	r := &Reunion{tema: t, abierta: abierta, convoca: quien, acta: acta, part: part, rondas: rondas, inicio: time.Now(), inicioT: a.t}
	var nombres []string
	for _, id := range part {
		nombres = append(nombres, a.nombreReu(id))
	}
	tit := "Reunión: " + t
	if abierta {
		tit = t
	}
	rondasTxt := fmt.Sprintf("sin límite: sigue hasta que %s la cierra", perfil.Nombre)
	if rondas > 0 {
		rondasTxt = strconv.Itoa(rondas)
	}
	cab := fmt.Sprintf("# %s\n\n- Fecha: %s\n- Convocó: %s\n- Participan: %s\n- Rondas: %s\n\n",
		tit, time.Now().Format("2006-01-02 15:04"), a.nombreReu(quien), strings.Join(nombres, ", "), rondasTxt)
	if err := os.WriteFile(acta, []byte(cab), 0o644); err != nil {
		return "", err
	}
	if _, ok := a.terms["orquestador"]; ok && !contiene(r.part, "orquestador") {
		r.part = append(r.part, "orquestador") // escribe las conclusiones: también se sienta
	}
	a.reu = r
	a.siguienteRonda()
	a.vistaReu = true
	a.esc.Mesa(r.part)
	rel, _ := filepath.Rel(a.proy, acta)
	return fmt.Sprintf("Meeting started (%d participants; it goes on until %s closes it). Minutes: %s. Chimu gives each one the floor in turn: wait for yours.", len(r.part), perfil.Nombre, rel), nil
}

// siguienteRonda pone en la cola la ronda que sigue. Sin límite de rondas la
// reunión sigue hasta que la persona la cierra (■ END); con límite, después
// de la última vienen las conclusiones.
func (a *App) siguienteRonda() {
	r := a.reu
	if r.rondas > 0 && r.ronda >= r.rondas {
		if _, ok := a.terms["orquestador"]; ok {
			r.cola = append(r.cola, &turno{quien: "orquestador", tipo: "cerrar"})
		}
		return
	}
	r.ronda++
	for _, id := range r.part {
		r.cola = append(r.cola, &turno{quien: id, ronda: r.ronda, tipo: "ronda"})
	}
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

func (a *App) colorReu(id string) rl.Color {
	if id == persona {
		return verdeUI
	}
	return a.colorRolID(id)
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
	var txt []string
	para, pasa := "", false
	for i := 0; i < len(args); i++ {
		if args[i] == "--pasa" {
			pasa = true
			continue
		}
		if args[i] == "--a" && i+1 < len(args) {
			para = strings.TrimPrefix(args[i+1], "@")
			i++
			continue
		}
		txt = append(txt, args[i])
	}
	texto := strings.TrimSpace(strings.Join(txt, " "))
	if para == "david" {
		para = persona
	}
	if para != "" && !contiene(r.part, para) {
		return "", fmt.Errorf("«%s» is not in this meeting", para)
	}
	if r.actual.quien != quien || r.jev != nil {
		return "", fmt.Errorf("it is not your turn: %s has the floor", a.nombreReu(r.actual.quien))
	}
	if pasa {
		a.anotar(r.actual, "", "")
		return "Passed. Your turn is over: wait, do nothing else.", nil
	}
	if texto == "" && quien != persona {
		return "", fmt.Errorf("say something: chimu decir \"…\" [--a id]")
	}
	if quien == persona && para == "" && a.hablaPersona(texto) {
		return "Noted in the minutes.", nil
	}
	a.anotar(r.actual, texto, para)
	return "Noted in the minutes. Your turn is over: wait, do nothing else.", nil
}

// escribirActa agrega una intervención al acta (archivo y pantalla).
func (a *App) escribirActa(quien, etiqueta, texto, para string, nivel string) {
	r := a.reu
	tit := a.nombreReu(quien)
	if etiqueta != "" {
		tit += " · " + etiqueta
	}
	if nivel == "##" {
		tit = "Conclusiones"
	}
	cuerpo := texto
	if para != "" {
		cuerpo += "\n\n→ **Pregunta a " + a.nombreReu(para) + "**"
	}
	if f, err := os.OpenFile(r.acta, os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		fmt.Fprintf(f, "%s %s\n\n%s\n\n", nivel, tit, cuerpo)
		f.Close()
	}
	r.dichas = append(r.dichas, intervencion{quien: quien, etiqueta: etiqueta, texto: texto, para: para, cuando: time.Now()})
	r.desp = 0
	if en := a.esc.Entidad(quien); en != nil {
		en.destello = 1
	}
}

// anotar escribe el turno en curso en el acta y avanza.
func (a *App) anotar(t *turno, texto, para string) {
	r := a.reu
	var etiq string
	nivel := "###"
	switch t.tipo {
	case "cerrar":
		nivel = "##"
	case "respuesta":
		etiq = "responde a " + a.nombreReu(t.deQuien)
	default:
		etiq = fmt.Sprintf("ronda %d", t.ronda)
	}
	if texto == "" {
		texto = "_(pasa)_"
	}
	a.escribirActa(t.quien, etiq, texto, para, nivel)
	r.actual = nil
	if para != "" && para != t.quien && t.prof < maxRepreg && t.tipo != "cerrar" {
		resp := &turno{quien: para, tipo: "respuesta", deQuien: t.quien, pregunta: texto, prof: t.prof + 1, ronda: t.ronda}
		frente := []*turno{resp}
		if t.quien == persona { // conversación con uno: contesta y la palabra vuelve a la persona
			frente = append(frente, &turno{quien: persona, tipo: "ronda", ronda: t.ronda})
		}
		r.cola = append(frente, r.cola...)
		if de, dst := a.esc.Entidad(t.quien), a.esc.Entidad(para); de != nil && dst != nil {
			a.esc.rayos = append(a.esc.rayos, Rayo{de: de, a: dst, color: colorDe(de.M.Color, 255)})
		}
	}
	if t.tipo == "respuesta" && t.deQuien == persona && !strings.HasPrefix(texto, "_(") {
		a.compartirIntercambio(t, texto)
	}
	if t.tipo == "cerrar" {
		a.terminarReunion("")
	}
}

// compartirIntercambio: la persona le preguntó algo a uno y ya contestó. JEV
// decide a quiénes más les sirve saberlo; a esos se les pasa la pregunta y la
// respuesta para que estén al tanto, sin que contesten.
func (a *App) compartirIntercambio(t *turno, respuesta string) {
	r := a.reu
	otros := map[string]string{}
	for _, id := range r.part {
		if id != persona && id != t.quien {
			otros[id] = fmt.Sprintf("%s (puesto: %s)", a.nombreReu(id), id)
		}
	}
	inter := fmt.Sprintf("%s le preguntó a %s: «%s»\n%s respondió: «%s»", perfil.Nombre, a.nombreReu(t.quien), unaLinea(t.pregunta), a.nombreReu(t.quien), unaLinea(respuesta))
	ctx, _ := a.contextoJev()
	clave := claveJev()
	ch := make(chan compartir, 1)
	r.comp = ch
	go func() { ch <- compartir{ids: pertinentesJev(clave, ctx, inter, otros), intercambio: inter} }()
}

// recibirCompartir: llegó la decisión de JEV; se les pasa a los elegidos.
func (a *App) recibirCompartir() {
	r := a.reu
	if r.comp == nil {
		return
	}
	var c compartir
	select {
	case c = <-r.comp:
		r.comp = nil
	default:
		return
	}
	var nombres []string
	for _, id := range c.ids {
		term := a.terms[id]
		if term == nil || !term.viva.Load() {
			continue
		}
		term.Pegar(personalizar("[Reunión de equipo · para que estés al tanto] " + strings.ReplaceAll(c.intercambio, "\n", " / ") +
			" — No contestes ni uses `chimu decir`: solo tenelo en cuenta para tu trabajo. Respondé acá únicamente «ok»."))
		term.enviar(ultraviolet.KeyPressEvent{Code: ultraviolet.KeyEnter})
		nombres = append(nombres, a.nombreReu(id))
	}
	if len(nombres) == 0 {
		return
	}
	nota := "_(Chimu se lo pasó para que estén al tanto a: " + strings.Join(nombres, ", ") + ")_"
	if f, err := os.OpenFile(r.acta, os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		fmt.Fprintf(f, "%s\n\n", nota)
		f.Close()
	}
	r.dichas = append(r.dichas, intervencion{quien: "", texto: nota, cuando: time.Now()})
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
}

// cortar: el botón END. Primero salta a las conclusiones; si ya se están
// escribiendo (o no hay orquestador), termina en el acto.
func (a *App) cortar() {
	r := a.reu
	if r == nil || r.fin {
		return
	}
	_, hayOrq := a.terms["orquestador"]
	cerrando := (r.actual != nil && r.actual.tipo == "cerrar") || (r.actual == nil && len(r.cola) > 0 && r.cola[0].tipo == "cerrar")
	if cerrando || !hayOrq {
		a.terminarReunion("Reunión terminada por " + perfil.Nombre + ".")
		return
	}
	if f, err := os.OpenFile(r.acta, os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		fmt.Fprintf(f, "_%s cortó la reunión: pasamos a las conclusiones._\n\n", perfil.Nombre)
		f.Close()
	}
	if r.actual != nil && r.actual.quien != persona && r.actual.dado {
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
	for _, id := range r.part {
		if id == persona {
			id = "david"
		}
		ids = append(ids, id)
	}
	como := "Respondé con `chimu decir \"…\"` (con Bash; para varias líneas: `chimu decir <<'EOF'` … `EOF`). Hablá breve, como en una reunión, en {idioma}. " +
		"Si querés preguntarle algo a alguien, agregá `--a <id>` (" + strings.Join(ids, ", ") + ") y te contesta enseguida. " +
		"Si no tenés nada que sumar, pasá con `chimu pasar`, sin explicar por qué. " +
		"En este turno no hagas otra cosa: ni código ni archivos ni mensajes; lo que haya que hacer sale en las conclusiones."
	cab := "[Reunión de equipo] "
	if !r.abierta {
		cab = fmt.Sprintf("[Reunión de equipo · «%s»] ", r.tema)
	}
	var s string
	switch {
	case t.tipo == "cerrar":
		s = cab + fmt.Sprintf("{persona} cerró la reunión (o terminaron las rondas). Releé el acta `%s` y escribí las conclusiones con `chimu decir`. **Decidido es solo lo que {persona} dijo o aprobó en el acta**: lo que propuso el equipo "+
			"y {persona} no aprobó va como «propuesto, falta que {persona} decida», aunque todos estén de acuerdo. Los pedidos que salen van como propuesta. "+
			"Las conclusiones son lo que dijo el equipo, no tu opinión. **No anotes ni repartas ningún pedido hasta que {persona} los apruebe** "+
			"en tu consola: cuando termine la reunión, preguntale cuáles se hacen.", rel)
	case t.tipo == "respuesta":
		s = cab + fmt.Sprintf("%s te pregunta: «%s». Leé el acta `%s` si necesitás contexto y respondé. ", a.nombreReu(t.deQuien), unaLinea(t.pregunta), rel) + como
	case t.quien == r.convoca && t.ronda == 1 && len(r.dichas) == 0:
		if r.abierta {
			s = cab + fmt.Sprintf("Convocaste una reunión de equipo: hablás primero. Planteá lo que quieras tratar. El acta es `%s`. ", rel) + como
		} else {
			s = cab + fmt.Sprintf("Convocaste esta reunión y hablás primero: presentá el tema, el contexto y qué hay que decidir. El acta es `%s`. ", rel) + como
		}
	default:
		ronda := fmt.Sprintf("Ronda %d (la reunión sigue hasta que {persona} la cierre)", t.ronda)
		if r.rondas > 0 {
			ronda = fmt.Sprintf("Ronda %d de %d", t.ronda, r.rondas)
		}
		s = cab + fmt.Sprintf("%s: te toca hablar. Leé el acta `%s` (lo que dijeron los demás) y aportá desde tu rol. Sos uno más en la mesa. Si una pregunta del acta fue para otro, no la contestes ni hables por él. "+
			"Si no tenés nada relevante que sumar, pasá (`chimu pasar`) en vez de decir que pasás. No te despidas ni cierres: la reunión sigue hasta que {persona} la cierre. ", ronda, rel) + como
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
		if a.t-r.finT > 8 { // la mesa y el acta quedan unos segundos; después, a las consolas
			a.reu = nil
			a.vistaReu = false
			a.esc.Mesa(nil)
		}
		a.esc.habla = ""
		return
	}
	a.recibirCompartir()
	if r.jev != nil { // esperando a JEV para saber a quién le habló la persona
		select {
		case para := <-r.jev:
			r.jev = nil
			a.anotar(r.actual, r.jevTxt, para)
		default:
		}
		return
	}
	if r.actual == nil {
		if len(r.cola) == 0 {
			a.siguienteRonda()
		}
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
		return // espera lo que escriba en su chat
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

// ---------- el chat de la persona ----------

// enviarChat: Enter en el chat. En su turno habla (vacío = pasa); fuera de
// su turno interviene (vacío no hace nada). "@id texto" le pregunta a id.
func (a *App) enviarChat() {
	r := a.reu
	if r == nil || r.fin {
		return
	}
	txt, para := strings.TrimSpace(r.entrada), ""
	if strings.HasPrefix(txt, "@") {
		if sp := strings.IndexAny(txt, " ,:"); sp > 1 {
			p := strings.ToLower(txt[1:sp])
			if p == "david" {
				p = persona
			}
			if contiene(r.part, p) && p != persona {
				para, txt = p, strings.TrimSpace(txt[sp+1:])
			} else {
				r.aviso, r.avisoT = "@"+p+" is not in this meeting", a.t
				return
			}
		}
	}
	if r.actual == nil || r.actual.quien != persona || r.jev != nil { // fuera de su turno el chat está bloqueado
		return
	}
	r.entrada = ""
	if para == "" && a.hablaPersona(txt) {
		return
	}
	a.anotar(r.actual, txt, para)
}

// teclearChat: lo que se escribe va al chat. Devuelve true si se quedó con
// el teclado (en la pantalla de reunión, siempre; con las consolas a la
// vista, solo en el turno de la persona).
func (a *App) teclearChat() bool {
	r := a.reu
	if r == nil || r.fin {
		return false
	}
	miTurno := r.actual != nil && r.actual.quien == persona
	if !a.vistaReu && !miTurno {
		return false
	}
	if !miTurno { // mientras habla otro, el chat está bloqueado: se descarta lo que se escribe
		for rl.GetCharPressed() != 0 {
		}
		r.entrada = ""
		return true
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
	if ctrl && rl.IsKeyPressed(rl.KeyU) {
		r.entrada = ""
	}
	if ctrl && rl.IsKeyPressed(rl.KeyV) {
		r.entrada += strings.ReplaceAll(rl.GetClipboardText(), "\n", " ")
	}
	if rl.IsKeyPressed(rl.KeyEnter) || rl.IsKeyPressed(rl.KeyKpEnter) {
		a.enviarChat()
	}
	return true
}

// ---------- la pantalla de reunión ----------

// lluvia de datos (estilo matrix) sobre la sala
type gota struct {
	x, y, vel float32
	largo     int
	letras    []rune
}

var runasMatrix = []rune("ｱｲｳｴｵｶｷｸｹｺｻｼｽｾｿﾀﾁﾂﾃﾄﾅﾆﾇﾈﾉﾊﾋﾌﾍﾎﾏﾐﾑﾒﾓﾔﾕﾖﾗﾘﾙﾚﾛﾜﾝ0123456789チーム")

func (a *App) lluvia(r rl.Rectangle, f *Fuente, gotas *[]gota, dt, fuerza float32) {
	paso := float32(f.Tam) + 2
	cols := int(r.Width / (paso * 0.9))
	if len(*gotas) != cols {
		*gotas = make([]gota, cols)
		for i := range *gotas {
			(*gotas)[i] = nuevaGota(float32(i)*paso*0.9, r.Height, true)
		}
	}
	rl.BeginScissorMode(int32(r.X), int32(r.Y), int32(r.Width), int32(r.Height))
	rl.BeginBlendMode(rl.BlendAdditive)
	for i := range *gotas {
		g := &(*gotas)[i]
		g.y += g.vel * dt
		if rand.Float32() < 0.04 {
			g.letras[rand.Intn(len(g.letras))] = runasMatrix[rand.Intn(len(runasMatrix))]
		}
		for j := 0; j < g.largo; j++ {
			y := g.y - float32(j)*paso
			if y < -paso || y > r.Height {
				continue
			}
			al := (1 - float32(j)/float32(g.largo)) * fuerza
			c := rl.Color{0, 255, 102, uint8(clamp01(al*0.55) * 255)}
			if j == 0 {
				c = rl.Color{190, 255, 210, uint8(clamp01(fuerza*0.9) * 255)}
			}
			f.Letra(g.letras[j%len(g.letras)], r.X+g.x, r.Y+y, c)
		}
		if g.y-float32(g.largo)*paso > r.Height {
			*g = nuevaGota(g.x, r.Height, false)
		}
	}
	rl.EndBlendMode()
	rl.EndScissorMode()
}

func nuevaGota(x, alto float32, inicio bool) gota {
	g := gota{x: x, vel: 60 + rand.Float32()*160, largo: 6 + rand.Intn(18)}
	if inicio {
		g.y = rand.Float32() * alto
	} else {
		g.y = -rand.Float32() * alto * 0.5
	}
	for i := 0; i < g.largo; i++ {
		g.letras = append(g.letras, runasMatrix[rand.Intn(len(runasMatrix))])
	}
	return g
}

// cuadroReunion dibuja la pantalla de reunión (entre la barra y el pie).
func (a *App) cuadroReunion(W, H, top, pie float32) {
	r := a.reu
	dt := rl.GetFrameTime()
	m := float32(14)
	// la franja de la reunión: estado, agenda y botones
	fy := top + 8
	fh := float32(46)
	a.franjaReunion(rl.Rectangle{X: m, Y: fy, Width: W - 2*m, Height: fh})
	cuerpoY := fy + fh + 10
	cuerpoH := H - pie - cuerpoY - m
	izq := float32(math.Floor(float64(W * 0.55)))
	sala := rl.Rectangle{X: m, Y: cuerpoY, Width: izq - m, Height: cuerpoH}
	acta := rl.Rectangle{X: izq + m, Y: cuerpoY, Width: W - izq - 2*m, Height: cuerpoH}

	// la sala
	in := panel(a.fUI, sala.X, sala.Y, sala.Width, sala.Height, "MEETING ROOM // "+mayus(a.conf.Titulo), verdeUI, a.t)
	tex := a.esc.Dibujar(int32(in.Width), int32(in.Height+10), "", a.fUI, a.fUIc)
	rl.DrawTexturePro(tex, rl.Rectangle{Width: float32(tex.Width), Height: -float32(tex.Height)},
		rl.Rectangle{X: in.X, Y: in.Y - 4, Width: in.Width, Height: in.Height + 10}, rl.Vector2{}, 0, rl.White)
	a.areaEsc = rl.Rectangle{X: in.X, Y: in.Y - 4, Width: in.Width, Height: in.Height + 10}
	a.lluvia(a.areaEsc, a.fUIc, &a.gotas, dt, 0.5)
	if !r.fin {
		s := "● LIVE"
		c := rl.Color{255, 40, 80, uint8(160 + 95*math.Sin(float64(a.t*4)))}
		a.fUI.Texto(s, in.X+in.Width-a.fUI.Medir(s)-12, in.Y+6, c)
	}

	// el acta, como chat
	a.panelActa(acta)

	// la entrada a la reunión: una lluvia de datos que se disuelve
	if e := a.t - r.inicioT; e < 1.8 {
		k := 1 - e/1.8
		rl.DrawRectangle(0, int32(top), int32(W), int32(H-top), rl.Color{0, 8, 3, uint8(k * 235)})
		a.lluvia(rl.Rectangle{X: 0, Y: top, Width: W, Height: H - top}, a.fUIc, &a.gotasEntrada, dt*2, k*1.6)
		s := "◉ ENTERING TEAM MEETING"
		a.fTit.Texto(s, W/2-a.fTit.Medir(s)/2, H/2-20, rl.Color{190, 255, 210, uint8(k * 255)})
	}
}

// franjaReunion: "◉ IN SESSION", el reloj, la agenda de turnos y botones.
func (a *App) franjaReunion(rr rl.Rectangle) {
	r := a.reu
	chaflan(rr.X, rr.Y, rr.Width, rr.Height, 10, rl.Color{0, 22, 10, 255}, verdeUI)
	x := rr.X + 16
	y := rr.Y + rr.Height/2 - float32(a.fUI.Tam)/2 - 2
	pulso := uint8(150 + 105*math.Sin(float64(a.t*3)))
	est := "◉ IN SESSION"
	if r.fin {
		est, pulso = "◼ ADJOURNED", 200
	}
	x += a.fUI.Texto(est, x, y, rl.Color{0, 255, 102, pulso}) + 18
	d := time.Since(r.inicio).Round(time.Second)
	x += a.fUI.Texto(fmt.Sprintf("%02d:%02d", int(d.Minutes()), int(d.Seconds())%60), x, y, textoUI) + 18
	if !r.fin && r.ronda > 0 {
		x += a.fUI.Texto(fmt.Sprintf("ROUND %d", r.ronda), x, y, tenue) + 18
	}
	x += a.fUI.Texto(mayus(r.tema), x, y, verdeUI) + 24

	// botones a la derecha
	bx := rr.X + rr.Width - 12
	boton := func(s string, borde rl.Color) bool {
		w := a.fUI.Medir(s) + 24
		bx -= w
		b := rl.Rectangle{X: bx, Y: rr.Y + 8, Width: w, Height: rr.Height - 16}
		enc := rl.CheckCollisionPointRec(rl.GetMousePosition(), b)
		fondo := rl.Color{borde.R / 6, borde.G / 6, borde.B / 6, 255}
		if enc {
			fondo = rl.Color{borde.R / 3, borde.G / 3, borde.B / 3, 255}
		}
		chaflan(b.X, b.Y, b.Width, b.Height, 6, fondo, borde)
		a.fUI.Texto(s, b.X+12, b.Y+b.Height/2-float32(a.fUI.Tam)/2-2, borde)
		bx -= 10
		return enc && rl.IsMouseButtonPressed(rl.MouseButtonLeft)
	}
	if !r.fin {
		fin := "■ END"
		if r.actual != nil && r.actual.tipo == "cerrar" {
			fin = "■ END NOW"
		}
		if boton(fin, rojoNeon) {
			a.cortar()
		}
	}
	if boton("▤ CONSOLES  ALT+M", cianNeon) {
		a.vistaReu = false
	}

	// la agenda: quién ya habló, quién tiene la palabra y quién sigue
	type ficha struct {
		id, s string
		est   int // 0 hecho, 1 ahora, 2 sigue
	}
	var fichas []ficha
	if n := len(r.dichas); n > 0 {
		for _, d := range r.dichas[max(0, n-2):] {
			fichas = append(fichas, ficha{d.quien, "✓ " + mayus(a.nombreReu(d.quien)), 0})
		}
	}
	if r.actual != nil {
		fichas = append(fichas, ficha{r.actual.quien, "▶ " + mayus(a.nombreReu(r.actual.quien)), 1})
	}
	for _, t := range r.cola {
		s := mayus(a.nombreReu(t.quien))
		if t.tipo == "cerrar" {
			s = "CONCLUSIONS"
		}
		fichas = append(fichas, ficha{t.quien, s, 2})
	}
	f := a.fUIc
	for _, fi := range fichas {
		w := f.Medir(fi.s) + 18
		if x+w > bx-10 {
			f.Texto("…", x, y+2, tenue)
			break
		}
		col := a.colorReu(fi.id)
		fondo, borde, txt := rl.Color{0, 0, 0, 0}, rl.Color{col.R, col.G, col.B, 90}, rl.Color{col.R, col.G, col.B, 150}
		switch fi.est {
		case 0:
			borde, txt = rl.Color{col.R, col.G, col.B, 50}, rl.Color{col.R, col.G, col.B, 90}
		case 1:
			fondo = rl.Color{col.R / 4, col.G / 4, col.B / 4, 255}
			borde = rl.Color{col.R, col.G, col.B, pulso}
			txt = col
		}
		chaflan(x, rr.Y+10, w, rr.Height-20, 5, fondo, borde)
		f.Texto(fi.s, x+9, rr.Y+rr.Height/2-float32(f.Tam)/2-1, txt)
		x += w + 6
	}
}

// panelActa: el acta en vivo como chat, y el chat de la persona abajo.
func (a *App) panelActa(rr rl.Rectangle) {
	r := a.reu
	in := panel(a.fUI, rr.X, rr.Y, rr.Width, rr.Height, "MINUTES // LIVE", verdeUI, a.t)
	f := a.fUIc
	lh := float32(f.Tam) + 7
	miTurno := r.actual != nil && r.actual.quien == persona && !r.fin

	altoEntrada := lh*2 + 26
	ey := in.Y + in.Height - altoEntrada
	bottom := ey - 10

	// las intervenciones, pegadas abajo (lo último a la vista)
	type bloque struct {
		quien, cab, hora string
		lineas           []string
		ancho, alto      float32
		derecha, cierre  bool
		pasa             bool
	}
	anchoMax := in.Width * 0.84
	var bloques []bloque
	alto := float32(0)
	for _, d := range r.dichas {
		b := bloque{quien: d.quien, hora: d.cuando.Format("15:04")}
		b.cab = mayus(a.nombreReu(d.quien))
		if d.etiqueta != "" {
			b.cab += " · " + mayus(d.etiqueta)
		}
		if d.quien == "orquestador" && d.etiqueta == "" { // las conclusiones
			b.cab, b.cierre = "◆ CONCLUSIONS · "+mayus(a.nombreReu(d.quien)), true
		}
		b.derecha = d.quien == persona
		ancho := anchoMax
		if b.cierre {
			ancho = in.Width - 8
		}
		texto := d.texto
		if strings.HasPrefix(texto, "_(") && strings.HasSuffix(texto, ")_") { // las notas de Chimu, sin el formato
			texto = strings.Trim(texto, "_")
		}
		if d.para != "" {
			texto += "\n→ @" + mayus(a.nombreReu(d.para))
		}
		b.lineas = acomodar(f, texto, ancho-28)
		b.ancho = ancho
		b.alto = lh*float32(len(b.lineas)+1) + 18
		if d.texto == "_(pasa)_" || d.quien == "" { // un pase o una nota de Chimu: una línea chica, sin globo
			b.pasa, b.alto = true, lh+2
		}
		bloques = append(bloques, b)
		alto += b.alto + 10
	}
	// quién está hablando ahora
	estado := ""
	var estCol rl.Color
	switch {
	case r.fin:
		rel, _ := filepath.Rel(a.proy, r.acta)
		estado, estCol = "◼ MEETING ADJOURNED · MINUTES SAVED IN "+rel, tenue
	case r.actual != nil && r.actual.quien != persona:
		puntos := strings.Repeat("·", 1+int(a.t*3)%3)
		nom := mayus(a.nombreReu(r.actual.quien))
		if r.actual.dado {
			estado = "● " + nom + " IS SPEAKING " + puntos
		} else {
			estado = "◌ WAITING FOR " + nom + " TO FINISH WHAT THEY ARE DOING " + puntos
		}
		estCol = a.colorReu(r.actual.quien)
	case miTurno:
		estado, estCol = "▶ THE FLOOR IS YOURS", verdeUI
	}
	if estado != "" {
		alto += lh + 8
	}
	if rl.CheckCollisionPointRec(rl.GetMousePosition(), in) {
		r.desp += rl.GetMouseWheelMove() * lh * 3
	}
	top := in.Y + 4
	maxD := float32(math.Max(0, float64(alto-(bottom-top))))
	r.desp = float32(clampF(float64(r.desp), 0, float64(maxD)))
	y := bottom - alto + r.desp
	if alto < bottom-top {
		y = top
	}
	rl.BeginScissorMode(int32(in.X), int32(top), int32(in.Width), int32(bottom-top))
	if len(bloques) == 0 && !r.fin {
		s := "The meeting is starting. Everything said here goes to the minutes."
		f.Texto(s, in.X+in.Width/2-f.Medir(s)/2, top+20, tenue)
		y += lh + 30
	}
	for _, b := range bloques {
		col := a.colorReu(b.quien)
		x := in.X + 4
		if b.derecha {
			x = in.X + in.Width - b.ancho - 4
		}
		if b.pasa {
			if y+b.alto > top && y < bottom {
				s := "◦ " + mayus(a.nombreReu(b.quien)) + " PASSES"
				if b.quien == "" {
					s = "◦ " + mayus(strings.Trim(strings.Replace(b.lineas[0], "Chimu se lo pasó para que estén al tanto a:", "shared, for context, with", 1), "()"))
				}
				if b.derecha {
					f.Texto(s, in.X+in.Width-f.Medir(s)-12, y, tenue)
				} else {
					f.Texto(s, x+14, y, tenue)
				}
			}
			y += b.alto + 4
			continue
		}
		if y+b.alto > top && y < bottom {
			fondo := rl.Color{col.R / 9, col.G / 9, col.B / 9, 255}
			borde := rl.Color{col.R, col.G, col.B, 120}
			if b.cierre {
				fondo, borde = rl.Color{0, 30, 14, 255}, verdeUI
			}
			chaflan(x, y, b.ancho, b.alto, 8, fondo, borde)
			rl.DrawRectangle(int32(x), int32(y+6), 3, int32(b.alto-12), col)
			f.Texto(b.cab, x+14, y+8, col)
			f.Texto(b.hora, x+b.ancho-f.Medir(b.hora)-12, y+8, tenue)
			for i, l := range b.lineas {
				c := textoUI
				if strings.HasPrefix(l, "→ @") {
					c = col
				}
				f.Texto(l, x+14, y+8+lh*float32(i+1), c)
			}
		}
		y += b.alto + 10
	}
	if estado != "" {
		f.Texto(estado, in.X+8, y+4, estCol)
	}
	rl.EndScissorMode()

	// el chat de la persona
	borde := rl.Color{90, 90, 100, 90}
	fondo := rl.Color{10, 10, 14, 255}
	if miTurno {
		borde = rl.Color{0, 255, 102, uint8(170 + 85*math.Sin(float64(a.t*4)))}
		fondo = rl.Color{0, 34, 16, 255}
	}
	chaflan(in.X, ey, in.Width, altoEntrada, 8, fondo, borde)
	ayuda := "▣ LOCKED · WAIT FOR YOUR TURN"
	if r.actual != nil && r.actual.quien != persona {
		ayuda = "▣ LOCKED · " + mayus(a.nombreReu(r.actual.quien)) + " HAS THE FLOOR · YOU SPEAK WHEN IT'S YOUR TURN"
	}
	if miTurno {
		ayuda = "YOUR TURN: ENTER SPEAKS (EMPTY = PASS) · @ID ASKS SOMEONE"
	}
	if r.fin {
		ayuda = "THE MEETING IS OVER"
	}
	if r.aviso != "" && a.t-r.avisoT < 4 {
		ayuda = "⚠ " + mayus(r.aviso)
	}
	colAyuda := tenue
	if miTurno {
		colAyuda = verdeUI
	}
	f.Texto(ayuda, in.X+14, ey+8, colAyuda)
	cur := ""
	if int(a.t*2)%2 == 0 && miTurno {
		cur = "▌"
	}
	s := "❯ " + r.entrada + cur
	for f.Medir(s) > in.Width-30 && len([]rune(s)) > 4 {
		s = "…" + string([]rune(s)[3:])
	}
	f.Texto(s, in.X+14, ey+8+lh+4, textoUI)
}

// botonReunion: en la barra, convoca una reunión de equipo (o vuelve a ella).
func (a *App) botonReunion(x, y float32) float32 {
	s := "◉ TEAM MEETING"
	volver := a.reu != nil && !a.vistaReu
	if volver {
		s = "◉ BACK TO MEETING"
	} else if a.reu != nil {
		s = "◉ IN MEETING"
	}
	if a.barraCorta {
		s = strings.Replace(strings.Replace(s, "TEAM ", "", 1), "MEETING", "MEET", 1)
	}
	w := a.fUI.Medir(s) + 24
	b := rl.Rectangle{X: x, Y: y, Width: w, Height: 30}
	enc := rl.CheckCollisionPointRec(rl.GetMousePosition(), b)
	fondo := rl.Color{0, 30, 14, 230}
	if enc {
		fondo = rl.Color{0, 70, 30, 240}
	}
	borde := verdeUI
	if volver {
		borde.A = uint8(150 + 105*math.Sin(float64(a.t*4)))
	}
	chaflan(b.X, b.Y, b.Width, b.Height, 6, fondo, borde)
	a.fUI.Texto(s, b.X+12, b.Y+5, verdeUI)
	if enc && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
		if a.reu != nil {
			a.vistaReu = true
		} else if _, err := a.convocar(persona, nil); err != nil {
			a.aviso, a.avisoHasta = err.Error(), a.t+6
		}
	}
	return w
}

// interrumpirReunion: Chimu se cierra o cambia de equipo en medio de una
// reunión. El acta lo dice, para que nadie la lea después como si siguiera.
func (a *App) interrumpirReunion(por string) {
	r := a.reu
	a.reu, a.vistaReu = nil, false
	if r == nil || r.fin {
		return
	}
	if f, err := os.OpenFile(r.acta, os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		fmt.Fprintf(f, "---\n\n**Reunión interrumpida (%s, %s): no terminó y no hay conclusiones. No sigue en curso.**\n", por, time.Now().Format("15:04"))
		f.Close()
	}
}

// nombrado: el primer participante nombrado en el texto (por su id o por la
// primera palabra de su nombre, sin importar mayúsculas ni tildes).
func (a *App) nombrado(txt string) string {
	norm := func(s string) string {
		return strings.ToLower(strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "Á", "a", "É", "e", "Í", "i", "Ó", "o", "Ú", "u").Replace(s))
	}
	palabras := strings.FieldsFunc(norm(txt), func(c rune) bool {
		return !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == 'ñ' || c == '-' || c == '_')
	})
	mejor, pos := "", len(palabras)
	for _, id := range a.reu.part {
		if id == persona {
			continue
		}
		claves := []string{norm(id)}
		if n := strings.Fields(norm(a.nombreReu(id))); len(n) > 0 {
			claves = append(claves, n[0])
		}
		for i, w := range palabras {
			if i < pos && contiene(claves, w) {
				mejor, pos = id, i
			}
		}
	}
	return mejor
}

// hablaPersona: la persona dijo algo sin @. ¿A quién le habla? Con JEV se
// pregunta en segundo plano (el turno queda retenido hasta la respuesta, como
// mucho unos segundos) y devuelve true; sin JEV, decide por nombre acá mismo
// y devuelve false para que se anote enseguida.
func (a *App) hablaPersona(texto string) bool {
	r := a.reu
	clave := claveJev()
	if clave == "" || strings.TrimSpace(texto) == "" {
		if strings.Contains(texto, "?") {
			if p := a.nombrado(texto); p != "" {
				a.anotar(r.actual, texto, p)
				return true
			}
		}
		return false
	}
	ctx, cand := a.contextoJev()
	ch := make(chan string, 1)
	r.jev, r.jevTxt = ch, texto
	r.aviso, r.avisoT = "◌ JEV: WHO ARE YOU TALKING TO…", a.t
	nombre := a.nombrado(texto)
	go func() {
		p, ok := destinatarioJev(clave, ctx, texto, cand)
		if !ok { // JEV no contestó: por nombre, si hubo pregunta
			p = ""
			if strings.Contains(texto, "?") {
				p = nombre
			}
		}
		ch <- p
	}()
	return true
}
