package main

// Reacciones de las entidades según lo que hace el agente, y el brillo (bloom)
// que derrama la energía sobre la escena.

import (
	"math"
	"math/rand"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type tipoEfecto int

const (
	efEscaneo  tipoEfecto = iota // leer, buscar
	efChispas                    // editar, escribir
	efDescarga                   // correr un comando
	efSatelite                   // lanzar un subagente
	efRecibe                     // le llega un mensaje
	efOnda                       // cualquier otra herramienta
)

type chispa struct{ p, v rl.Vector3 }

type efecto struct {
	tipo   tipoEfecto
	edad   float32
	dur    float32
	chis   []chispa
	puntas []rl.Vector3 // descarga: adonde pega cada rayo
	color  rl.Color
	fase   float32
}

func efectoDeHerramienta(h string) tipoEfecto {
	switch h {
	case "Read", "Grep", "Glob", "WebFetch", "WebSearch", "ToolSearch", "ReadMcpResourceTool", "LSP":
		return efEscaneo
	case "Edit", "Write", "NotebookEdit":
		return efChispas
	case "Bash", "Monitor":
		return efDescarga
	case "Agent", "Workflow":
		return efSatelite
	}
	return efOnda
}

func nuevoEfecto(t tipoEfecto, en *Entidad, c rl.Vector3, esc float32) *efecto {
	ef := &efecto{tipo: t, color: colorDe(en.M.Color, 255), fase: rand.Float32() * 6.28}
	switch t {
	case efEscaneo:
		ef.dur = 1.3
	case efChispas:
		ef.dur = 1.6
		for i := 0; i < 34; i++ {
			d := rl.Vector3Normalize(rl.Vector3{X: rand.Float32()*2 - 1, Y: rand.Float32()*1.4 - 0.2, Z: rand.Float32()*2 - 1})
			ef.chis = append(ef.chis, chispa{p: rl.Vector3Add(c, rl.Vector3Scale(d, esc)), v: rl.Vector3Scale(d, 2.2+rand.Float32()*2.8)})
		}
	case efDescarga:
		ef.dur = 0.8
		for i := 0; i < 4; i++ {
			a := rand.Float64() * 2 * math.Pi
			ef.puntas = append(ef.puntas, rl.Vector3{X: en.Pos.X + float32(math.Cos(a))*1.2, Y: 0, Z: en.Pos.Z + float32(math.Sin(a))*1.2})
		}
	case efSatelite:
		ef.dur = 5
	case efRecibe:
		ef.dur = 1.1
		ef.color = rl.Color{255, 255, 255, 255}
	default:
		ef.dur = 1.4
	}
	return ef
}

func (ef *efecto) avanzar(dt float32) bool {
	ef.edad += dt
	if ef.tipo == efChispas {
		for i := range ef.chis {
			ch := &ef.chis[i]
			ch.v.Y -= 4.5 * dt
			ch.v = rl.Vector3Scale(ch.v, float32(math.Exp(float64(-dt*1.2))))
			ch.p = rl.Vector3Add(ch.p, rl.Vector3Scale(ch.v, dt))
			if ch.p.Y < 0.02 { // rebotan en la grilla
				ch.p.Y = 0.02
				ch.v.Y = -ch.v.Y * 0.35
			}
		}
	}
	return ef.edad < ef.dur
}

// líneas del efecto (dentro de BeginMode3D)
func (ef *efecto) lineas(c rl.Vector3, esc float32, t float32) {
	k := ef.edad / ef.dur
	a := uint8(clamp01(1-k) * 255)
	col := ef.color
	col.A = a
	switch ef.tipo {
	case efEscaneo:
		// dos planos de luz que recorren la entidad de abajo arriba
		for j := 0; j < 2; j++ {
			f := clamp01(k*1.25 - float32(j)*0.25)
			y := c.Y - esc*1.7 + f*esc*3.4
			r := esc * 1.9 * float32(math.Sqrt(math.Max(0.05, 1-math.Pow(float64((y-c.Y)/(esc*1.8)), 2))))
			cc := rl.Color{170, 255, 255, uint8(float32(a) * (1 - float32(j)*0.4))}
			anillo(rl.Vector3{X: c.X, Y: y, Z: c.Z}, r, rl.MatrixIdentity(), 48, cc, 0, 0)
			anillo(rl.Vector3{X: c.X, Y: y, Z: c.Z}, r*1.04, rl.MatrixIdentity(), 48, col, 12, 0.5)
		}
	case efDescarga:
		// rayos quebrados del núcleo al piso; la forma cambia cada 50 ms
		semilla := int64(t*20) + int64(ef.fase*1000)
		rr := rand.New(rand.NewSource(semilla))
		for _, p := range ef.puntas {
			prev := c
			n := 7
			for i := 1; i <= n; i++ {
				f := float32(i) / float32(n)
				q := rl.Vector3Lerp(c, p, f)
				if i < n {
					q.X += (rr.Float32() - 0.5) * 0.5
					q.Y += (rr.Float32() - 0.5) * 0.4
					q.Z += (rr.Float32() - 0.5) * 0.5
				}
				rl.DrawLine3D(prev, q, rl.Color{255, 255, 255, a})
				rl.DrawLine3D(rl.Vector3Add(prev, rl.Vector3{X: 0.015}), rl.Vector3Add(q, rl.Vector3{X: 0.015}), col)
				prev = q
			}
			anillo(p, 0.15+k*0.6, rl.MatrixIdentity(), 16, col, 0, 0)
		}
	case efRecibe:
		for j := 0; j < 3; j++ {
			m := rl.MatrixMultiply(rl.MatrixRotateX(float32(j)*1.05), rl.MatrixRotateZ(float32(j)*0.7))
			anillo(c, esc*(1.1+k*2.4), m, 48, rl.Color{255, 255, 255, a}, 0, 0)
		}
	case efOnda:
		anillo(c, esc+ef.edad*2.2, rl.MatrixRotateX(0.2), 48, col, 0, 0)
	case efSatelite:
		p := ef.posSatelite(c, esc, t)
		rl.DrawLine3D(c, p, rl.Color{col.R, col.G, col.B, a / 3})
		anillo(p, 0.16, rl.MatrixRotateX(t*3), 16, col, 0, 0)
	}
}

func (ef *efecto) posSatelite(c rl.Vector3, esc float32, t float32) rl.Vector3 {
	ang := float64(ef.fase + ef.edad*2.4)
	r := esc * (2.6 + 0.4*float32(math.Sin(float64(ef.edad*1.3))))
	return rl.Vector3{X: c.X + float32(math.Cos(ang))*r, Y: c.Y + 0.5*float32(math.Sin(ang*1.7)), Z: c.Z + float32(math.Sin(ang))*r}
}

// brillos del efecto (dentro de BeginMode3D, con mezcla aditiva)
func (ef *efecto) brillos(cam rl.Camera3D, tex rl.Texture2D, c rl.Vector3, esc float32, t float32) {
	k := ef.edad / ef.dur
	a := uint8(clamp01(1-k) * 255)
	col := ef.color
	col.A = a
	switch ef.tipo {
	case efChispas:
		for _, ch := range ef.chis {
			rl.DrawBillboard(cam, tex, ch.p, 0.16, col)
			rl.DrawBillboard(cam, tex, ch.p, 0.06, rl.Color{255, 255, 255, a})
		}
	case efSatelite:
		p := ef.posSatelite(c, esc, t)
		al := a
		if k < 0.1 {
			al = uint8(k * 10 * 255)
		}
		rl.DrawBillboard(cam, tex, p, 0.9, rl.Color{col.R, col.G, col.B, al})
		rl.DrawBillboard(cam, tex, p, 0.3, rl.Color{255, 255, 255, al})
	case efDescarga:
		for _, p := range ef.puntas {
			rl.DrawBillboard(cam, tex, rl.Vector3Add(p, rl.Vector3{Y: 0.1}), 0.9*(1-k), col)
		}
	case efRecibe:
		rl.DrawBillboard(cam, tex, c, esc*6*(1-k), rl.Color{255, 255, 255, a / 2})
	}
}

// ---------- bloom ----------

const fsBrillo = `#version 330
in vec2 fragTexCoord;
in vec4 fragColor;
uniform sampler2D texture0;
uniform float umbral;
out vec4 finalColor;
void main(){
  vec3 c = texture(texture0, fragTexCoord).rgb;
  float l = max(c.r, max(c.g, c.b));
  float k = smoothstep(umbral, umbral + 0.35, l);
  finalColor = vec4(c * k, 1.0);
}`

const fsDesenfoque = `#version 330
in vec2 fragTexCoord;
in vec4 fragColor;
uniform sampler2D texture0;
uniform vec2 paso;
out vec4 finalColor;
void main(){
  float w[5] = float[](0.227027, 0.1945946, 0.1216216, 0.054054, 0.016216);
  vec3 c = texture(texture0, fragTexCoord).rgb * w[0];
  for (int i = 1; i < 5; i++) {
    c += texture(texture0, fragTexCoord + paso * float(i) * 1.6).rgb * w[i];
    c += texture(texture0, fragTexCoord - paso * float(i) * 1.6).rgb * w[i];
  }
  finalColor = vec4(c, 1.0);
}`

type Bloom struct {
	brillo, desenf     rl.Shader
	locUmbral, locPaso int32
	a, b               rl.RenderTexture2D
	final              rl.RenderTexture2D
	w, h               int32
	Intensidad         float32
}

func NuevoBloom() *Bloom {
	b := &Bloom{Intensidad: 1.35}
	b.brillo = rl.LoadShaderFromMemory("", fsBrillo)
	b.desenf = rl.LoadShaderFromMemory("", fsDesenfoque)
	b.locUmbral = rl.GetShaderLocation(b.brillo, "umbral")
	b.locPaso = rl.GetShaderLocation(b.desenf, "paso")
	return b
}

func (b *Bloom) Valido() bool { return rl.IsShaderValid(b.brillo) && rl.IsShaderValid(b.desenf) }

func (b *Bloom) ajustar(w, h int32) {
	if w == b.w && h == b.h {
		return
	}
	if b.w > 0 {
		rl.UnloadRenderTexture(b.a)
		rl.UnloadRenderTexture(b.b)
		rl.UnloadRenderTexture(b.final)
	}
	b.w, b.h = w, h
	b.a = rl.LoadRenderTexture(w/2, h/2)
	b.b = rl.LoadRenderTexture(w/2, h/2)
	b.final = rl.LoadRenderTexture(w, h)
	for _, t := range []rl.Texture2D{b.a.Texture, b.b.Texture, b.final.Texture} {
		rl.SetTextureFilter(t, rl.FilterBilinear)
	}
}

func pasada(dst rl.RenderTexture2D, src rl.Texture2D, sh *rl.Shader) {
	rl.BeginTextureMode(dst)
	rl.ClearBackground(rl.Black)
	if sh != nil {
		rl.BeginShaderMode(*sh)
	}
	rl.DrawTexturePro(src, rl.Rectangle{Width: float32(src.Width), Height: -float32(src.Height)},
		rl.Rectangle{Width: float32(dst.Texture.Width), Height: float32(dst.Texture.Height)}, rl.Vector2{}, 0, rl.White)
	if sh != nil {
		rl.EndShaderMode()
	}
	rl.EndTextureMode()
}

// Aplicar devuelve la escena con el brillo sumado.
func (b *Bloom) Aplicar(escena rl.RenderTexture2D) rl.Texture2D {
	w, h := escena.Texture.Width, escena.Texture.Height
	b.ajustar(w, h)
	rl.SetShaderValue(b.brillo, b.locUmbral, []float32{0.42}, rl.ShaderUniformFloat)
	pasada(b.a, escena.Texture, &b.brillo)
	for i := 0; i < 2; i++ {
		rl.SetShaderValue(b.desenf, b.locPaso, []float32{1 / float32(w/2), 0}, rl.ShaderUniformVec2)
		pasada(b.b, b.a.Texture, &b.desenf)
		rl.SetShaderValue(b.desenf, b.locPaso, []float32{0, 1 / float32(h/2)}, rl.ShaderUniformVec2)
		pasada(b.a, b.b.Texture, &b.desenf)
	}
	rl.BeginTextureMode(b.final)
	rl.ClearBackground(rl.Black)
	rl.DrawTexturePro(escena.Texture, rl.Rectangle{Width: float32(w), Height: -float32(h)}, rl.Rectangle{Width: float32(w), Height: float32(h)}, rl.Vector2{}, 0, rl.White)
	rl.BeginBlendMode(rl.BlendAdditive)
	g := uint8(clamp01(b.Intensidad/2) * 255)
	for i := 0; i < 2; i++ { // dos veces: intensidad hasta 2
		rl.DrawTexturePro(b.a.Texture, rl.Rectangle{Width: float32(w / 2), Height: -float32(h / 2)}, rl.Rectangle{Width: float32(w), Height: float32(h)}, rl.Vector2{}, 0, rl.Color{g, g, g, 255})
	}
	rl.EndBlendMode()
	rl.EndTextureMode()
	return b.final.Texture
}
