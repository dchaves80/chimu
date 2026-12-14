# El taller · editor de shaders y materiales de Chimu

Un editor visual de shaders y materiales para **cualquier juego hecho en Java con jMonkeyEngine 3**, adentro de Chimu. Lo usa la persona y lo ven (y lo usan) los agentes: todos ven todo lo que hacen los demás, en vivo.

El pedido completo, con las aclaraciones y lo decidido: [`requerimientos/req001-editor-de-shaders/REQUERIMIENTO.txt`](../requerimientos/req001-editor-de-shaders/REQUERIMIENTO.txt).

## La idea en corto

- **Una solapa de Chimu**, como la de reuniones: **⬡ SHADER LAB** en la barra (o Alt+T). La abre la persona, o un agente que necesita trabajar.
- **Se invita a quien haga falta.** Lo normal es un agente, el especialista en shaders, pero pueden ser varios. Cada uno entra **con su misma sesión de siempre**: es el mismo Claude que tiene su consola en Chimu, no una copia.
- **Un solo estado, que ven todos.** El material, el modelo, las perillas, la luz, la cámara y el grafo son uno solo. Si la persona mueve una perilla, el agente la ve. Si el agente une dos nodos por la API, la persona los ve unirse.
- **El agente trabaja sin pantalla** por la API (comandos `chimu taller …`). Cuando la persona dice «vamos al editor y mostrame qué hiciste», se van los dos a la solapa.
- **Por nodos, como el Shader Graph de Unity:** efectos ya hechos, fórmulas y código GLSL, unidos con cables. El especialista puede **crear sus propios nodos**.
- **Se elige el modelo** sobre el que va el material (primitivas o modelos del proyecto), para ver cómo se comporta según la forma.
- **Fiel al juego:** usa la misma versión de jME, los mismos `.j3md` y shaders del proyecto (leídos de donde están), la misma gamma y los mismos filtros.

## Cómo está hecho

Dos partes, las dos en este repositorio (decisión e1):

| Parte | Lenguaje | Qué hace |
|---|---|---|
| La solapa (`taller.go`, en la raíz de Chimu) | Go + raylib | Dibuja la vista, el panel, el grafo, las consolas y el registro. Recibe los clics y los comandos de los agentes. Es dueña del estado. |
| El motor (`taller/motor/`) | Java + jME 3 | Carga los materiales del proyecto, compila los shaders y dibuja fuera de pantalla. Tiene que ser Java: es lo único que dibuja exactamente como el juego. |

Hablan así:
- **Imagen:** el motor dibuja en un FrameBuffer propio y deja cada cuadro en memoria compartida (`/dev/shm`). Chimu lo copia a una textura. No pasa por un socket ni por un PNG.
- **Órdenes:** Chimu le manda al motor una línea JSON por orden, por la entrada estándar (girar, acercar, modelo, perilla…). El motor contesta por la salida estándar (listo, compiló, error en tal línea).

## Roadmap

Cada etapa termina con algo que se puede usar y probar. El diseño técnico fino de cada una se hace al empezarla, con lo aprendido en la anterior.

### Etapa 0 · La prueba del motor ← *hecha, falta que la pruebe David*
Lo único que puede fallar de verdad: que jME dibuje fuera de pantalla y Chimu muestre la imagen fluida, en la máquina de David (OpenGL ES 3.2, ANGLE sobre Vulkan).
- [x] El motor en Java: superficie sin ventana, FrameBuffer propio sRGB con bloom, cuadros a memoria compartida.
- [x] La solapa **⬡ SHADER LAB** en Chimu (Alt+T), con la vista 3D en vivo.
- [x] Un material real de Vein Diggers (la Gema) sobre una primitiva, y la lista de los `.j3md` del proyecto.
- [x] Girar con el mouse, acercar con la rueda, cambiar de primitiva (cubo, esfera, plano, cilindro, toro).
- [x] Medido: cuadros por segundo del motor y del lado de Chimu.

**Medido el 2026-12-13** en la máquina de David (OpenGL ES 3.2, ANGLE sobre Vulkan), con la vista a 1018×1027:

