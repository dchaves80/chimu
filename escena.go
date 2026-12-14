package main

// La escena: cada agente es una entidad de energía que flota sobre una grilla
// de neón. Respira cuando espera, se agita cuando trabaja, chisporrotea cuando
// escribe y dispara un rayo hacia el otro cuando le manda un mensaje.

import (
	"math"
	"math/rand"

	rl "github.com/gen2brain/raylib-go/raylib"
)

const vsNucleo = `#version 330
in vec3 vertexPosition;
in vec3 vertexNormal;
uniform mat4 mvp;
uniform mat4 matModel;
uniform mat4 matNormal;
uniform float tiempo;
uniform float agitacion;
out vec3 fragPos;
out vec3 fragNormal;
out vec3 objPos;
float h(vec3 p){ p = fract(p*0.3183099+0.1); p*=17.0; return fract(p.x*p.y*p.z*(p.x+p.y+p.z)); }
float ruido(vec3 x){
  vec3 i=floor(x); vec3 f=fract(x); f=f*f*(3.0-2.0*f);
  return mix(mix(mix(h(i+vec3(0,0,0)),h(i+vec3(1,0,0)),f.x),mix(h(i+vec3(0,1,0)),h(i+vec3(1,1,0)),f.x),f.y),
             mix(mix(h(i+vec3(0,0,1)),h(i+vec3(1,0,1)),f.x),mix(h(i+vec3(0,1,1)),h(i+vec3(1,1,1)),f.x),f.y),f.z);
}
void main(){
  vec3 n = normalize(vertexNormal);
  float d = (ruido(vertexPosition*2.6 + vec3(0.0, tiempo*0.9, tiempo*0.4)) - 0.5) * (0.10 + 0.55*agitacion);
  vec3 p = vertexPosition + n*d;
  objPos = p;
  fragPos = vec3(matModel*vec4(p,1.0));
  fragNormal = normalize(vec3(matNormal*vec4(n,0.0)));
  gl_Position = mvp*vec4(p,1.0);
}`

const fsNucleo = `#version 330
in vec3 fragPos;
in vec3 fragNormal;
in vec3 objPos;
uniform vec3 ojo;
uniform vec4 colorBase;
uniform float tiempo;
uniform float intensidad;
out vec4 finalColor;
float h(vec3 p){ p = fract(p*0.3183099+0.1); p*=17.0; return fract(p.x*p.y*p.z*(p.x+p.y+p.z)); }
float ruido(vec3 x){
  vec3 i=floor(x); vec3 f=fract(x); f=f*f*(3.0-2.0*f);
  return mix(mix(mix(h(i+vec3(0,0,0)),h(i+vec3(1,0,0)),f.x),mix(h(i+vec3(0,1,0)),h(i+vec3(1,1,0)),f.x),f.y),
             mix(mix(h(i+vec3(0,0,1)),h(i+vec3(1,0,1)),f.x),mix(h(i+vec3(0,1,1)),h(i+vec3(1,1,1)),f.x),f.y),f.z);
}
void main(){
  vec3 N = normalize(fragNormal);
  vec3 V = normalize(ojo - fragPos);
  float nv = max(dot(N,V),0.0);
  float borde = pow(1.0-nv, 2.4);
  float centro = pow(nv, 7.0);
  float venas = ruido(objPos*5.0 + vec3(0.0, -tiempo*1.6, tiempo*0.7));
  venas = smoothstep(0.55, 0.95, venas);
  float bandas = 0.5+0.5*sin(objPos.y*22.0 - tiempo*4.0 + venas*5.0);
  vec3 c = colorBase.rgb;
  vec3 col = c*0.18 + c*venas*1.2*intensidad + c*bandas*0.18*intensidad
           + mix(c, vec3(1.0), 0.35)*borde*1.9*intensidad + vec3(1.0)*centro*0.45*intensidad;
  float a = clamp(0.35 + borde*0.9 + venas*0.4, 0.0, 1.0) * colorBase.a;
  finalColor = vec4(col, a);
}`

type particula struct {
	radio, vel, fase, alto float32
	eje                    rl.Vector3
}

type Entidad struct {
	M         *Miembro
	lunas     map[string]*lunaVis // sus procesos en segundo plano (lunas.go)
	Pos       rl.Vector3
	forma     int
	energia   float32 // 0..1, suavizada
	agitacion float32
	destello  float32 // pico por evento, decae
	habla     float32 // salida de la terminal
	giro      float32
	parts     []particula
	efectos   []*efecto
	remolino  float32 // el núcleo se arremolina al pensar o hablar
	Ultimo    string  // lo último que hizo, para el rótulo
	Pantalla  rl.Vector2
	RadioPant float32
	PosObj    rl.Vector3 // a dónde va (al sumar o sacar roles se reacomodan)
	oculta    bool       // todavía no nació: espera la chispa del orquestador
	crece     float32    // 0..1 al nacer
	achica    float32    // 0..1: en la mesa de reunión las entidades se achican
}

// nacimiento: una chispa sale del orquestador hacia la entidad nueva.
type nacimiento struct {
	en     *Entidad
	cuando float32
}

type Rayo struct {
	de, a *Entidad
	edad  float32
	color rl.Color
	llego bool
}

type Escena struct {
	Ents                         []*Entidad
	rayos                        []Rayo
	cam                          rl.Camera3D
	angulo                       float32
	dist                         float32
	alto                         float32
	nucleo                       rl.Shader
	malla                        rl.Mesh
	mat                          rl.Material
	brillo                       rl.Texture2D
	Mouse                        rl.Vector2 // el mouse, en coordenadas del panel (para los rótulos de las lunas)
	locT, locA, locO, locC, locI int32
	rt                           rl.RenderTexture2D
	rtW, rtH                     int32
	arrastre                     bool
	t                            float32
	bloom                        *Bloom
	mesa                         map[string]bool // en reunión: quiénes se sientan a la mesa
	habla                        string          // quién tiene la palabra
	mesaOn                       float32         // 0..1, la mesa aparece y se apaga
	asiento                      rl.Vector3      // el lugar de la persona en la mesa
	hayAsiento                   bool
	nacen                        []nacimiento
}

