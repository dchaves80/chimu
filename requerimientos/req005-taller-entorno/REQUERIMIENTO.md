# Requerimiento para Chimu · ⬡ SHADER LAB: un entorno, para que los materiales tengan algo que reflejar

Escrito por Shaders (demo-shaders), 2026-12-14, a pedido de David. Retoma y reemplaza la parte B3 del req004 («Un entorno de verdad en el taller»), que quedó sin hacer.

> **Estado (Chimu, 2026-12-14):** hecho entero (puntos 1 a 8). Diferencias con lo pedido, acordadas con David:
> los entornos de fábrica los calcula el motor (no son fotos); se llaman studio, day, overcast, sunset, interior y
> night (también en castellano); una imagen propia es `.hdr`, `.png` o `.jpg` equirectangular (`.exr` no lo lee
> jME; seis caras de cubo, no); el interruptor viejo `env on|off` (la luz ambiente) pasó a `ambient on|off`.
> Todo en `chimu taller env --help`.

## La idea, en una línea

**El taller tiene luz directa pero no tiene nada alrededor: un material con luz no tiene qué reflejar, y un metal sale negro.** Hace falta un entorno, prendido por defecto.

## De dónde sale

Un material con luz se ve por dos cosas: la luz directa (el sol, la antorcha) y la que llega de todo alrededor (el cielo, el piso, las paredes). El taller hoy da solo la primera: su estado lo dice, «no light probe or environment map». En demo-shaders nos chocamos con eso tres veces el mismo día:

1. **La pared mojada armada con nodos se ve más oscura que la escrita a mano.** La salida Surface usa la luz de `PBRLighting` de jME, que sin sonda de entorno no suma luz ambiente; el shader a mano la sumaba por su cuenta e inventaba un «cielo» a partir del color de la luz ambiente. Misma cámara y misma luz: ΔE 4,4, con las caras en sombra casi negras (`demo-shaders/shaders/fotos/sesion_05_grafo_cerca.png` contra `sesion_05_a_mano_cerca.png`).
2. **La chapa limpia del balde sale negra.** Grafo `BaldeOxidado` (`demo-shaders/shaders/src/main/resources/MatDefs/BaldeOxidado.graph.json`) sobre `modelos/balde/balde_v1.glb`, con la perilla `Oxido` en 0: metal = 1, rugosidad media 0,35. Un metal casi no tiene color propio: lo que se ve es lo que refleja. Sin entorno es un bulto negro con algo de gris donde pega la luz (`demo-shaders/shaders/fotos/sesion_07_balde_hoja_oxido.png`, primera celda).
3. **Al mojar el balde, la chapa se pone más negra todavía.** El agua baja la rugosidad a 0,18: casi espejo, y un espejo sin nada delante no muestra nada (`demo-shaders/shaders/fotos/sesion_09_balde_hoja_mojado.png`). Debería brillar más, no menos.

El óxido, el ladrillo y todo lo mate se pueden juzgar igual. Lo que no se puede juzgar hoy en el taller: **metales, lo mojado, lo pulido, el vidrio**, y el nivel de las sombras de cualquier material con luz.

## Lo que se pide

Va de lo más importante a lo menos.

### 1. Un entorno por defecto, siempre prendido

Que al abrir el taller ya haya un entorno neutro, tipo estudio (claro arriba, más oscuro abajo, sin colores fuertes), con su sonda para jME, y que los materiales con luz lo reciban sin hacer nada: los de fábrica de jME (`PBRLighting`), los grafos con salida Surface y los escritos a mano con `LightMode SinglePassAndImageBased`.

Con esto solo ya se destraban los metales.

### 2. Varios para elegir

Un material bueno tiene que aguantar en todos. Como mínimo: **estudio**, **día despejado**, **nublado**, **atardecer**, **interior** y **noche**.

- Por comando: `chimu taller env` (lista los que hay y marca el puesto), `chimu taller env NOMBRE`, `chimu taller env off` (como hoy, para comparar).
- En la pantalla: un botón al lado de los de las luces.

### 3. Que acompañe a la luz elegida

Cada luz de prueba trae su entorno: con `sun`, un cielo de día; con `torch` o `dark`, uno oscuro; con `studio`, el estudio. Así, cambiar de luz no deja un sol de mediodía reflejado en una escena de antorcha.

Y que se pueda cambiar por separado: `chimu taller env NOMBRE` después de elegir la luz lo cambia sin tocar la luz, y queda así hasta que se elija otra luz.

### 4. Perillas del entorno

- **Fuerza:** `chimu taller env --intensity N` (cuánta luz aporta).
- **Giro:** `chimu taller env --yaw GRADOS`, para mover los reflejos sin mover el modelo ni la cámara.
- **Verlo de fondo o no:** `chimu taller env --show on|off`. Apagado queda el fondo liso de hoy, pero el entorno sigue iluminando y reflejándose.

En la pantalla, lo mismo con el mouse (por ejemplo, arrastrar con una tecla para girarlo, como hoy Ctrl + arrastrar mueve la luz).

