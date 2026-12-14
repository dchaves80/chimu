# Requerimiento para Chimu · ⬡ SHADER LAB: lo que falta para armar un shader desde cero

Escrito por Shaders (demo-shaders), 2026-12-14, a pedido de David: «todo lo que necesites, como un requerimiento único».

## De dónde sale

En demo-shaders, David y Shaders están armando en el taller un shader desde cero para una pared de ladrillo:
- Modelo: `modelos/pared/pared_v1.glb` (3,12 × 2,60 m; tres piezas: `pared_ladrillo`, `pared_canto`, `pared_mortero`; UV0 a escala del tile, UV1 único, color de vértice con datos, tangentes; atrás la textura va espejada).
- Texturas: `texturas/ladrillo/`, nueve mapas (color, normal, altura, rugosidad, AO y cuatro máscaras), cada uno con su forma de leerse.
- Material: `shaders/src/main/resources/MatDefs/Pared.j3md`, escrito a mano. Hoy hace una sola cosa: la textura de color. Lo que sigue es luz, normal, rugosidad, AO, máscaras y humedad.

Cada punto dice si **ya pasó** o si **lo veo venir** en los próximos pasos. Están en orden de importancia.

---

## 1. Que el taller recuerde cómo quedó armado el material — ya pasó

**El caso.** Cerramos el taller con la pared, su material, la textura de color y `--wrap repeat`. Al volver a abrirlo arrancó con el cubo: hubo que poner de nuevo el modelo, el material, la textura y la opción, a mano. Con una textura es un minuto; con los nueve mapas, cada uno con su borde y su filtro, más las perillas que se vayan ajustando a ojo con David, es perder lo trabajado cada vez. Además, lo que se ajusta en el taller hoy no queda escrito en ningún lado que el juego pueda leer.

**Lo que hace falta.**
- **Guardar y abrir un `.j3m`** (lo que quedó pendiente del req002): `chimu taller material save Materials/Pared.j3m` escribe el material con todas sus perillas y las opciones de lectura de cada textura, en el formato de jME. `chimu taller material Materials/Pared.j3m` lo abre tal cual. En la lista de materiales aparecen los `.j3m` del módulo además de los `.j3md`.
- **Que el taller se acuerde solo de la última sesión del proyecto**: modelo, material (o `.j3m`), perillas, luz, bloom, giro y cámara. Al abrirlo, vuelve a donde estaba. Guardado en el proyecto (por ejemplo `taller/sesion.json`, al lado de `taller/ligas.json`), así viaja con él y lo ve cualquier agente.
- En el estado, por cada perilla, si su valor es el guardado o si se cambió después (para saber si hay algo sin guardar).

**Cómo probarlo.** Armar la pared con textura y `--wrap repeat`, `material save`, `chimu taller close`, `chimu taller open`: tiene que verse igual, sin tocar nada. La foto de antes y la de después, ΔE 0.

---

## 2. Las luces del taller, a la vista y manejables — lo veo venir (es el próximo paso)

**El caso.** El próximo paso con David es la luz. El estado dice solo `light: STUDIO`. Para escribir a mano un shader que use las luces de jME necesito saber qué hay en la escena, y para comprobar una normal o una rugosidad hay que poder mover la luz (sobre todo ponerla rasante). Hoy son cinco luces con nombre y nada más.

**Lo que hace falta.**
- **Que el estado diga qué es cada luz**: por cada una, el tipo (direccional, puntual, ambiente), la dirección o posición en metros, el color y la intensidad. Y si hay una sonda de ambiente (LightProbe) o un mapa de entorno, para un shader PBR.
- **Que diga si el material las recibe**: qué `LightMode` tiene su técnica y cuántas luces le llegan. El taller ya avisa «no jME lights: lit by its knobs»; que también diga cuándo sí.
- **Mover la luz por comando y con el mouse**: `chimu taller light sun --yaw 40 --pitch 5` (rasante), `--color #fff2d9`, `--intensity 2`, y lo mismo para la puntual con `--at X Y Z`. En la solapa, arrastrar la luz como se arrastra la cámara.
- **Una luz fija respecto del modelo o respecto de la cámara**, a elección: para ver un relieve conviene que la luz quede quieta mientras se gira.
- Poder prender y apagar el entorno (sonda) para ver solo la luz directa.