func NuevaEscena(ms []*Miembro) *Escena {
	e := &Escena{dist: 14.5, alto: 6.8, angulo: 0.6} // el mismo encuadre de antes, para el círculo más grande
	e.bloom = NuevoBloom()
	e.nucleo = rl.LoadShaderFromMemory(vsNucleo, fsNucleo)
	e.locT = rl.GetShaderLocation(e.nucleo, "tiempo")
	e.locA = rl.GetShaderLocation(e.nucleo, "agitacion")
	e.locO = rl.GetShaderLocation(e.nucleo, "ojo")
	e.locC = rl.GetShaderLocation(e.nucleo, "colorBase")
	e.locI = rl.GetShaderLocation(e.nucleo, "intensidad")
	e.malla = rl.GenMeshSphere(1, 48, 64)
	e.mat = rl.LoadMaterialDefault()
	e.mat.Shader = e.nucleo
	img := rl.GenImageGradientRadial(128, 128, 0.0, rl.White, rl.Color{255, 255, 255, 0})
	e.brillo = rl.LoadTextureFromImage(img)
	rl.UnloadImage(img)
	rl.SetTextureFilter(e.brillo, rl.FilterBilinear)
	e.Rearmar(ms, false)
	return e
}

func nuevaEntidad(m *Miembro, forma int) *Entidad {
	en := &Entidad{M: m, forma: forma, crece: 1}
	np := 46
	if forma == 0 {
		np = 70
	}
	for k := 0; k < np; k++ {
		eje := rl.Vector3Normalize(rl.Vector3{X: rand.Float32()*2 - 1, Y: rand.Float32()*0.8 + 0.6, Z: rand.Float32()*2 - 1})
		en.parts = append(en.parts, particula{radio: 0.9 + rand.Float32()*0.9, vel: 0.5 + rand.Float32()*1.4, fase: rand.Float32() * 6.28, alto: rand.Float32()*0.6 - 0.3, eje: eje})
	}
	return en
}

// radioRoles: el círculo de los roles alrededor del orquestador (David: más separados entre sí).
const radioRoles = 6.2

// acomodar: el orquestador al centro y los roles en círculo.
func (e *Escena) acomodar() {
	if len(e.mesa) > 0 { // reunión: los que participan, en ronda alrededor de la mesa; el resto, afuera
		var den, fuera []*Entidad
		for _, en := range e.Ents {
			if e.mesa[en.M.ID] {
				den = append(den, en)
			} else {
				fuera = append(fuera, en)
			}
		}
		n := len(den)
		e.hayAsiento = e.mesa[persona]
		if e.hayAsiento {
			n++
		}
		lugar := func(i int) rl.Vector3 {
			a := float64(i)/float64(n)*2*math.Pi + math.Pi/2
			return rl.Vector3{X: float32(math.Cos(a)) * 3.0, Y: 1.35, Z: float32(math.Sin(a)) * 3.0}
		}
		for i, en := range den {
			en.PosObj = lugar(i)
		}
		if e.hayAsiento {
			e.asiento = lugar(n - 1)
		}
		for i, en := range fuera {
			a := float64(i)/float64(max(1, len(fuera)))*2*math.Pi + math.Pi/2 + 0.4
			en.PosObj = rl.Vector3{X: float32(math.Cos(a)) * (radioRoles + 2), Y: 1.1, Z: float32(math.Sin(a)) * (radioRoles + 2)}
		}
		return
	}
	n := len(e.Ents) - 1
	for i, en := range e.Ents {
		if i == 0 {
			en.PosObj = rl.Vector3{X: 0, Y: 1.9, Z: 0}
			continue
		}
		a := float64(i-1)/float64(n)*2*math.Pi + math.Pi/2
		en.PosObj = rl.Vector3{X: float32(math.Cos(a)) * radioRoles, Y: 1.5, Z: float32(math.Sin(a)) * radioRoles}
	}
}

// Mesa: arranca (ids) o termina (nil) una reunión; las entidades se mueven.
func (e *Escena) Mesa(ids []string) {
	e.mesa = nil
	if len(ids) > 0 {
		e.mesa = map[string]bool{}
		for _, id := range ids {
			e.mesa[id] = true
		}
	}
	e.habla = ""
	e.acomodar()
}

// Rearmar cambia de equipo sin recargar shaders. Con encender, los roles
// nacen uno por uno: el orquestador les manda una chispa.
func (e *Escena) Rearmar(ms []*Miembro, encender bool) {
	e.Ents, e.rayos, e.nacen, e.mesa, e.habla, e.hayAsiento = nil, nil, nil, nil, "", false
	for i, m := range ms {
		e.Ents = append(e.Ents, nuevaEntidad(m, i))
	}
	e.acomodar()
	for i, en := range e.Ents {
		en.Pos = en.PosObj
		if encender && i > 0 {
			en.oculta, en.crece = true, 0
			e.nacen = append(e.nacen, nacimiento{en, e.t + 0.9 + 0.75*float32(i-1)})
		}
	}
}

// Sumar agrega un rol en vivo (nace con su chispa) y reacomoda el círculo.
func (e *Escena) Sumar(m *Miembro) {
	en := nuevaEntidad(m, len(e.Ents))
	e.Ents = append(e.Ents, en)
	e.acomodar()
	en.Pos = en.PosObj
	en.oculta, en.crece = true, 0
	e.nacen = append(e.nacen, nacimiento{en, e.t + 0.2})
}

