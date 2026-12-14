package main

// El taller por comando (etapa 2): `chimu taller …` desde la consola de un
// agente. Es el mismo taller que ve la persona (una sola cosa viva): cada orden
// pasa por el Chimu abierto, mueve lo mismo que el mouse y queda en el registro
// con el nombre de quien la dio. Si la solapa está cerrada, el motor corre igual,
// sin mostrar nada (y sin dibujar más que lo que se le pide).
//
// Cada orden que cambia algo se contesta cuando el motor ya la hizo: Chimu le
// manda una marca detrás, y la respuesta es lo que pasó entre la orden y la
// marca (lo mismo que dice el registro), con los errores a la vista.

import (
	"encoding/json"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const ayudaTaller = `chimu taller — the shader lab, by command (the same lab the person sees)

  NEW (req005): an environment around the model, on by default, so lit materials have something to reflect
  (metals, wet and polished things): «chimu taller env» (details: chimu taller env --help). The flat ambient
  light switch is now «chimu taller ambient auto|on|off» (it was «env on|off»); «auto», the default, turns it
  off while the environment reaches the material, because jME multiplies the environment by it.
  Photos and sheets carry what they were taken with, and «compare» warns when the environment differs.

  chimu taller [state] [--json]   what is open: project, material, model, lights, camera, defines, knobs, errors
                                  The lab remembers where it was (material, knobs, model, light, camera) in the
                                  project's taller/sesion.json, and goes back there when it opens.
  chimu taller open               start the lab's engine in the background and open the project's module; the
                                  person's screen does not change. Every other command opens it if needed, so this
                                  is only to have it ready. It comes back where it was (taller/sesion.json)
  chimu taller show               «come see»: switches the person's screen to the lab tab and puts your console in
                                  its AGENTS panel, so you both look at the same thing. Use it when the person asks
                                  to be shown something, never just to work (that goes by command, unseen)
  chimu taller invite ROLE        put another role's console in the lab's AGENTS panel (that role is told what is
                                  on screen); it is the same session as always. Example: chimu taller invite shaders
  chimu taller leave [ROLE]       take a console out of the panel (no ROLE: yours); its session goes on as before
  chimu taller close              stop the lab's engine (the session is saved first; «open» brings it back)

  chimu taller modules            the project's jME modules: each folder with a pom.xml or build.gradle that uses
                                  jMonkeyEngine, with its resources folder and jME version. The lab opens the first;
  chimu taller module NAME        open another one. Example: chimu taller module shaders
                                  No module yet? Any folder with this pom.xml is one (its materials go in
                                  src/main/resources/MatDefs, its shaders in src/main/resources/Shaders):
                                    <project xmlns="http://maven.apache.org/POM/4.0.0"><modelVersion>4.0.0</modelVersion>
                                      <groupId>demo</groupId><artifactId>shaders</artifactId><version>0.1</version>
                                      <dependencies><dependency><groupId>org.jmonkeyengine</groupId>
                                        <artifactId>jme3-core</artifactId><version>3.10.0-stable</version></dependency></dependencies>
                                    </project>
                                  The lab never compiles your project: it only reads the pom (jME version) and the assets.
  chimu taller materials          the module's materials: every .j3md (a material definition: knobs + shaders) and
                                  every saved .j3m (a .j3md with its knobs set), relative to the resources folder
  chimu taller material M.j3md|M.j3m   put it on the model. A .j3md opens with its knobs at their defaults; a .j3m
                                  with what it saved. Example: chimu taller material MatDefs/Pared.j3md
                                  jME's own work too: material Common/MatDefs/Light/Lighting.j3md (or PBRLighting.j3md,
                                  Common/MatDefs/Misc/Unshaded.j3md…), to compare against or to start from
  chimu taller material save Materials/Pared.j3m    save what is on as a .j3m, the file the game loads
                                  (assetManager.loadMaterial), relative to the module's resources. It writes every
                                  knob with its value and, for each texture, how it is read, in the .j3m's own words:
                                    ColorMap : Flip WrapRepeat MinTrilinear texturas/ladrillo.png
                                  Flip: the lab loads textures upside down (flipY), like assetManager.loadTexture in
                                  code, because that is how jME's UVs expect a .png/.jpg. A .j3m loads a texture NOT
                                  flipped unless it says Flip, so save writes Flip on every texture the lab shows
                                  flipped: the game then sees exactly what the lab shows. If the state says «not
                                  flipped» for one (a .j3m without Flip, or «knob TEX --flip off»), save leaves it
                                  out. Anisotropy has no word in a .j3m: save says so (set it in code). After saving,
                                  the material on is that .j3m, and the state marks with * the knobs changed since.
  chimu taller rescan             read the project again (new modules, materials, models, images, your .nodo files)
                                  without closing the lab; «modules», «materials» and «models» also rescan first
  chimu taller models [FILTER]    the project's models (.glb, .gltf, .j3o, .obj), filtered by words in the path.
                                  Example: chimu taller models pared
  chimu taller model cube|sphere|plane|cylinder|torus|PATH   put the material on a built-in shape or on a model of
                                  the project (centered, the camera frames its size; it reloads when re-exported).
                                  Example: chimu taller model modelos/pared/pared.glb
  chimu taller model --info       per piece: triangles, the file's material, box in meters, each attribute and its
                                  range (position, normal, tangent and its w sign, UV0, UV1, vertex color), empty nodes
  chimu taller view normal|tangent|bitangent|uv0|uv1|color|color.r|color.g|color.b|wire|off
                                  a check view over the material (it does not touch it)
  chimu taller view tex KNOB      that texture flat, as the shader gets it, with its edge reading around it
  chimu taller view node ID[.OUTPUT]   what comes out of a node of the open graph, big on the model (its small
                                  view, without light): «view node n3» its first output, «view node n4.u» that
                                  one. It follows the graph and the knobs as they change; «view off» goes back
  chimu taller code [vert|frag]   the shader as the GPU gets it: #imports pasted in, the defines that are on and
                                  the GLSL version; to see what a define or an import really does (default: frag)
  chimu taller knob K [VALUE] [--try]   set a knob (no VALUE: its default). Colors as #rrggbb (sRGB).
                                  A comment in the .j3md gives a number its range and step for the slider:
                                    // humedad que sube desde el piso [0..1]      // alto en metros [0..2.5 step 0.05]
                                  A texture knob says if it reads sRGB or linear (-LINEAR in the .j3md); a texture
                                  named like data (normal, rugosidad, ao, mascara, altura…) on an sRGB knob warns.
                                  A knob bound to the game's JSON is saved there, unless --try
  chimu taller knob TEX [PATH] [--wrap repeat|clamp|mirror|U/V] [--filter nearest|linear|trilinear] [--aniso 1-16]
                    [--flip on|off]   how a texture is read (default: jME's, clamp · trilinear). Without PATH it changes
                                  only that; a new PATH keeps it. Same words as a .j3m (WrapRepeat MinTrilinear PATH).
                                  --flip: the image upside down (flipY), on by default like assetManager.loadTexture in
                                  code; a .j3m without «Flip» opens it off. The state says «flipped (Flip)» or «not
                                  flipped»; «material save» writes Flip when it is on, so the .j3m looks the same.
                                  Example: chimu taller knob ColorMap --flip off
  chimu taller light studio|dark|lamp|torch|sun [--yaw D --pitch D] [--color #rrggbb] [--intensity F]
                                  [--at X Y Z] [--follow model|camera] [--ambient auto|on|off]
                                  The test lights: studio (white, from above and to the side), dark (almost
                                  black), lamp (from the camera, like a helmet lamp), torch (a warm point light that
                                  flickers with g_Time) and sun (with the sky's ambient). Naming a light, even the
                                  one already on, puts it back as it comes: direction, color and strength. Without
                                  a name, the options adjust the light that is on:
                                    --yaw/--pitch   where the main light comes from, in degrees (pitch 5: grazing)
                                    --color         its color; --intensity scales it (0: off; raising it again
                                                    brings the color back)
                                    --at X Y Z      puts a point light (the torch) there; --follow camera turns the
                                                    light with the view (model: it stays with the model)
                                    --ambient       see «chimu taller ambient» below
                                  Example: chimu taller light sun --pitch 5 --intensity 2
                                  In the view, Ctrl+drag moves the light. The state lists every light and how many
                                  reach the material. Each light brings its environment (below): studio → studio,
                                  sun → day, dark, lamp and torch → night.
  chimu taller env [NAME|PATH|off|auto] [--intensity N] [--yaw DEG] [--show on|off] [--reset]     (new, req005)
                                  the environment: what is around the model, for the material to reflect (without
                                  one a metal is black). On by default: the one the light brings. Built-in: studio,
                                  day, overcast, sunset, interior, night; or an equirectangular .hdr/.png/.jpg of the
                                  project. «env» alone lists them; --intensity 0-8 (default 1); --yaw turns it
                                  (degrees, default 0); --show off hides it from the background (it still lights);
                                  «env off» is the lab without it. The state says if it reaches the material.
                                  Example: chimu taller env overcast --yaw 90 · all the detail: chimu taller env --help
  chimu taller ambient auto|on|off   the flat ambient light that each light brings (studio × 0.26, sun × 0.5, torch
                                  × 0.03…). jME multiplies the environment's light by it, so «auto» (the default)
                                  turns it off while the environment reaches the material (PBRLighting, Surface) and
                                  on when it does not (Lighting.j3md, a hand-written shader that does not read the
                                  probe). on / off: always. It stays when the light changes; the state warns when
                                  it is lowering the environment and by how much. Also «light --ambient auto|on|off».
                                  (Before req005, «env on|off» / «light --env on|off» was this switch.)
  chimu taller bloom on|off       the glow filter (what makes Glow shine), as the game sets it if its code has one
                                  (intensity and mode are read from it). Example: chimu taller bloom off
  chimu taller rotate on|off      turn the model by itself (a camera you set stops it)
  chimu taller camera YAW PITCH [DIST] [--at X Y Z] [--ortho|--persp]   degrees and meters; --at is the point it
                                  looks at, in the model file's meters. A camera you set stops the rotation.
  chimu taller camera front|back|left|right|top [DIST]    quick views · camera save NAME · camera NAME ·
                                  camera rm NAME (forget a saved one). Example: chimu taller camera rm prueba_env
                                  In the view: drag turns, the wheel zooms, the middle button moves the point.
  chimu taller bind [on|off]      bind the material's knobs to the game's JSON (the proposed one). Bindings live in
                                  <project>/taller/ligas.json (it travels with the game; you can write it too):
                                    {"ligas": [{"material": "MatDefs/Gema.j3md", "archivo": "arte/gemas.json",
                                      "grupo": "gemas",  (the variants: ruby, gold…; "" if none)
                                      "objeto": "",      (no group: the object with the keys; "" = the root)
                                      "params": {"Color": "color", "Brillo": "brillo"}}]}   (knob → key)
  chimu taller variant V          with a bound JSON that has variants (gems: ruby, gold…), take that one's values.
                                  Example: chimu taller variant esmeralda
  chimu taller photo FILE.png [--size WxH] [--time SECONDS]
                                  what the lab shows right now (the same frame the person sees); --size draws it at
                                  that size (then the view goes back), --time freezes the shaders' g_Time for it, so
                                  two photos are comparable. The PNG carries what it was taken with (material,
                                  model, light, environment); «compare» warns when the environment or light differ

Node graphs (a material made of nodes, like Unity's Shader Graph; the game gets a plain .j3md):
  chimu taller nodes              the palette: every node type, its inputs and outputs, what it does
  chimu taller graphs             the graphs of the module (MatDefs/*.graph.json) and Chimu's examples
  chimu taller graph new NAME [--surface]   a new graph with only its output node (Output; --surface: Surface).
                                  Example: chimu taller graph new Muro --surface
  chimu taller graph open NAME    open a graph of the module or an example (an example opens as a new, unsaved one)
  Two outputs, one per graph:
    Output    the material shines by itself, no light (a gem, a hologram): color, alpha, glow
    Surface   the lights light it, the same light as jME's PBRLighting (a wall, a floor, metal): color (albedo),
              normal (tangent space, from a Normal map), roughness, metallic, occlusion, emission, alpha, glow.
              It takes jME's lights (LightMode SinglePassAndImageBased); «chimu taller light» shows which reach it.
    «graph new Muro --surface» starts with Surface; «node add surface» in a graph with Output swaps it in its
    place (and «node add output» back): the wires to inputs both have stay, the others are said.
  chimu taller graph from MatDefs/X.j3md [NAME]   a hand-written material as ONE node of a new graph (NAME:
                                  XGrafo): its knobs, vertex code, defines and Glow; then wire nodes around it
  chimu taller graph              the open graph: its nodes, values, wires (← from) and knobs
  chimu taller node add TYPE [--knob NAME] [--name "NAME"] [--at X Y]   prints its id (n2, n3…); it lands in a
                                  free spot. Example: chimu taller node add mix --name "Humedad de la base"
  chimu taller node name ID "NAME"   what that node is in this graph (no NAME: without it). It shows in the
                                  editor («Humedad de la base · Mix»), in «chimu taller graph» and in the code
  chimu taller wire n2.result n5.a                        (a bare node: its first output / first free input)
  chimu taller unwire n5.a        take out the wire that goes into that input
  chimu taller node rm ID         take a node out (and its wires)
  chimu taller node set ID INPUT VALUE   the value of an input with no wire, or of a param. Example:
                                  chimu taller node set n4 speed 2.5 · chimu taller node set n2 value #d850f0
  chimu taller node knob ID NAME  that node's params become a knob of the material, called NAME (what the person
                                  and the game move); without NAME it stops being a knob
  chimu taller node move ID X Y   its place in the editor (only how it looks)
  chimu taller node code ID [--file F | --reset]          see or replace a node's own GLSL code
                                  (in the tab, «SAVE AS NEW NODE» turns that code into a node of the project)
  Your own nodes: a node type is a text file; the project's go in <project>/taller/nodos/NAME.nodo (NAME is
  its type for «node add»). They show in «chimu taller nodes» with their file, next to Chimu's, and are made
  the same way. After writing or changing one: «chimu taller rescan» (the open graph is regenerated). Format:
      name: Wet                        what the palette shows
      about: Darkens and smooths a porous surface.   one line: what it does
      group: Water                     its group in the palette
      in float wet = 0.8               an input: float, vec2, vec3 or vec4, its name, its value with no wire
                                       (a value can be UV, NORMAL, VIEW, POSITION or TIME)
      param float darken = 0.6         a knob of the material (float, color or texture)
      out vec3 color                   an output
      global                           optional: functions and constants, written once per node type
      float hash(vec2 p) { … }
      code                             the body: reads the inputs and params, writes every output
      color = …;
      param texture image linear       a texture of data (a normal map, a height): read linear, not sRGB
  In the code: TIME (seconds), UV, NORMAL and VIEW (normalized, world), POSITION (world). Chimu's own nodes,
  as examples: «chimu taller node code ID» on any node of the graph shows its code.
  Your own nodes as GLSL functions: a file <module resources>/Nodos/NAME.glsllib; each function with a
  «// node: NAME» line above it is a node (its params are its sockets). The same file is #import-ed by
  hand-written shaders, so one function serves both. Read live: change the file and the graph recompiles.
      // node: Mojar                   the node's name (or «// nodo:»)
      // group: Agua                   optional: its group in the palette (default: Mine)
      // Darkens and smooths a porous surface.        the lines after: what it does
      void mojar(
          in  vec3  color,             // the dry color = 0.6 0.35 0.25
          in  float altura,            // 0 = the deepest [0..1] = 1
          in  float mojado,            // how wet [0..1] = 0.8 · knob
          in  sampler2D alturas,       // the height map · linear
          out vec3  colorMojado,
          out float pelicula           // where water stayed
      ) { … }
    Per param, its comment: what it is; «[a..b]» its range (the slider); «= VALUE» its value with no wire (the
    last «=»; UV, NORMAL, VIEW, POSITION or TIME also work); «· knob» it becomes a knob of the material when
    nothing is wired to it; «· linear» a texture of data. in: float, int, bool, vec2/3/4, sampler2D,
    samplerCube; out: the outputs. A function that returns a value adds an output «result».
    A sampler2D input takes a Texture node's «map» output (or becomes a texture knob if nothing is wired).
  chimu taller nodes --mine       only the project's own nodes, in detail: file:line, sockets, notes, values
  chimu taller node new NAME [--group G]   a new function node from a template, in Nodos/G.glsllib (or
                                  NAME.glsllib); prints file:line. Example: chimu taller node new Mojar --group Agua
  chimu taller node check NAME    compiles that node alone (the material is untouched): «it compiles» or the
                                  error at file:line in its own file
  chimu taller node show NAME [OUTPUT] [--force]   a small graph to see one node: it, knobs for its inputs, and
                                  OUTPUT (or its first) to the color. Unsaved; --force if the open graph has changes
  If a node's file changes and a wire's socket is gone, the wire stays but is not used: «chimu taller graph»
  and the state say WARNING with which.
  The model's data, as nodes of the group Inputs (the vertex shader passes them only to the graphs):
    Vertex color (rgb, alpha, r, g, b) · UV2 (uv, u, v) · Tangent (tangent, side: −1 where the texture is
    mirrored) · Normal map (normal, for Surface; directX 1 for a DirectX map, as jME's NormalType −1) ·
    Object (position and normal in the model's own space) · Camera (dist in meters, screen 0..1, front 1/0) ·
    World (height: the world's Y, up: 1 a floor, 0 a wall, −1 a ceiling, position, normal).
    If the graph uses tangents, vertex color or a second UV and the model shown has none, it says WARNING
    («the graph uses vertex colors (n2) and sphere does not have them») instead of showing black.
    Output treats what it gets as a color (0.5 shows as sRGB 0.73); «view color.r» shows the raw number.
  chimu taller graph code         the shader the graph generates right now: the live one, kept in the lab's own
                                  folder, not in the game; it changes with every node, wire or value
  chimu taller graph save         write it into the game: MatDefs/NAME.graph.json (the graph), NAME.j3md and
                                  Shaders/NAME.vert, NAME.frag and NAMEGlow.frag in the module. Until then nothing of
                                  the game changes
  A graph is a file: <module resources>/MatDefs/NAME.graph.json (next to its .j3md). You can also write one and
  «graph open NAME». «chimu taller graphs» also lists Chimu's examples (Holograma, GemaQueLate). The format:
    {"name": "GemaQueLate",
     "nodes": [{"id": "n1", "type": "output", "x": 740, "y": 230},
               {"id": "n2", "type": "color", "x": 20, "y": 20, "knob": "Tinte", "values": {"value": "#d850f0"}},
               {"id": "n3", "type": "code", "x": 260, "y": 40, "code": "result = a * t;"}],   (code: its own GLSL)
     "wires": [{"from": "n2.rgb", "to": "n1.color"}]}
    "type" is a node type (chimu taller nodes); "knob" names the material's knob for a node with params; "values"
    are the inputs with no wire and the params; x, y are its place in the editor.
  Every change regenerates the shader and recompiles it at once; an error names its node.

  chimu taller variants K V1 V2 [V3…] [--dir DIR]   one photo per value of knob K (the knob goes back),
                                  and an opciones.json ready for «chimu elegir» (run that in the background)
  chimu taller sheet [K V1 V2 …] [--vs REV] [--shapes [cube sphere …]] [--out F.png] [--cell WxH] [--time T]
                                  ONE image to compare, to look at: a column per value of knob K (or REV and
                                  now), a row per shape (or the model shown); same camera, light and time in
                                  every cell, and under each one its ΔE against the first column. Prints the
                                  numbers too. Everything goes back as it was (the environment too). Its header says
                                  the material, light, model and environment. Default: taller-hojas/….png
  chimu taller vs REV | off       show the material with the files as they were in commit REV (HEAD~1, a hash,
                                  a tag): shaders, .j3md, .j3m, textures and models of the module that changed
                                  since; the knobs stay as now. The view says THEN while it lasts; off goes back
  chimu taller measure FILE.png [X Y W H]           the mean color of a zone (#rrggbb and L*), its brightest
                                  pixel and how much is clipped; the zone in fractions 0–1 or pixels (default: all).
                                  Example: chimu taller measure foto.png 0.4 0.4 0.2 0.2
  chimu taller compare A.png B.png [X Y W H]        ΔE between the zones' mean colors, and how many pixels changed;
                                  with two lab photos, a WARNING if they were taken with a different environment or light
                                  Example: chimu taller compare antes.png despues.png 0.25 0.25 0.5 0.5

Each order that changes something answers when the engine has done it, with what happened
(the same lines the lab's log shows). An error (a shader that does not compile, a knob that
does not exist) makes the command fail, with the file and line when there is one.`

var talSubordenes = map[string]string{
	"": "estado", "estado": "estado", "state": "estado", "status": "estado",
	"abrir": "abrir", "open": "abrir", "mostrar": "mostrar", "show": "mostrar", "cerrar": "cerrar", "close": "cerrar",
	"modulos": "modulos", "modules": "modulos", "modulo": "modulo", "module": "modulo",
	"materiales": "materiales", "materials": "materiales", "material": "material",
	"modelos": "modelos", "models": "modelos", "modelo": "modelo", "model": "modelo",
	"perilla": "perilla", "knob": "perilla", "param": "perilla", "perillas": "estado", "knobs": "estado",
	"luz": "luz", "light": "luz", "bloom": "bloom", "girar": "girar", "rotate": "girar",
	"camara": "camara", "camera": "camara", "ligar": "ligar", "bind": "ligar", "variante": "variante", "variant": "variante",
	"grafo": "grafo", "graph": "grafo", "grafos": "grafos", "graphs": "grafos", "nodos": "nodos", "nodes": "nodos",
	"nodo": "nodo", "node": "nodo", "cable": "cable", "wire": "cable", "soltar": "soltar", "unwire": "soltar",
	"codigo": "codigo", "code": "codigo", "vista": "vista", "view": "vista", "releer": "releer", "rescan": "releer",
	"env": "entorno", "entorno": "entorno", "environment": "entorno", "ambient": "ambiente", "ambiente": "ambiente", "vs": "vs", "versus": "vs",
	"foto": "foto", "photo": "foto", "invitar": "invitar", "invite": "invitar", "sacar": "sacar", "leave": "sacar", "uninvite": "sacar",
}

var talLucesCLI = map[string]string{"studio": "estudio", "estudio": "estudio", "dark": "oscuro", "oscuro": "oscuro", "lamp": "lampara",
	"lampara": "lampara", "torch": "antorcha", "antorcha": "antorcha", "sun": "sol", "sol": "sol"}

var talModelosCLI = map[string]string{"cube": "cubo", "cubo": "cubo", "sphere": "esfera", "esfera": "esfera", "plane": "plano", "plano": "plano",
	"cylinder": "cilindro", "cilindro": "cilindro", "torus": "toro", "toro": "toro"}

func siNo(s string) (bool, bool) {
	switch strings.ToLower(s) {
	case "si", "sí", "on", "yes", "true", "1":
		return true, true
	case "no", "off", "false", "0":
		return false, true
	}
	return false, false
}

type pendienteTaller struct {
	fin    chan string
	desde  int // t.nReg cuando llegó la orden: la respuesta son las líneas del registro desde ahí
	envios int // t.envios cuando se pidió la marca: si después se mandó algo más, se pide otra
	foto   string
	cuando time.Time
	fotoW  int  // la foto pidió otro tamaño: después vuelve el de la vista
	fotoT  bool // la foto fijó el tiempo: después corre de nuevo
}

// yo: quién hace lo que se anota (la persona, o el agente que dio la orden).
func (t *Taller) yo() string {
	if t.actor != "" {
		return t.actor
	}
	return "you"
}

func (a *App) actorDe(quien string) string {
	if quien == "" {
		return "terminal"
	}
	n, _ := a.nombreDe(quien)
	return n
}

// ordenTaller: `chimu taller …`, en el hilo principal.
func (a *App) ordenTaller(o orden) string {
	if a.casa || a.conf == nil {
		return "error: open a project first: the lab works on the project's jME game"
	}
	args := o.Args
	comoJSON := false
	for i := 0; i < len(args); i++ {
		if args[i] == "--json" {
			comoJSON = true
			args = append(args[:i:i], args[i+1:]...)
			i--
		}
	}
	sub, arg := "", ""
	if len(args) > 0 {
		sub = strings.ToLower(args[0])
	}
	if len(args) > 1 {
		arg = args[1]
	}
	que, ok := talSubordenes[sub]
	if !ok {
		return "error: unknown «chimu taller " + sub + "» (chimu taller --help)"
	}
	actor := a.actorDe(o.Quien)
	vivo := a.tal != nil && a.tal.estado != "terminado" && a.tal.estado != "error"
	switch que {
	case "estado":
		if !vivo {
			if comoJSON {
				return `{"abierto": false}`
			}
			return "lab: closed. «chimu taller open» starts it in the background; «chimu taller show» opens it on the person's screen."
		}
		if comoJSON {
			return a.estadoTallerJSON()
		}
		return a.estadoTaller()
	case "cerrar":
		if a.tal == nil {
			return "The lab was not open."
		}
		a.cerrarTaller()
		return "Lab closed (engine stopped)."
	case "modulos", "materiales", "modelos", "grafos", "nodos":
		if !vivo {
			a.arrancarTaller(false, actor)
		} else if que != "grafos" && que != "nodos" {
			a.tal.releerProyecto() // req003: lo que se agregó mientras el taller estaba abierto
		} else if que == "nodos" {
			a.tal.gr.tipos = nil // un .nodo recién escrito o cambiado
		}
		return a.listaTaller(que, strings.Join(args[1:], " "))
	case "releer":
		if !vivo {
			a.arrancarTaller(false, actor)
			return "The lab started and read the project."
		}
		antes := len(a.tal.mats)
		a.tal.releerProyecto()
		a.tal.gr.tipos = nil // los .nodo del proyecto, también
		a.regenerar(false)   // si hay un grafo abierto, con los nodos como están ahora
		a.tal.anotar(actor + ": rescanned the project")
		return fmt.Sprintf("Rescanned: %d modules · %d materials in %s (before: %d) · models and images are read again when listed.",
			len(a.tal.mods), len(a.tal.mats), a.tal.mod.Nombre, antes)
	}
	// lo que cambia algo: con el motor andando (si no, se lo arranca sin mostrarlo)
	if !vivo {
		a.arrancarTaller(que == "mostrar", actor)
	}
	t := a.tal
	if t == nil || t.estado == "error" {
		return "error: the lab's engine could not start" + talMsg(t)
	}
	desde := t.nReg
	if !vivo {
		desde = 0 // la respuesta también cuenta cómo arrancó
	}
	t.actor = actor
	defer func() { t.actor = "" }()
	foto := ""
	var fotoW, fotoH int
	var fotoT *float64
	switch que {
	case "grafo", "nodo", "cable", "soltar":
		r, esperar := a.ordenGrafo(que, args, o)
		if !esperar {
			return r
		}
	case "abrir":
	case "mostrar":
		if !a.vistaTal {
			a.abrirTaller()
			t.anotar(actor + " showed the lab")
		}
		if a.terms[o.Quien] != nil { // «vamos al taller»: el que lo muestra queda en la solapa, con su consola
			a.invitarAlTaller(o.Quien, false)
		}
	case "invitar":
		id := strings.ToLower(arg)
		for _, x := range a.orden {
			if n, _ := a.nombreDe(x); strings.EqualFold(n, arg) {
				id = x
			}
		}
		if err := a.invitarAlTaller(id, true); err != nil {
			return "error: " + err.Error()
		}
	case "sacar":
		id := strings.ToLower(arg)
		if arg == "" && o.Quien != "" {
			id = o.Quien
		}
		a.sacarDelTaller(id)
	case "modulo":
		var m *ModuloJME
		for i := range t.mods {
			if t.mods[i].Nombre == arg || filepath.Base(t.mods[i].Dir) == arg {
				m = &t.mods[i]
			}
		}
		if m == nil {
			return "error: no module «" + arg + "» (chimu taller modules)"
		}
		mostrar := a.vistaTal
		a.tallerModulo(*m)
		if !mostrar && a.vistaTal { // cambiar de módulo no le cambia la pantalla a la persona
			a.vistaTal = false
		}
		t = a.tal
		desde = 0
		t.actor = actor
	case "material":
		if arg == "" {
			return "error: which material? (chimu taller materials)"
		}
		if strings.EqualFold(arg, "save") || strings.EqualFold(arg, "guardar") {
			if len(args) < 3 {
				return "error: material save PATH.j3m (relative to the module's resources, like Materials/Pared.j3m)"
			}
			if _, err := a.guardarJ3m(args[2]); err != nil {
				return "error: " + err.Error()
			}
			break
		}
		mt := ""
		t.releerProyecto() // un .j3m o un .j3md recién escrito
		for _, x := range t.mats {
			if x == arg || strings.EqualFold(nombreMaterial(x), arg) || strings.EqualFold(strings.TrimSuffix(filepath.Base(x), ".j3md"), arg) ||
				strings.EqualFold(strings.TrimSuffix(filepath.Base(x), ".j3m"), arg) && strings.HasSuffix(x, ".j3m") && !strings.HasSuffix(arg, ".j3md") {
				mt = x
			}
		}
		for _, x := range t.mats { // el nombre exacto gana (Pared.j3m y Pared.j3md)
			if strings.EqualFold(filepath.Base(x), arg) || x == arg {
				mt = x
			}
		}
		if mt == "" && (strings.HasSuffix(arg, ".j3md") || strings.HasSuffix(arg, ".j3m")) {
			mt = arg // uno de jME (Common/MatDefs/…) u otro que el motor sepa encontrar
		}
		if mt == "" {
			return "error: no material «" + arg + "» (chimu taller materials)"
		}
		if mt == t.material {
			t.anotar(actor + ": material → " + nombreMaterial(mt) + " (it was already)")
		}
		a.tallerMaterial(mt)
	case "modelo":
		if arg == "--info" || arg == "info" {
			t.extra = nil
			t.enviar(map[string]any{"cmd": "info"})
			break
		}
		if arg == "" {
			return "error: which model? cube, sphere, plane, cylinder, torus or a path (chimu taller models)"
		}
		m := arg
		if p, ok := talModelosCLI[strings.ToLower(arg)]; ok {
			m = p
		}
		a.tallerModelo(m)
	case "perilla":
		p := t.perilla(arg)
		if p == nil {
			return "error: the material has no knob «" + arg + "» (chimu taller state)"
		}
		var vs []string
		probar := false
		op := map[string]string{} // --wrap, --filter, --aniso: cómo se lee una textura
		for i := 2; i < len(args); i++ {
			x := args[i]
			switch {
			case x == "--try" || x == "--probar":
				probar = true
			case x == "--wrap" || x == "--filter" || x == "--aniso" || x == "--flip":
				if i+1 >= len(args) {
					return "error: " + x + " needs a value (chimu taller --help)"
				}
				op[x], i = args[i+1], i+1
			default:
				vs = append(vs, x)
			}
		}
		v := strings.Join(vs, " ")
		if len(vs) == 0 {
			v = p.Def
		}
		if p.Tipo == "Texture2D" {
			l := leerLectura(p.V) // la textura nueva se lee como la anterior, salvo lo que se pida
			if len(vs) > 0 {
				if n := leerLectura(v); n.Valor() != n.Ruta { // vino con sus palabras (WrapRepeat …)
					l = n
				} else {
					l.Ruta = n.Ruta
				}
			} else if len(op) == 0 {
				l = leerLectura(p.Def)
			}
			if err := l.conOpciones(op["--wrap"], op["--filter"], op["--aniso"], op["--flip"]); err != nil {
				return "error: " + err.Error()
			}
			if l.Ruta == "" && len(op) > 0 {
				return "error: «" + p.K + "» has no texture yet: give its path too"
			}
			v = l.Valor()
		} else if len(op) > 0 {
			return "error: --wrap, --filter, --aniso and --flip are for texture knobs"
		}
		if probar { // a prueba: no se guarda en el JSON ligado
			t.noGuardar = true
			defer func() { t.noGuardar = false }()
		}
		if p.Tipo == "Vector4" && p.Texto == "Color" && strings.HasPrefix(v, "#") && len(v) == 7 {
			v += "ff"
		}
		a.tallerParam(p.K, v, true)
		if p.fijo { // fuera del rango que declara el .j3md: se pone igual, con aviso
			for _, x := range strings.Fields(v) {
				if f, err := strconv.ParseFloat(x, 64); err == nil && (f < p.lo || f > p.hi) {
					t.anotar(fmt.Sprintf("WARNING %s %s is outside its declared range [%g..%g]", p.K, x, p.lo, p.hi))
					break
				}
			}
		}
	case "entorno":
		eo, err := t.ordenEntorno(args[1:])
		if err != nil {
			return "error: " + err.Error()
		}
		if eo == nil { // sin nada: la lista y el puesto
			return t.listaEntornos()
		}
		t.envActor = actor
		t.enviar(eo)
	case "luz", "ambiente":
		opc := args[1:]
		if que == "ambiente" {
			opc = []string{"--ambient", arg}
		} else if arg != "" && !strings.HasPrefix(arg, "--") {
			l, ok := talLucesCLI[strings.ToLower(arg)]
			if !ok {
				return "error: light is studio, dark, lamp, torch or sun (then options: chimu taller --help)"
			}
			a.tallerLuz(l) // nombrar la luz la pone como viene, aunque ya estuviera (sin nombre se ajusta la que está)
			opc = args[2:]
		}
		if len(opc) == 0 && arg == "" {
			if que == "ambiente" {
				return "error: ambient auto|on|off (auto: off while the environment reaches the material)"
			}
			return "error: light studio|dark|lamp|torch|sun [--yaw D --pitch D --color #rrggbb --intensity F --at X Y Z --follow model|camera --ambient auto|on|off]"
		}
		if len(opc) > 0 {
			aj, err := ajusteDeLuz(opc)
			if err != nil {
				return "error: " + err.Error()
			}
			if t.luzAj == nil {
				t.luzAj = map[string]any{}
			}
			o := map[string]any{"cmd": "luz_ajuste"}
			for k, v := range aj {
				o[k] = v
				if k != "ambiente" { // la ambiente no es de la luz: queda al cambiar de luz (va aparte en la sesión)
					t.luzAj[k] = v
				}
			}
			t.enviar(o)
			if que == "ambiente" {
				t.anotar(actor + ": ambient light → " + arg)
			} else {
				t.anotar(actor + ": light → " + strings.Join(opc, " "))
			}
		}
	case "bloom":
		si, ok := siNo(arg)
		if !ok {
			return "error: bloom on or off"
		}
		a.tallerBloom(si)
	case "girar":
		si, ok := siNo(arg)
		if !ok {
			return "error: rotate on or off"
		}
		a.tallerGirar(si)
		t.anotar(fmt.Sprintf("%s: rotate %s", actor, map[bool]string{true: "on", false: "off"}[si]))
	case "camara":
		if _, err := a.ordenCamara(args[1:]); err != nil {
			return "error: " + err.Error()
		}
	case "codigo":
		cual := strings.ToLower(arg)
		if cual == "" {
			cual = "frag"
		}
		if cual != "frag" && cual != "vert" && cual != "fragment" && cual != "vertex" {
			return "error: code [vert|frag]"
		}
		t.extra = nil
		t.enviar(map[string]any{"cmd": "codigo", "cual": cual})
	case "vista":
		m := strings.ToLower(arg)
		if m == "" {
			return "error: view normal|tangent|bitangent|uv0|uv1|color|color.r|color.g|color.b|wire|tex KNOB|node ID[.OUTPUT]|off"
		}
		if m == "node" || m == "nodo" {
			if len(args) < 3 {
				return "error: view node ID[.OUTPUT] (chimu taller graph lists them)"
			}
			if err := a.mandarVerNodo(args[2]); err != nil {
				return "error: " + err.Error()
			}
			t.anotar(actor + ": view → node " + t.verNodo)
			break
		}
		o := map[string]any{"cmd": "vista", "modo": m}
		if m == "tex" {
			if len(args) < 3 || t.perilla(args[2]) == nil || t.perilla(args[2]).Tipo != "Texture2D" {
				return "error: view tex KNOB (a texture knob of the material: chimu taller state)"
			}
			o["k"] = t.perilla(args[2]).K
		}
		t.enviar(o)
		t.anotar(actor + ": view → " + strings.Join(args[1:], " "))
	case "ligar":
		si := true
		if arg != "" {
			var ok bool
			if si, ok = siNo(arg); !ok {
				return "error: bind on or off"
			}
		}
		if !si {
			if t.lg.liga == nil {
				return "error: the material is not bound to a JSON"
			}
			a.desligar()
		} else {
			if t.lg.liga != nil {
				return "error: already bound to " + t.lg.liga.Archivo
			}
			if len(t.lg.prop) == 0 {
				return "error: no JSON of the game matches this material's knobs"
			}
			a.ligar(t.lg.prop[0])
		}
	case "variante":
		if t.lg.liga == nil || t.lg.liga.Grupo == "" {
			return "error: the material is not bound to a JSON with variants"
		}
		esta := false
		for _, v := range t.lg.variantes {
			esta = esta || v == arg
		}
		if !esta {
			return "error: no variant «" + arg + "»: " + strings.Join(t.lg.variantes, ", ")
		}
		a.elegirVariante(arg, false)
	case "vs":
		if r := a.ordenVs(arg, actor); r != "" {
			return r
		}
	case "foto":
		if arg == "" || !strings.HasSuffix(strings.ToLower(arg), ".png") {
			return "error: photo FILE.png [--size WxH] [--time SECONDS]"
		}
		foto = arg
		if !filepath.IsAbs(foto) {
			foto = filepath.Join(o.Cwd, foto)
		}
		for i := 2; i < len(args); i++ {
			switch args[i] {
			case "--size":
				if i+1 >= len(args) {
					return "error: --size WxH, like 1280x720"
				}
				w, h, err := tamFoto(args[i+1])
				if err != nil {
					return "error: " + err.Error()
				}
				fotoW, fotoH, i = w, h, i+1
			case "--time":
				if i+1 >= len(args) {
					return "error: --time SECONDS (the shaders' g_Time, frozen for the photo)"
				}
				f, err := strconv.ParseFloat(args[i+1], 64)
				if err != nil {
					return "error: --time SECONDS"
				}
				fotoT, i = &f, i+1
			default:
				return "error: photo FILE.png [--size WxH] [--time SECONDS]"
			}
		}
		if fotoW > 0 {
			t.enviar(map[string]any{"cmd": "tam", "ancho": fotoW, "alto": fotoH})
		}
		if fotoT != nil {
			t.enviar(map[string]any{"cmd": "tiempo", "t": *fotoT})
		}
	}
	a.esperarMotor(o.fin, desde, foto)
	if p := t.pend[t.nMarca]; p != nil && (fotoW > 0 || fotoT != nil) {
		p.fotoW, p.fotoT = fotoW, fotoT != nil
	}
	return esperarMarca
}

func talMsg(t *Taller) string {
	if t != nil && t.msg != "" {
		return ": " + t.msg
	}
	return ""
}

// esperarMotor: pide una marca; la respuesta sale cuando el motor la contesta.
func (a *App) esperarMotor(fin chan string, desde int, foto string) {
	t := a.tal
	if t.pend == nil {
		t.pend = map[int64]*pendienteTaller{}
	}
	t.nMarca++
	t.pend[t.nMarca] = &pendienteTaller{fin: fin, desde: desde, foto: foto, cuando: time.Now()}
	t.enviar(map[string]any{"cmd": "marca", "id": t.nMarca})
	t.pend[t.nMarca].envios = t.envios
}

// marcaTaller: el motor ya hizo todo lo anterior a la marca.
func (a *App) marcaTaller(t *Taller, id int64) {
	p := t.pend[id]
	if p == nil {
		return
	}
	defer a.guardarSesionYa() // la orden ya está hecha: queda en la sesión antes de contestar
	delete(t.pend, id)
	if t.envios != p.envios { // después de la orden se mandó algo más (las perillas de un JSON): otra vuelta
		t.nMarca++
		t.pend[t.nMarca] = p
		t.enviar(map[string]any{"cmd": "marca", "id": t.nMarca})
		p.envios = t.envios
		return
	}
	lineas := t.lineasDesde(p.desde)
	if len(t.extra) > 0 { // lo que el motor contestó (info del modelo, el shader compilado)
		lineas = append(lineas, t.extra...)
		t.extra = nil
	}
	if p.foto != "" {
		if w, h, err := t.guardarFoto(p.foto); err != nil {
			lineas = append(lineas, "ERROR photo: "+err.Error())
		} else {
			lineas = append(lineas, fmt.Sprintf("photo: %s (%d×%d)", p.foto, w, h))
		}
		if p.fotoW > 0 { // vuelve al tamaño de la vista
			w, h := t.pedW, t.pedH
			if w <= 0 {
				w, h = t.texW, t.texH
			}
			if w > 0 {
				t.enviar(map[string]any{"cmd": "tam", "ancho": w, "alto": h})
			}
		}
		if p.fotoT {
			t.enviar(map[string]any{"cmd": "tiempo", "t": nil})
		}
	}
	p.fin <- respuestaTaller(lineas, t)
}

func respuestaTaller(lineas []string, t *Taller) string {
	var errs []string
	for _, l := range lineas {
		if strings.HasPrefix(l, "ERROR") {
			errs = append(errs, l)
		}
	}
	cuerpo := strings.Join(lineas, "\n")
	if cuerpo == "" {
		cuerpo = "(nothing changed)"
	}
	if len(errs) > 0 {
		s := "error: " + strings.TrimPrefix(errs[len(errs)-1], "ERROR ")
		if t.codigo != "" {
			s += "\n  › " + t.codigo
		}
		return s + "\n" + cuerpo
	}
	return cuerpo
}

// lineasDesde: lo que se anotó en el registro desde la orden (sin la hora).
func (t *Taller) lineasDesde(desde int) []string {
	n := t.nReg - desde
	if n > len(t.registro) {
		n = len(t.registro)
	}
	var out []string
	for _, l := range t.registro[len(t.registro)-n:] {
		if i := strings.Index(l, "  "); i >= 0 {
			l = l[i+2:]
		}
		out = append(out, l)
	}
	return out
}

// vencerEsperas: si el motor se fue o no contesta, a quien espera se le dice.
func (a *App) vencerEsperas(t *Taller, motivo string) {
	for id, p := range t.pend {
		if motivo != "" || time.Since(p.cuando) > 45*time.Second {
			m := motivo
			if m == "" {
				m = "the lab's engine did not answer in 45 s"
			}
			p.fin <- "error: " + m + "\n" + strings.Join(t.lineasDesde(p.desde), "\n")
			delete(t.pend, id)
		}
	}
}

// guardarFoto: el último cuadro de la memoria compartida, a PNG (dado vuelta: viene de abajo hacia arriba).
func (t *Taller) guardarFoto(ruta string) (int, int, error) {
	if t.mem == nil {
		return 0, 0, fmt.Errorf("the engine has not drawn anything yet")
	}
	le := func(o int) uint32 {
		return uint32(t.mem[o]) | uint32(t.mem[o+1])<<8 | uint32(t.mem[o+2])<<16 | uint32(t.mem[o+3])<<24
	}
	slot, w, h := int(le(16)), int(le(20)), int(le(24))
	if w <= 0 || h <= 0 || w > talAnchoMax || h > talAltoMax {
		return 0, 0, fmt.Errorf("no frame")
	}
	base := talCabecera + slot*talTamSlot
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	fila := w * 4
	for y := 0; y < h; y++ {
		copy(img.Pix[y*fila:(y+1)*fila], t.mem[base+(h-1-y)*fila:base+(h-y)*fila])
	}
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255 // el alfa del cuadro no es transparencia: es lo que dejó el shader
	}
	os.MkdirAll(filepath.Dir(ruta), 0o755)
	b, err := pngConNota(img, t.notaFoto()) // con qué se sacó (req005: compare avisa si el entorno no es el mismo)
	if err != nil {
		return 0, 0, err
	}
	return w, h, os.WriteFile(ruta, b, 0o644)
}