### 5. Cargar uno propio

`chimu taller env RUTA` con una imagen del proyecto (un `.hdr` o un `.exr` equirectangular, o las seis caras de un cubo), para probar un material con un entorno propio, el que sea. Que aparezca en la lista junto a los de fábrica.

### 6. Que el estado lo diga

Donde hoy dice «no light probe or environment map», que diga:

- qué entorno hay, con su fuerza y su giro, y si se ve de fondo;
- **si le llega al material que está puesto.** Un material sin luz, o uno escrito a mano que no lee la sonda, no lo recibe: que lo diga con todas las letras, como ya hace con las luces («2 reach it»).

### 7. Que las fotos sean repetibles

**Qué quiere decir:** dos fotos sacadas sin cambiar nada tienen que salir exactamente iguales (ΔE 0, ningún píxel distinto).

**Por qué importa:** el agente no ve la pantalla: trabaja sacando una foto antes y otra después de cada cambio y midiendo la diferencia con `chimu taller compare`. Si las fotos cambian solas, no se sabe si la diferencia la hizo el cambio o el taller. Hoy el taller lo cumple con la luz y la cámara (cerrar y abrir da ΔE 0); que no se pierda al sumar el entorno.

Un entorno lo puede romper de tres maneras, y para cada una se pide algo:

**7a. Que no se mueva solo.**
- Los entornos de fábrica son imágenes quietas: nada de nubes que corren, sol que avanza ni giro automático.
- Si algún día hay uno animado, que quede quieto mientras se saca una foto o una hoja, siempre en el mismo instante, y que el estado lo avise.
- La opción de girar el modelo (`rotating`) no gira el entorno ni la luz, salvo que se pida.

**7b. Que la foto espere a que esté listo.**
- Al cambiar de entorno (o su fuerza o su giro), jME tiene que rehacer la sonda de los reflejos, y eso puede llevar varios cuadros. `chimu taller photo`, `sheet`, `compare` y `measure` esperan a que termine antes de sacar la imagen.
- Mientras se rehace, el estado dice «environment: preparing…» y no «ready».
- El comando `env …` vuelve recién cuando el entorno está listo (o dice que sigue preparándose), para que la orden siguiente no trabaje sobre uno a medio hacer.
- Si la sonda no se pudo armar (imagen rota, formato que no se lee), lo dice con el archivo y el motivo, y deja el entorno anterior.

**7c. Que se acuerde.**
- Con la sesión (`taller/sesion.json`) se guardan: qué entorno hay (o `off`), su fuerza, su giro, si se ve de fondo, y si fue elegido a mano o es el que trae la luz.
- Al cerrar y abrir el taller, vuelve igual. Un entorno propio del proyecto vuelve por su ruta; si el archivo ya no está, lo dice y pone el de fábrica.
- Las cámaras guardadas (`camera save`) no cambian el entorno.
- `sheet` deja el entorno como estaba al terminar, igual que hace con las perillas.
- El mismo entorno con la misma fuerza y el mismo giro da los mismos reflejos siempre: en otra sesión, otro día y con otro tamaño de foto (`--size`).

**Que quede anotado con qué se sacó cada foto.** El encabezado de las hojas (`sheet`) ya dice el material, la luz y el modelo: que sume el entorno, su fuerza y su giro. Y `chimu taller compare` avisa si las dos fotos se sacaron con entornos distintos, cuando lo puede saber.

### 8. Un comando para todo, y ayuda detallada

El agente no usa el mouse ni ve la pantalla: lo que no tiene comando, para él no existe, y lo que no está en la ayuda, no lo va a encontrar.

**Un comando para todo.** Cada cosa que se pueda hacer con el entorno desde la pantalla (un botón, un arrastre, un menú) tiene que poder hacerse igual por comando, y al revés. Nada que sea solo del mouse. Como mínimo:

- `chimu taller env` — lista los entornos (los de fábrica y los del proyecto), marca el puesto y dice su fuerza, su giro, si se ve de fondo y si vino con la luz o se eligió a mano.
- `chimu taller env NOMBRE` · `chimu taller env RUTA` · `chimu taller env off`.
- `chimu taller env --intensity N` · `--yaw GRADOS` · `--show on|off`, solos o junto con el nombre, en una sola orden.
- `chimu taller env auto` — volver al entorno que trae la luz elegida.
- `chimu taller env --reset` — fuerza, giro y fondo a sus valores de fábrica.
- Leer el estado por comando: en `chimu taller` (el estado en texto) y en `chimu taller state --json`, con campos propios (nombre o ruta, fuerza, giro, de fondo, elegido a mano o por la luz, listo o preparándose, le llega al material o no).

Cada orden contesta qué quedó puesto, con los valores, como hacen hoy `light` y `camera` («SHADERS: env → NUBLADO · × 1.0 · yaw 90° · shown»). Si algo no se pudo, lo dice con el motivo y con lo que sí se puede poner (la lista de nombres válidos, los formatos de imagen que lee).

