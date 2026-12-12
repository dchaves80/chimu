package main

import (
	"strings"
	"testing"
)

func TestPersonalizar(t *testing.T) {
	viejo := perfil
	defer func() { perfil = viejo }()
	perfil = Perfil{Nombre: "Ana", Idioma: "portugués"}
	s := personalizar(sistemaCasa("/x"))
	if strings.Contains(s, "{persona}") || strings.Contains(s, "{idioma}") || !strings.Contains(s, "Ana") || !strings.Contains(s, "portugués") {
		t.Fatal("quedaron huecos sin completar o faltan los datos del perfil")
	}
	for _, a := range comandoCasa("/x", "sid", false) {
		if strings.Contains(a, "{persona}") || strings.Contains(a, "David") {
			t.Fatalf("argumento sin personalizar: %q", a)
		}
	}
	if idiomaDeLang("es_AR.UTF-8") != "castellano" || idiomaDeLang("en_US.UTF-8") != "inglés" {
		t.Fatal("idioma de LANG")
	}
}
