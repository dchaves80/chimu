# El taller · editor de shaders y materiales de Chimu

Un editor visual de shaders y materiales para **cualquier juego hecho en Java con jMonkeyEngine 3**, adentro de Chimu. Lo usa la persona y lo ven (y lo usan) los agentes: todos ven todo lo que hacen los demás, en vivo.

El pedido completo, con las aclaraciones y lo decidido: [`requerimientos/req001-editor-de-shaders/REQUERIMIENTO.txt`](../requerimientos/req001-editor-de-shaders/REQUERIMIENTO.txt).

## La idea en corto

- **Una solapa de Chimu**, como la de reuniones: **⬡ SHADER LAB** en la barra (o Alt+T). La abre la persona, o un agente que necesita trabajar.
- **Se invita a quien haga falta.** Lo normal es un agente, el especialista en shaders, pero pueden ser varios. Cada uno entra **con su misma sesión de siempre**: es el mismo Claude que tiene su consola en Chimu, no una copia.
- **Un solo estado, que ven todos.** El material, el modelo, las perillas, la luz, la cámara y el grafo son uno solo. Si la persona mueve una perilla, el agente la ve. Si el agente une dos nodos por la API, la persona los ve unirse.
- **El agente trabaja sin pantalla** por la API (comandos `chimu taller …`). Cuando la persona dice «vamos al editor y mostrame qué hiciste», se van los dos a la solapa.
- **Por nodos, como el Shader Graph de Unity:** efectos ya hechos, fórmulas y código GLSL, unidos con cables. El especialista puede **crear sus propios nodos**.
- **Se elige el modelo** sobre el que va el material (primitivas, modelos del proyecto, una escena del juego), para ver cómo se comporta según la forma.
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

**Dónde quedó (2026-12-14):** se abre Vein Diggers y un ejemplo Gradle en jME 3.6.1 sin adaptador; los errores salen en su línea. Falta comprobar «igual que el juego» foto contra foto: la gema y el halo sí se arman con lo que ya hay, pero Terreno, Fosforo y Cielo reciben del código del juego cosas que no están en ningún archivo (el atlas de texturas que arma `Texturas.atlas`, la posición de la lámpara, el sol). Eso es el adaptador del juego del punto 1 del requerimiento («una escena del juego»): queda para cuando se haga la escena, junto con las fotos de la etapa 2.

### Etapa 2 · Los agentes en el taller ← *en curso*
- [x] **La API por comando** (2026-12-14): `chimu taller …` (o `chimu lab …`) desde la consola de cualquier agente. Pasa por el Chimu abierto: es el mismo taller que ve la persona, y lo que hace el agente queda en el registro con su nombre («SHADERS: Late → 0.5»). Estado (`chimu taller`, también `--json`), módulos, materiales, modelos, perillas, luz, bloom, giro, cámara (grados y metros), ligar el JSON y elegir variante. Cada orden se contesta **cuando el motor ya la hizo** (Chimu le manda una marca detrás; si en el medio se mandó algo más, como las perillas de un JSON, otra vuelta): la respuesta son las líneas del registro de esa orden, y si hubo un error (un shader que no compila, con su archivo y su línea; un valor que no sirve) el comando falla. `chimu taller --help` lo explica todo; a los agentes se les cuenta en sus instrucciones.
- [x] **Sin pantalla:** si la solapa no está abierta, el agente igual trabaja: el motor arranca en segundo plano y la pantalla de la persona no cambia. En pausa no se dibuja más que lo que se pide (una foto, una marca). `chimu taller show` la pone en la pantalla de la persona («vamos al taller»).
- [x] **Fotos a PNG:** `chimu taller photo foto.png`, el mismo cuadro que ve la persona (o el que vería, si no está mirando), con todo lo anterior ya hecho.
- [x] **Medir sobre la foto** (sin Chimu abierto): `chimu taller measure foto.png [X Y W H]` (color medio en sRGB, L*, el píxel más brillante, cuánto está quemado) y `chimu taller compare a.png b.png [zona]` (ΔE de los colores medios, con su lectura: «no se nota» … «otro color», y cuántos píxeles cambian de forma visible).
- [x] **Variantes a la bandeja** (2026-12-14): `chimu taller variants K V1 V2 V3` saca una foto por valor (con la cámara quieta, los valores a prueba: no tocan el JSON del juego), devuelve la perilla a como estaba y deja un `opciones.json` listo para `chimu elegir`, con el valor de ahora marcado CURRENT. Lo que la persona elige le vuelve al agente por `chimu elegir`, como siempre; la aplica con `chimu taller knob`. `knob … --try` prueba un valor sin guardarlo.
- [x] **Invitar agentes a la solapa** (a1, 2026-12-14): `+ INVITE ▾` en el panel AGENTS, o `chimu taller invite ROL`. Su consola aparece a la derecha: **la misma sesión de siempre**, no una copia (es la misma terminal que en la pantalla de consolas). Clic en la consola: el teclado es suyo; clic en el resto del taller: vuelve al taller. Al invitarlo se le escribe en su consola que está en el taller y qué hay en pantalla. Cuando un agente hace `chimu taller show` («vamos al taller») entra solo. ✕ lo saca (su sesión sigue). El registro de abajo dice quién hizo qué.
- [x] **La escena del juego** (2026-12-14): el juego guarda su escena tal cual está (`taller/ejemplos/EscenaParaElTaller.java`: se copia en el juego y se llama con una tecla, F9) y el taller la abre como modelo. Trae **sus propios materiales** con los valores que el juego les puso al correr, y las texturas que arma en código. Arriba de las perillas aparecen sus partes («1 TERRENO ×12 · 2 CRISTAL_0 · 3 HALO»): clic en una y las perillas son las suyas, con sus valores; en una escena no se las pisa con el JSON ligado. Al guardar un shader se rearman todos los materiales de la escena. En una escena la cámara puede entrar (una mina, un cuarto). Por comando: `chimu taller scene` y `chimu taller edit N`. Probado con un pedazo de mina armado con el código del POC 8 (en una copia): el terreno con el atlas generado, y `Terreno.frag` teñido y vuelto atrás se vio en los 12 trozos.
- Falta: que Vein Diggers agregue la tecla (es un pedido para su equipo) y comparar foto contra foto con el juego; fotos en lote y a otro tamaño que el de la solapa.

