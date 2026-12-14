package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Un material a mano chico, con lo difícil: un #import del proyecto que declara texCoord y g_Time, Defines,
// RenderState y una técnica Glow con otro .frag.
func TestMaterialAMano(t *testing.T) {
	d := t.TempDir()
	esc := func(ruta, txt string) {
		p := filepath.Join(d, ruta)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(txt), 0o644)
	}
	esc("MatDefs/Cristal.j3md", `MaterialDef Cristal {
    MaterialParameters {
        Texture2D ColorMap
        Color Color : 1.0 0.5 0.2 1.0
        // cuánto late
        Float Late : 0.3
    }
    Technique {
        VertexShader GLSL150 GLSL100 : Shaders/Cristal.vert
        FragmentShader GLSL150 GLSL100 : Shaders/Cristal.frag
        WorldParameters {
            WorldViewProjectionMatrix
            Time
        }
        Defines {
            COLORMAP : ColorMap
        }
        RenderState {
            Blend Additive
        }
    }
    Technique Glow {
        VertexShader GLSL150 GLSL100 : Shaders/Cristal.vert
        FragmentShader GLSL150 GLSL100 : Shaders/CristalGlow.frag
        WorldParameters {
            WorldViewProjectionMatrix
        }
    }
}
`)
	esc("Shaders/Cristal.vert", "uniform mat4 g_WorldViewProjectionMatrix;\nattribute vec3 inPosition;\nattribute vec2 inTexCoord;\nvarying vec2 texCoord;\nvoid main() {\n    texCoord = inTexCoord;\n    gl_Position = g_WorldViewProjectionMatrix * vec4(inPosition, 1.0);\n}\n")
	esc("Shaders/Cristal.glsllib", "varying vec2 texCoord;\nuniform float g_Time;\nuniform vec4 m_Color;\nuniform float m_Late;\n")
	esc("Shaders/Cristal.frag", "#import \"Shaders/Cristal.glsllib\"\nvoid main() {\n    gl_FragColor = m_Color * (1.0 - m_Late * sin(g_Time));\n}\n")
	esc("Shaders/CristalGlow.frag", "#import \"Shaders/Cristal.glsllib\"\nvoid main(void) {\n    gl_FragColor = vec4(m_Color.rgb, 1.0);\n}\n")

	tp, err := leerMano([]string{d}, "MatDefs/Cristal.j3md")
	if err != nil {
		t.Fatal(err)
	}
	if len(tp.Params) != 3 || tp.Params[1].Nombre != "Color" || tp.Params[1].J3md != "Color" || tp.Mano.Glow == nil {
		t.Fatalf("params %+v glow %v", tp.Params, tp.Mano.Glow)
	}
	tipos, _ := tiposDeNodo("")
	tipos[tp.ID] = tp
	g := &Grafo{Nombre: "CristalGrafo",
		Nodos:  []NodoGrafo{{ID: "n1", Tipo: "output"}, {ID: "n2", Tipo: tp.ID, Valores: map[string]string{"Late": "0.5"}}},
		Cables: []Cable{{De: "n2.rgb", A: "n1.color"}, {De: "n2.alpha", A: "n1.alpha"}, {De: "n2.glow", A: "n1.glow"}},
	}
	gen, err := generar(g, tipos)
	if err != nil {
		t.Fatal(err)
	}
	cuenta := func(s, sub string) int { return strings.Count(s, sub) }
	if cuenta(gen.Frag, "varying vec2 texCoord;") != 0 || cuenta(gen.Frag, "uniform float g_Time;") != 0 {
		t.Error("the #import already declares texCoord and g_Time: the graph must not declare them again\n" + gen.Frag)
	}
	if cuenta(gen.Frag, "uniform vec4 m_Color;") != 0 {
		t.Error("the hand-written knobs are declared by its own code")
	}
	for _, want := range []string{"void chimuMano()", "chimuManoColor = m_Color", "#define CHIMU_MANO_GLOW vec3(0.0)", "n2_glow = CHIMU_MANO_GLOW;", "gl_FragColor = vec4(out_color, out_alpha);"} {
		if !strings.Contains(gen.Frag, want) {
			t.Errorf("frag: missing %q", want)
		}
	}
	for _, want := range []string{"#define CHIMU_MANO_GLOW chimuManoColor.rgb", "vec4(m_Color.rgb, 1.0)"} {
		if !strings.Contains(gen.Glow, want) {
			t.Errorf("glow frag: missing %q", want)
		}
	}
	for _, want := range []string{"Float Late : 0.5", "Color Color : 1.0 0.5 0.2 1.0", "Texture2D ColorMap\n", "COLORMAP : ColorMap", "Blend Additive", "            Time\n"} {
		if !strings.Contains(gen.J3md, want) {
			t.Errorf("j3md: missing %q\n%s", want, gen.J3md)
		}
	}
	if !strings.Contains(gen.Vert, "void chimuManoVert()") || cuenta(gen.Vert, "varying vec2 texCoord;") != 1 || !strings.Contains(gen.Vert, "varying vec3 wNormal;") {
		t.Error("vert:\n" + gen.Vert)
	}
	if _, err := generarMini(g, tipos); err != nil {
		t.Error("mini:", err)
	}
}