| | |
|---|---|
| Cuadros del motor | 60 por segundo (tope fijado en 60) |
| Cuadros nuevos en la solapa | 59–60 por segundo |
| Leer el cuadro de la placa (`glReadPixels`) | 2,1–2,8 ms (0,75 ms a 640×360) |
| Del clic en la solapa al primer cuadro | 1,3 s con el motor ya compilado; ~6,5 s si tiene que compilarlo |

Lo que quedó probado de paso:
- Los colores llegan bien (sin el rojo y el azul cruzados) y la imagen, derecha.
- Un shader roto no tira el motor: avisa el error con el archivo y la línea, y sigue el último material que andaba (o el de luces de jME, si era el primero). La línea es la del shader ya armado con sus `#import`; llevarla a la línea del archivo es de la etapa 1.
- Al cerrar Chimu se cierra el motor y se borra la memoria compartida. Con la solapa cerrada, el motor deja de dibujar.

**Cómo probarla:** abrí un proyecto en Chimu y apretá **⬡ SHADER LAB** (o Alt+T). Lee solo el proyecto (ver la etapa 1). Para probarla desde un equipo sin jME (como `demo`) con otro proyecto, sin abrir el equipo de ese proyecto: `CHIMU_TALLER_PROYECTO=~/Work/veta chimu demo`; con una carpeta de recursos suelta: `CHIMU_TALLER_RECURSOS=…/src/main/resources chimu demo`. Por comando: `chimu diag taller [modelo X | material M.j3md | girar si|no | param K [V] | selector K [filtro] | modulo NOMBRE|lista]`.

**Lo que la etapa 0 todavía no hace:** las perillas (la gema abre con las de muestra del rubí), los materiales que necesitan texturas o datos del juego se ven negros (Terreno, por ejemplo), la versión de jME es fija (3.10) y los recursos se eligen por fecha, no leyendo el `pom.xml`. Todo eso es la etapa 1.

**Cuándo está:** David abre la solapa y ve la gema latiendo sobre un cubo, la gira con el mouse y cambia de forma, sin tirones.

