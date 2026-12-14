package main

// Las lunas del agente: cada proceso que un agente deja corriendo en segundo plano (Bash con run_in_background)
// es una esferita de su color que orbita su entidad. Se detectan en /proc: un hijo del proceso de Claude cuya salida
// va a «…/tasks/<id>.output». La descripción y si terminó bien salen de la transcripción de su sesión.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Luna: un proceso en segundo plano de un agente.
type Luna struct {
	ID, Que string
	Desde   time.Time
}

var reTarea = regexp.MustCompile(`/tasks/([A-Za-z0-9_-]+)\.output$`)

// hijos: los procesos hijos directos de pid.
func hijos(pid int) []int {
	var out []int
	tareas, _ := filepath.Glob(fmt.Sprintf("/proc/%d/task/*/children", pid))
	for _, t := range tareas {
		b, _ := os.ReadFile(t)
		for _, f := range strings.Fields(string(b)) {
			var n int
			if _, err := fmt.Sscan(f, &n); err == nil {
				out = append(out, n)
			}
		}
	}
	return out
}

// comandoDe: el comando que corre la shell de Claude Code (lo que va dentro de «eval '…'»).
func comandoDe(pid int) string {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	if err != nil {
		return ""
	}
	s := strings.ReplaceAll(string(b), "\x00", " ")
	i := strings.Index(s, "eval '")
	if i < 0 {
		return ""
	}
	s = s[i+6:]
	if j := strings.Index(s, "' < /dev/null"); j >= 0 {
		s = s[:j]
	}
	return strings.TrimSpace(strings.ReplaceAll(s, `'"'"'`, "'"))
}

// desdeProceso: cuándo arrancó el proceso.
func desdeProceso(pid int) time.Time {
	if st, err := os.Stat(fmt.Sprintf("/proc/%d", pid)); err == nil {
		return st.ModTime()
	}
	return time.Now()
}

// lunasDe: los procesos en segundo plano del agente con proceso pid.
func lunasDe(pid int) []Luna {
	if pid <= 0 {
		return nil
	}
	var out []Luna
	for _, h := range hijos(pid) {
		dst, err := os.Readlink(fmt.Sprintf("/proc/%d/fd/1", h))
		if err != nil {
			continue
		}
		m := reTarea.FindStringSubmatch(dst)
		if m == nil {
			continue
		}
		out = append(out, Luna{ID: m[1], Que: comandoDe(h), Desde: desdeProceso(h)})
	}
	return out
}

// tareasEnTranscripcion: de la transcripción, qué tareas quedaron de verdad en segundo plano (Claude Code manda a
// archivo también la salida de los comandos comunes), la descripción de cada una y cómo terminó («ok», «fail»).
func tareasEnTranscripcion(arch string, ids map[string]bool) (fondo map[string]bool, desc, fin map[string]string) {
	fondo, desc, fin = map[string]bool{}, map[string]string{}, map[string]string{}
	f, err := os.Open(arch)
	if err != nil || len(ids) == 0 {
		return
	}
	defer f.Close()
	descUso := map[string]string{} // tool_use_id -> description
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		l := sc.Text()
		if strings.Contains(l, `"run_in_background":true`) {
			var r struct {
				Message struct {
					Content []struct {
						Type, ID string
						Input    struct{ Description string } `json:"input"`
					} `json:"content"`
				} `json:"message"`
			}
			if json.Unmarshal([]byte(l), &r) == nil {
				for _, c := range r.Message.Content {
					if c.Type == "tool_use" && c.Input.Description != "" {
						descUso[c.ID] = c.Input.Description
					}
				}
			}
		}
		if !strings.Contains(l, "background with ID: ") && !strings.Contains(l, "<task-id>") {
			continue
		}
		for id := range ids {
			if strings.Contains(l, "with ID: "+id) {
				fondo[id] = true
				for uso, d := range descUso {
					if strings.Contains(l, uso) {
						desc[id] = d
					}
				}
			}
			if strings.Contains(l, "<task-id>"+id+"</task-id>") {
				fin[id] = "ok"
				if strings.Contains(l, "<status>failed") || regexp.MustCompile(`exit code [1-9]`).MatchString(l) {
					fin[id] = "fail"
				}
			}
		}
	}
	return
}

// estadoLuna: lo que el vigía sabe de una tarea (la descripción la busca una vez; el final, hasta que aparece).
type estadoLuna struct {
	desc, fin string
	fondo     bool // la transcripción confirma que quedó en segundo plano
	viva      bool
	muerta    time.Time
}

