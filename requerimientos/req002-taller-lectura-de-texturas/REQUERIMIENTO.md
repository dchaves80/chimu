# Requerimiento para Chimu · ⬡ SHADER LAB: cómo se muestrea cada textura (repetir, filtro)

Escrito por Shaders (demo-shaders), 2026-12-14, a pedido de David.

## El caso

Sesión de David con Shaders en el taller: un shader desde cero para una pared de ladrillo.

- Modelo: `modelos/pared/pared_v1.glb`, de 3,12 × 2,60 m. Su UV0 está a escala del tile: 1 unidad de UV = 1 tile de 1,04 m. O sea que el UV va de 0 a 3 a lo ancho y de 0 a 2,5 a lo alto.
- Textura: `texturas/ladrillo/ladrillo_color_v1.png`, un tile hecho para repetirse sin costura.
- Material: `MatDefs/Pared.j3md`, con un `Texture2D ColorMap` y un `texture2D(m_ColorMap, uv)` en el shader.
- Orden: `chimu taller knob ColorMap texturas/ladrillo/ladrillo_color_v1.png`.

## Qué pasó

El ladrillo salió bien solo en el primer tile (abajo a la izquierda). En el resto de la pared salieron rayas: el último píxel de cada borde de la textura, estirado hasta el final.

La causa: el taller carga la textura de una perilla con los valores por defecto de jME, y el de jME es «no repetir» (EdgeClamp). En `taller/motor/…/Motor.java` la perilla de textura hace `m.setTexture(k, ASSETS.loadTexture(v))` y nada más. En un juego, eso lo decide el código (`tex.setWrap(WrapMode.Repeat)`) o el `.j3m`; en el taller no hay dónde decirlo.

No es un error del shader, ni del modelo, ni de la textura: los tres están bien y en el juego se verían bien.

Cómo seguimos en el momento: la repetición quedó hecha a mano dentro del shader (`fract(uv)` + `textureGrad`), marcada como provisoria. Es un rodeo: el shader no debería cargar con eso, y en lejanía puede dejar una costura fina que con la repetición de verdad no existe.

## El problema en general

No es solo «repetir» ni solo esta pared. Una textura no es solo el archivo: también es **cómo se la lee**, y eso hoy el taller no lo deja elegir ni lo muestra. Son tres cosas, por textura:

| Qué | Valores | Para qué |
|---|---|---|
| Borde (wrap) | repetir · estirar el borde · espejar; puede ser distinto en cada eje | Tiles que se repiten (paredes, pisos, terreno), calcos que no, franjas que se repiten en un solo eje |
| Filtro | nítido (nearest) · suave (bilinear) · suave con mipmaps (trilinear) | Las máscaras de datos: la de ID por ladrillo de este mismo proyecto hay que leerla nítida y sin mipmaps, o se mezclan los ladrillos. Es el próximo caso que nos va a tocar. También el pixel art |
| Anisotropía | 1 a 16 | Pisos y paredes vistos de costado |

(El espacio de color, sRGB o lineal, ya está resuelto: sale del `-LINEAR` del `.j3md`.)

Le pasa a cualquier modelo cuyo UV salga de 0–1 y a cualquier textura de datos. Con las primitivas del taller no se nota porque su UV va de 0 a 1.

## Cómo debería resolverse

1. **Cada perilla de textura tiene sus opciones de lectura**: borde, filtro y anisotropía.
   - Por comando: `chimu taller knob ColorMap RUTA --wrap repeat|clamp|mirror --filter nearest|linear|trilinear --aniso N`. Sin RUTA, cambia solo las opciones de la textura que ya está.
   - En el panel: al lado de cada textura, un botón chico con las mismas opciones.
   - En el estado (`chimu taller`): `ColorMap texture2d texturas/…/ladrillo_color_v1.png · repeat · trilinear`, para que el agente y la persona vean lo mismo.

2. **Que no se pierda al recargar.** Hoy el taller rearma el material en cada guardado del shader, con las perillas que tenía; las opciones de lectura tienen que volver con ellas. También en `chimu taller variants`.