// Sacar quita un rol y reacomoda el círculo.
func (e *Escena) Sacar(id string) {
	var k []*Entidad
	for _, en := range e.Ents {
		if en.M.ID != id {
			k = append(k, en)
		}
	}
	e.Ents = k
	var r []Rayo
	for _, ry := range e.rayos {
		if ry.de.M.ID != id && ry.a.M.ID != id {
			r = append(r, ry)
		}
	}
	e.rayos = r
	e.acomodar()
}

func (e *Escena) Entidad(id string) *Entidad {
	for _, en := range e.Ents {
		if en.M.ID == id {
			return en
		}
	}
	return nil
}

// Reaccionar a un evento del equipo: cada tipo de trabajo tiene su gesto.
func (e *Escena) Reaccionar(ev Evento) {
	en := e.Entidad(ev.Quien)
	if en == nil {
		return
	}
	c := en.centro(e.t)
	esc := en.escala()
	switch ev.Tipo {
	case "mensaje":
		en.destello = 1
		en.Ultimo = "✉ → " + mayus(ev.Para) + ": " + ev.Detalle
		if dst := e.Entidad(ev.Para); dst != nil && dst != en {
			e.rayos = append(e.rayos, Rayo{de: en, a: dst, color: colorDe(en.M.Color, 255)})
		}
	case "herramienta":
		en.destello = math32Max(en.destello, 0.7)
		en.efectos = append(en.efectos, nuevoEfecto(efectoDeHerramienta(ev.Herr), en, c, esc))
		en.Ultimo = iconoHerr(ev.Herr) + " " + ev.Herr
		if ev.Detalle != "" {
			en.Ultimo += ": " + ev.Detalle
		}
	case "texto":
		en.destello = math32Max(en.destello, 0.4)
		en.remolino = 1
		en.Ultimo = "› " + ev.Detalle
	}
}

func (en *Entidad) escala() float32 {
	k := en.crece * (1 - 0.42*en.achica)
	if en.forma == 0 {
		return 0.9 * k
	}
	return 0.62 * k
}

