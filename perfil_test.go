package main

import (
	"os"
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

func TestProyectosDeOtroLado(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp+"/config")
	t.Setenv("CHIMU_BASE", tmp+"/base")
	afuera := tmp + "/otro/lado/propinas"
	if err := os.MkdirAll(afuera+"/.claude", 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(afuera+"/.claude/chimu.json", []byte(`{"id":"propinas","titulo":"Propinas","roles":[{"id":"programador"}]}`), 0o644)
	if len(listarProyectos(dirBase())) != 0 {
		t.Fatal("la base nueva tendría que estar vacía")
	}
	recordarProyecto(afuera)
	recordarProyecto(afuera) // no se duplica
	ps := listarProyectos(dirBase())
	if len(ps) != 1 || ps[0].Ruta != afuera || !ps[0].Equipo || ps[0].Roles != 1 || ps[0].Titulo != "Propinas" {
		t.Fatalf("listado: %+v", ps)
	}
}
