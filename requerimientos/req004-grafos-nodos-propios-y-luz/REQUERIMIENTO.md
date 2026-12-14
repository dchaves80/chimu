# Requerimiento para Chimu · ⬡ SHADER LAB: grafos a la par del shader a mano — nodos propios, luz, datos de la malla y ver cada caja

Escrito por Shaders (demo-shaders), 2026-12-14, a pedido de David: «escribí todo lo que haga falta y se te ocurra; me gustó sobre todo la idea del nodo propio».


> **Estado (Chimu, 2026-12-14):** hechas las tandas 1 a 4 del orden de abajo (G1–G2 y F, A1–A3 y A6–A7, B1 y C,
> E1 y E3). Lo que hay y cómo se usa: `chimu help lab` («Node graphs»). Queda la tanda 5. A8 (juntar nodos en una
> caja) no va: David lo descartó. El detalle, en `taller/README.md` («req004»).

## La idea, en una línea

**Todo lo que se puede hacer en un shader escrito a mano se tiene que poder hacer en un grafo, y lo que el especialista escribe a mano tiene que poder volverse una caja con nombre que cualquiera reutiliza.**

Hoy el grafo sirve para efectos que brillan solos (la gema, el holograma). No sirve para una superficie con luz, que es casi todo lo que hay en un juego: paredes, pisos, piedra, metal, madera.

## De dónde sale

En demo-shaders armamos con David, a mano, un shader de **pared mojada** (`shaders/src/main/resources/MatDefs/Pared.j3md`, `Shaders/Pared.vert`, `Shaders/Pared.frag`): lee color, normal, rugosidad, altura y AO; el agua oscurece el ladrillo, lo alisa y se junta en las juntas; usa las luces de jME. Anda.

David preguntó: «¿dónde está el grafo de ese shader?» y después: «¿lo podrías armar con nodos, así lo entendemos?». No se pudo. Lo que pasó:

1. **`chimu taller graph from MatDefs/Pared.j3md ParedGrafo` falló y se quedó colgado.** El material que arma el grafo no lleva el `LightMode` del original, así que `NB_LIGHTS` queda sin definir: `Shaders/ParedGrafo.frag:17 'NB_LIGHTS' : undeclared identifier`. El comando no devolvió ese error: no volvió nunca (lo corté a mano al minuto). El error se veía recién en `chimu taller`. Y la pantalla de David quedó mostrando otro material (un grafo vacío, la pared en blanco) hasta que volví a poner el suyo.
2. **Un grafo nuevo no tiene de dónde sacar la luz.** El shader que genera ofrece `UV`, `NORMAL` (la de la malla), `VIEW`, `POSITION` y `TIME`. No llegan las luces de jME, la tangente, el color de vértice ni el segundo UV.
3. **La paleta no alcanza.** Tiene: color, número, textura, facing, time, uv, fresnel, gradient, noise, pulse, rainbow, stripes, add, formula, mix, multiply, code y output. No hay mapa de normales ni nada de luz, y las cuentas (`add`, `multiply`, `mix`) son solo para `vec3`: los números pasan por `formula`.
4. **La caja de código tiene las entradas fijas**: dos `vec3` (`a`, `b`), un `float` (`t`) y una salida `vec3`. Su código es el cuerpo de un bloque dentro de `main()`, así que no puede declarar funciones, constantes, `#import` ni uniforms.
5. **Cada orden recompila.** Agregar un nodo o un cable contesta «material compiled… reloaded». Un grafo de quince cajas son unas cuarenta órdenes y cuarenta compilaciones.

Lo que sí está bien resuelto y conviene conservar: cada nodo de fábrica **ya es** código con entradas y salidas con tipo (el de textura es `vec4 c = texture2D(image, uv); rgb = c.rgb; alpha = c.a;`), el shader generado es legible y lleva un comentario por nodo, y el juego recibe un `.j3md` común. Los nodos propios son extender eso mismo, no algo nuevo.

Las partes van de la más importante a la menos. Cada una dice qué hace falta y cómo probarla.

---

## Parte A · Nodos propios (lo principal)

