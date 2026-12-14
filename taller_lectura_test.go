package main

import (
	"strings"
	"testing"
)

func TestLectura(t *testing.T) {
	l := leerLectura("WrapRepeat MinTrilinear Aniso8 texturas/ladrillo color.png")
	if l.WrapU != "Repeat" || l.WrapV != "Repeat" || l.Aniso != 8 || l.Ruta != "texturas/ladrillo color.png" {
		t.Fatalf("%+v", l)
	}
	if got := l.Valor(); got != "WrapRepeat Aniso8 texturas/ladrillo color.png" { // Trilinear es lo de jME: no se escribe
		t.Error(got)
	}
	if l := leerLectura("Textures/Minimal.png"); l.Ruta != "Textures/Minimal.png" || l.Valor() != "Textures/Minimal.png" {
		t.Errorf("a plain path must stay a path: %+v", l)
	}
	n := leerLectura("tex/id.png")
	if err := n.conOpciones("repeat/clamp", "nearest", "", ""); err != nil {
		t.Fatal(err)
	}
	if got := n.Valor(); got != "WrapRepeat_S MinNearestNoMipMaps MagNearest tex/id.png" {
		t.Error(got)
	}
	if got := leerLectura(n.Valor()).Humano(); got != "U repeat / V clamp · nearest · flipped (Flip)" {
		t.Error(got)
	}
	if err := n.conOpciones("sideways", "", "", ""); err == nil {
		t.Error("a wrong --wrap must fail")
	}
}

func TestLecturaFlip(t *testing.T) {
	l := leerLectura("NoFlip WrapRepeat texturas/x.png")
	if !l.NoFlip || l.WrapU != "Repeat" || l.Ruta != "texturas/x.png" {
		t.Fatal(l)
	}
	if l.Valor() != "NoFlip WrapRepeat texturas/x.png" || !strings.Contains(l.Humano(), "not flipped") {
		t.Error(l.Valor(), l.Humano())
	}
	if err := l.conOpciones("", "", "", "on"); err != nil || l.NoFlip || l.Valor() != "WrapRepeat texturas/x.png" || !strings.Contains(l.Humano(), "flipped (Flip)") {
		t.Error(l, err)
	}
	if err := l.conOpciones("", "", "", "maybe"); err == nil {
		t.Error("--flip maybe must fail")
	}
}