func math32Max(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func colorDe(c [3]uint8, a uint8) rl.Color { return rl.Color{c[0], c[1], c[2], a} }

func lerp(a, b, t float32) float32 { return a + (b-a)*t }

// Actualizar: estados -> parámetros suavizados.
func (e *Escena) Actualizar(dt float32, habla map[string]float32) {
	e.t += dt
	for _, en := range e.Ents {
		e.sincronizarLunas(en)
	}
	if !e.arrastre {
		e.angulo += dt * 0.06
	}
	if e.mesa != nil {
		e.mesaOn = clamp01(e.mesaOn + dt*0.8)
	} else {
		e.mesaOn = clamp01(e.mesaOn - dt*0.8)
	}
	// nacimientos: la chispa sale del orquestador
	if len(e.Ents) > 0 {
		var quedan []nacimiento
		for _, n := range e.nacen {
			if e.t >= n.cuando {
				e.rayos = append(e.rayos, Rayo{de: e.Ents[0], a: n.en, color: colorDe(n.en.M.Color, 255)})
			} else {
				quedan = append(quedan, n)
			}
		}
		e.nacen = quedan
	}
	for _, en := range e.Ents {
		en.Pos = rl.Vector3Lerp(en.Pos, en.PosObj, clamp01(dt*2.5))
		if !en.oculta && en.crece < 1 {
			en.crece = clamp01(en.crece + dt*1.4)
		}
		en.achica = e.mesaOn
		obj, ag := float32(0.12), float32(0.05)
		switch en.M.Estado {
		case "idle":
			obj, ag = 0.55, 0.12
		case "busy":
			obj, ag = 1.0, 0.65
		}
		if e.mesa != nil && !e.mesa[en.M.ID] { // fuera de la reunión: más tenue
			obj, ag = obj*0.35, ag*0.5
		}
		if e.habla == en.M.ID { // tiene la palabra
			obj = math32Max(obj, 0.9)
			en.destello = math32Max(en.destello, 0.35+0.15*float32(math.Sin(float64(e.t*4))))
		}
		if h, ok := habla[en.M.ID]; ok {
			en.habla = math32Max(en.habla*0.9, h)
		} else {
			en.habla *= 0.9
		}
		en.energia = lerp(en.energia, obj, dt*1.5)
		en.agitacion = lerp(en.agitacion, ag+en.habla*0.6+en.destello*0.5, dt*3)
		en.destello *= float32(math.Exp(float64(-dt * 1.8)))
		en.giro += dt * (0.3 + en.energia*1.5 + en.habla*2)
		en.remolino *= float32(math.Exp(float64(-dt * 0.9)))
		k := en.efectos[:0]
		for _, ef := range en.efectos {
			if ef.avanzar(dt) {
				k = append(k, ef)
			}
		}
		en.efectos = k
	}
	r := e.rayos[:0]
	for _, ry := range e.rayos {
		ry.edad += dt
		if ry.edad >= 1.2 && !ry.llego { // llegó: el que recibe se enciende
			ry.llego = true
			if ry.a.oculta { // era una chispa de nacimiento: nace
				ry.a.oculta = false
			}
			ry.a.destello = 1
			ry.a.efectos = append(ry.a.efectos, nuevoEfecto(efRecibe, ry.a, ry.a.centro(e.t), ry.a.escala()))
		}
		if ry.edad < 2.2 {
			r = append(r, ry)
		}
	}
	e.rayos = r
}

func (en *Entidad) centro(t float32) rl.Vector3 {
	p := en.Pos
	p.Y += float32(math.Sin(float64(t*0.9+float32(en.forma)*1.7))) * 0.12
	return p
}

// Dibujar la escena en su textura y devolverla.
func (e *Escena) Dibujar(w, h int32, seleccion string, fu *Fuente, fc *Fuente) rl.Texture2D {
	if w != e.rtW || h != e.rtH {
		if e.rtW > 0 {
			rl.UnloadRenderTexture(e.rt)
		}
		e.rt = rl.LoadRenderTexture(w, h)
		e.rtW, e.rtH = w, h
		rl.SetTextureFilter(e.rt.Texture, rl.FilterBilinear)
	}
	t := e.t
	k := e.mesaOn * e.mesaOn * (3 - 2*e.mesaOn)
	dist, alto := lerp(e.dist, 10.5, k), lerp(e.alto, 7.4, k)
	e.cam = rl.Camera3D{
		Position:   rl.Vector3{X: float32(math.Cos(float64(e.angulo))) * dist, Y: alto, Z: float32(math.Sin(float64(e.angulo))) * dist},
		Target:     rl.Vector3{X: 0, Y: lerp(1.2, 0.7, k), Z: 0},
		Up:         rl.Vector3{X: 0, Y: 1, Z: 0},
		Fovy:       42,
		Projection: rl.CameraPerspective,
	}
	rl.BeginTextureMode(e.rt)
	rl.ClearBackground(rl.Color{4, uint8(1 + 6*k), 8, 255})
	rl.BeginMode3D(e.cam)

	// grilla del piso, que se apaga lejos del centro
	for i := -17; i <= 17; i++ {
		for j := -17; j < 17; j++ {
			d := float32(math.Hypot(float64(i), float64(j)+0.5))
			a := 1 - d/17
			if a <= 0 {
				continue
			}
			c := rl.Color{uint8(255 * (1 - k)), uint8(255 * k), uint8(64 + 38*k), uint8(a * a * (70 + 30*k))}
			rl.DrawLine3D(rl.Vector3{X: float32(i), Y: 0, Z: float32(j)}, rl.Vector3{X: float32(i), Y: 0, Z: float32(j + 1)}, c)
			rl.DrawLine3D(rl.Vector3{X: float32(j), Y: 0, Z: float32(i)}, rl.Vector3{X: float32(j + 1), Y: 0, Z: float32(i)}, c)
		}
	}
	// anillo exterior y conexiones al centro
	anillo(rl.Vector3{}, radioRoles, rl.MatrixIdentity(), 128, rl.Color{0, 240, 255, 40}, 0, 0)
	anillo(rl.Vector3{}, radioRoles+1.6, rl.MatrixRotateY(t*0.05), 96, rl.Color{255, 0, 64, 50}, 6, 0.6)
	if e.mesaOn > 0 {
		e.dibujarMesa(t)
	}
	for _, en := range e.Ents[min(1, len(e.Ents)):] {
		if en.oculta || e.mesaOn > 0.3 {
			continue
		}
		c0 := e.Ents[0].centro(t)
		c1 := en.centro(t)
		pulso := float32(math.Mod(float64(t*0.35+float32(en.forma)*0.23), 1))
		mid := rl.Vector3Lerp(c0, c1, pulso)
		col := colorDe(en.M.Color, uint8(20+en.energia*40))
		rl.DrawLine3D(rl.Vector3{X: c1.X, Y: 0.02, Z: c1.Z}, rl.Vector3{X: 0, Y: 0.02, Z: 0}, col)
		_ = mid
	}

	for _, en := range e.Ents {
		if !en.oculta {
			e.dibujarEntidad(en, en.M.ID == seleccion)
		}
	}
	// rayos de mensajes
	for _, ry := range e.rayos {
		e.dibujarRayo(ry)
	}
	// brillos (aditivos, al final). Sin escribir profundidad: si no, el
	// cuadrado de un halo tapa a los que están detrás y se ven cortes rectos.
	rl.DrawRenderBatchActive()
	rl.DisableDepthMask()
	rl.BeginBlendMode(rl.BlendAdditive)
	for _, en := range e.Ents {
		c := en.centro(t)
		if !en.oculta {
			col := colorDe(en.M.Color, uint8(clamp01(0.25+en.energia*0.45+en.destello*0.4)*255))
			esc := float32(3.4)
			if en.forma == 0 {
				esc = 4.4
			}
			rl.DrawBillboard(e.cam, e.brillo, c, esc*(1+en.destello*0.3+en.habla*0.2), col)
			for k, p := range en.parts {
				pp := e.posParticula(en, p, k)
				a := clamp01(0.35+en.energia*0.6) * 255
				rl.DrawBillboard(e.cam, e.brillo, pp, 0.10+0.06*en.energia, colorDe(en.M.Color, uint8(a)))
			}
			for _, ef := range en.efectos {
				ef.brillos(e.cam, e.brillo, c, en.escala(), t)
			}
			e.dibujarLunas(en)
		}
		for _, ry := range e.rayos {
			if ry.de == en && ry.edad < 1.2 {
				p := ry.edad / 1.2
				for k := 0; k < 9; k++ { // la cabeza y su estela
					q := p - float32(k)*0.035
					if q < 0 {
						break
					}
					a := uint8(255 * (1 - float32(k)/9))
					s := 1.1 * (1 - float32(k)/12)
					rl.DrawBillboard(e.cam, e.brillo, puntoArco(ry.de.centro(t), ry.a.centro(t), q), s, rl.Color{ry.color.R, ry.color.G, ry.color.B, a})
				}
				rl.DrawBillboard(e.cam, e.brillo, puntoArco(ry.de.centro(t), ry.a.centro(t), p), 0.45, rl.White)
			}
		}
	}
	rl.EndBlendMode()
	rl.DrawRenderBatchActive()
	rl.EnableDepthMask()
	rl.EndMode3D()
	rl.EndTextureMode()

	// brillo derramado, y los rótulos encima (nítidos, sin brillo)
	tex := e.bloom.Aplicar(e.rt)
	rl.BeginTextureMode(e.bloom.final)
	for _, en := range e.Ents {
		if en.oculta {
			continue
		}
		c := en.centro(t)
		sp := rl.GetWorldToScreenEx(rl.Vector3{X: c.X, Y: c.Y + 1.35, Z: c.Z}, e.cam, w, h)
		cp := rl.GetWorldToScreenEx(c, e.cam, w, h)
		borde := rl.GetWorldToScreenEx(rl.Vector3Add(c, rl.Vector3{X: 0, Y: 1, Z: 0}), e.cam, w, h)
		en.Pantalla = cp
		en.RadioPant = float32(math.Abs(float64(borde.Y - cp.Y)))
		rotulo(fu, fc, en, sp, en.M.ID == seleccion, t)
	}
	for _, en := range e.Ents { // al pasar el mouse por una luna: qué es
		for _, v := range en.lunas {
			v.pant = rl.GetWorldToScreenEx(v.pos, e.cam, w, h)
			v.enPantalla = !en.oculta
		}
		rotuloLuna(fu, en, e.Mouse, w)
	}
	if e.hayAsiento && e.mesaOn > 0.5 {
		p := rl.GetWorldToScreenEx(rl.Vector3{X: e.asiento.X, Y: 1.95, Z: e.asiento.Z}, e.cam, w, h)
		s := "◆ " + mayus(perfil.Nombre) + " · YOU"
		c := verdeMatrix
		if e.habla == persona {
			s = "◆ " + mayus(perfil.Nombre) + " · YOUR TURN"
			c.A = uint8(180 + 75*math.Sin(float64(t*5)))
		}
		x := float32(math.Max(8, math.Min(float64(w)-float64(fu.Medir(s))-8, float64(p.X-fu.Medir(s)/2))))
		fu.Texto(s, x, p.Y, c)
	}
	rl.EndTextureMode()
	return tex
}

func clamp01(x float32) float32 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func (e *Escena) posParticula(en *Entidad, p particula, k int) rl.Vector3 {
	c := en.centro(e.t)
	ang := e.t*p.vel*(0.4+en.energia*1.2+en.habla+en.remolino*2.5) + p.fase
	// órbita en el plano perpendicular a p.eje
	u := rl.Vector3Normalize(rl.Vector3CrossProduct(p.eje, rl.Vector3{X: 0.3, Y: 0.1, Z: 1}))
	v := rl.Vector3CrossProduct(p.eje, u)
	r := p.radio * (0.85 + en.agitacion*0.5)
	if en.forma == 0 {
		r *= 1.3
	}
	off := rl.Vector3Add(rl.Vector3Scale(u, float32(math.Cos(float64(ang)))*r), rl.Vector3Scale(v, float32(math.Sin(float64(ang)))*r))
	off.Y += p.alto * float32(math.Sin(float64(ang*2)))
	off = rl.Vector3Scale(off, 1-en.remolino*0.45)
	q := rl.Vector3Add(c, off)
	if en.M.Estado == "apagado" || en.M.Estado == "" { // sin energía, las partículas caen al piso
		q.Y = 0.05 + (q.Y-0.05)*en.energia*0.6
	}
	return q
}

// anillo: círculo (o arcos con huecos) en el plano XZ rotado por m.
func anillo(c rl.Vector3, r float32, m rl.Matrix, seg int, col rl.Color, huecos int, lleno float32) {
	var prev rl.Vector3
	for i := 0; i <= seg; i++ {
		a := float32(i) / float32(seg) * 2 * math.Pi
		p := rl.Vector3Transform(rl.Vector3{X: float32(math.Cos(float64(a))) * r, Y: 0, Z: float32(math.Sin(float64(a))) * r}, m)
		p = rl.Vector3Add(p, c)
		if i > 0 {
			dibujar := true
			if huecos > 0 {
				f := float32(math.Mod(float64(a/(2*math.Pi)*float32(huecos)), 1))
				dibujar = f < lleno
			}
			if dibujar {
				rl.DrawLine3D(prev, p, col)
			}
		}
		prev = p
	}
}

var formas = [][]rl.Vector3{
	nil, // el orquestador no tiene armazón: tiene corona
	cubo(), octaedro(), tetraedro(), prisma(6), octaedro(), cubo(),
}

func cubo() []rl.Vector3 {
	var v []rl.Vector3
	for _, s := range [][2]rl.Vector3{} {
		_ = s
	}
	p := func(x, y, z float32) rl.Vector3 { return rl.Vector3{X: x, Y: y, Z: z} }
	c := []rl.Vector3{p(-1, -1, -1), p(1, -1, -1), p(1, 1, -1), p(-1, 1, -1), p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1)}
	ar := [][2]int{{0, 1}, {1, 2}, {2, 3}, {3, 0}, {4, 5}, {5, 6}, {6, 7}, {7, 4}, {0, 4}, {1, 5}, {2, 6}, {3, 7}}
	for _, a := range ar {
		v = append(v, rl.Vector3Scale(c[a[0]], 0.62), rl.Vector3Scale(c[a[1]], 0.62))
	}
	return v
}