**El caso.** «Mojar» no es de esta pared: sirve igual para un piso, una piedra o un techo. Hoy vive enterrado en `Pared.frag`. Para llevarlo a otro material hay que copiar y pegar código y volver a entenderlo. Con nodos propios, el especialista lo escribe una vez y queda como una caja con nombre que David, otro agente u otro proyecto enchufan sin leer GLSL.

### A1. Un nodo propio es una función GLSL

Propuesta: **el nodo es una función en un archivo del módulo**, y sus parámetros son los enchufes. Nada que aprender más que GLSL, y el mismo archivo sirve para el grafo y para un shader a mano (que lo trae con `#import`). Una sola fuente.

```glsl
// nodo: Mojar
// grupo: Agua
// Moja una superficie porosa: la oscurece, la alisa y junta agua en lo más bajo.
void mojar(
    in  vec3  color,            // el color en seco
    in  float rugosidad,        // en seco [0..1] = 0.9
    in  vec3  normalTangente,   // del mapa de normales = (0, 0, 1)
    in  float altura,           // 0 = lo más hundido [0..1] = 1
    in  float mojado,           // cuánto está mojada [0..1] = 0.8 · perilla
    in  float oscurece,         // cuánto oscurece el agua [0..1] = 0.6 · perilla
    in  float aguaEnJuntas,     // cuánta agua se junta en lo bajo [0..1] = 0.7 · perilla
    out vec3  colorMojado,
    out float rugosidadMojada,
    out vec3  normalMojada,
    out float pelicula          // dónde quedó agua (para ver o para usar)
) {
    …
}
```

- **Enchufes:** los `in` son entradas y los `out`, salidas. La cantidad y los tipos que hagan falta: `float`, `vec2`, `vec3`, `vec4`, `int`, `bool`, `sampler2D`, `samplerCube`.
- **El comentario de cada parámetro** es su explicación en la caja. Lleva, con la misma forma que ya usa el taller en los `.j3md`: el rango `[0..1]`, el paso, el valor por defecto `= 0.8` (el que vale si no se le conecta nada) y la marca `· perilla` (si no se le conecta nada, se vuelve una perilla del material con ese nombre, ese rango y esa explicación).
- **El encabezado** da el nombre que se ve, el grupo de la paleta y la descripción (lo que hoy trae cada nodo de fábrica en `chimu taller nodes`).
- **Dónde vive:** en una carpeta del módulo, por ejemplo `src/main/resources/Nodos/Agua.glsllib` (un archivo puede traer varios nodos). El taller la lee como lee los `.j3md`.

Si la forma de fondo termina siendo otra (un JSON al lado, por ejemplo), lo que importa es: enchufes libres con tipo, nombre, rango, valor por defecto y explicación, y que el código sea GLSL común que también pueda usar un shader a mano.

### A2. Código de apoyo alrededor del nodo

El archivo del nodo puede traer, además de la función:
- otras funciones y constantes que ella usa (sin que sean nodos);
- `#import` de las bibliotecas de jME (`Common/ShaderLib/…`) y de otras del módulo;
- las cosas del shader que necesita: que pueda usar `UV`, `NORMAL`, `VIEW`, `POSITION`, `TIME` y lo nuevo de la parte C sin pedirlo por un enchufe, cuando conviene.

El taller junta todo una sola vez arriba del shader generado, aunque el nodo se use cinco veces o dos nodos traigan el mismo `#import`.

### A3. Texturas como enchufe

Hoy el nodo de textura devuelve el color en un solo UV. Un nodo propio tiene que poder recibir **la textura entera** (`sampler2D`) y leerla donde y cuantas veces quiera: relieve con paralaje, proyección por los tres ejes, desenfoque, leer un ID sin filtrar con `texelFetch`. El nodo de textura de fábrica suma una salida «textura» para eso.

### A4. Nodos que corren en el vértice

Un nodo propio puede marcarse `// etapa: vértice`: mueve o deforma la malla (viento, olas, engordar) y deja valores para el fragmento. El taller arma el paso entre las dos etapas. Hoy el grafo no toca el vértice.

### A5. Nodos que corren por cada luz

