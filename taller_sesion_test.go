package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestRangoDeNota(t *testing.T) {
	lo, hi, paso, ok := rangoDeNota("humedad que sube desde el piso [0..1]")
	if !ok || lo != 0 || hi != 1 || paso != 0 {
		t.Error(lo, hi, paso, ok)
	}
	lo, hi, paso, ok = rangoDeNota("alto del zócalo en metros [-0.5..2.5 step 0.05]")
	if !ok || lo != -0.5 || hi != 2.5 || paso != 0.05 {
		t.Error(lo, hi, paso, ok)
	}
	if _, _, _, ok := rangoDeNota("sin rango [nada]"); ok {
		t.Error("no range")
	}
	p := &Perilla{K: "Humedad", Tipo: "Float", V: "7", Nota: "[0..1]"}
	p.rango()
	p.agrandar(7)
	if p.lo != 0 || p.hi != 1 {
		t.Error("a declared range does not grow", p.lo, p.hi)
	}
}

func TestAvisoEspacioDeColor(t *testing.T) {
	p := &Perilla{K: "ColorMap", Tipo: "Texture2D"}
	if avisoEspacioDeColor(p, "texturas/ladrillo_normal.png") == "" {
		t.Error("a normal map on an sRGB knob must warn")
	}
	if avisoEspacioDeColor(p, "texturas/ladrillo_color.png") != "" {
		t.Error("a color texture must not warn")
	}
	p.Lineal = true
	if avisoEspacioDeColor(p, "texturas/ladrillo_rugosidad.png") != "" {
		t.Error("a -LINEAR knob must not warn")
	}
}

func TestAjusteDeLuz(t *testing.T) {
	o, err := ajusteDeLuz(strings.Fields("--yaw 40 --pitch 5 --color #fff2d9 --intensity 2 --at 1 2 3 --follow camera --ambient off"))
	if err != nil {
		t.Fatal(err)
	}
	if o["yaw"] != 40.0 || o["pitch"] != 5.0 || o["color"] != "#fff2d9ff" || o["fuerza"] != 2.0 || o["sigue"] != "camara" || o["ambiente"] != "off" {
		t.Error(o)
	}
	if at := o["at"].([]float64); len(at) != 3 || at[2] != 3 {
		t.Error(at)
	}
	for _, mal := range []string{"--color red", "--at 1 2", "--follow sky", "--yaw", "--nada 1", "--env off"} {
		if _, err := ajusteDeLuz(strings.Fields(mal)); err == nil {
			t.Error("must refuse:", mal)
		}
	}
}

func TestTamFoto(t *testing.T) {
	if w, h, err := tamFoto("1280x720"); err != nil || w != 1280 || h != 720 {
		t.Error(w, h, err)
	}
	for _, mal := range []string{"1280", "8x8", "99999x10", "axb"} {
		if _, _, err := tamFoto(mal); err == nil {
			t.Error("must refuse:", mal)
		}
	}
}

func TestSesionIdaYVuelta(t *testing.T) {
	raiz := t.TempDir()
	mod := filepath.Join(raiz, "shaders")
	tl := &Taller{raiz: raiz, mod: ModuloJME{Dir: mod}, mats: []string{"MatDefs/Pared.j3md", "Materials/Pared.j3m"},
		material: "Materials/Pared.j3m", modelo: "modelos/pared/pared.glb", luz: "sol", estado: "listo", sesionLista: true,
		luzAj: map[string]any{"yaw": 40.0, "pitch": 5.0}, cam: map[string]any{"yaw": 30.0, "pitch": 10.0, "dist": 2.0}}
	tl.per.lista = []*Perilla{{K: "Humedad", V: "0.4", Def: "0"}, {K: "Brillo", V: "1", Def: "1"}}
	a := &App{tal: tl}
	a.guardarSesion()
	s := leerSesion(raiz)
	if s == nil || s.Modulo != "shaders" || s.Material != "Materials/Pared.j3m" || s.Perillas["Humedad"] != "0.4" || len(s.Perillas) != 1 || s.Girar {
		t.Fatalf("%+v", s)
	}
	nuevo := &Taller{raiz: raiz, mod: ModuloJME{Dir: mod}, mats: tl.mats, material: talLighting, modelo: "cubo", luz: "estudio"}
	ps, ok := nuevo.volverASesion(s)
	if !ok || nuevo.material != "Materials/Pared.j3m" || nuevo.modelo != "modelos/pared/pared.glb" || nuevo.luz != "sol" || ps["Humedad"] != "0.4" {
		t.Error(ok, nuevo.material, nuevo.modelo, nuevo.luz, ps)
	}
	otro := &Taller{raiz: raiz, mod: ModuloJME{Dir: filepath.Join(raiz, "otro")}}
	if _, ok := otro.volverASesion(s); ok {
		t.Error("another module does not come back to this session")
	}
}

func TestMaterialesConJ3m(t *testing.T) {
	r := t.TempDir()
	os.MkdirAll(filepath.Join(r, "MatDefs"), 0o755)
	os.MkdirAll(filepath.Join(r, "Materials"), 0o755)
	os.WriteFile(filepath.Join(r, "MatDefs", "Pared.j3md"), []byte("MaterialDef P {}"), 0o644)
	os.WriteFile(filepath.Join(r, "Materials", "Pared.j3m"), []byte("Material P : MatDefs/Pared.j3md {}"), 0o644)
	mats, _ := matsDe([]string{r})
	if strings.Join(mats, ",") != "MatDefs/Pared.j3md,Materials/Pared.j3m" {
		t.Error(mats)
	}
	if nombreMaterial("Materials/Pared.j3m") != "PARED (.j3m)" {
		t.Error(nombreMaterial("Materials/Pared.j3m"))
	}
}

// Cada orden del taller está en su ayuda (chimu help lab): con alguno de sus nombres.
func TestAyudaDelTaller(t *testing.T) {
	por := map[string][]string{}
	for k, v := range talSubordenes {
		if k != "" {
			por[v] = append(por[v], k)
		}
	}
	for v, ks := range por {
		if v == "estado" {
			continue // chimu taller, a secas
		}
		esta := false
		for _, k := range ks {
			esta = esta || regexp.MustCompile(`(chimu taller |· |\b)`+regexp.QuoteMeta(k)+`\b`).MatchString(ayudaTaller)
		}
		if !esta {
			t.Errorf("«chimu taller %s» is not in the lab's help (ayudaTaller)", ks[0])
		}
	}
	for _, c := range []string{"variants", "sheet", "measure", "compare"} { // las que corren sin Chimu
		if !strings.Contains(ayudaTaller, "chimu taller "+c) {
			t.Errorf("«chimu taller %s» is not in the lab's help", c)
		}
	}
}