### Etapa 1 · El taller con un material ← *hecha, salvo la comparación con el juego*
- [x] **Panel de perillas** armado solo a partir del `.j3md` (2026-12-13): cada perilla en el orden en que está escrita, con su tipo y el comentario del archivo como explicación. Números: barra para arrastrar (Shift: fino) o clic para escribir; casillas; colores con selector (tono, saturación, brillo y `#hex` en sRGB); vectores por componente; texturas de una lista. Clic derecho: el valor por defecto. El motor precompila cada cambio: si una perilla rompe el shader, vuelve atrás y avisa. El valor que se ve es el que contesta el motor.
- [x] **Leer el proyecto de verdad** (2026-12-14): Chimu busca los módulos jME del proyecto (cada `pom.xml` o `build.gradle` que usa `jme3-core`, sin entrar en `target/` ni `build/`) y de cada uno saca la versión de jME (también si está en una propiedad, en el pom de arriba, en `gradle.properties` o en `libs.versions.toml`), sus carpetas de assets (`src/main/resources`, `assets/`) y sus `.j3md`. Abre el que tiene shaders tocados más recientemente; arriba a la izquierda se elige otro. El motor se arma **con la versión de jME del juego**, cada una en su carpeta (`taller/motor/target/jme-<versión>`, bajada de Maven Central); si no se puede, sigue con la 3.10 y lo dice. La raíz del proyecto también es carpeta de assets, después de las del módulo (Vein Diggers carga `arte/exportados/…` desde ahí), y una textura que sale de ahí se vigila igual. La lista de texturas trae todas las imágenes del proyecto (las de git, respetando su `.gitignore`): primero las del módulo, y se achica escribiendo. Probado con Vein Diggers (8 módulos, jME 3.10; Terreno con `veta_oro.png`, recargada al guardarla) y con un proyecto Gradle de ejemplo en jME 3.6.1 sin nada de Vein Diggers.
- [x] Lista de materiales del módulo; elegir uno.
- [x] **Elegir el modelo** (2026-12-14): las cinco primitivas, o cualquier modelo del proyecto (`.glb`, `.gltf`, `.j3o`, `.obj`) desde una lista que se achica escribiendo (en Vein Diggers, «gema rubi» deja 12). El motor lo carga centrado y **sin cambiarle el tamaño** (hay shaders que miden en metros); la cámara y su plano cercano se ajustan a su radio. Si no carga, queda el anterior y lo dice el registro. Probado con `gema_rubi.glb` (0,19 m), `gema_rubi_cerca.glb` y `batea.glb` (dos geometrías).
- [x] **Luces de prueba y bloom** (2026-12-14): arriba de la vista, cinco luces (estudio, a oscuras, lámpara desde la cámara como la del casco, antorcha que titila al costado, sol con el cielo del POC 8; tecla L) y el bloom prendido o apagado (tecla B). El bloom arranca **como en el juego**: su intensidad y su modo se leen del código Java del módulo (en Vein Diggers, 2,2 en modo Objects, de `Poc8.java:402`); si el juego no usa bloom, arranca apagado. Las luces son las de jME: les sirven a los materiales que las usan (Lighting, PBR). Los de Vein Diggers traen su luz en sus perillas (SolColor, LamparaPos, FuegoColor…) y el taller lo avisa al lado del bloom: «no jME lights: lit by its knobs».
- [x] **Recarga en vivo** (2026-12-13): el motor vigila las carpetas de recursos; al guardar un `.frag`, `.vert`, `.glsllib`, `.j3md` o una textura, rearma el material sin caché y con las perillas que tenía. Si no compila: el error en **su archivo y su línea** (también dentro de un `#import`; se lleva desde el «Bad compile» de jME, que marca cada import), con la línea de código, y sigue el último que andaba. Si el material pedido no compilaba desde el principio, se lo vuelve a intentar en cada guardado. Probado rompiendo `Gema.frag` (línea 21) y `Gema.glsllib` (línea 5) en una copia.
- [x] Recarga al cambiar un modelo del proyecto: si el diseñador vuelve a exportar el modelo que se está viendo (o su `.bin`), se lo carga de nuevo con el material de ese momento.
- [x] **Perillas ligadas a un JSON del juego** (2026-12-14). Una liga dice qué parámetro del material sale de qué clave de qué archivo, y se guarda en `taller/ligas.json` de la raíz del proyecto (viaja con el juego en git; un agente la puede escribir a mano). Si el material no tiene, el taller busca un JSON del proyecto con claves que se parezcan a las perillas (Ritmo ↔ `ritmo_s`) y del tipo justo, y la propone con un botón: primero el archivo que el código del juego nombra con su ruta. Con la liga puesta: el material abre con los valores del archivo; si hay variantes (las gemas: rubí, oro…) se elige una, y al poner el modelo `gema_oro.glb` pasa sola al oro; lo que se toca se guarda en el archivo **cambiando solo esa clave**, sin tocar el formato ni el resto; si otro cambia el archivo (el diseñador, un agente), se vuelve a leer. Cada perilla ligada muestra su clave (`← ritmo_s`). Probado en una copia de Vein Diggers con `gemas_brillo.json`: ligó Color, Brillo, Late y Ritmo; al tocar dos perillas del oro, el diff del archivo fueron esas dos líneas.

**Cuándo está:** se abre Vein Diggers (`pruebas/poc8`) y muestra sus materiales (Terreno, Fosforo, FosforoMundo, Haz, Cielo, Gema, Halo) igual que el juego, y se abre un ejemplo de jME sin adaptador. Al romper un shader se ve el error en su línea y sigue el anterior.

**Dónde quedó (2026-12-14):** se abre Vein Diggers y un ejemplo Gradle en jME 3.6.1 sin adaptador; los errores salen en su línea. Los materiales que reciben datos del código del juego (Terreno, Fosforo y Cielo: el atlas que arma `Texturas.atlas`, la lámpara, el sol) se ven con lo que dan sus perillas, no como en el juego. Abrir una escena del juego para eso se probó y David lo descartó (2026-12-14).

