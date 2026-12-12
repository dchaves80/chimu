package main

import "testing"

func TestFiltroTitulos(t *testing.T) {
	var f filtroTitulos
	out, tit, hay := f.Filtrar([]byte("a\x1b]0;✳ veta\abc\x1b]8;;http://x\x1b\\d"))
	if string(out) != "abc\x1b]8;;http://x\x1b\\d" || tit != "✳ veta" || !hay {
		t.Fatalf("out=%q tit=%q hay=%v", out, tit, hay)
	}
	// partido en dos lecturas, con el ESC al final de la primera
	out1, _, hay1 := f.Filtrar([]byte("x\x1b"))
	out2, tit2, hay2 := f.Filtrar([]byte("]2;⠂ nombre"))
	out3, tit3, hay3 := f.Filtrar([]byte("\ay"))
	if string(out1)+string(out2)+string(out3) != "xy" || hay1 || hay2 || !hay3 || tit3 != "⠂ nombre" {
		t.Fatalf("%q %q %q %q %v", out1, out2, out3, tit2+tit3, hay3)
	}
}
