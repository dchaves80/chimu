package main

import (
	"encoding/json"
	"testing"
)

// El bucle da la vuelta adentro del bloque, sin huecos, con bloques de cualquier tamaño.
func TestMezclaBucleSinHueco(t *testing.T) {
	ref := make([]float32, 1000)
	for i := range ref {
		ref[i] = float32(i%97)/97 - 0.5
	}
	z := &mezclador{}
	v := &voz{m: ref, canales: 1, bucle: true, vol: 1}
	z.sonar(v)
	var out []float32
	for _, n := range []int{333, 1, 4800, 777, 2048, 3600} {
		data := make([]float32, n*2)
		z.llenar(data, n)
		out = append(out, data...)
	}
	ini := int(entrada*tasaMezcla) + 1 // después de la subida inicial
	for f := ini; f < len(out)/2; f++ {
		w := ref[f%len(ref)]
		if out[2*f] != w || out[2*f+1] != w {
			t.Fatalf("cuadro %d: %v/%v, se esperaba %v", f, out[2*f], out[2*f+1], w)
		}
	}
}

// Sin bucle suena una vez y termina; apagado baja en fundido y termina.
func TestMezclaFinYFundido(t *testing.T) {
	z := &mezclador{}
	uno := &voz{m: make([]float32, 500), canales: 1, vol: 1}
	z.sonar(uno)
	z.llenar(make([]float32, 2*600), 600)
	if z.sigue(uno) {
		t.Fatal("un sonido sin bucle tendría que terminar")
	}
	m := make([]float32, 2*48000)
	for i := range m {
		m[i] = 1
	}
	b := &voz{m: m, canales: 2, bucle: true, vol: 1}
	z.sonar(b)
	z.llenar(make([]float32, 2*1000), 1000)
	z.apagar(b)
	data := make([]float32, 2*1000)
	z.llenar(data, 1000)
	if z.sigue(b) || len(z.voces) != 0 {
		t.Fatal("apagado tendría que terminar después del fundido")
	}
	if data[0] < 0.9 || data[2*500] != 0 {
		t.Fatalf("el fundido tendría que bajar en ~10 ms: %v … %v", data[0], data[2*500])
	}
	for f := 1; f < 500; f++ {
		if data[2*f] > data[2*f-2] {
			t.Fatalf("el fundido sube en %d", f)
		}
	}
}

// Los adjuntos aceptan texto o {"archivo", "bucle"}, y sin bucle se guardan como texto.
func TestAdjuntoJSON(t *testing.T) {
	var g Grupo
	if err := json.Unmarshal([]byte(`{"clave":"x","adjuntos":["a.png",{"archivo":"b.ogg","bucle":true},{"archivo":"c.ogg"}]}`), &g); err != nil {
		t.Fatal(err)
	}
	want := []Adjunto{{"a.png", false}, {"b.ogg", true}, {"c.ogg", false}}
	for i, w := range want {
		if g.Adjuntos[i] != w {
			t.Fatalf("adjunto %d: %+v", i, g.Adjuntos[i])
		}
	}
	b, _ := json.Marshal(g.Adjuntos)
	if string(b) != `["a.png",{"archivo":"b.ogg","bucle":true},"c.ogg"]` {
		t.Fatalf("se guardó %s", b)
	}
}