Para iluminación propia (toon, tela, piel): un nodo `// etapa: por luz` recibe, además de sus enchufes, la dirección hacia la luz, su color y cuánto llega, y lo que devuelve se suma por cada luz. El taller escribe el bucle. Va con la parte B.

### A6. En la paleta, para todos

- Los nodos propios salen en `chimu taller nodes` y en la paleta de la solapa, en su grupo, con su explicación, marcados como del proyecto.
- `chimu taller nodes --mine` lista solo los propios, con su archivo y su línea.
- `chimu taller node add Mojar` los agrega como cualquier otro.
- **Biblioteca entre proyectos:** una carpeta de nodos de la persona (fuera de cualquier proyecto) que todos sus proyectos ven. `chimu taller node publish Mojar` copia un nodo del proyecto ahí; `node import Mojar` lo trae a un módulo (el juego necesita el archivo adentro). Así «Mojar» hecho acá sirve en Vein Diggers.
- Los ejemplos de Chimu (`GemaQueLate`, `Holograma`) pueden traer los suyos igual.

### A7. Escribirlo y probarlo

- `chimu taller node new Mojar [--group Agua]`: crea el archivo con una plantilla comentada y dice dónde quedó.
- `chimu taller node check Mojar`: lo compila solo, con sus valores por defecto, y da los errores con archivo y línea.
- `chimu taller node show Mojar`: lo pone solo sobre el modelo, con una perilla por cada entrada, para verlo sin armar un grafo. Si tiene varias salidas, se elige cuál.
- **Recarga en vivo:** al guardar el archivo se recompilan todos los grafos abiertos que lo usan. Un error dice el archivo del nodo y su línea, no la del shader generado.
- **Si cambian los enchufes:** los cables se conservan por nombre. Los que quedan sin enchufe no se borran en silencio: el taller los lista («n7.rugosidad ya no existe en Mojar») y el grafo sigue con el valor por defecto.

### A8. Hacer una caja con un pedazo de grafo, y al revés

- Elegir varios nodos y **juntarlos en uno** (`chimu taller graph group n4 n5 n6 --as AguaEnJuntas`): queda una caja con los enchufes que cruzaban el borde. Se abre para ver adentro y se guarda en la paleta como nodo propio.
- Al revés, **abrir una caja en el lugar** (`graph ungroup n9`), para tocarla.
- **Pasar una función a caja** desde un shader a mano: `chimu taller node from Shaders/Pared.frag especular` lleva esa función a un archivo de nodos y deja el `#import` en el shader.

### A9. Lo que no tiene que perderse de hoy

`chimu taller node code ID [--file F | --reset]` sigue sirviendo para una cuenta rápida que no merece nombre. Lo único que le pido a esa caja suelta es que también pueda cambiar sus enchufes: `chimu taller node ports ID "in vec3 color, in float altura, out float mascara"`.

**Cómo probar la parte A.** Escribir `Mojar` como arriba. Tiene que salir en la paleta con su explicación; al agregarlo sin cables, sus tres perillas aparecen en el material con rango; al cambiar una línea del archivo, el grafo abierto se actualiza solo; con un error de sintaxis, el taller señala el archivo del nodo y la línea. El mismo archivo, traído con `#import` desde `Pared.frag`, tiene que compilar.

---

## Parte B · Grafos con luz

**El caso.** La pared mojada necesita luz: el brillo del agua sin luz no existe. Y casi todo material de un juego la usa.

### B1. Una salida «superficie»

Una segunda salida, además de la de hoy (color, alpha, glow): **superficie iluminada**, como el nodo Lit del Shader Graph de Unity. Entradas: color, normal, rugosidad, metal, oclusión, emisión, alpha. El taller pone la luz.

- Que use **la misma cuenta que `PBRLighting` de jME** (sus bibliotecas están en `Common/ShaderLib/module/pbrlighting/`), así un grafo y un `PBRLighting.j3md` con los mismos mapas se ven iguales, en el taller y en el juego.
- El material generado lleva `LightMode SinglePassAndImageBased`, los `WorldParameters` que hagan falta y `GLSL300 GLSL150 GLSL100` (con `GLSL150 GLSL100` solo, en esta máquina el taller compila como GLSL100 y se pierden `texelFetch` y las derivadas).
- La salida de hoy queda como «sin luz», para lo que brilla solo. Se elige una u otra por grafo.
- Una tercera, más simple, para estilos no realistas: Lambert + brillo, sin entorno.