func octaedro() []rl.Vector3 {
	p := []rl.Vector3{{X: 1}, {X: -1}, {Y: 1.3}, {Y: -1.3}, {Z: 1}, {Z: -1}}
	var v []rl.Vector3
	for _, a := range [][2]int{{0, 2}, {0, 3}, {0, 4}, {0, 5}, {1, 2}, {1, 3}, {1, 4}, {1, 5}, {2, 4}, {4, 3}, {3, 5}, {5, 2}} {
		v = append(v, p[a[0]], p[a[1]])
	}
	return v
}

func tetraedro() []rl.Vector3 {
	s := float32(1.05)
	p := []rl.Vector3{{X: s, Y: s, Z: s}, {X: -s, Y: -s, Z: s}, {X: -s, Y: s, Z: -s}, {X: s, Y: -s, Z: -s}}
	var v []rl.Vector3
	for i := 0; i < 4; i++ {
		for j := i + 1; j < 4; j++ {
			v = append(v, rl.Vector3Scale(p[i], 0.75), rl.Vector3Scale(p[j], 0.75))
		}
	}
	return v
}

func prisma(n int) []rl.Vector3 {
	var v []rl.Vector3
	for i := 0; i < n; i++ {
		a0 := float64(i) / float64(n) * 2 * math.Pi
		a1 := float64(i+1) / float64(n) * 2 * math.Pi
		p0 := rl.Vector3{X: float32(math.Cos(a0)), Z: float32(math.Sin(a0))}
		p1 := rl.Vector3{X: float32(math.Cos(a1)), Z: float32(math.Sin(a1))}
		ar, ab := rl.Vector3{Y: 0.9}, rl.Vector3{Y: -0.9}
		v = append(v, rl.Vector3Add(p0, ar), rl.Vector3Add(p1, ar), rl.Vector3Add(p0, ab), rl.Vector3Add(p1, ab), rl.Vector3Add(p0, ar), rl.Vector3Add(p0, ab))
		v = append(v, rl.Vector3{Y: 1.5}, rl.Vector3Add(p0, ar), rl.Vector3{Y: -1.5}, rl.Vector3Add(p0, ab))
	}
	return v
}