### Etapa 2 · Los agentes en el taller ← *en curso*
- [x] **La API por comando** (2026-12-14): `chimu taller …` (o `chimu lab …`) desde la consola de cualquier agente. Pasa por el Chimu abierto: es el mismo taller que ve la persona, y lo que hace el agente queda en el registro con su nombre («SHADERS: Late → 0.5»). Estado (`chimu taller`, también `--json`), módulos, materiales, modelos, perillas, luz, bloom, giro, cámara (grados y metros), ligar el JSON y elegir variante. Cada orden se contesta **cuando el motor ya la hizo** (Chimu le manda una marca detrás; si en el medio se mandó algo más, como las perillas de un JSON, otra vuelta): la respuesta son las líneas del registro de esa orden, y si hubo un error (un shader que no compila, con su archivo y su línea; un valor que no sirve) el comando falla. `chimu taller --help` lo explica todo; a los agentes se les cuenta en sus instrucciones.
- [x] **Sin pantalla:** si la solapa no está abierta, el agente igual trabaja: el motor arranca en segundo plano y la pantalla de la persona no cambia. En pausa no se dibuja más que lo que se pide (una foto, una marca). `chimu taller show` la pone en la pantalla de la persona («vamos al taller»).
- [x] **Fotos a PNG:** `chimu taller photo foto.png`, el mismo cuadro que ve la persona (o el que vería, si no está mirando), con todo lo anterior ya hecho.
- [x] **Medir sobre la foto** (sin Chimu abierto): `chimu taller measure foto.png [X Y W H]` (color medio en sRGB, L*, el píxel más brillante, cuánto está quemado) y `chimu taller compare a.png b.png [zona]` (ΔE de los colores medios, con su lectura: «no se nota» … «otro color», y cuántos píxeles cambian de forma visible).
- [x] **Variantes a la bandeja** (2026-12-14): `chimu taller variants K V1 V2 V3` saca una foto por valor (con la cámara quieta, los valores a prueba: no tocan el JSON del juego), devuelve la perilla a como estaba y deja un `opciones.json` listo para `chimu elegir`, con el valor de ahora marcado CURRENT. Lo que la persona elige le vuelve al agente por `chimu elegir`, como siempre; la aplica con `chimu taller knob`. `knob … --try` prueba un valor sin guardarlo.
- [x] **Invitar agentes a la solapa** (a1, 2026-12-14): `+ INVITE ▾` en el panel AGENTS, o `chimu taller invite ROL`. Su consola aparece a la derecha: **la misma sesión de siempre**, no una copia (es la misma terminal que en la pantalla de consolas). Clic en la consola: el teclado es suyo; clic en el resto del taller: vuelve al taller. Al invitarlo se le escribe en su consola que está en el taller y qué hay en pantalla. Cuando un agente hace `chimu taller show` («vamos al taller») entra solo. ✕ lo saca (su sesión sigue). El registro de abajo dice quién hizo qué.
- Falta: fotos en lote y a otro tamaño que el de la solapa.

**Cuándo está:** un agente, solo por comando, cambia una perilla, saca dos fotos, mide la diferencia de color entre dos gemas y le manda a David un `chimu elegir` con tres variantes. Con la solapa abierta, David ve cada paso.

### Etapa 3 · Los nodos ← *en curso*
Cómo se ve (lo que David quería desde el principio, 2026-12-14):