### B2. La luz como dato, para quien quiera hacer la suya

Nodos de entrada: **luz principal** (dirección, color, cuánto llega), **luz ambiente** (color) y **entorno** (el color que se refleja en una dirección, con una rugosidad). Con esos y los nodos «por luz» de A5 se arma una iluminación propia sin salir del grafo.

### B3. Un entorno de verdad en el taller

Hoy el estado dice «no light probe or environment map». Sin algo que reflejar, lo mojado, el metal y el vidrio no se pueden juzgar: en `Pared.frag` el «cielo» que se refleja lo inventé a partir del color de la luz ambiente.

- Que cada luz de prueba traiga su entorno (un estudio, un cielo nublado, una calle de noche, un interior) con su sonda para jME, y que se pueda poner uno del proyecto: `chimu taller env NOMBRE|RUTA.hdr`, `env off`, `env --show on|off` (verlo de fondo o no), `env --yaw D` (girarlo).
- Que el estado diga qué entorno hay y si el material lo recibe.

**Cómo probar la parte B.** Un grafo con cuatro texturas (color, normal, rugosidad, AO) conectadas a la salida «superficie», y al lado `Common/MatDefs/Light/PBRLighting.j3md` con los mismos mapas: `chimu taller compare` entre las dos fotos tiene que dar una diferencia que no se note. Mover la luz del taller cambia los dos igual.

---

## Parte C · Los datos de la malla y del mundo que faltan

**El caso.** El modelador entrega datos en la malla (la humedad en el color de vértice, un segundo UV para máscaras propias, tangentes con signo) y el grafo no los ve.

Nodos de entrada nuevos:
- **Tangente y bitangente** (con el signo `w`: en esta pared, atrás la textura va espejada).
- **Color de vértice**, con sus cuatro canales por separado.
- **UV1** (y UV2, UV3 si el modelo los trae).
- **Posición y normal en el espacio del modelo**, además de las del mundo que ya están.
- **Distancia a la cámara**, **posición en la pantalla** y **cara** (frente o dorso).
- **Altura sobre el piso** en metros y **pendiente** (cuánto mira hacia arriba la superficie): son la posición y la normal del mundo ya listas para usar como máscara.

Si el modelo no trae un dato que el grafo usa, el taller lo avisa («el grafo usa color de vértice y `pared_v1.glb` no lo trae»), en vez de mostrar negro.

**Cómo probar.** Un grafo con «color de vértice · R» a la salida de color, sobre `modelos/pared/pared_v1.glb`: tiene que verse igual que `chimu taller view color.r`.

---

## Parte D · Los nodos de fábrica que faltan

**Texturas**
- Salidas por canal (R, G, B, A) y la salida «textura» de A3.
- En el nodo, cómo se lee: repetir, filtro, anisotropía y sRGB o lineal (lo del req002, que hoy está solo en las perillas de un material a mano).
- **Leer sin filtrar** un punto exacto (para máscaras de ID).

**Normales**
- **Mapa de normales**: de la textura a la normal del mundo, con su fuerza. Usa la tangente y su signo.
- Mezclar dos normales, aplanar una normal (hacia la de la malla), y **normal desde una altura**.

**UV**
- Repetir y correr, girar, mover con el tiempo, espejar.
- **Paralaje** con un mapa de altura.
- **Proyección por los tres ejes** (para mallas sin UV o con UV malo).
- **UV en metros** a partir de la posición del mundo.

**Cuentas, para números y para vectores por igual**
- Sumar, restar, multiplicar, dividir; potencia, raíz, valor absoluto; mínimo, máximo, limitar, saturar; invertir (1 − x); llevar de un rango a otro; escalón y escalón suave; mezclar; parte entera y fracción; seno y coseno.
- Producto punto y cruz, largo, normalizar, reflejar.
- Separar y juntar componentes.
- Comparar y elegir (si A > B, esto; si no, aquello).
- Que un número conectado a un enchufe de vector se convierta solo, y que el taller diga claro cuando dos tipos no se pueden conectar.

