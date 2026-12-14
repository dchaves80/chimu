package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const ejemploGemas = "requerimientos/req001-editor-de-shaders/anexos/ejemplo_perillas_gemas_brillo.json"

func perillasGema() []*Perilla {
	return []*Perilla{
		{K: "ColorMap", Tipo: "Texture2D"},
		{K: "Color", Tipo: "Vector4", Texto: "Color"},
		{K: "Brillo", Tipo: "Float"},
		{K: "Late", Tipo: "Float"},
		{K: "Ritmo", Tipo: "Float"},
		{K: "Fase", Tipo: "Float"},
	}
}

func TestReemplazarValor(t *testing.T) {
	src, err := os.ReadFile(ejemploGemas)
	if err != nil {
		t.Fatal(err)
	}
	out, err := reemplazarValor(src, []string{"gemas", "rubi", "late"}, "0.2")
	if err != nil {
		t.Fatal(err)
	}
	// cambia una sola cosa: el late del rubí, no el de la jennite (0.35) ni nada más
	if strings.Count(string(out), `"late": 0.2,`) != 1 || len(out) != len(src)-1 {
		t.Fatalf("salió:\n%s", out)
	}
	if string(src[:200]) != string(out[:200]) {
		t.Errorf("tocó el principio del archivo")
	}
	out, err = reemplazarValor(out, []string{"gemas", "oro", "color"}, `"#ffcc00"`)
	if err != nil || !strings.Contains(string(out), `"color": "#ffcc00"`) {
		t.Fatalf("color: %v\n%s", err, out)
	}
	if _, err := reemplazarValor(src, []string{"gemas", "nada", "late"}, "1"); err == nil {
		t.Errorf("una clave que no está tiene que dar error")
	}
}

func TestVariantesDe(t *testing.T) {
	src, _ := os.ReadFile(ejemploGemas)
	v := variantesDe(src, "gemas")
	if strings.Join(v, ",") != "jennite,diamante,esmeralda,oro,rubi,vetina" {
		t.Errorf("variantes: %v", v)
	}
}

func TestProponerLigas(t *testing.T) {
	d := t.TempDir()
	src, _ := os.ReadFile(ejemploGemas)
	escribir(t, filepath.Join(d, "arte/exportados/gemas_brillo.json"), string(src))
	escribir(t, filepath.Join(d, "arte/borradores/v1/gemas_brillo.json"), string(src))
	escribir(t, filepath.Join(d, "otro.json"), `{"nada": 1}`)
	ls := proponerLigas("MatDefs/Gema.j3md", perillasGema(), []string{"arte/borradores/v1/gemas_brillo.json", "arte/exportados/gemas_brillo.json", "otro.json"}, d,
		`leer(raiz.resolve("arte/exportados/gemas_brillo.json"))`)
	if len(ls) != 2 {
		t.Fatalf("propuestas: %+v", ls)
	}
	l := ls[0]
	if l.Archivo != "arte/exportados/gemas_brillo.json" || l.Grupo != "gemas" || l.Objeto != "" {
		t.Errorf("la primera: %+v", l)
	}
	want := map[string]string{"Color": "color", "Brillo": "brillo", "Late": "late", "Ritmo": "ritmo_s"}
	for k, v := range want {
		if l.Params[k] != v {
			t.Errorf("%s ← %q, quería %q (%v)", k, l.Params[k], v, l.Params)
		}
	}
}

func TestValoresJSON(t *testing.T) {
	c := &Perilla{K: "Color", Tipo: "Vector4", Texto: "Color"}
	if v, ok := valorDeJSON(c, "#E03828"); !ok || v != "#e03828ff" {
		t.Errorf("color de JSON: %q", v)
	}
	if v, ok := valorParaJSON(c, "#e03828", "#ffcc00ff"); !ok || v != `"#ffcc00"` {
		t.Errorf("color a JSON: %q", v)
	}
	f := &Perilla{K: "Brillo", Tipo: "Float"}
	if v, _ := valorParaJSON(f, 1.5, "2"); v != "2.0" {
		t.Errorf("número a JSON: %q", v)
	}
	if _, ok := valorParaJSON(f, "texto", "2"); ok {
		t.Errorf("un número no va donde había texto")
	}
}
