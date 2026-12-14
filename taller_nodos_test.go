package main

import (
	"strings"
	"testing"
)

// grafoGema: la gema que late con brillo en los bordes, armada con nodos (el ejemplo de la etapa 3).
func grafoGema() *Grafo {
	return &Grafo{Nombre: "GemaNodos",
		Nodos: []NodoGrafo{
			{ID: "n1", Tipo: "color", Perilla: "Tinte", Valores: map[string]string{"value": "#d850f0"}},
			{ID: "n2", Tipo: "pulse", Valores: map[string]string{"speed": "3.2"}},
			{ID: "n3", Tipo: "multiply"},
			{ID: "n4", Tipo: "fresnel"},
			{ID: "n5", Tipo: "add"},
			{ID: "n6", Tipo: "number", Perilla: "Brillo", Valores: map[string]string{"value": "1.5"}},
			{ID: "n7", Tipo: "multiply"},
			{ID: "n8", Tipo: "output"},
			{ID: "n9", Tipo: "noise"}, // suelto: no llega a la salida, no se genera
		},
		Cables: []Cable{
			{"n1.rgb", "n3.a"}, {"n2.result", "n3.b"},
			{"n3.result", "n5.a"}, {"n4.result", "n5.b"},
			{"n5.result", "n8.color"},
			{"n3.result", "n7.a"}, {"n6.result", "n7.b"}, {"n7.result", "n8.glow"},
		}}
}

func TestNodosDeFabrica(t *testing.T) {
	tipos, errs := tiposDeNodo("")
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if len(tipos) < 15 {
		t.Fatalf("only %d node types", len(tipos))
	}
	p := tipos["pulse"]
	if p.Nombre != "Pulse" || len(p.Entran) != 3 || p.Entran[0].Def != "TIME" || len(p.Salen) != 1 || !strings.Contains(p.Codigo, "sin(") {
		t.Fatalf("pulse: %+v", p)
	}
	if tipos["noise"].Global == "" {
		t.Fatal("noise has no global code")
	}
}

func TestGenerarGema(t *testing.T) {
	tipos, _ := tiposDeNodo("")
	gen, err := generar(grafoGema(), tipos)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"Color Tinte : 0.6867 0.0802 0.8714 1.0", "Float Brillo : 1.5", "Technique Glow", "Shaders/GemaNodosGlow.frag", "CameraPosition"} {
		if !strings.Contains(gen.J3md, s) {
			t.Errorf("j3md without «%s»:\n%s", s, gen.J3md)
		}
	}
	for _, s := range []string{"uniform vec4 m_Tinte;", "float speed = 3.2;", "vec3 b = vec3(n2_result);", "vec3 out_color = n5_result;", "gl_FragColor = vec4(out_color, out_alpha);"} {
		if !strings.Contains(gen.Frag, s) {
			t.Errorf("frag without «%s»:\n%s", s, gen.Frag)
		}
	}
	if strings.Contains(gen.Frag, "chimuNoise") {
		t.Error("the loose noise node was generated")
	}
	if !strings.Contains(gen.Glow, "gl_FragColor = vec4(out_glow, 1.0);") {
		t.Error("the glow pass does not write glow")
	}
	// el orden: el color y el latido antes de multiplicarlos
	if strings.Index(gen.Frag, "// n1 ·") > strings.Index(gen.Frag, "// n3 ·") || strings.Index(gen.Frag, "// n2 ·") > strings.Index(gen.Frag, "// n3 ·") {
		t.Error("nodes out of order")
	}
	// cada línea del cuerpo de n2 es de n2
	for i, l := range strings.Split(gen.Frag, "\n") {
		if strings.Contains(l, "sin(time * speed)") && gen.LineaNodo[i+1] != "n2" {
			t.Errorf("line %d is of %q, not n2", i+1, gen.LineaNodo[i+1])
		}
	}
}

func TestGenerarErrores(t *testing.T) {
	tipos, _ := tiposDeNodo("")
	g := grafoGema()
	g.Cables = append(g.Cables, Cable{"n5.result", "n3.a"}) // n3 → n5 → n3
	if _, err := generar(g, tipos); err == nil || !strings.Contains(err.Error(), "circle") {
		t.Errorf("a loop: %v", err)
	}
	g = grafoGema()
	g.Nodos[5].Perilla = "Tinte"
	if _, err := generar(g, tipos); err == nil || !strings.Contains(err.Error(), "Tinte") {
		t.Errorf("two knobs with one name: %v", err)
	}
	g = grafoGema() // un cable a un enchufe que ya no existe (el nodo cambió): no frena el grafo, se avisa
	g.Cables[0].De = g.Cables[0].De + "_nada"
	if gen, err := generar(g, tipos); err != nil || len(gen.Avisos) != 1 || !strings.Contains(gen.Avisos[0], "no longer exists") {
		t.Errorf("a wire from an output that does not exist: %v %v", err, gen)
	}
}