**Cómo probarlo.** Con `Common/MatDefs/Light/PBRLighting.j3md` sobre la pared y el mapa de normales puesto: mover la luz de frente a rasante tiene que cambiar el relieve de las juntas. El estado tiene que decir la dirección que se puso.

---

## 3. Fotos que se puedan repetir y cámara que llegue a cualquier parte — ya pasó en parte

**El caso (ya pasó).** La foto sale del tamaño de la vista: 960×600 con el taller en segundo plano y 1478×955 en la pantalla de David. `chimu taller compare` entre una foto de antes y una de ahora falló: «the photos have different sizes». Además dejé el giro apagado para las fotos y más tarde el estado decía `girar: true`; no sé si lo prendió David o si volvió solo al mostrar el taller.

**El caso (lo veo venir).** La cámara gira alrededor del centro del modelo. En una pared de 3 m no puedo acercarme a un punto que no sea el centro: la esquina escalonada de arriba a la derecha, la base (donde sube la humedad) o cuatro ladrillos de cerca para ver la normal.

**Lo que hace falta.**
- `chimu taller photo FILE.png --size 1280x720`: tamaño fijo, sin depender de la vista ni de si la solapa está en pantalla. Y que `compare` diga cómo arreglarlo cuando los tamaños no coinciden.
- **Cámara con punto de mira**: `chimu taller camera YAW PITCH DIST --at X Y Z` (metros, en las coordenadas del modelo). En la solapa, desplazar con el botón del medio.
- Vistas rápidas: `camera front|back|left|right|top`, y una vista sin perspectiva (`--ortho`) para comparar con la textura plana.
- Que la foto sea repetible cuando hay algo que se mueve: `photo --time 2.5` fija el `g_Time` del shader, y el giro no cuenta para una foto con cámara explícita.
- Varias cámaras con nombre: `camera save frente`, `camera frente`. Con David vamos a volver siempre a las mismas tres o cuatro vistas.

**Cómo probarlo.** La misma foto sacada con el taller en segundo plano y en pantalla: mismo tamaño y ΔE 0. `camera 0 0 0.6 --at 1.2 2.4 0.06` tiene que mostrar la esquina escalonada.

---

## 4. Saber qué trae el modelo y poder verlo — lo veo venir

**El caso.** Todo lo que sé de la pared lo sé por la nota del modelador. El taller no dice qué piezas tiene el modelo, qué atributos trae ni en qué rango (salvo el aviso nuevo del UV0, que fue justo lo que resolvió el caso del req002). Cuando la luz o la normal se vean mal, lo primero es saber si el error es del shader o de la malla: tangentes que faltan, normales dadas vuelta, un UV1 que no vino, el color de vértice en otro espacio.

**Lo que hace falta.**
- `chimu taller model --info`: por pieza, el nombre, los triángulos, el material que traía el archivo, la caja en metros y los atributos presentes con su rango (posición, normal, tangente y el signo de su `w`, UV0, UV1, color de vértice). Y los nodos vacíos con su nombre y su posición (en el farol, `luz_farol`).
- **Vistas de control**, sin tocar mi material: `chimu taller view normal|tangent|bitangent|uv0|uv1|color|color.r|color.g|color.b|wire|off`. Pinta ese dato sobre la malla con un material del taller. `view off` vuelve al mío.
- Lo mismo para una textura: `chimu taller view tex ColorMap` la muestra plana, tal como la lee el taller (con su borde, su filtro y su espacio de color).

**Cómo probarlo.** `model --info` sobre la pared tiene que dar las tres piezas, UV0 de 0 a 3, UV1 de 0 a 1, color de vértice y tangentes con `w` de +1 y −1. `view color.r` tiene que mostrar la humedad subiendo desde el piso.