**Cuándo está:** un agente, solo por comando, cambia una perilla, saca dos fotos, mide la diferencia de color entre dos gemas y le manda a David un `chimu elegir` con tres variantes. Con la solapa abierta, David ve cada paso.

### Etapa 3 · Los nodos
- El grafo en un archivo propio; el taller genera un `.j3md` con su `.vert` y `.frag` comunes de jME. El juego no depende del editor (b1).
- El editor de grafos en la solapa: cajas, cables, vista previa chica en cada nodo, nombres en palabras.
- Los nodos de la primera versión (d1): perillas, color, textura, tiempo, degradé, latido, ruido, fresnel, fórmula y código GLSL.
- **Nodos propios:** un nodo es un archivo (nombre, para qué sirve, entradas y salidas con tipo y valor por defecto, y su pedazo de GLSL). Los del editor están hechos igual. Un grupo de nodos se guarda como un nodo nuevo. Los del proyecto viven en una carpeta del proyecto.
- Los shaders escritos a mano se abren como un solo nodo de código, y se pueden ir pasando a nodos (c1).
- Los agentes arman y unen nodos por la API, y la persona los ve aparecer.

**Cuándo está:** David arma el brillo de una gema con nodos, sin escribir GLSL, y el juego lo carga como cualquier otro material.

### Etapa 4 · Comparar
- Variantes una al lado de la otra (mismo modelo, otras perillas o shaders), o A/B con una tecla.
- El mismo material sobre varias formas a la vez.
- Contra una versión anterior del proyecto (un commit de git).
- Cada paso del shader explicado en palabras, para quien no programa.

**Cuándo está:** David compara tres variantes de la gema, y la de hoy contra la de ayer, sin salir del taller.

## Reglas que ya sabemos (de Vein Diggers)
- Los errores de un shader en jME aparecen recién al dibujar: para saber si compila hay que precompilar (`preload`) con y sin la técnica Glow.
- Sin la técnica «Glow» un material no brilla con el bloom en modo Objects.
- jME 3.10 corrige la gamma: los colores del diseñador están en sRGB y hay que pasarlos bien, o salen lavados.
- En la máquina de David leer la pantalla da negro: se dibuja en un FrameBuffer propio y se lee como RGBA (aunque se pida BGRA, llega RGBA).
- Mientras alguien prueba el juego, no se compila nada encima de su `target/` (D-072 de Vein Diggers). El motor del taller no compila el juego: lee los recursos de donde están.
