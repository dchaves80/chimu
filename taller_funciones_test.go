package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const aguaDePrueba = `// Nodos del agua.

// nodo: Mojar
// grupo: Agua
// Moja una superficie porosa.
void mojar(
    in  vec3  color,            // el color en seco = (0.6, 0.35, 0.25)
    in  float altura,           // 0 = lo más hundido [0..1] = 1
    in  float mojado,           // cuánto está mojada [0..1] = 0.8 · perilla
    out vec3  colorMojado,
    out float pelicula          // dónde quedó agua
) {
    pelicula = mojado * (1.0 - altura);
    colorMojado = color * (1.0 - 0.5 * mojado);
}

// node: Height
// Reads the height.
float alturaDe(in sampler2D mapa /* the height · linear */, in vec2 donde /* = UV */) {
    return texture2D(mapa, donde).r;
}
`

func TestLeerFunciones(t *testing.T) {
	ns, errs := leerFunciones("Nodos/Agua.glsllib", "res/Nodos/Agua.glsllib", aguaDePrueba)
	if len(errs) > 0 || len(ns) != 2 {
		t.Fatalf("%d nodes, errors %v", len(ns), errs)
	}
	m := ns[0]
	if m.ID != "mojar" || m.Nombre != "Mojar" || m.Grupo != "Agua" || m.Acerca != "Moja una superficie porosa." || m.Linea != 3 || m.LineaFin != 15 {
		t.Errorf("header: %+v", m)
	}
	if strings.Join(m.Firma, ",") != "color,altura,mojado,colorMojado,pelicula" || len(m.Entran) != 3 || len(m.Salen) != 2 {
		t.Errorf("sockets: %v in %v out %v", m.Firma, m.Entran, m.Salen)
	}
	if p := m.Entran[1]; p.Def != "1" || p.Nota != "0 = lo más hundido [0..1]" || p.Perilla {
		t.Errorf("altura: %+v", p)
	}
	if p := m.Entran[2]; p.Def != "0.8" || !p.Perilla || p.Nota != "cuánto está mojada [0..1]" {
		t.Errorf("mojado: %+v", p)
	}
	if p := m.Entran[0]; p.Def != "0.6, 0.35, 0.25" {
		t.Errorf("color: %+v", p)
	}
	h := ns[1]
	if h.Grupo != "Mine" || h.Retorno != "float" || len(h.Salen) != 1 || h.Salen[0].Nombre != "result" {
		t.Errorf("height: %+v", h)
	}
	if p := h.Entran[0]; p.Tipo != "sampler2D" || p.Marcas != "-LINEAR" || p.Nota != "the height" {
		t.Errorf("mapa: %+v", p)
	}
	if p := h.Entran[1]; p.Def != "UV" {
		t.Errorf("donde: %+v", p)
	}
	// lo que no es un nodo se dice, con su archivo y su línea
	_, errs = leerFunciones("Nodos/X.glsllib", "X.glsllib", "// node: Bad\nvoid bad(inout vec3 c) { }\n// node: NoOut\nvoid noOut(in float a) { }\n")
	if len(errs) != 2 || !strings.Contains(errs[0].Error(), "X.glsllib:2") || !strings.Contains(errs[1].Error(), "no output") {
		t.Errorf("errors: %v", errs)
	}
}

func TestGrafoConFunciones(t *testing.T) {
	d := t.TempDir()
	os.MkdirAll(filepath.Join(d, "Nodos"), 0o755)
	os.WriteFile(filepath.Join(d, "Nodos", "Agua.glsllib"), []byte(aguaDePrueba), 0o644)
	tipos, errs := tiposDeNodo("", d)
	if len(errs) > 0 || tipos["mojar"] == nil || tipos["alturaDe"] == nil {
		t.Fatalf("errors %v", errs)
	}
	g := &Grafo{Nombre: "Muro", Nodos: []NodoGrafo{
		{ID: "n1", Tipo: "output"}, {ID: "n2", Tipo: "mojar"}, {ID: "n3", Tipo: "alturaDe"}, {ID: "n4", Tipo: "texture", Perilla: "Alto"}},
		Cables: []Cable{{"n2.colorMojado", "n1.color"}, {"n3.result", "n2.altura"}, {"n4.map", "n3.mapa"}}}
	gen, err := generar(g, tipos)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`#import "Nodos/Agua.glsllib"`, "#define n4_map m_Alto", "n3_result = alturaDe(n4_map, (UV));",
		"mojar(vec3(0.6, 0.35, 0.25), n3_result, m_Mojado, n2_colorMojado, n2_pelicula);"} {
		if !strings.Contains(gen.Frag, want) {
			t.Errorf("frag: missing %q\n%s", want, gen.Frag)
		}
	}
	if strings.Count(gen.Frag, `#import "Nodos/Agua.glsllib"`) != 1 {
		t.Error("the node file is imported once")
	}
	for _, want := range []string{"// cuánto está mojada [0..1]\n        Float Mojado : 0.8", "Texture2D Alto -LINEAR"} {
		if !strings.Contains(gen.J3md, want) {
			t.Errorf("j3md: missing %q\n%s", want, gen.J3md)
		}
	}
	// una textura no entra en un número
	g.Cables = append(g.Cables, Cable{"n4.map", "n2.mojado"})
	if _, err := generar(g, tipos); err == nil || !strings.Contains(err.Error(), "texture") {
		t.Errorf("a texture into a number: %v", err)
	}
}
