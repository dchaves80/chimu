package main

// JEV (TypeSafe) decide a quién le habla la persona en una reunión: un
// clasificador rápido (~0,25 s) y barato. Es opcional: la clave se lee de
// CHIMU_JEV_KEY_FILE o ~/.config/chimu/jev.key, y sin clave (o si JEV falla)
// se usa la detección por nombre. La clave nunca se imprime.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const jevURL = "https://api.typesafe.ai/v1/systemone"

func rutaClaveJev() string {
	if p := os.Getenv("CHIMU_JEV_KEY_FILE"); p != "" {
		return p
	}
	d, _ := os.UserConfigDir()
	return filepath.Join(d, "chimu", "jev.key")
}

func claveJev() string {
	b, err := os.ReadFile(rutaClaveJev())
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// destinatarioJev devuelve el id del participante al que le habla la persona,
// "" si le habla a todos, y ok=false si JEV no está o no contestó.
func destinatarioJev(clave, contexto, texto string, cand map[string]string) (string, bool) {
	crit := map[string]string{"todos": "A todo el equipo o a nadie en particular"}
	for id, desc := range cand {
		crit[id] = "A " + desc
	}
	cuerpo, _ := json.Marshal(map[string]any{
		"model": "jev-latest",
		"state": contexto + "\n\nLO QUE ACABA DE DECIR " + strings.ToUpper(perfil.Nombre) + ":\n«" + texto + "»",
		"questions": map[string]any{"a": map[string]any{
			"type": "choice",
			"instructions": "¿A quién le está hablando " + perfil.Nombre + " con lo que acaba de decir? " +
				"Elegí a quien nombra o a quien le pregunta o pide algo, aunque lo nombre con el puesto, un apodo o mal escrito. " +
				"Si habla en general o no se dirige a nadie, «todos».",
			"criteria": crit,
		}},
	})
	req, err := http.NewRequest("POST", jevURL, bytes.NewReader(cuerpo))
	if err != nil {
		return "", false
	}
	req.Header.Set("Authorization", "Bearer "+clave)
	req.Header.Set("Content-Type", "application/json")
	res, err := (&http.Client{Timeout: 4 * time.Second}).Do(req)
	if err != nil {
		return "", false
	}
	defer res.Body.Close()
	var j struct {
		Answers map[string]struct {
			Choice        string             `json:"choice"`
			Probabilities map[string]float64 `json:"probabilities"`
		} `json:"answers"`
	}
	if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&j) != nil {
		return "", false
	}
	r, ok := j.Answers["a"]
	if !ok {
		return "", false
	}
	if _, es := cand[r.Choice]; !es || r.Probabilities[r.Choice] < 0.5 {
		return "", true
	}
	return r.Choice, true
}

// contextoJev: quién está en la mesa y lo último que se dijo, para que JEV
// entienda «vos», «el de recién» o una pregunta que sigue a otra.
func (a *App) contextoJev() (string, map[string]string) {
	r := a.reu
	cand := map[string]string{}
	var b strings.Builder
	b.WriteString("REUNIÓN DE EQUIPO. Participantes:\n")
	for _, id := range r.part {
		if id == persona {
			continue
		}
		d := fmt.Sprintf("%s (puesto: %s)", a.nombreReu(id), id)
		cand[id] = d
		b.WriteString("- " + d + "\n")
	}
	b.WriteString("\nLO ÚLTIMO QUE SE DIJO:\n")
	ini := len(r.dichas) - 3
	if ini < 0 {
		ini = 0
	}
	for _, d := range r.dichas[ini:] {
		t := d.texto
		if len(t) > 400 {
			t = t[:400] + "…"
		}
		b.WriteString(a.nombreReu(d.quien) + ": " + unaLinea(t) + "\n")
	}
	return b.String(), cand
}

// pertinentesJev: de los que no participaron de un intercambio, a quiénes les
// sirve saberlo para su trabajo. Sin JEV (o si falla) no se le pasa a nadie:
// igual lo leen en el acta cuando les toca.
func pertinentesJev(clave, contexto, intercambio string, otros map[string]string) []string {
	if clave == "" || len(otros) == 0 {
		return nil
	}
	qs := map[string]any{}
	for id, desc := range otros {
		qs[id] = map[string]any{"type": "noul", "instructions": "¿A " + desc + " le sirve enterarse de este intercambio para su trabajo " +
			"(le cambia algo, lo involucra o tiene que tenerlo en cuenta)? Si no tiene nada que ver con su puesto, no."}
	}
	cuerpo, _ := json.Marshal(map[string]any{"model": "jev-latest", "state": contexto + "\n\nEL INTERCAMBIO:\n" + intercambio, "questions": qs})
	req, err := http.NewRequest("POST", jevURL, bytes.NewReader(cuerpo))
	if err != nil {
		return nil
	}
	req.Header.Set("Authorization", "Bearer "+clave)
	req.Header.Set("Content-Type", "application/json")
	res, err := (&http.Client{Timeout: 6 * time.Second}).Do(req)
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	var j struct {
		Answers map[string]struct {
			Noul float64 `json:"noul"`
		} `json:"answers"`
	}
	if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&j) != nil {
		return nil
	}
	var r []string
	for id := range otros {
		if j.Answers[id].Noul >= 0.5 {
			r = append(r, id)
		}
	}
	sort.Strings(r)
	return r
}