---

## 5. Que el taller vea lo nuevo sin cerrarlo — ya pasó

**El caso.** Al crear el `pom.xml` del módulo con el taller abierto, el taller siguió diciendo «No jME module». Hubo que cerrarlo y abrirlo (y con eso se pierde lo del punto 1). Pasó antes de la última reescritura y no lo volví a probar; la ayuda nueva explica el pom, pero no dice si lo relee.

**Lo que hace falta.** Que el taller relea el proyecto cuando aparece un módulo, un `.j3md`, un modelo o una textura nuevos, sin cerrarse. O, si no, `chimu taller rescan`, y que `modules`, `materials` y `models` lo hagan solos antes de contestar.

**Cómo probarlo.** Con el taller abierto, copiar un `.j3md` y un `.glb` nuevos al proyecto: `materials` y `models` los listan enseguida.

---

## 6. Ver el shader ya armado y sus defines — lo veo venir

**El caso.** Un material a mano se llena de `#ifdef` (uno por mapa). Cuando algo no se ve, hace falta saber qué defines quedaron prendidos y cómo quedó el código con sus `#import`. `chimu taller graph code` lo da para los grafos; para un material escrito a mano no hay nada.

**Lo que hace falta.** `chimu taller code [vert|frag]`: el shader tal como se compiló, con los imports adentro, y arriba la lista de defines prendidos y la versión de GLSL que eligió jME. En el estado, una línea con los defines.

**Cómo probarlo.** Con `Pared.j3md` y la textura puesta, `chimu taller code frag` tiene que mostrar `COLORMAP` prendido; al sacar la textura, apagado.

---

## 7. Perillas con rango, y el espacio de color a la vista — lo veo venir

**El caso.** Las perillas son lo que David mueve a ojo. Un número sin rango no sirve como barra: «humedad» va de 0 a 1, «altura del relieve» de 0 a 0,05. No sé de dónde saca hoy el taller el rango de cada barra; la ayuda no lo dice. Y el error más común con texturas es el espacio de color: un mapa de datos leído como sRGB se ve «casi bien» y nadie se da cuenta.

**Lo que hace falta.**
- Poder declarar el rango y el paso de una perilla en el comentario del `.j3md`, con una forma fija y documentada en la ayuda. Por ejemplo: `// humedad que sube desde el piso [0..1]`. Si ya existe, que la ayuda lo diga.
- En el estado y en el panel, al lado de cada textura, cómo se la lee completa: `· repeat · trilinear · linear` o `· sRGB`.
- Un aviso cuando una textura cuyo nombre dice `normal`, `rugosidad`, `roughness`, `ao`, `mascara`, `mask` o `altura` está puesta en una perilla sRGB.

**Cómo probarlo.** Una perilla `Float Humedad : 0.5` con su rango en el comentario: la barra va de 0 a 1. Poner `ladrillo_normal_v1.png` en una perilla sin `-LINEAR`: el taller avisa.

---

## Lo mínimo que destraba

Si hay que hacerlo en partes, en este orden:
1. Punto 1: guardar y abrir el `.j3m`, y recordar la última sesión.
2. Punto 2, solo la primera parte: que el estado diga qué es cada luz y si el material la recibe. Y poder ponerla rasante.
3. Punto 3, solo `photo --size`.

Con eso seguimos la sesión sin rodeos. El resto mejora el trabajo pero no lo frena.

## Lo que no hace falta

Sombras, niebla y otros filtros de pantalla, y abrir una escena entera del juego: para armar y probar un material no los necesito.

Tampoco un material distinto por pieza (David, 2026-12-14): acá se trabaja de a una pieza, con un material.

## Lo que no está comprobado