// ---------- estado y listas ----------

func (a *App) estadoTaller() string {
	t := a.tal
	var b strings.Builder
	donde := "in the background (the person does not see it)"
	if a.vistaTal {
		donde = "on the person's screen"
	}
	fmt.Fprintf(&b, "lab: %s · jME %s · %s\n", map[string]string{"listo": "ready", "arrancando": "starting"}[t.estado], t.jme, donde)
	if t.mod.Dir != "" {
		fmt.Fprintf(&b, "project: %s", t.mod.Nombre)
		if t.mod.Build != "" {
			fmt.Fprintf(&b, " (%s)", t.mod.Build)
		}
		fmt.Fprintf(&b, " · %s\n", cuantos(len(t.mod.Mats), "material", "materials"))
	}
	fmt.Fprintf(&b, "material: %s", t.material)
	if t.pedido != "" && t.pedido != t.material {
		fmt.Fprintf(&b, " (asked for %s, which does not compile)", t.pedido)
	}
	b.WriteString("\n")
	if t.msg != "" {
		fmt.Fprintf(&b, "ERROR: %s\n", t.msg)
		if t.codigo != "" {
			fmt.Fprintf(&b, "  › %s\n", t.codigo)
		}
	}
	for _, x := range append(append([]string{}, t.gr.avisos...), t.gr.faltan...) { // un cable sin enchufe; un dato que el modelo no trae
		fmt.Fprintf(&b, "WARNING graph: %s\n", x)
	}
	fmt.Fprintf(&b, "model: %s\n", modeloCLI(t.modelo))
	bl := "off"
	if t.bloomSi {
		bl = fmt.Sprintf("%.3g", t.bloomF)
	}
	fmt.Fprintf(&b, "light: %s · bloom %s", talNombreLuz[t.luz], bl)
	if c := t.cam; c != nil {
		fmt.Fprintf(&b, " · camera yaw %v° pitch %v° dist %v m", c["yaw"], c["pitch"], c["dist"])
		if at, ok := c["at"].([]any); ok && len(at) == 3 && (fmt.Sprint(at[0]) != "0" || fmt.Sprint(at[1]) != "0" || fmt.Sprint(at[2]) != "0") {
			fmt.Fprintf(&b, " at %s", vec3Texto(at))
		}
		if o, _ := c["orto"].(bool); o {
			b.WriteString(" · no perspective")
		}
	}
	if t.girar {
		b.WriteString(" · rotating")
	} else {
		b.WriteString(" · still")
	}
	b.WriteString("\n")
	b.WriteString(t.textoLuces())
	if len(t.camaras) > 0 {
		ns := []string{}
		for k := range t.camaras {
			ns = append(ns, k)
		}
		sort.Strings(ns)
		fmt.Fprintf(&b, "saved cameras: %s\n", strings.Join(ns, ", "))
	}
	if t.glsl != "" || len(t.defines) > 0 {
		d := strings.Join(t.defines, " ")
		if d == "" {
			d = "none"
		}
		fmt.Fprintf(&b, "shader: %s · defines on: %s  (chimu taller code)\n", t.glsl, d)
	}
	if t.vs != "" {
		fmt.Fprintf(&b, "VS: showing %s, not now («chimu taller vs off» goes back)\n", t.vs)
	}
	if t.vista != "" {
		fmt.Fprintf(&b, "VIEW: %s (a check view over the material; «chimu taller view off» goes back)\n", t.vista)
	}
	if l := t.lg.liga; l != nil {
		fmt.Fprintf(&b, "json: %s", l.Archivo)
		if l.Grupo != "" {
			fmt.Fprintf(&b, " · %s → %s (of %s)", l.Grupo, t.lg.variante, strings.Join(t.lg.variantes, ", "))
		}
		b.WriteString("\n")
	} else if len(t.lg.prop) > 0 {
		fmt.Fprintf(&b, "json: not bound; «chimu taller bind» would bind %d knobs to %s\n", len(t.lg.prop[0].Params), t.lg.prop[0].Archivo)
	}
	if len(t.invitados) > 0 {
		fmt.Fprintf(&b, "agents in the lab: %s\n", invitadosTexto(a))
	}
	if t.j3m != "" {
		n := 0
		for _, p := range t.per.lista {
			if t.sinGuardar(p) {
				n++
			}
		}
		if n > 0 {
			fmt.Fprintf(&b, "j3m: %s · %s changed since it was opened or saved (* below): «chimu taller material save %s» keeps them\n", t.j3m, cuantos(n, "knob", "knobs"), t.j3m)
		} else {
			fmt.Fprintf(&b, "j3m: %s · everything as saved\n", t.j3m)
		}
	}
	b.WriteString("knobs:\n")
	for _, p := range t.per.lista {
		v := p.V
		if v == "" {
			v = "—"
		}
		extra := ""
		if l := t.lg.liga; l != nil && l.Params[p.K] != "" {
			extra = "  ← " + l.Params[p.K]
		}
		if p.Def != "" && p.Def != p.V {
			extra += "  (default " + p.Def + ")"
		}
		if p.Tipo == "Texture2D" {
			if p.V != "" {
				v = textoTextura(p.V)
			}
			v += map[bool]string{true: " · linear", false: " · sRGB"}[p.Lineal]
			if w := avisoEspacioDeColor(p, leerLectura(p.V).Ruta); w != "" {
				extra += "  ⚠ data texture read as sRGB"
			}
		}
		if p.fijo {
			r := fmt.Sprintf("[%g..%g", p.lo, p.hi)
			if p.paso > 0 {
				r += fmt.Sprintf(" step %g", p.paso)
			}
			extra += "  " + r + "]"
		}
		marca := " "
		if t.sinGuardar(p) {
			marca = "*"
		}
		fmt.Fprintf(&b, " %s%-18s %-10s %s%s\n", marca, p.K, strings.ToLower(p.Texto), v, extra)
	}
	return strings.TrimRight(b.String(), "\n")
}