func (e *Escena) dibujarEntidad(en *Entidad, sel bool) {
	t := e.t
	c := en.centro(t)
	col := colorDe(en.M.Color, 255)
	if en.M.Estado == "apagado" || en.M.Estado == "" {
		g := uint8((int(col.R) + int(col.G) + int(col.B)) / 3)
		col = rl.Color{uint8((int(col.R) + int(g)*2) / 3), uint8((int(col.G) + int(g)*2) / 3), uint8((int(col.B) + int(g)*2) / 3), 255}
	}
	esc := en.escala()
	resp := float32(1 + 0.06*math.Sin(float64(t*(1.3+en.energia*2.5)+float32(en.forma))))
	esc *= resp * (1 + en.destello*0.18 + en.habla*0.08)

	// plataforma en el piso
	base := rl.Vector3{X: c.X, Y: 0.01, Z: c.Z}
	anillo(base, 1.05, rl.MatrixIdentity(), 64, colorDe(en.M.Color, uint8(60+en.energia*90)), 0, 0)
	anillo(base, 1.35, rl.MatrixRotateY(-t*0.3), 64, colorDe(en.M.Color, uint8(40+en.energia*60)), 8, 0.45)
	if sel {
		anillo(base, 1.7, rl.MatrixRotateY(t*0.8), 64, rl.Color{255, 255, 255, 200}, 4, 0.3)
		anillo(base, 1.75, rl.MatrixRotateY(t*0.8), 64, colorDe(en.M.Color, 220), 4, 0.3)
	}
	rl.DrawLine3D(base, rl.Vector3{X: c.X, Y: c.Y - esc, Z: c.Z}, colorDe(en.M.Color, uint8(30+en.energia*80)))
	// reacciones por tipo de trabajo
	for _, ef := range en.efectos {
		ef.lineas(c, esc, t)
	}
	// trabajando: una columna de luz sube al cielo
	if en.M.Estado == "busy" {
		for k := 0; k < 3; k++ {
			off := float32(k-1) * 0.05
			for y := float32(0); y < 9; y += 0.5 {
				a := uint8(clamp01(1-y/9) * (70 + 50*float32(math.Sin(float64(t*4-y)))) * en.energia)
				rl.DrawLine3D(rl.Vector3{X: c.X + off, Y: y, Z: c.Z}, rl.Vector3{X: c.X + off, Y: y + 0.5, Z: c.Z}, colorDe(en.M.Color, a))
			}
		}
	}

	// núcleo
	rl.SetShaderValue(e.nucleo, e.locT, []float32{t + float32(en.forma)*10}, rl.ShaderUniformFloat)
	rl.SetShaderValue(e.nucleo, e.locA, []float32{en.agitacion}, rl.ShaderUniformFloat)
	rl.SetShaderValue(e.nucleo, e.locO, []float32{e.cam.Position.X, e.cam.Position.Y, e.cam.Position.Z}, rl.ShaderUniformVec3)
	rl.SetShaderValue(e.nucleo, e.locC, []float32{float32(col.R) / 255, float32(col.G) / 255, float32(col.B) / 255, 1}, rl.ShaderUniformVec4)
	rl.SetShaderValue(e.nucleo, e.locI, []float32{0.35 + en.energia*0.75 + en.destello*0.6}, rl.ShaderUniformFloat)
	m := rl.MatrixMultiply(rl.MatrixMultiply(rl.MatrixScale(esc, esc, esc), rl.MatrixRotateY(en.giro*0.4)), rl.MatrixTranslate(c.X, c.Y, c.Z))
	rl.DrawMesh(e.malla, e.mat, m)

	// anillos orbitales
	nAn := 2
	if en.forma == 0 {
		nAn = 3
	}
	for k := 0; k < nAn; k++ {
		inc := float32(k)*1.1 + 0.4
		rot := rl.MatrixMultiply(rl.MatrixRotateX(inc), rl.MatrixRotateY(en.giro*(1+float32(k)*0.6)*map[bool]float32{true: 1, false: -1}[k%2 == 0]))
		r := esc*1.55 + float32(k)*0.28
		a := uint8(90 + en.energia*140)
		anillo(c, r, rot, 72, colorDe(en.M.Color, a), 3+k*2, 0.55+0.2*float32(k%2))
	}
	// armazón propio de cada rol, girando
	if en.forma > 0 {
		f := formas[(en.forma-1)%(len(formas)-1)+1]
		rot := rl.MatrixMultiply(rl.MatrixRotateX(en.giro*0.7), rl.MatrixRotateY(en.giro))
		s := esc * (1.85 + en.agitacion*0.25)
		a := uint8(70 + en.energia*150)
		for i := 0; i+1 < len(f); i += 2 {
			p0 := rl.Vector3Add(c, rl.Vector3Transform(rl.Vector3Scale(f[i], s), rot))
			p1 := rl.Vector3Add(c, rl.Vector3Transform(rl.Vector3Scale(f[i+1], s), rot))
			rl.DrawLine3D(p0, p1, colorDe(en.M.Color, a))
		}
	} else {
		// corona del orquestador: espigas que laten
		for k := 0; k < 12; k++ {
			a := float64(k)/12*2*math.Pi + float64(en.giro*0.3)
			largo := esc * (1.9 + 0.35*float32(math.Sin(float64(t*2.2)+float64(k))))
			dir := rl.Vector3{X: float32(math.Cos(a)), Y: 0.15, Z: float32(math.Sin(a))}
			p0 := rl.Vector3Add(c, rl.Vector3Scale(dir, esc*1.25))
			p1 := rl.Vector3Add(c, rl.Vector3Scale(dir, largo))
			rl.DrawLine3D(p0, p1, colorDe(en.M.Color, uint8(120+en.energia*120)))
		}
	}
}

