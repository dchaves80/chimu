package main

import (
	"os"
	"regexp"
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

// Un equipo solo con el orquestador (roles vacío): se lee y el Manager sabe que vale.
func TestEquipoSoloOrquestador(t *testing.T) {
	d := t.TempDir()
	os.MkdirAll(d+"/.claude", 0o755)
	os.WriteFile(d+"/.claude/chimu.json", []byte(`{"id":"solo","titulo":"Solo","roles":[]}`), 0o644)
	c, err := leerConfig(d)
	if err != nil || len(c.Roles) != 0 || c.Titulo != "Solo" {
		t.Fatalf("config %+v, err %v", c, err)
	}
	if s := sistemaOrqProyecto(d, c, "solo-orquestador"); !strings.Contains(s, "todavía ninguno") {
		t.Error("the orchestrator should be told there are no roles yet")
	}
	if !strings.Contains(sistemaCasa("/x"), "Cualquier carpeta es un proyecto, también una vacía") {
		t.Error("the Manager must know a team can be only the orchestrator")
	}
}

// Una carpeta vacía se abre como proyecto: el mínimo, sin roles; lo que ya tiene no se toca.
func TestCarpetaVaciaEsProyecto(t *testing.T) {
	d := t.TempDir() + "/Demo Shaders"
	os.MkdirAll(d, 0o755)
	if !carpetaVacia(d) {
		t.Fatal("an empty folder should count as empty")
	}
	c, err := asegurarEquipo(d)
	if err != nil || c.ID != "demoshaders" || c.Titulo != "Demo Shaders" || len(c.Roles) != 0 {
		t.Fatalf("config %+v, err %v", c, err)
	}
	if !carpetaVacia(d) { // .claude no cuenta
		t.Error(".claude should not make the folder count as not empty")
	}
	os.WriteFile(d+"/.claude/chimu.json", []byte(`{"id":"x","titulo":"Mío","roles":[{"id":"a"}]}`), 0o644)
	if c, _ := asegurarEquipo(d); c.Titulo != "Mío" || len(c.Roles) != 1 {
		t.Error("an existing team must not be overwritten")
	}
}

// Ningún comando de Chimu se puede quedar sin ayuda, y todos los agentes la tienen en su base.
func TestAyudaCompleta(t *testing.T) {
	for k := range ordenesCliente {
		if !regexp.MustCompile(`\b` + k + `\b`).MatchString(ayudaGeneral) {
			t.Errorf("«chimu %s» is not in chimu help (ayuda.go)", k)
		}
	}
	for _, tema := range []string{"team", "meet", "inbox", "lab", "elegir", "taller", "sumar", "decir"} {
		if s, ok := ayudaDe(tema); !ok || s == "" {
			t.Errorf("no help for «%s»", tema)
		}
	}
	c := &Config{ID: "p", Titulo: "P", Roles: []Rol{{ID: "a", Nombre: "A"}}}
	for nombre, s := range map[string]string{"Manager": sistemaCasa("/x"), "orchestrator": sistemaOrqProyecto("/x", c, "p-orq")} {
		if !strings.Contains(s, "chimu help") || !strings.Contains(s, "puede que Chimu no lo tenga") || !strings.Contains(s, "Tu proyecto es tu carpeta") || strings.Contains(s, "ni corras `--help`") || strings.Contains(s, "ni `--help`") {
			t.Errorf("%s: chimu help must be at hand, never forbidden", nombre)
		}
	}
}

func TestAyudaEnLosRoles(t *testing.T) {
	c := &Config{ID: "p", Titulo: "P", prefijo: "chimu", Roles: []Rol{{ID: "a", Nombre: "A"}}}
	a := comandoRol("/x", c, c.Roles[0], "p-orq", "", false)
	s := strings.Join(a, " ")
	if !strings.Contains(s, "chimu help") {
		t.Error("a role must have chimu help at hand:\n" + s)
	}
}