func TestConvertir(t *testing.T) {
	for _, c := range [][3]string{{"float", "vec3", "vec3(x)"}, {"vec4", "vec3", "x.rgb"}, {"vec3", "vec4", "vec4(x, 1.0)"}, {"vec2", "float", "x.x"}} {
		if got := convertir("x", c[0], c[1]); got != c[2] {
			t.Errorf("%s → %s: %s", c[0], c[1], got)
		}
	}
	if got := literal("1", "vec3"); got != "vec3(1.0)" {
		t.Error(got)
	}
	if got := literal("UV.y", "float"); got != "(UV.y)" {
		t.Error(got)
	}
}

func TestGenerarMini(t *testing.T) {
	tipos, _ := tiposDeNodo("")
	g := grafoGema()
	gen, err := generarMini(g, tipos)
	if err != nil {
		t.Fatal(err)
	}
	// todos los nodos menos la salida, en el orden del grafo, también el ruido suelto
	var ids []string
	for _, n := range g.Nodos {
		if !tipos[n.Tipo].esSalida {
			ids = append(ids, n.ID)
		}
	}
	if strings.Join(gen.Minis, ",") != strings.Join(ids, ",") {
		t.Errorf("minis %v, want %v", gen.Minis, ids)
	}
	for _, want := range []string{
		"uniform float m_Ver;",
		"MaterialDef GemaNodos_Mini {",
		"Float Ver : 0",
		"FragmentShader GLSL300 GLSL150 GLSL100 : Shaders/GemaNodos_Mini.frag",
		"VertexShader GLSL300 GLSL150 GLSL100 : Shaders/GemaNodos.vert",
		"gl_FragColor = vec4(chimuVer, 1.0);",
	} {
		if !strings.Contains(gen.Frag+gen.J3md, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(gen.J3md, "Glow") || gen.Glow != "" {
		t.Error("the small views have no Glow")
	}
	if !strings.Contains(gen.Frag, "chimuVer = vec3(n2_result);") { // un float se ve gris
		t.Error("a float should show as grey:\n" + gen.Frag)
	}
}

func TestSuperficieYDatosDeMalla(t *testing.T) {
	tipos, errs := tiposDeNodo("")
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	for _, id := range []string{"surface", "normalmap", "tangent", "vertexcolor", "uv2", "object", "camera", "world"} {
		if tipos[id] == nil {
			t.Fatalf("no node %s", id)
		}
	}
	g := &Grafo{Nombre: "Lit", Nodos: []NodoGrafo{
		{ID: "n1", Tipo: "surface"}, {ID: "n2", Tipo: "texture", Perilla: "Base"},
		{ID: "n3", Tipo: "normalmap", Perilla: "Normales", Nombre: "Relieve"}, {ID: "n4", Tipo: "vertexcolor"}},
		Cables: []Cable{{De: "n2.rgb", A: "n1.color"}, {De: "n3.normal", A: "n1.normal"}, {De: "n4.r", A: "n1.roughness"}}}
	gen, err := generar(g, tipos)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []string{"LightMode SinglePassAndImageBased", "Texture2D Normales -LINEAR", "GLSL300 GLSL150 GLSL100", "WorldNormalMatrix"} {
		if !strings.Contains(gen.J3md, x) {
			t.Errorf("j3md without %q:\n%s", x, gen.J3md)
		}
	}
	for _, x := range []string{"PBRLightingUtils.glsllib", "PBRLightingUtils_computeDirectLightContribution", "surface.normal = normalize(surface.tbnMat", "// n3 · Relieve · Normal map", "chimuColor"} {
		if !strings.Contains(gen.Frag, x) {
			t.Errorf("frag without %q", x)
		}
	}
	if !strings.Contains(gen.Glow, "#define CHIMU_GLOW 1") || strings.Contains(gen.Frag, "#define CHIMU_GLOW 1") {
		t.Error("only the Glow pass defines CHIMU_GLOW")
	}
	if !strings.Contains(gen.Vert, "wTangent = vec4(") || !strings.Contains(gen.Vert, "attribute vec4 inColor;") || strings.Contains(gen.Frag, "attribute ") {
		t.Error("the vertex shader passes tangent and vertex color; the fragment has no attributes")
	}
	mini, err := generarMini(g, tipos)
	if err != nil {
		t.Fatal(err)
	}
	// las primeras salidas tienen esfera; todas tienen su Ver para «view node»
	if mini.Salidas["n2.rgb"] != 0 || len(mini.Minis) != 3 {
		t.Errorf("minis %v salidas %v", mini.Minis, mini.Salidas)
	}
	for _, s := range []string{"n2.alpha", "n3.normal", "n4.g", "n4.alpha"} {
		if v, ok := mini.Salidas[s]; !ok || (s != "n3.normal" && v < len(mini.Minis)) {
			t.Errorf("salida %s: %v %v", s, v, ok)
		}
	}
	if _, ok := mini.Salidas["n2.map"]; ok {
		t.Error("a texture output has no view")
	}
	// un grafo con Surface sola compila
	g2 := &Grafo{Nombre: "X", Nodos: []NodoGrafo{{ID: "n1", Tipo: "surface"}}}
	if _, err := generar(g2, tipos); err != nil {
		t.Error("an empty Surface graph must compile:", err)
	}
}