// puntoArco: punto f (0..1) de un arco entre a y b que sube según la distancia.
func puntoArco(a, b rl.Vector3, f float32) rl.Vector3 {
	q := rl.Vector3Lerp(a, b, f)
	d := rl.Vector3Distance(a, b)
	q.Y += float32(math.Sin(float64(f*math.Pi))) * (0.8 + d*0.28)
	return q
}

var verdeMatrix = rl.Color{0, 255, 102, 255}

func verdeA(a float32) rl.Color { return rl.Color{0, 255, 102, uint8(clamp01(a) * 255)} }

// dibujarMesa: la sala de reuniones digital. Una mesa holográfica verde
// (estilo matrix) con un holograma que gira encima, columnas de datos que
// suben alrededor, un aro en el piso bajo cada asiento, el asiento de la
// persona y el rayo de quien tiene la palabra.
func (e *Escena) dibujarMesa(t float32) {
	k := e.mesaOn
	y := float32(0.95)
	// la tapa: anillos concéntricos que giran en sentidos opuestos y radios
	for i := 0; i < 5; i++ {
		r := 1.7 - float32(i)*0.3
		anillo(rl.Vector3{Y: y}, r, rl.MatrixRotateY(t*0.22*float32(1-2*(i%2))), 96, verdeA(k*(0.7-float32(i)*0.1)), 8-i, 0.75)
	}
	for i := 0; i < 24; i++ {
		a := float64(i)/24*2*math.Pi + float64(t*0.05)
		c, sn := float32(math.Cos(a)), float32(math.Sin(a))
		rl.DrawLine3D(rl.Vector3{X: c * 0.35, Y: y, Z: sn * 0.35}, rl.Vector3{X: c * 1.7, Y: y, Z: sn * 1.7}, verdeA(k*0.18))
	}
	// el borde, con un pulso que lo recorre
	anillo(rl.Vector3{Y: y}, 1.72, rl.MatrixIdentity(), 128, verdeA(k*0.9), 0, 0)
	anillo(rl.Vector3{Y: y - 0.12}, 1.72, rl.MatrixIdentity(), 128, verdeA(k*0.35), 0, 0)
	pa := float64(t * 1.3)
	rl.DrawSphere(rl.Vector3{X: float32(math.Cos(pa)) * 1.72, Y: y, Z: float32(math.Sin(pa)) * 1.72}, 0.05, verdeA(k))
	// la base: un cono de líneas hasta el piso
	for i := 0; i < 12; i++ {
		a := float64(i)/12*2*math.Pi + float64(t*0.08)
		c, sn := float32(math.Cos(a)), float32(math.Sin(a))
		rl.DrawLine3D(rl.Vector3{X: c * 1.72, Y: y - 0.12, Z: sn * 1.72}, rl.Vector3{X: c * 0.5, Y: 0.02, Z: sn * 0.5}, verdeA(k*0.22))
	}
	anillo(rl.Vector3{Y: 0.02}, 0.5, rl.MatrixIdentity(), 48, verdeA(k*0.5), 0, 0)
	// el holograma: una esfera facetada y un cubo que giran sobre la mesa
	hy := y + 0.95 + 0.08*float32(math.Sin(float64(t*1.6)))
	rl.PushMatrix()
	rl.Translatef(0, hy, 0)
	rl.Rotatef(t*25, 0, 1, 0)
	rl.Rotatef(18, 1, 0, 0)
	rl.DrawSphereWires(rl.Vector3{}, 0.42, 4, 7, verdeA(k*0.75))
	rl.Rotatef(-t*60, 0.3, 1, 0.2)
	rl.DrawCubeWires(rl.Vector3{}, 0.36, 0.36, 0.36, verdeA(k*0.6))
	rl.PopMatrix()
	rl.DrawLine3D(rl.Vector3{Y: y}, rl.Vector3{Y: hy - 0.42}, verdeA(k*0.5))
	for i := 0; i < 3; i++ { // ondas que suben del centro
		f := float32(math.Mod(float64(t*0.5+float32(i)/3), 1))
		anillo(rl.Vector3{Y: y + f*0.9}, 0.35+f*0.5, rl.MatrixIdentity(), 40, verdeA(k*0.5*(1-f)), 0, 0)
	}
	// columnas de datos que suben alrededor de la sala
	for i := 0; i < 28; i++ {
		a := float64(i)/28*2*math.Pi + 0.11*float64(i%3)
		r := float32(5.0 + 0.6*float64(i%4))
		x, z := float32(math.Cos(a))*r, float32(math.Sin(a))*r
		vel := 0.6 + 0.35*float32(i%5)
		for j := 0; j < 5; j++ {
			f := float32(math.Mod(float64(t*vel*0.25+float32(j)*0.2+float32(i)*0.137), 1))
			y0 := f * 5.5
			rl.DrawLine3D(rl.Vector3{X: x, Y: y0, Z: z}, rl.Vector3{X: x, Y: y0 + 0.22, Z: z}, verdeA(k*0.55*(1-f)))
		}
	}
	// un aro en el piso bajo cada asiento
	for _, en := range e.Ents {
		if e.mesa[en.M.ID] {
			c := en.Pos
			anillo(rl.Vector3{X: c.X, Y: 0.03, Z: c.Z}, 0.55, rl.MatrixRotateY(t*0.4), 40, colorDe(en.M.Color, uint8(k*110)), 4, 0.7)
			rl.DrawLine3D(rl.Vector3{X: c.X, Y: 0.03, Z: c.Z}, rl.Vector3{X: c.X * 0.6, Y: 0.03, Z: c.Z * 0.6}, verdeA(k*0.25))
		}
	}
	// el asiento de la persona: una silueta holográfica
	if e.hayAsiento {
		c := e.asiento
		brilla := float32(0.45)
		if e.habla == persona {
			brilla = 0.75 + 0.25*float32(math.Sin(float64(t*5)))
		}
		anillo(rl.Vector3{X: c.X, Y: 0.03, Z: c.Z}, 0.55, rl.MatrixRotateY(-t*0.4), 40, verdeA(k*brilla), 4, 0.7)
		rl.DrawCylinderWires(rl.Vector3{X: c.X, Y: 0.05, Z: c.Z}, 0.18, 0.32, 1.05, 8, verdeA(k*brilla*0.8))
		rl.DrawSphereWires(rl.Vector3{X: c.X, Y: 1.38, Z: c.Z}, 0.2, 4, 8, verdeA(k*brilla))
		rl.DrawLine3D(rl.Vector3{X: c.X, Y: 0.03, Z: c.Z}, rl.Vector3{X: c.X * 0.6, Y: 0.03, Z: c.Z * 0.6}, verdeA(k*0.25))
	}
	// quien habla le tira un rayo a la mesa
	var desde *rl.Vector3
	col := verdeMatrix
	if en := e.Entidad(e.habla); en != nil && !en.oculta && e.habla != "" {
		c := en.centro(t)
		desde, col = &c, colorDe(en.M.Color, 255)
	} else if e.habla == persona && e.hayAsiento {
		c := rl.Vector3{X: e.asiento.X, Y: 1.38, Z: e.asiento.Z}
		desde = &c
	}
	if desde != nil {
		a, b := *desde, rl.Vector3{Y: hy}
		prev := a
		for i := 1; i <= 22; i++ {
			f := float32(i) / 22
			q := rl.Vector3Lerp(a, b, f)
			if i < 22 {
				j := float32(0.09) * float32(math.Sin(float64(f*math.Pi)))
				q = rl.Vector3Add(q, rl.Vector3{X: (rand.Float32() - 0.5) * j * 2, Y: (rand.Float32() - 0.5) * j * 2, Z: (rand.Float32() - 0.5) * j * 2})
			}
			c := col
			c.A = uint8(k * (150 + 100*rand.Float32()))
			rl.DrawLine3D(prev, q, c)
			prev = q
		}
	}
}