// leerLunas: los procesos en segundo plano de m, con su descripción y, al terminar, cómo salió.
func (v *Vigia) leerLunas(m *Miembro, vivo bool) {
	var ls []Luna
	if vivo {
		ls = lunasDe(m.Pid)
	}
	if v.lunas == nil {
		v.lunas, v.tamTrans, v.buscados = map[string]*estadoLuna{}, map[string]int64{}, map[string]map[string]bool{}
	}
	ahora := map[string]bool{}
	for _, l := range ls {
		ahora[l.ID] = true
	}
	buscar := map[string]bool{}
	for _, l := range ls {
		st := v.lunas[l.ID]
		if st == nil {
			st = &estadoLuna{}
			v.lunas[l.ID] = st
		}
		st.viva = true
		if !st.fondo || st.desc == "" {
			buscar[l.ID] = true
		}
	}
	for _, l := range m.Lunas { // las que se fueron: se busca cómo terminaron, unos segundos
		if st := v.lunas[l.ID]; st != nil && !ahora[l.ID] {
			if st.viva {
				st.viva, st.muerta = false, time.Now()
			}
		}
	}
	for id, st := range v.lunas {
		if !st.viva && st.fin == "" && time.Since(st.muerta) < 8*time.Second {
			buscar[id] = true
		}
		if !st.viva && time.Since(st.muerta) > time.Minute {
			delete(v.lunas, id)
		}
	}
	arch := ""
	if m.SessionID != "" {
		arch = transcripcion(m.Cwd, m.SessionID)
	}
	if st, err := os.Stat(arch); err == nil && len(buscar) > 0 && (st.Size() != v.tamTrans[arch] || !todos(buscar, v.buscados[arch])) {
		v.tamTrans[arch], v.buscados[arch] = st.Size(), buscar // sin cambios en la transcripción no se vuelve a leer
		fondo, desc, fin := tareasEnTranscripcion(arch, buscar)
		for id := range fondo {
			v.lunas[id].fondo = true
		}
		for id, d := range desc {
			v.lunas[id].desc = d
		}
		for id, f := range fin {
			v.lunas[id].fin = f
		}
	}
	var deFondo []Luna // solo las confirmadas: un comando común que tarda no es una luna
	for _, l := range ls {
		if st := v.lunas[l.ID]; st != nil && st.fondo {
			deFondo = append(deFondo, l)
		}
	}
	ls = deFondo
	finales := map[string]string{}
	for i, l := range ls {
		if st := v.lunas[l.ID]; st != nil && st.desc != "" {
			ls[i].Que = st.desc
		}
	}
	for _, l := range m.Lunas {
		if st := v.lunas[l.ID]; st != nil && st.fin != "" {
			finales[l.ID] = st.fin
		}
	}
	for id, f := range m.FinLuna { // lo que ya se sabía, sigue
		if _, ok := finales[id]; !ok && v.lunas[id] != nil {
			finales[id] = f
		}
	}
	v.mu.Lock()
	// las que se fueron quedan en la lista hasta saber cómo terminaron (o 8 s), así la escena las despide bien
	for _, l := range m.Lunas {
		if st := v.lunas[l.ID]; st != nil && !st.viva && st.fin == "" && time.Since(st.muerta) < 8*time.Second {
			ls = append(ls, l)
		}
	}
	m.Lunas, m.FinLuna = ls, finales
	v.mu.Unlock()
}

// ---- en la escena ----

// lunaVis: una luna en pantalla, con su nacimiento y su final.
type lunaVis struct {
	id, que     string
	desde       time.Time
	nace, muere float32 // muere < 0: sigue viva
	fallo       bool
	radio, vel  float32
	fase, incl  float32
	pos         rl.Vector3
	pant        rl.Vector2
	enPantalla  bool
}

const (
	lunaNacer = 0.7 // segundos del destello y el rayo
	lunaMorir = 1.0
)

// sincronizarLunas: compara las lunas del agente con las que se ven; las nuevas nacen, las que ya no están mueren.
func (e *Escena) sincronizarLunas(en *Entidad) {
	vivas := map[string]Luna{}
	for _, l := range en.M.Lunas {
		vivas[l.ID] = l
	}
	if en.lunas == nil {
		en.lunas = map[string]*lunaVis{}
	}
	for id, l := range vivas {
		if v := en.lunas[id]; v != nil {
			v.que = l.Que
			continue
		}
		k := float32(len(en.lunas))
		en.lunas[id] = &lunaVis{id: id, que: l.Que, desde: l.Desde, nace: e.t, muere: -1,
			radio: 1.9 + 0.35*float32(math.Mod(float64(k), 4)), vel: 0.9 + 0.25*float32(math.Mod(float64(k*1.7), 3)),
			fase: k * 2.4, incl: -0.45 + 0.3*float32(math.Mod(float64(k), 4))}
	}
	for id, v := range en.lunas {
		if _, ok := vivas[id]; !ok && v.muere < 0 {
			v.muere = e.t
			v.fallo = en.M.FinLuna[id] == "fail"
		}
		if v.muere >= 0 && e.t-v.muere > lunaMorir {
			delete(en.lunas, id)
		}
	}
}