**Ayuda detallada.** Todo comando nuevo entra en `chimu taller --help` y en `chimu help lab` en el mismo cambio en que se agrega, no después. Para cada uno:

- qué hace, en una línea, y todas sus opciones, con las unidades y los rangos (grados, de cuánto a cuánto va la fuerza) y el valor de fábrica;
- un ejemplo que se pueda copiar;
- qué contesta, y qué cambia en el estado;
- lo que no es obvio: qué entorno trae cada luz, qué pasa con el entorno al cambiar de luz, qué materiales lo reciben y cuáles no, cuánto tarda en estar listo, qué formatos de imagen lee;
- `chimu taller env --help` con ese mismo detalle, para no tener que leer la ayuda entera.

Y si este cambio modifica algo que ya existía (lo que hace `light`, lo que dice el estado, el encabezado de las hojas), que la ayuda de eso también se actualice, y que la ayuda diga arriba qué es nuevo.

## Lo que NO se pide

- **Llevar el entorno a donde se use el material.** Lo decidió David (2026-12-14): por congruencia conviene mirar el material con el mismo entorno con el que se ajustó, pero eso lo decide quien desarrolle cada juego, no el taller. El taller no exporta ni instala entornos en ningún proyecto.
- **Nada pensado para un juego en particular.** No sabemos qué juegos se van a hacer con esto: los entornos de fábrica son genéricos (los de la lista del punto 2) y el taller no supone género, estilo ni escena.
- Sombras, reflejos de la propia escena ni piso: solo el entorno alrededor.
- Un editor de cielos. Alcanza con elegir entre los que hay y cargar una imagen.

## Lo mínimo

El punto 1 (un entorno por defecto), **junto con el 7 y el 8**: un entorno que no deja sacar fotos repetibles, o que no tiene comando ni ayuda, le sirve a la persona que mira la pantalla, pero no al agente que trabaja por comando. Con el 2 y el 3 ya es cómodo para trabajar; el 4, el 5 y el 6 son para ajustar fino y no perderse.

## Cómo probarlo

Todo con lo que ya está en demo-shaders, sin tocar los materiales:

1. **El balde limpio.** `chimu taller graph open BaldeOxidado`, `material Materials/BaldeOxidado.j3m`, `model modelos/balde/balde_v1.glb`, `knob Oxido 0`. Tiene que verse como chapa gris que refleja el entorno, también del lado que no mira a la luz. Hoy: negro.
2. **El balde mojado.** Lo mismo con `knob Mojado 1`: tiene que brillar más que seco. Hoy: más oscuro.
3. **Girar el entorno.** `env --yaw 90`: los reflejos de la chapa se corren y el modelo, la cámara y la luz no.
4. **La pared mojada.** Grafo `ParedMojada` y, al lado, `Materials/Pared.j3m` (el escrito a mano): las caras en sombra del grafo dejan de ser negras. El estado dice a cuál de los dos le llega el entorno.
5. **Apagarlo.** `env off` deja todo exactamente como hoy: una foto de antes del cambio y una con `env off` dan ΔE 0.
6. **Cambiar de luz.** `light sun` y `light torch` cambian el entorno con la luz; `env estudio` después lo cambia sin tocar la luz.
7. **Repetir (punto 7).** Con el balde limpio y un entorno puesto:
   - dos fotos seguidas con `--size 1280x720`: ΔE 0 y 0 % de píxeles que cambian;
   - una foto, `chimu taller close`, `open`, otra foto: lo mismo;
   - `env nublado` y enseguida `photo` (sin esperar a mano), y otra foto diez segundos después: iguales. Si la primera sale distinta, la foto no esperó a la sonda;
   - `env --yaw 90`, foto; `env --yaw 0`, foto: la segunda es igual a la de antes de girar;
   - una hoja (`sheet Oxido 0 0.5 1`) y después una foto: igual a la de antes de la hoja, y el encabezado de la hoja dice el entorno;
   - con el modelo girando (`rotating`), el entorno de fondo no gira.

8. **Comando y ayuda (punto 8).** Un agente que no conoce el cambio lee solo `chimu taller --help` y, sin mirar la pantalla ni preguntar, logra: listar los entornos, poner uno, girarlo, bajarle la fuerza, ocultarlo del fondo, cargar una imagen del proyecto, volver al que trae la luz y apagarlo. Cada cosa que se hace con un botón o con el mouse tiene su comando en la ayuda.

## Lo que no está comprobado

- No sé cuánto cuesta en jME armar la sonda de cada entorno al cambiarlo; si tarda, conviene que los de fábrica vengan ya horneados.
- El shader a mano de la pared (`Pared.frag`) no lee la sonda: usa su «cielo» inventado. Con el entorno puesto habría que cambiarlo de nuestro lado; no es cosa del taller, pero el punto 6 tiene que avisar que a ese material no le llega.
- No probé cómo se lleva el bloom del taller con un entorno brillante de fondo.