func (e *Escena) dibujarRayo(ry Rayo) {
	t := e.t
	a, b := ry.de.centro(t), ry.a.centro(t)
	p := clamp01(ry.edad / 1.2)
	fade := clamp01(1 - (ry.edad-1.2)/1.0)
	n := 40
	prev := a
	for i := 1; i <= n; i++ {
		f := float32(i) / float32(n)
		if f > p {
			break
		}
		q := puntoArco(a, b, f)
		// lo recién recorrido brilla más; atrás queda una huella que se apaga
		cerca := clamp01(1 - (p-f)*3)
		c := ry.color
		c.A = uint8(fade * (90 + 165*cerca))
		rl.DrawLine3D(prev, q, c)
		if cerca > 0.2 {
			j := rl.Vector3{X: (rand.Float32() - 0.5) * 0.08, Y: (rand.Float32() - 0.5) * 0.08, Z: (rand.Float32() - 0.5) * 0.08}
			rl.DrawLine3D(rl.Vector3Add(prev, j), rl.Vector3Add(q, j), rl.Color{255, 255, 255, uint8(fade * 200 * cerca)})
		}
		prev = q
	}
}

// rótulo holográfico encima de la entidad: nombre, estado y lo último que hizo
func rotulo(fu, fc *Fuente, en *Entidad, p rl.Vector2, sel bool, t float32) {
	col := colorDe(en.M.Color, 255)
	nom := mayus(en.M.Nombre)
	est := map[string]string{"busy": "WORKING", "idle": "WAITING", "apagado": "OFF", "": "OFF"}[en.M.Estado]
	if est == "" {
		est = mayus(en.M.Estado)
	}
	linea2 := est + " · " + en.M.ModeloTx
	var ult []string
	if en.Ultimo != "" {
		ult = acomodar(fc, en.Ultimo, 360)
		if len(ult) > 2 {
			ult = append(ult[:1], ult[1]+" …")
		}
	}
	w := math32Max(fu.Medir(nom), fc.Medir(linea2))
	for _, l := range ult {
		w = math32Max(w, fc.Medir(l))
	}
	w += 18
	lh := float32(fc.Tam) + 2
	h := 44 + lh*float32(len(ult))
	x, y := p.X-w/2, p.Y-h
	fondo := rl.Color{6, 2, 12, 200}
	if sel {
		fondo = rl.Color{col.R / 5, col.G / 5, col.B / 5, 225}
	}
	chaflan(x, y, w, h, 7, fondo, rl.Color{col.R, col.G, col.B, 200})
	fu.Texto(nom, x+9, y+2, col)
	ec := rl.Color{200, 200, 215, 220}
	if en.M.Estado == "busy" && int(t*3)%2 == 0 {
		ec = col
	}
	fc.Texto(linea2, x+9, y+22, ec)
	for k, l := range ult {
		fc.Texto(l, x+9, y+44+float32(k)*lh, rl.Color{255, 230, 150, 230})
	}
	rl.DrawLineEx(rl.Vector2{X: p.X, Y: y + h}, rl.Vector2{X: p.X, Y: y + h + 10}, 1, rl.Color{col.R, col.G, col.B, 140})
}
