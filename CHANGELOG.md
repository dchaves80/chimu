# Chimu · changelog

Lo que cambió, lo más nuevo arriba. Cada línea dice qué cambió para quien usa Chimu (David o un agente); el
detalle está en el commit, en `taller/README.md` y en cada `requerimientos/reqNNN/`.

## 2026-12-14

### Taller · lo último (pedidos de Shaders, de demo-shaders)
- **`material save` escribe `Flip`** en cada textura que el taller muestra dada vuelta, así el `.j3m` se ve en el
  juego igual que en el taller (antes no lo escribía y el `.j3m` guardado se veía distinto). El estado dice
  «flipped (Flip)» o «not flipped» por textura, y `knob TEX --flip on|off` lo elige. `b5ff60b`
- **Luz:** `light --intensity 0` ya no deja la luz negra al volver a subirla, y nombrar una luz (aunque ya esté
  puesta, por ejemplo `light sun`) la devuelve a como viene: dirección, color y fuerza. `1364c10`
- **Ayuda más detallada:** `material save` explica el `Flip` con un ejemplo; `light` explica cada luz y cada
  opción; los comandos de una sola línea dicen qué hacen de verdad, varios con ejemplo (open, show, invite,
  leave, close, modules, module, materials, rescan, models, model, code, bloom, rotate, variant, graphs,
  graph new/open/code/save, unwire, node rm/set/knob/move, measure). `1364c10` `85e1569` `065844e`
- **La luz ambiente ya no achica el entorno:** jME multiplica los reflejos por ella. `ambient auto|on|off`;
  `auto` (por defecto) la apaga cuando el entorno le llega al material y la deja si no. Se mantiene al cambiar
  de luz, va en la sesión, y el estado avisa cuánto baja el entorno si está prendida. `5a20994`
- `camera rm NAME` borra una cámara guardada; `env --yaw` acepta de -360 a 360 (fuera, error); las `.png` y
  `.jpg` del proyecto con forma de entorno aparecen en `chimu taller env`. `5a20994`
- **La sesión se guarda en el acto**, al terminar cada orden y al cerrar el taller: cerrar enseguida de un cambio
  ya no vuelve a un estado anterior. `8dd7818`

### Taller · entorno (req005)
- Un **entorno alrededor del modelo**, prendido por defecto, para que metales, cosas mojadas y pulidas tengan qué
  reflejar. Seis generados por el taller (studio, day, overcast, sunset, interior, night) o una imagen del
  proyecto (`.hdr`, `.png`, `.jpg`); cada luz trae el suyo. `chimu taller env` (detalle: `env --help`), botón
  E ENV y tecla E. Las fotos llevan adentro con qué entorno y luz se sacaron, y `compare` avisa si difieren;
  fotos repetibles (ΔE 0). El viejo `env on|off` pasó a ser `ambient`. `1464eb8` `6af6523`

### Taller · grafos y nodos (req004)
- Nodos propios como **función GLSL** (`Nodos/X.glsllib` con `// node:`), que sirven también con `#import` en un
  shader a mano; `node new`, `node check`, `node show`, `nodes --mine`. `c971d9d`
- Salida **Surface** con la misma luz que el PBR de jME, y los datos de la malla como nodos (color de vértice,
  UV2, tangente, mapa de normales, objeto, cámara, mundo). `c971d9d`
- `view node ID` (lo que sale de un nodo, grande sobre el modelo) y `node name ID "NOMBRE"`. `c971d9d`
- `graph from` con las luces de jME, y ningún comando del taller queda colgado. `bd3edf8`
- La ayuda: nodos propios (`.nodo`), formato de un grafo y de las ligas, materiales de jME, ejemplos de Chimu;
  un test controla que toda orden del taller esté en su ayuda. `ca55a4f` `a1b555e` `c5f6ea2`

### Taller · comparar, para el agente (etapa 4)
- `chimu taller sheet`: una sola imagen con una columna por valor de una perilla (o por commit) y una fila por
  forma, con el ΔE de cada cuadro. `chimu taller vs REV`: el material como era en un commit. `344c4d0`

### Taller · pedidos de Shaders (req002, req003)
- Cómo se lee cada textura: `--wrap`, `--filter`, `--aniso`, y aviso si el modelo tiene UV fuera de 0–1. `19ee56c`
- Armar un shader desde cero: guardar y abrir `.j3m`, luces regulables, fotos a otro tamaño y con el tiempo
  congelado, cámaras guardadas, vistas de control del modelo, `model --info`, `rescan`, `code`, rango de
  perillas en el `.j3md`. `e490a13`

### Taller · el editor (etapas 0 a 3)
- La solapa ⬡ SHADER LAB: jME dibuja fuera de pantalla y Chimu lo muestra; perillas armadas desde el `.j3md`,
  recarga en vivo, errores en su archivo y línea, la versión de jME del juego, luces de prueba y bloom, modelos
  del proyecto, perillas ligadas al JSON del juego. `1ed2c8a` … `a98ccf0`
- Los agentes lo usan por comando (`chimu taller …`), se los invita a la solapa y mandan variantes a la
  bandeja. `5307a39` `7652e0c`
- Editor de nodos: el lienzo, el generador y el shader temporal; vista chica en cada nodo, zoom y encuadre;
  ejemplos (Holograma, GemaQueLate); los shaders hechos a mano se abren como un solo nodo. `c788d92` … `b02e520`
- Descartado por David: la escena del juego y agrupar nodos. `d672d4c` `c84b80d`

### Chimu
- Cada agente se queda en su carpeta: ni otros proyectos de `~/Work` ni el código de Chimu. `283d22c`
- Las lunas del agente: sus procesos en segundo plano orbitan su entidad, en su color. `22faa5d`
- Los agentes más separados en la vista (radio 6,2). `37bbff0`
- Cualquier carpeta es un proyecto (también una vacía, con el orquestador solo), y `chimu help` siempre a mano
  para todos los agentes; si Chimu no tiene algo, lo sugieren en vez de inventarlo. `3763f32` `407dc46` `410cf0c`

## 2026-12-13
- Bandeja (◆ INBOX): todo lo que David tiene que elegir, contestar o verificar. `199f508`
- Bug 001 cerrado: los sonidos de la bandeja suenan sin hueco en los bucles. `a9414a7` `d0413ac`
