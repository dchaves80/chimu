package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func escribir(t *testing.T, p, s string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestModulosJME(t *testing.T) {
	d := t.TempDir()
	// Maven con la versión en una propiedad del pom de arriba
	escribir(t, filepath.Join(d, "pom.xml"), `<project><properties><jme.ver>3.8.1-stable</jme.ver></properties></project>`)
	escribir(t, filepath.Join(d, "juego/pom.xml"), `<project><dependencies><dependency><groupId>org.jmonkeyengine</groupId>
	  <artifactId>jme3-core</artifactId>
	  <version>${jme.ver}</version></dependency></dependencies></project>`)
	escribir(t, filepath.Join(d, "juego/src/main/resources/MatDefs/A.j3md"), "MaterialDef A {}")
	// Gradle con variable en gradle.properties y assets/
	escribir(t, filepath.Join(d, "otro/build.gradle"), `dependencies { implementation "org.jmonkeyengine:jme3-core:$jmeVersion" }`)
	escribir(t, filepath.Join(d, "otro/gradle.properties"), "jmeVersion=3.6.1-stable\n")
	escribir(t, filepath.Join(d, "otro/assets/Materials/B.j3md"), "MaterialDef B {}")
	// sin jME: no cuenta; target/: se saltea
	escribir(t, filepath.Join(d, "web/pom.xml"), `<project></project>`)
	escribir(t, filepath.Join(d, "juego/target/pom.xml"), `<project>jme3-core</project>`)

	ms := modulosJME(d)
	if len(ms) != 2 {
		t.Fatalf("módulos: %+v", ms)
	}
	por := map[string]ModuloJME{}
	for _, m := range ms {
		por[m.Nombre] = m
	}
	if m := por["juego"]; m.Build != "Maven" || m.Version != "3.8.1-stable" || len(m.Mats) != 1 || m.Mats[0] != "MatDefs/A.j3md" {
		t.Errorf("juego: %+v", m)
	}
	if m := por["otro"]; m.Build != "Gradle" || m.Version != "3.6.1-stable" || len(m.Mats) != 1 || m.Mats[0] != "Materials/B.j3md" {
		t.Errorf("otro: %+v", m)
	}
}

func TestVersionGradleCatalogo(t *testing.T) {
	d := t.TempDir()
	escribir(t, filepath.Join(d, "gradle/libs.versions.toml"), "[versions]\njme3 = \"3.7.0-stable\"\n")
	if v := versionGradle(d, d, `implementation libs.jme3.core // jme3`); v != "3.7.0-stable" {
		t.Errorf("versión: %q", v)
	}
}

func TestImagenesDe(t *testing.T) {
	d := t.TempDir()
	escribir(t, filepath.Join(d, "juego/src/main/resources/Textures/a.png"), "x")
	escribir(t, filepath.Join(d, "arte/b.png"), "x")
	escribir(t, filepath.Join(d, "arte/notas.txt"), "x")
	m := ModuloJME{Dir: filepath.Join(d, "juego"), Build: "Maven", Recursos: []string{filepath.Join(d, "juego/src/main/resources")}}
	got := imagenesDe(m, d)
	if len(got) != 2 || got[0] != "Textures/a.png" || got[1] != "arte/b.png" {
		t.Errorf("imágenes: %v", got)
	}
}

func TestBloomDe(t *testing.T) {
	d := t.TempDir()
	escribir(t, filepath.Join(d, "pom.xml"), "jme3-core")
	escribir(t, filepath.Join(d, "src/main/java/a/Juego.java"), `class Juego {
    static final float BLOOM = 2.2f;
    void f() {
        BloomFilter bloom = new BloomFilter(BloomFilter.GlowMode.Objects);
        bloom.setBloomIntensity(BLOOM);
    }
}`)
	b := bloomDe(ModuloJME{Dir: d, Build: "Maven"})
	if !b.Usa || b.Fuerza != "2.2" || b.Modo != "Objects" || b.Donde != "Juego.java:4" {
		t.Errorf("bloom: %+v", b)
	}
	escribir(t, filepath.Join(d, "src/main/java/a/Juego.java"), `class Juego { void f() { var b = new BloomFilter(GlowMode.Scene); b.setBloomIntensity(1.5f); } }`)
	if b := bloomDe(ModuloJME{Dir: d, Build: "Maven"}); b.Fuerza != "1.5" || b.Modo != "Scene" {
		t.Errorf("bloom literal: %+v", b)
	}
	escribir(t, filepath.Join(d, "src/main/java/a/Juego.java"), `class Juego {}`)
	if b := bloomDe(ModuloJME{Dir: d, Build: "Maven"}); b.Usa {
		t.Errorf("sin bloom: %+v", b)
	}
}

// El pom mínimo de la ayuda (chimu help lab) alcanza para que el taller vea un módulo.
func TestPomMinimoDeLaAyuda(t *testing.T) {
	d := t.TempDir()
	i := strings.Index(ayudaTaller, "<project")
	j := strings.Index(ayudaTaller, "</project>") + len("</project>")
	os.MkdirAll(filepath.Join(d, "shaders/src/main/resources/MatDefs"), 0o755)
	os.WriteFile(filepath.Join(d, "shaders/pom.xml"), []byte(ayudaTaller[i:j]), 0o644)
	ms := modulosJME(d)
	if len(ms) != 1 || ms[0].Version != "3.10.0-stable" {
		t.Fatalf("modules: %+v", ms)
	}
}