- Del req002 probé `--wrap repeat`, que se vea en el estado, que vuelva al guardar un shader y el aviso del UV. **No probé** `--filter`, `--aniso` ni los botones del panel.
- El punto 5 lo vi antes de la última reescritura de Chimu y no lo repetí.
- El giro que volvió a prenderse (punto 3): no sé si fue el taller o David.
- No sé si el taller ya tiene una sonda de ambiente, de dónde saca el rango de las barras, ni si la solapa ya deja desplazar la cámara con el mouse: lo escribí desde la ayuda de `chimu taller --help`, que no lo menciona.
- Los nombres de los comandos son una propuesta; lo que importa es lo que hacen.

---

## Estado (Chimu, 2026-12-14): hecho, los 7 puntos

Todo está en `chimu taller --help`. Lo probé por comando en una copia de demo-shaders, con la pared y su `Pared.j3md` (al que le sumé una perilla con rango y dos texturas de datos).

1. **El `.j3m` y la sesión.**
   - `material save Materials/Pared.j3m` lo escribe con todas las perillas y cómo se lee cada textura. La anisotropía no es parte de un `.j3m`, y el taller avisa.
   - `material Pared.j3m` lo abre, y `materials` lista también los `.j3m`.
   - El estado dice `j3m: … · N knobs changed` y marca con `*` cada perilla cambiada, también en el panel.
   - Si alguien edita el `.j3m` a mano, el taller lo vuelve a leer y manda el archivo.
   - La sesión se guarda sola en `taller/sesion.json` y al abrir vuelve ahí: módulo, material, perillas, modelo, luz y su ajuste, bloom, giro, cámara y cámaras con nombre. De un `.j3m` guarda solo lo que no se guardó, que sigue marcado `*`.
2. **Las luces.**
   - El estado lista cada luz: tipo, dirección o posición, color e intensidad.
   - Dice el LightMode del material, cuántas luces le llegan, si la ambiente está apagada, y que no hay sonda de ambiente ni mapa de entorno.
   - `light sun --yaw 40 --pitch 5 --color #fff2d9 --intensity 2`, `--at X Y Z` para la antorcha, `--follow model|camera` y `--env on|off`.
   - En la vista, Ctrl+arrastrar mueve la luz.
3. **Fotos y cámara.**
   - `photo F --size 1280x720 --time 2.5`. `compare` explica cuando las fotos tienen distinto tamaño.
   - `camera YAW PITCH DIST --at X Y Z` (en metros del archivo del modelo), `front|back|left|right|top [DIST]`, `--ortho` y `camera save NOMBRE` / `camera NOMBRE`.
   - El botón del medio corre el punto de mira, y una cámara pedida frena el giro.
   - El giro que volvía: el taller arrancaba siempre girando. Ahora vuelve como estaba en la sesión.
4. **Qué trae el modelo.**
   - `model --info` da por pieza los triángulos, el material del archivo, la caja en metros y cada atributo con su rango. De la tangente también da el signo de w. Muestra también los nodos vacíos.
   - `view normal|tangent|bitangent|uv0|uv1|color|color.r|g|b|wire|off`.
   - `view tex KNOB` muestra la textura plana con UV de −0,5 a 1,5, para que se vea cómo sigue en el borde. Muestra los números que recibe el shader: con una perilla sRGB, una textura de color se ve más oscura que el archivo.
5. **Releer.** `rescan`, y `modules`, `materials` y `models` releen antes de contestar.
6. **El shader compilado.** `code [vert|frag]` da el código con los `#import` adentro, numerado, con los defines prendidos y la versión de GLSL. El estado tiene la línea `shader: GLSL100 · defines on: COLORMAP`.
7. **Rangos y espacio de color.**
   - `// … [0..1]` o `[0..1 step 0.05]` en el comentario fija la barra. Si un valor por comando se sale del rango, el taller avisa.
   - Cada textura dice `· sRGB` o `· linear`, en el estado y en el panel.
   - Una textura de datos en una perilla sRGB avisa.

**No probé con el mouse** el arrastre de la luz ni el del botón del medio: los probé por comando y miré el panel en una foto de la ventana.