// posLuna: dónde está la luna ahora (orbita el centro del agente; al nacer sale de él, al morir vuelve).
func (e *Escena) posLuna(en *Entidad, v *lunaVis) rl.Vector3 {
	c := en.centro(e.t)
	r := v.radio * en.escala()
	if a := e.t - v.nace; a < lunaNacer {
		r *= 0.35 + 0.65*clamp01(a/lunaNacer)
	}
	if v.muere >= 0 && !v.fallo {
		r *= 1 - clamp01((e.t-v.muere)/lunaMorir)
	}
	ang := float64(e.t*v.vel + v.fase)
	m := rl.MatrixMultiply(rl.MatrixRotateX(v.incl), rl.MatrixRotateY(v.fase))
	off := rl.Vector3Transform(rl.Vector3{X: float32(math.Cos(ang)) * r, Z: float32(math.Sin(ang)) * r}, m)
	return rl.Vector3Add(c, off)
}

// dibujarLunas: en el pase aditivo. El destello en el agente y el rayo al nacer; la luna con su estela.
func (e *Escena) dibujarLunas(en *Entidad) {
	t := e.t
	c := en.centro(t)
	for _, v := range en.lunas {
		p := e.posLuna(en, v)
		v.pos = p
		col := colorDe(en.M.Color, 255)
		alfa := float32(1)
		if a := t - v.nace; a < lunaNacer { // nace: destello en el agente y un rayo hasta la luna
			k := 1 - a/lunaNacer
			rl.DrawBillboard(e.cam, e.brillo, c, 3.5*k+0.5, colorDe(en.M.Color, uint8(220*k)))
			for i := 0; i < 3; i++ {
				off := rl.Vector3{X: 0.03 * float32(i-1), Y: 0.03 * float32(i-1)}
				rl.DrawLine3D(rl.Vector3Add(c, off), rl.Vector3Add(p, off), rl.Color{255, 255, 255, uint8(255 * k)})
			}
			for i := 0; i <= 8; i++ {
				rl.DrawBillboard(e.cam, e.brillo, rl.Vector3Lerp(c, p, float32(i)/8), 0.35*k, colorDe(en.M.Color, uint8(200*k)))
			}
		}
		if v.muere >= 0 {
			d := clamp01((t - v.muere) / lunaMorir)
			alfa = 1 - d
			if v.fallo { // falló: parpadea en rojo
				col = rl.Color{255, 40, 60, 255}
				if math.Sin(float64(t*28)) < 0 {
					alfa *= 0.25
				}
			}
		}
		for k := 0; k < 6; k++ { // la estela
			q := *v
			q.fase -= float32(k) * 0.09 / max(v.vel, 0.1)
			pp := e.posLuna(en, &q)
			a := alfa * (1 - float32(k)/6) * 0.5
			rl.DrawBillboard(e.cam, e.brillo, pp, 0.35*(1-float32(k)/8), rl.Color{col.R, col.G, col.B, uint8(255 * a)})
		}
		rl.DrawBillboard(e.cam, e.brillo, p, 0.9, rl.Color{col.R, col.G, col.B, uint8(200 * alfa)})
		rl.DrawBillboard(e.cam, e.brillo, p, 0.32, rl.Color{255, 255, 255, uint8(230 * alfa)})
	}
}

// rotuloLuna: al pasar el mouse por una luna, qué es y hace cuánto corre.
func rotuloLuna(fu *Fuente, en *Entidad, mouse rl.Vector2, w int32) {
	for _, v := range en.lunas {
		if !v.enPantalla || rl.Vector2Distance(mouse, v.pant) > 14 {
			continue
		}
		que := v.que
		if len([]rune(que)) > 60 {
			que = string([]rune(que)[:59]) + "…"
		}
		s := que + " · " + haceCuanto(v.desde)
		x := float32(math.Max(8, math.Min(float64(w)-float64(fu.Medir(s))-16, float64(v.pant.X+14))))
		rl.DrawRectangle(int32(x-6), int32(v.pant.Y-24), int32(fu.Medir(s)+12), 22, rl.Color{8, 4, 16, 230})
		rl.DrawRectangleLines(int32(x-6), int32(v.pant.Y-24), int32(fu.Medir(s)+12), 22, colorDe(en.M.Color, 220))
		fu.Texto(s, x, v.pant.Y-22, colorDe(en.M.Color, 255))
		return
	}
}

func haceCuanto(d time.Time) string {
	s := time.Since(d)
	switch {
	case s < time.Minute:
		return fmt.Sprintf("%ds", int(s.Seconds()))
	case s < time.Hour:
		return fmt.Sprintf("%d min", int(s.Minutes()))
	}
	return fmt.Sprintf("%dh %02dm", int(s.Hours()), int(s.Minutes())%60)
}

func todos(a, b map[string]bool) bool {
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}
