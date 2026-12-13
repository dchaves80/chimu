package main

// El sonido de la bandeja: un mezclador propio que corre en el hilo de audio.
//
// Antes se usaba MusicStream, que se rellena una vez por cuadro desde el ciclo
// de dibujo: si un cuadro se traba, el buffer se vacía y se oye un corte (bug
// 001). Ahora cada sonido se decodifica entero una vez y el hilo de audio lo
// va leyendo él solo: los bucles dan la vuelta adentro del mismo bloque, sin
// reposicionar nada, y nada depende de los cuadros.

import (
	"sync"

	rl "github.com/gen2brain/raylib-go/raylib"
)

const (
	tasaMezcla = 48000
	fundido    = 0.010 // s: al cortar un sonido baja en 10 ms, sin chasquido
	entrada    = 0.003 // s: al empezar sube en 3 ms (solo la primera vez, no en cada vuelta)
)

// voz: un sonido decodificado entero, en float32 intercalado.
type voz struct {
	m         []float32
	canales   int // 1 o 2
	pos       int // en cuadros
	bucle     bool
	vol       float32
	gan       float32 // ganancia actual (rampa)
	meta      float32 // 0 cuando se está apagando
	terminada bool    // llegó al final (sin bucle) o terminó de apagarse
}

type mezclador struct {
	mu    sync.Mutex
	st    rl.AudioStream
	voces []*voz
	listo bool
}

var mezcla mezclador

// iniciar: el dispositivo y el stream del mezclador, una sola vez.
// raylib-go guarda un único callback global: este es el único stream con callback.
func (z *mezclador) iniciar() bool {
	if z.listo {
		return true
	}
	if !rl.IsAudioDeviceReady() {
		rl.InitAudioDevice()
	}
	if !rl.IsAudioDeviceReady() {
		return false
	}
	z.st = rl.LoadAudioStream(tasaMezcla, 32, 2)
	if !rl.IsAudioStreamValid(z.st) {
		return false
	}
	rl.SetAudioStreamCallback(z.st, z.llenar)
	rl.PlayAudioStream(z.st)
	z.listo = true
	return true
}

// llenar corre en el hilo de audio: no reserva memoria ni espera nada largo.
func (z *mezclador) llenar(data []float32, cuadros int) {
	for i := range data {
		data[i] = 0
	}
	z.mu.Lock()
	defer z.mu.Unlock()
	pasoIn := float32(1.0 / (entrada * tasaMezcla))
	pasoOut := float32(1.0 / (fundido * tasaMezcla))
	vivas := z.voces[:0]
	for _, v := range z.voces {
		n := len(v.m) / v.canales
		for f := 0; f < cuadros && !v.terminada; f++ {
			if v.pos >= n {
				if !v.bucle || n == 0 {
					v.terminada = true
					break
				}
				v.pos = 0
			}
			switch {
			case v.gan < v.meta:
				v.gan = min(v.meta, v.gan+pasoIn)
			case v.gan > v.meta:
				v.gan = max(v.meta, v.gan-pasoOut)
			}
			if v.gan == 0 && v.meta == 0 {
				v.terminada = true
				break
			}
			g := v.gan * v.vol
			if v.canales == 1 {
				s := v.m[v.pos] * g // mono a los dos lados, como el navegador
				data[2*f] += s
				data[2*f+1] += s
			} else {
				data[2*f] += v.m[2*v.pos] * g
				data[2*f+1] += v.m[2*v.pos+1] * g
			}
			v.pos++
		}
		if !v.terminada {
			vivas = append(vivas, v)
		}
	}
	for i := len(vivas); i < len(z.voces); i++ {
		z.voces[i] = nil
	}
	z.voces = vivas
}

// cargarVoz decodifica el archivo entero a 48 kHz, mono o estéreo.
func cargarVoz(p string) *voz {
	w := rl.LoadWave(p)
	if !rl.IsWaveValid(w) {
		return nil
	}
	// WaveFormat cambia w.Data: se libera la onda que quede al final, no la de ahora
	defer func() { rl.UnloadWave(w) }()
	ch := int(w.Channels)
	if ch > 2 {
		ch = 2
	}
	if int(w.SampleRate) != tasaMezcla || int(w.Channels) != ch {
		rl.WaveFormat(&w, tasaMezcla, int32(w.SampleSize), int32(ch))
	}
	if w.FrameCount == 0 {
		return nil
	}
	c := rl.LoadWaveSamples(w)
	m := make([]float32, len(c))
	copy(m, c)
	rl.UnloadWaveSamples(c)
	return &voz{m: m, canales: ch}
}

// sonar agrega una voz al mezclador.
func (z *mezclador) sonar(v *voz) {
	z.mu.Lock()
	v.meta = 1
	z.voces = append(z.voces, v)
	z.mu.Unlock()
}

// apagar: la voz baja en fundido y el mezclador la suelta sola.
func (z *mezclador) apagar(v *voz) {
	z.mu.Lock()
	v.meta = 0
	z.mu.Unlock()
}

func (z *mezclador) sigue(v *voz) bool {
	z.mu.Lock()
	defer z.mu.Unlock()
	return !v.terminada
}