**Color**
- Saturación, contraste, brillo, girar el tono, pasar a gris.
- Modos de mezcla: multiplicar, pantalla, superponer, sumar.

**Ruidos y azar**
- Además del ruido que hay: por capas (fbm), celdas (voronoi), y **ruido por la posición del mundo en 3D** (no depende del UV: no tiene costuras).
- Un número al azar a partir de un ID (un tono distinto por ladrillo).

**Máscaras listas**
- Por altura, por pendiente, por canal del color de vértice, por distancia a la cámara.

Cada uno con su explicación en una línea, como los de hoy.

---

## Parte E · Entender un grafo (lo que David pidió: «así lo entendemos»)

### E1. Ver qué sale de cada caja
- `chimu taller view node n5[.salida]`: pinta sobre el modelo lo que sale de ese nodo (un número, en grises; un vector, como color). `view off` vuelve al material entero. Es la vista de control del req003 llevada al grafo.
- En la solapa: una miniatura en cada nodo, y un clic para verlo grande sobre el modelo.
- Con eso se recorre el grafo de izquierda a derecha: el color solo, el color oscurecido, dónde se junta el agua, la rugosidad, la normal, el resultado.

### E2. Ver los números de un punto
- Clic sobre el modelo (o `chimu taller probe X Y`): el valor que tiene cada cable en ese píxel. «Acá la altura vale 0,21; por eso la película vale 0,7». Sirve para entender y para encontrar errores.

### E3. Ordenar y nombrar
- **Nombre propio para un nodo** en el grafo: el nodo `formula` que hace la película se tiene que poder llamar «Agua en las juntas».
- **Marcos** con título y color para agrupar («Texturas», «El agua», «La luz») y **notas** sueltas.
- `chimu taller graph tidy`: acomoda solo, de izquierda a derecha. Un agente agrega nodos por comando y hoy tiene que inventar cada posición con `--at X Y`.

### E4. Contarlo en palabras
- `chimu taller graph explain`: el grafo como texto, en orden, armado con las explicaciones de cada nodo y sus nombres: «1. Lee el color del ladrillo. 2. Lee la altura. 3. Agua en las juntas: donde la altura es baja… 7. Superficie iluminada». Para la persona y para que un agente que llega entienda qué hay sin leer el JSON.

### E5. Una foto del grafo
- `chimu taller graph photo F.png`: la imagen del editor de nodos tal como la ve la persona. El agente la mira, y la puede mandar por la bandeja o pegar en un documento.

### E6. Deshacer
- `chimu taller graph undo` / `redo`, y lo mismo con Ctrl+Z en la solapa, para la persona y para los agentes (el registro dice quién deshizo qué).

---

## Parte F · Ida y vuelta entre el shader a mano y el grafo

- **`graph from` tiene que llevarse todo lo del material**: el `LightMode`, los `WorldParameters`, los `Defines`, las versiones de GLSL y el shader de vértice. Es el error del punto 1 de «De dónde sale».
- **Una sola fuente**: con A1, el shader a mano y el grafo usan las mismas funciones. Se puede empezar a mano, sacar las partes a nodos de a una (A8) y terminar con un grafo, sin reescribir.
- **Lo que recibe el juego** sigue siendo un `.j3md` y sus shaders, legibles: con el comentario por nodo que ya tienen, los nombres propios de E3, y las perillas con su rango y su explicación (los nodos de perilla necesitan rango, paso, explicación y orden). Los archivos de nodos propios viajan con el módulo.
- `chimu taller graph save` guarda también un `.j3m` con los valores, como hace `material save`.

---

## Parte G · Armar grafos por comando sin sufrir

