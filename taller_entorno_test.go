package main

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOrdenEntorno(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "cielos"), 0o755)
	os.WriteFile(filepath.Join(dir, "cielos", "patio.hdr"), []byte("#?RADIANCE\n"), 0o644)
	tl := &Taller{raiz: dir}
	o, err := tl.ordenEntorno(strings.Fields("overcast --yaw 90 --intensity 0.5 --show off"))
	if err != nil {
		t.Fatal(err)
	}
	if o["nombre"] != "nublado" || o["giro"] != 90.0 || o["fuerza"] != 0.5 || o["fondo"] != false {
		t.Error(o)
	}
	for txt, n := range map[string]string{"off": "off", "auto": "auto", "on": "auto", "noche": "noche", "cielos/patio.hdr": "cielos/patio.hdr"} {
		o, err := tl.ordenEntorno([]string{txt})
		if err != nil || o["nombre"] != n {
			t.Error(txt, o, err)
		}
	}
	if o, _ := tl.ordenEntorno(nil); o != nil {
		t.Error("nothing: the list, not an order", o)
	}
	if o, _ := tl.ordenEntorno([]string{"--reset"}); o["reset"] != true {
		t.Error(o)
	}
	for _, mal := range []string{"marte", "cielos/no.hdr", "x.exr", "x.tga", "--intensity 9", "--yaw", "--show maybe", "studio night", "--nada"} {
		if _, err := tl.ordenEntorno(strings.Fields(mal)); err == nil {
			t.Error("must refuse:", mal)
		}
	}
	if !strings.Contains(tl.listaEntornos(), "cielos/patio.hdr") {
		t.Error("the project's .hdr must be listed")
	}
}

func TestEntornoEnSesion(t *testing.T) {
	tl := &Taller{}
	tl.entornoDesde(map[string]any{"si": true, "nombre": "atardecer", "auto": false, "fuerza": 0.7, "giro": 90.0, "fondo": false, "listo": true, "llega": "si"})
	s := tl.sesionEntorno()
	if s == nil || s.Nombre != "atardecer" || s.Auto || s.Giro != 90 || s.Fondo {
		t.Fatal(s)
	}
	if o := s.orden(); o["nombre"] != "atardecer" || o["giro"] != 90.0 {
		t.Error(o)
	}
	tl.entornoDesde(map[string]any{"si": false, "nombre": "atardecer"})
	if s := tl.sesionEntorno(); s.Nombre != "off" || s.orden()["nombre"] != "off" {
		t.Error(s)
	}
	if !strings.Contains(tl.textoEntorno(), "environment: off") {
		t.Error(tl.textoEntorno())
	}
}

func TestNotaEnPNG(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 3))
	b, err := pngConNota(img, "material=PARED; env=NIGHT · × 1 · yaw 0° · shown")
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "f.png")
	os.WriteFile(p, b, 0o644)
	if _, err := leerImagen(p); err != nil {
		t.Fatal("the PNG must still be readable:", err)
	}
	n := notaDePNG(p)
	if campoNota(n, "env") != "NIGHT · × 1 · yaw 0° · shown" || campoNota(n, "material") != "PARED" {
		t.Error(n)
	}
}