func (a *App) estadoTallerJSON() string {
	t := a.tal
	ps := []map[string]any{}
	for _, p := range t.per.lista {
		m := map[string]any{"k": p.K, "tipo": p.Texto, "v": p.V, "def": p.Def}
		if p.Tipo == "Texture2D" {
			m["lineal"] = p.Lineal
		}
		if t.guardado != nil {
			m["sin_guardar"] = t.sinGuardar(p)
		}
		if p.fijo {
			m["rango"] = []float64{p.lo, p.hi, p.paso}
		}
		if l := t.lg.liga; l != nil && l.Params[p.K] != "" {
			m["json"] = l.Params[p.K]
		}
		ps = append(ps, m)
	}
	o := map[string]any{"abierto": true, "estado": t.estado, "jme": t.jme, "visible": a.vistaTal, "modulo": t.mod.Nombre,
		"material": t.material, "pedido": t.pedido, "error": t.msg, "codigo": t.codigo, "modelo": t.modelo,
		"luz": t.luz, "bloom": t.bloomSi, "bloom_fuerza": t.bloomF, "girar": t.girar, "camara": t.cam, "perillas": ps, "vs": t.vs, "radio": t.radio,
		"luces": t.lucesTxt, "luz_sigue": t.luzSigue, "luz_ajuste": t.luzAj, "modo_luz": t.modoLuz, "luces_llegan": t.llegan,
		"environment": t.envJSON(), "ambient": map[string]any{"on": t.ambiente, "mode": t.ambModo, "intensity": t.ambF},
		"defines": t.defines, "glsl": t.glsl, "vista": t.vista, "camaras": t.camaras}
	if l := t.lg.liga; l != nil {
		o["json"] = map[string]any{"archivo": l.Archivo, "grupo": l.Grupo, "variante": t.lg.variante, "variantes": t.lg.variantes}
	}
	bs, _ := json.MarshalIndent(o, "", "  ")
	return string(bs)
}