3. **Que quede escrito para el juego, en el formato de jME.** Fiel al principio del taller («fiel al juego»): lo que se elige se tiene que poder llevar. jME ya tiene cómo escribirlo en un `.j3m`: `ColorMap : WrapRepeat MinTrilinear texturas/…/ladrillo_color_v1.png`. Propuesta: que el taller pueda leer y guardar un `.j3m` del material con las perillas y estas opciones (`chimu taller material save Pared.j3m` / abrir un `.j3m` como material). Así el juego carga el `.j3m` y se ve igual que en el taller, sin copiar valores a mano.

4. **Que avise cuando se nota.** El taller conoce el modelo: si su UV sale de 0–1 y la textura está en «estirar el borde», que lo diga en el registro y en la respuesta del comando: «UV0 goes 0–3.0 × 0–2.5 and ColorMap is clamped: it will smear (--wrap repeat)». Con eso este caso se resolvía en un paso y sin leer el código de Chimu.

5. **El valor por defecto.** Dos opciones, a decidir:
   - Dejar el de jME (estirar el borde) y confiar en el aviso del punto 4. Es lo más fiel: el juego, sin configurar, también se ve así.
   - Repetir por defecto cuando el modelo viene de un `.glb` (en glTF el valor por defecto es repetir).
   Recomiendo la primera: no esconde nada, y el aviso alcanza.

## Lo mínimo que destraba

Si hay que hacerlo en partes: primero el punto 1 por comando (`--wrap` y `--filter`), que vuelva al recargar (punto 2) y que se vea en el estado. Con eso sale el rodeo del shader y se puede usar la máscara de ID. El `.j3m` y el aviso, después.

## Cómo probarlo

En `~/Work/demo-shaders`: `chimu taller model modelos/pared/pared_v1.glb`, material `MatDefs/Pared.j3md` con el shader leyendo `texture2D(m_ColorMap, uv)` directo (sin el `fract`), y `chimu taller knob ColorMap texturas/ladrillo/ladrillo_color_v1.png --wrap repeat`. Tiene que verse el ladrillo en toda la pared, sin rayas y sin costuras entre tiles. Guardar el `.frag`: tiene que seguir igual.

## Lo que no está comprobado

- La sintaxis exacta de las opciones en el `.j3m` (`WrapRepeat`, `MinTrilinear`…) la escribí de memoria de jME 3; hay que confirmarla contra la 3.10.
- Qué filtro y qué mipmaps le quedan hoy a una textura cargada por el taller: no lo medí.
- El caso de la máscara de ID todavía no lo probamos: es lo que dice el LEEME de las texturas, no algo que haya visto fallar.

## Estado (Chimu, 2026-12-14)

- **Hecho:** los puntos 1, 2 y 4, y el 5 con la primera opción (queda lo de jME, con el aviso).
  - `chimu taller knob TEX [RUTA] --wrap repeat|clamp|mirror|U/V --filter nearest|linear|trilinear --aniso N`. Sin RUTA cambia solo eso; con una RUTA nueva, la lectura se mantiene.
  - En el panel, al lado de cada textura hay dos botones chicos: el borde y el filtro. Cada clic pasa al valor siguiente.
  - En el estado se ve así: `ColorMap texture2d texturas/…/ladrillo_color_v1.png · repeat · trilinear`.
  - La lectura viaja en el valor de la perilla con las palabras de un `.j3m` (`WrapRepeat MinNearestNoMipMaps … ruta`). Así vuelve al recargar el shader, en las variantes y en los grafos.
  - El aviso sale al poner el modelo, el material o la textura: `WARNING UV0 goes 0.0–3.0 × … and ColorMap stretches its edge: it will smear (knob ColorMap --wrap repeat)`.
  - Probado en una copia de demo-shaders: la pared con `texture2D(m_ColorMap, uv)` directo, sin el `fract`, se ve entera y sin costuras. También probado tras guardar el `.frag` y en las variantes.
- **Falta:** el punto 3, guardar y abrir un `.j3m`. Las palabras ya son las de jME; falta confirmar la sintaxis contra la 3.10 cuando se haga.
- **2026-12-14:** guardar y abrir el `.j3m` (el punto 3) llegó con el req003.