```
┌ MATERIAL ─────────┐┌ GRAPH // GEMA ───────────────────────────────────────────┐┌ AGENTS ─────────┐
│ PALETTE           ││  ┌─ Color ──────┐                                        ││ SHADERS         │
│  ▸ Knobs          ││  │ ■ #d850f0    │──┐   ┌─ Multiply ───┐                  ││ > agrego un     │
│    Color  Number  ││  └──────────────┘  ├──▶│ a × b        │──┐  ┌─ Add ────┐ ││   fresnel para  │
│  ▸ Effects        ││  ┌─ Time ───────┐  │   │ [mini view]  │  ├─▶│ a + b    │ ││   los bordes    │
│    Pulse  Noise   ││  └──────────────┘ ┌┘   └──────────────┘  │  └────┬─────┘ ││                 │
│    Fresnel  …     ││  ┌─ Pulse ───────┐│                      │       ▼       ││                 │
│  ▸ Formula        ││  │ speed  ○──3.2 │┘  ┌─ Fresnel ─────┐   │  ╔═ OUTPUT ═╗ ││                 │
│  ▸ GLSL code      ││  │ [mini view]   │   │ edge  ○──2.0  │───┘  ║ color    ║ ││                 │
│  ▸ Mine (custom)  ││  └───────────────┘   └───────────────┘      ║ glow     ║ ││                 │
│                   ││                                             ╚══════════╝ ││                 │
├───────────────────┤├─ PREVIEW ──────────┬─ LOG // WHO DID WHAT ───────────────┤│                 │
│ knobs             ││   ◆ (spinning)     │ 01:12  SHADERS: + Fresnel node      ││                 │
└───────────────────┘└────────────────────┴─────────────────────────────────────┘└─────────────────┘
```

- [x] **Los nodos son archivos** (2026-12-14): `taller/nodos/*.nodo`, uno por nodo: su nombre, para qué sirve, sus entradas (con su valor si no hay cable), sus perillas, sus salidas y **su propio código GLSL**. Los de fábrica: Color, Number y Texture (perillas), Time, UV, Facing, Pulse, Gradient, Noise, Fresnel, Rainbow, Stripes, Add, Multiply, Mix, Formula, GLSL code y Output (Facing, Rainbow y Stripes llegaron con el ejemplo del holograma). Los del proyecto van en `<raíz>/taller/nodos/` y están hechos igual (uno con el mismo nombre reemplaza al de fábrica).
- [x] **El generador** (2026-12-14): el grafo (`MatDefs/X.graph.json`, junto al material) → un `.j3md` común de jME con su `.vert`, su `.frag` y el `.frag` de la pasada Glow (el bloom). Ordena los nodos desde la salida (lo que no llega no se genera), convierte los tipos en los cables (un número a color, un color a número por su luminancia…), y las perillas de los nodos son las del material. Avisa un ciclo, un cable a un puerto que no existe, dos perillas con un nombre.
- [x] **El shader temporal** (2026-12-14): con cada cambio se escribe en una carpeta de trabajo, fuera del juego (`~/.cache/chimu/taller/…`), y el motor lo recompila enseguida. Un error de compilación dice **de qué nodo** es («node n9 (Formula): syntax error»). Recién `graph save` escribe el grafo y su material en el juego.
- [x] **Por comando** (2026-12-14): `chimu taller nodes` (la paleta), `graph new|open|save|code`, `node add|rm|set|knob|code|move`, `wire`, `unwire`, `graphs`. Probado armando la gema que late con brillo en los bordes, 8 nodos, sin escribir GLSL, y guardándola en una copia de Vein Diggers.
- [x] **El editor de grafos en la solapa** (2026-12-14): arriba de la vista, **◆ VIEW · ⬡ GRAPH · ‹› CODE**. En GRAPH, el lienzo: las cajas (con el color de su grupo), los cables, las salidas arriba a la derecha de cada caja y las entradas abajo, con su valor si no tienen cable (clic: se escribe). Arrastrar el título mueve; de una salida a una entrada, un cable; clic en una entrada con cable lo suelta y se lo lleva; Supr borra; arrastrar el fondo o la rueda mueve el lienzo; clic derecho o **+ NODE** abre la paleta (se filtra escribiendo). A la derecha, el material en vivo y la ficha del nodo elegido. Un nodo con error, en rojo. **▼ SAVE IN GAME** cuando hay cambios. En CODE, el shader temporal en vivo, con el nodo de cada línea y el elegido resaltado. Sin grafo: los del módulo y **+ NEW GRAPH**.
- [x] **El código de un nodo se edita** (2026-12-14): doble clic en el nodo (o ‹› EDIT ITS CODE): su GLSL, con lo que puede leer y escribir. APPLY (Ctrl+S) lo deja como código propio de ese nodo y recompila; **SAVE AS NEW NODE…** lo guarda como nodo del proyecto (`<raíz>/taller/nodos/`, grupo «Mine»), y queda en la paleta. Por comando: `node code ID --file F`.
- Falta probar con el mouse de verdad (el arrastre, los cables, el editor): se probó por comando y con fotos.
- [x] **La vista chica en cada nodo** (2026-12-14): abajo en cada caja, una esfera con lo que sale de ese nodo (un número se ve gris; un vec2, rojo y verde), en vivo y girando con la vista grande. Chimu genera un segundo shader, `X_Mini` (solo en la carpeta de trabajo), que calcula todos los nodos —también los sueltos— y pinta el que dice su perilla `Ver`; el motor pone una esfera por nodo en una sola escena vista desde muy lejos (casi sin perspectiva: Facing y Fresnel dan lo mismo que en la grande), todas con el mismo material y otra `Ver` (se compila una vez), y la deja en otra memoria compartida (`…-mini`, «CHTM»). Las perillas llegan también a las chicas. Hasta 64 nodos. (Una ventanita del motor por esfera, con `setViewPort`, salía aplastada en ANGLE: por eso una sola escena.)
- [x] **Acercar, alejar y encuadrar** (2026-12-14): la rueda acerca y aleja (30 %–160 %, con el punto bajo el mouse quieto); **F** encuadra todo el grafo, y al abrir uno se encuadra solo.
- [x] **Ejemplos que vienen con Chimu** (2026-12-14): `taller/ejemplos/` (Holograma, GemaQueLate). Se abren en cualquier proyecto (en la solapa, sin grafo abierto: EXAMPLES FROM CHIMU; por comando, `graph open Holograma`) y entran como un grafo nuevo, sin guardar.