func (a *App) listaTaller(que, filtro string) string {
	t := a.tal
	var b strings.Builder
	switch que {
	case "modulos":
		for _, m := range t.mods {
			marca := "  "
			if m.Dir == t.mod.Dir {
				marca = "● "
			}
			v := m.Version
			if v == "" {
				v = "?"
			}
			fmt.Fprintf(&b, "%s%-24s %-7s jME %-14s %s\n", marca, m.Nombre, m.Build, v, cuantos(len(m.Mats), "material", "materials"))
		}
		if len(t.mods) == 0 {
			b.WriteString("No jME module in this project (no pom.xml or build.gradle with jme3-core).")
		}
	case "materiales":
		for _, m := range t.mats {
			marca := "  "
			if m == t.material {
				marca = "● "
			}
			fmt.Fprintf(&b, "%s%s\n", marca, m)
		}
	case "grafos":
		gs := t.grafosDe()
		if len(gs) == 0 {
			b.WriteString("No graphs in this module yet: chimu taller graph new NAME\n")
		}

		for _, g := range gs {
			marca := "  "
			if t.gr.g != nil && t.gr.g.Nombre == g {
				marca = "● "
			}
			fmt.Fprintf(&b, "%s%s\n", marca, g)
		}
		fmt.Fprintf(&b, "examples from Chimu (graph open NAME brings one in): %s\n", strings.Join(ejemplosDeGrafo(), ", "))
		if ms := t.materialesAMano(); len(ms) > 0 {
			fmt.Fprintf(&b, "hand-written materials (graph from J3MD makes one a node): %s\n", strings.Join(ms, ", "))
		}
	case "nodos":
		mios := strings.Contains(filtro, "--mine") || strings.Contains(filtro, "--propios")
		b.WriteString(t.textoNodos(mios))
		if mios && !strings.Contains(b.String(), "\n") {
			b.WriteString("No nodes of your own yet. «chimu taller node new NAME» writes one (Nodos/NAME.glsllib in the module's resources).")
		}
	case "modelos":
		if !t.lm.leidos {
			t.lm.todos, t.lm.leidos = modelosDe(t.mod, t.raiz), true
		}
		b.WriteString("primitives: cube sphere plane cylinder torus\n")
		l := filtrar(t.lm.todos, filtro)
		sort.Strings(l)
		for _, m := range l {
			marca := "  "
			if m == t.modelo {
				marca = "● "
			}
			fmt.Fprintf(&b, "%s%s\n", marca, m)
		}
		if len(l) == 0 {
			b.WriteString("(no project model matches)\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// modeloCLI: el nombre de una primitiva como se la pide por comando (cube…); un modelo, con su ruta.
func modeloCLI(m string) string {
	for k, v := range talModelosCLI {
		if v == m && k != v {
			return k
		}
	}
	return m
}