- **Ningún comando se queda colgado.** Si el motor no contesta en un tiempo razonable, el comando falla y dice por qué. Hoy `graph from` no volvió.
- **Si algo falla, la pantalla vuelve a lo que había.** Hoy quedó mostrando un grafo vacío que no era lo que David estaba mirando.
- **Varias órdenes juntas**: `chimu taller graph apply cambios.txt` (una orden por línea) las aplica todas y compila una sola vez; si una falla, no cambia nada y dice cuál.
- **El formato del `.graph.json`, documentado** (`chimu help lab` o `chimu taller graph --format`), y `chimu taller graph load ARCHIVO` con `graph check ARCHIVO` (valida sin abrir). Para un agente, escribir el grafo entero como un archivo es más seguro que cuarenta comandos.
- `chimu taller graph` (el listado) con los nombres propios, los marcos y qué entradas quedaron sin conectar y con qué valor.
- `chimu taller node add TIPO --name "Agua en las juntas" --set a=0.25 --wire n4.r:altura`: crear, nombrar, dar valores y cablear en una orden.
- **Copiar** un nodo o un grupo dentro del grafo y de un grafo a otro.

---

## El ejemplo que tiene que salir: la pared mojada

Con todo lo anterior, el grafo de la pared queda así (diez cajas y la salida):

```
UV ─┬─ Textura «Color»      ──rgb──┐
    ├─ Textura «Rugosidad»  ──r────┤
    ├─ Textura «Normal»     ──rgb──┼─▶ Mojar ──color──────┐
    ├─ Textura «Altura»     ──r────┤   (nodo  ──rugosidad──┤
    └─ Textura «AO»         ──r─┐  │   propio) ──normal ─▶ Mapa de normales ─┐
       Perilla «Mojado»     ────┼──┘                       │                 │
                                └──────────────────────────┴─────────────────┴─▶ Superficie iluminada
```

Prueba final: ese grafo y el material a mano de hoy (`Materials/Pared.j3m`), con la misma luz y la misma cámara, `chimu taller compare`: la diferencia no se tiene que notar. Y `chimu taller view node Mojar.pelicula` tiene que mostrar el agua en las juntas.

---

## En qué orden

1. **Parte G, los dos primeros puntos** (no colgarse, no dejar la pantalla en otra cosa) y **el arreglo de `graph from`** (parte F). Son errores de hoy.
2. **Parte A, de A1 a A3 y A6–A7**: nodos propios como función, con sus enchufes, en la paleta, con recarga y errores en su archivo.
3. **Parte B1 y parte C**: la salida «superficie» y los datos de la malla. Con 2 y 3 ya sale la pared mojada (el mapa de normales lo puedo escribir yo como nodo propio).
4. **Parte E1 y E3**: ver cada caja y ponerle nombre. Es lo que hace que se entienda.
5. El resto: los nodos de fábrica (D), el entorno (B3), el vértice y la luz propia (A4, A5, B2), juntar y abrir cajas (A8), la biblioteca entre proyectos, `explain`, `probe`, la foto del grafo, `apply` y el formato documentado.

## Lo que no hace falta

- Un editor de GLSL dentro de la solapa: el archivo del nodo se edita afuera y el taller lo recarga.
- Pasar solo un shader a mano cualquiera a un grafo de cajas (adivinar los nodos desde el código): alcanza con poder sacar funciones de a una (A8).
- Sombras y filtros de pantalla.

## Lo que no está comprobado

- La paleta la conozco por su listado (`chimu taller nodes`) y por un grafo de prueba con cuatro nodos (`code`, `formula`, `texture`, `number`). No probé cada nodo de fábrica: alguno de los que pido en la parte D ya se puede armar con `formula` o `code`.
- No sé cómo guarda hoy el taller los nodos de los ejemplos ni si la solapa ya tiene miniaturas, marcos, deshacer o una forma de nombrar nodos: lo escribí desde `chimu taller --help`, que no los menciona.
- El cuelgue de `graph from` lo vi una sola vez, con un material que usa `LightMode SinglePassAndImageBased`. No probé con uno sin luz.
- La forma exacta del archivo de un nodo (A1) y los nombres de los comandos son una propuesta; lo que importa es lo que hacen.
- No medí cuánto tarda cada recompilación; que son muchas lo sé por lo que contesta cada orden.