**Ejemplo: el holograma de billete** (2026-12-14, armado por comando en una copia de Vein Diggers, `HologramaNodos`): Facing + UV + Noise → una Formula da el tono → Rainbow; Stripes → otra Formula dice cuánto arcoíris deja ver cada rayita → Mix entre el metal (perilla Plata) y el arcoíris; un nodo GLSL code dibuja el sello (anillos y estrella) en una capa «más adentro» que se corre con la mirada (por eso parece 3D) → Add → color; el sello × Brillo → glow. Al girar, las franjas de color se corren y el sello cambia de color y de lugar.
- ~~Un grupo de nodos se guarda como un nodo nuevo.~~ No hace falta (David, 2026-12-14).
- [x] **Los shaders escritos a mano, como un solo nodo** (c1, 2026-12-14): `graph from MatDefs/Gema.j3md` (o, en GRAPH sin grafo abierto, **HAND-WRITTEN → AS ONE NODE**) arma un grafo nuevo, `GemaGrafo`, con el material entero como un nodo —sus perillas con los mismos nombres, su `.vert`, su Defines, su RenderState y su Glow— conectado a la salida: se ve igual que el original (ΔE 0,33 con la Gema). Después se le enganchan nodos en el medio (la Gema + Fresnel → Add: brilla en los bordes sin tocar su archivo). Cómo: su `.frag` va entero adentro del del grafo con su `main()` renombrado y `gl_FragColor` cambiado; en el de Glow va el de su técnica Glow; su `.vert` también, con un `main` nuevo que además escribe lo que usan los otros nodos; lo que ya declara (también en sus `#import` del proyecto) no se vuelve a declarar. Se lee del proyecto cada vez: si se edita su archivo, el grafo lo toma. Doble clic: su `.frag`, como código propio del nodo (el archivo no se toca). Probado con los siete del POC 8 (Gema, Halo, Terreno, Cielo, Haz, Fósforo, FósforoMundo): compilan los siete. Uno por grafo.

**Cuándo está:** David arma el brillo de una gema con nodos, sin escribir GLSL, y el juego lo carga como cualquier otro material.

### Pedidos de los equipos
- [x] **req002, cómo se lee cada textura** (lo pidió Shaders, de demo-shaders): `--wrap`, `--filter` y `--aniso` en la perilla, botones en el panel, se ve en el estado, vuelve al recargar, y el aviso cuando el UV sale de 0–1. El `.j3m` llegó con el req003. Después (lo pidió Shaders, 2026-12-14): `--flip on|off` y el estado dice si la imagen se lee dada vuelta; `material save` escribe `Flip` cuando lo está (antes no, y el `.j3m` guardado se veía distinto). Arreglado también (lo vio Shaders): `light --intensity 0` dejaba la luz negra al volver a subirla, y nombrar la luz que ya estaba no la devolvía a como viene. La ayuda de los comandos más cortos se detalló, con ejemplos.
- [x] **req004, grafos a la par del shader a mano** (Shaders, de demo-shaders), tandas 1 a 4 (2026-12-14):
  - **Los errores:** `graph from` copia la línea de luz (`LightMode`) y los `-LINEAR`; un comando nunca queda
    colgado (el error vuelve enseguida, y a los 45 s como mucho); si el grafo convertido no compila, la pantalla
    vuelve a lo que había.
  - **Nodos propios como función GLSL:** `<recursos>/Nodos/X.glsllib`, una función con `// node: Nombre` arriba es
    un nodo (sus parámetros, los enchufes; el comentario de cada uno da rango, valor, `· knob` y `· linear`). Se
    lee en vivo; un error dice su archivo y su línea; el mismo archivo sirve con `#import` en un shader a mano.
    `node new`, `node check`, `node show`, `nodes --mine`; la salida «map» de Texture lleva la textura a una función.
  - **La salida Surface:** la luz de PBRLighting de jME (sus bibliotecas), con mapa de normales en espacio
    tangente. Contra `PBRLighting.j3md` con los mismos valores: ΔE 0,30 en una esfera; la pared de ladrillo con
    color y normales, 0,5 % de píxeles distintos (máx. ΔE 6,2). `graph new X --surface`; `node add surface`
    cambia la salida en su lugar.
  - **Los datos de la malla:** Vertex color, UV2, Tangent, Normal map, Object, Camera, World; si el modelo no trae
    lo que el grafo usa, lo avisa. GLSL300 primero, como PBRLighting.
  - **Ver cada caja y nombrarla:** `view node ID[.SALIDA]` (lo que sale de un nodo, en grande, sobre el modelo;
    también las salidas que no tienen esfera), `node name ID "…"` y `node add --name` (en el lienzo, el listado
    y los comentarios del código). Los nodos agregados por comando caen en un lugar libre.
  - De paso: un grafo guardado volvía a abrir con sus texturas vacías (el `.j3md` no las lleva); ahora se ponen.
  - Queda para después (parte 5 del pedido): los ~60 nodos de fábrica (D), el entorno con imágenes HDR (B3), los
    nodos de vértice y de luz propia (A4, A5, B2), la biblioteca entre proyectos, `explain`, `probe`, la foto del
    grafo, deshacer y `apply`. Juntar nodos en una caja (A8) no va (David).
- [x] **req005, un entorno** (Shaders, de demo-shaders; reemplaza la B3 del req004), 2026-12-14:
  - Prendido siempre, el que trae la luz (studio → estudio, sun → día, dark/lamp/torch → noche). Seis de
    fábrica que **calcula el motor** (`Entornos.java`: degradés con sol, cajas de luz, ventana; sin archivos ni
    licencias, idénticos siempre) y uno propio del proyecto: `.hdr` equirectangular o `.png`/`.jpg`. `.exr` no
    (jME no lo lee) ni seis caras de cubo (David, 2026-12-14).
  - La sonda sale de `FastLightProbeFactory` en el mismo cuadro (~100 ms): la foto siguiente ya la tiene.
    `env --intensity`, `--yaw`, `--show`, `--reset`, `off`, `auto`; botón ENV, tecla E, Shift+arrastrar gira.
  - El estado dice si le llega al material (PBRLighting y Surface sí; a mano, si lee `g_PrefEnvMap`).
  - Fotos repetibles: probado ΔE 0 en dos seguidas, al cerrar y abrir, enseguida y 10 s después de cambiarlo,
    yaw 90 y vuelta a 0, y antes y después de una hoja. `env off` da la misma foto que el taller de antes.
  - Con la sesión; en el encabezado de la hoja; dentro de cada PNG (bloque tEXt «chimu-taller»), y `compare`
    avisa si dos fotos tienen otro entorno u otra luz. La antorcha titila con el reloj de los shaders (con
    `--time` queda quieta).
  - La luz ambiente se llama ahora `ambient auto|on|off` / `light --ambient` (era `env on|off`).
  - Segunda vuelta (lo que vio Shaders): jME multiplica el entorno por la luz ambiente, así que con la de estudio
    (0,26) los reflejos quedaban al 26 %. `ambient auto` (por defecto) la apaga mientras el entorno le llega al
    material y la deja si no; no cambia con la luz, va en la sesión, y el estado avisa cuánto baja el entorno si
    está prendida. Además: `camera rm NAME`, `env --yaw` de -360 a 360 (fuera, error) y las `.png`/`.jpg` 2:1
    del proyecto en la lista de entornos. La sesión se guarda al terminar cada orden y al cerrar el taller.

### Ideas para más adelante
- **Un banco de shaders** (David, 2026-12-14: «me gustaría mucho, después lo vemos»). Sin definir todavía.

- [x] **req003, armar un shader desde cero** (Shaders, de demo-shaders): el material como `.j3m` y la sesión recordada en `taller/sesion.json`; las luces a la vista y regulables (de dónde viene, color, intensidad, posición, con el modelo o con la cámara, la ambiente); fotos de tamaño fijo y con el tiempo quieto; cámara con punto de mira, vistas rápidas, sin perspectiva y con nombre; `model --info`; vistas de control (normales, tangentes, UV, color de vértice, alambre, una textura plana); releer el proyecto; el shader compilado con sus defines; el rango de una perilla en su comentario y el espacio de color de cada textura.

### Etapa 4 · Comparar
Primero para el agente (David, 2026-12-14: «implementalo para la IA»): él ve fotos, así que la
comparación sale en **una sola imagen**.
- [x] `chimu taller sheet K V1 V2 …`: una columna por valor de la perilla, con la misma cámara, luz y
      tiempo; debajo de cada celda, su ΔE contra la primera. También imprime los números.
- [x] `--shapes [cube sphere …]`: una fila por forma, cada una entera y de tres cuartos.
- [x] `chimu taller vs REV | off` y `sheet --vs REV`: el material con los archivos como eran en un
      commit (los que cambiaron desde entonces, también lo no commiteado), al lado del de ahora. La
      vista dice THEN mientras dura; las perillas quedan como ahora (un .j3m que cambió viene como era).
- [ ] La vista partida en vivo para David (2–4 cuadros, A/B con una tecla).
- [ ] Cada paso del shader explicado en palabras, para quien no programa.

**Cuándo está:** David compara tres variantes de la gema, y la de hoy contra la de ayer, sin salir del taller.

## Reglas que ya sabemos (de Vein Diggers)
- Los errores de un shader en jME aparecen recién al dibujar: para saber si compila hay que precompilar (`preload`) con y sin la técnica Glow.
- Sin la técnica «Glow» un material no brilla con el bloom en modo Objects.
- jME 3.10 corrige la gamma: los colores del diseñador están en sRGB y hay que pasarlos bien, o salen lavados.
- En la máquina de David leer la pantalla da negro: se dibuja en un FrameBuffer propio y se lee como RGBA (aunque se pida BGRA, llega RGBA).
- Mientras alguien prueba el juego, no se compila nada encima de su `target/` (D-072 de Vein Diggers). El motor del taller no compila el juego: lee los recursos de donde están.
