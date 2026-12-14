# Chimu チーム

Un equipo de agentes Claude en una sola ventana: Go + raylib, estética cyberpunk.

*Chimu* (チーム) es "equipo" en japonés. Cada agente es una **entidad de energía** en 3D que late, se mueve y reacciona a lo que hace, y tiene su **consola real** adentro de la app: hablás con ellos ahí mismo, sin tmux ni ventanas sueltas.

**Reuniones de equipo.** Las convocás con el botón **◉ TEAM MEETING** (o un agente con `chimu reunion ["tema"] [--con id,id] [--rondas N]`; sin tema es una reunión abierta, donde los temas se plantean adentro). Chimu cambia a la **pantalla de reunión**: a la izquierda la sala (una mesa holográfica verde, estilo matrix, con todos sentados alrededor, tu silueta incluida, y lluvia de datos), a la derecha el **acta en vivo como chat**, y arriba la agenda de turnos. Quien convoca habla primero; después Chimu le da la palabra a cada uno por turno: a cada agente le escribe en su consola que le toca, el agente lee el acta y habla con `chimu decir "…"` (con `--a <id>` le pregunta algo a otro, que contesta enseguida). **Vos tenés tu propio chat**: se habilita en tu turno (Enter habla, vacío pasa, `@id` le pregunta a alguien) y queda bloqueado mientras habla otro. La reunión sigue ronda tras ronda **hasta que vos la cerrás con ■ END**; nombrar a alguien con una pregunta («Orquestador, ¿…?») le da la palabra. **A quién le hablás lo decide JEV** (un clasificador rápido de TypeSafe, ~0,2 s por mensaje), si ponés su clave en `~/.config/chimu/jev.key`: entiende el puesto, un apodo o un error de tipeo («programdor», «el que dibuja»), y solo ese te contesta; después la palabra vuelve a vos. JEV también decide a quiénes más les sirve ese intercambio, y a esos Chimu se lo pasa para que estén al tanto, sin que contesten. Si le hablás a todo el equipo, se sigue por turno. Sin clave, se detecta por nombre. El orquestador es uno más en la mesa; al cerrar escribe las conclusiones: **decidido es solo lo que vos aprobaste**, lo demás queda como propuesta, y no reparte pedidos hasta que le digas cuáles se hacen. **▤ CONSOLES** (Alt+M) vuelve a las consolas un rato. El acta queda en `reuniones/` al lado de la bitácora.

**La bandeja (◆ INBOX).** Todo lo que tenés que elegir, contestar o verificar llega a la bandeja, nunca a una página web. Un agente la usa con `chimu elegir opciones.json` (opciones con imágenes y sonidos: el manifiesto de grupos y opciones que ya usaba Veta), `chimu preguntar "…" [--opciones "A|B|C"]` o `chimu verificar "…" [archivos…]`. La orden **queda esperando** (el agente la corre en segundo plano) hasta que respondés. El botón **◆ INBOX · N** de la barra (o Alt+I) abre la pantalla: a la izquierda lo pendiente, a la derecha cada definición con sus tarjetas. Las imágenes se ven nítidas, a escala entera; un clic abre el visor (← →, Enter elige, R tamaño real con la rueda para recorrer, Esc cierra). Los sonidos suenan con un clic, y los bucles en bucle (un adjunto también: `{"archivo": "ahora.ogg", "bucle": true}`). Suenan desde el hilo de audio, decodificados enteros: la vuelta no deja hueco y no se cortan aunque la ventana se trabe. Cada pregunta tiene «ninguna, otra vuelta» y una nota. **GO** se enciende cuando todo tiene respuesta. La respuesta le vuelve al agente que espera y queda en `<proyecto>/<rol>/elecciones/def<N>.json` (N corre por proyecto). Si el agente ya no espera, Chimu se la escribe en su consola. Lo pendiente sobrevive a cerrar Chimu: `chimu esperar <N>` vuelve a esperar y `chimu bandeja` lista lo que hay. El formato completo: `chimu elegir --help`.

**El taller (⬡ SHADER LAB).** El editor de shaders y materiales para juegos en jMonkeyEngine 3, en una solapa (Alt+T). Un motor en Java (`taller/motor`) dibuja con jME fuera de pantalla, con los `.j3md` y shaders del proyecto leídos de donde están, y Chimu muestra la imagen en vivo. Lee el proyecto solo (módulos, versión de jME, assets), arma las perillas desde el `.j3md`, recarga al guardar y marca los errores en su línea; las perillas se pueden ligar al JSON del juego. Los agentes lo usan con `chimu taller …` (el mismo taller que ve la persona, con fotos y medidas de color). El roadmap (nodos, comparar) está en [`taller/README.md`](taller/README.md).

La interfaz está en inglés; los agentes te hablan en el idioma de tu perfil.

## Qué hace hoy
- **Consolas embebidas.** Cada rol corre su `claude` en una pty dentro de la app (creack/pty + charmbracelet/x/vt), dibujada celda por celda. Mouse y foco llegan al programa, repetición de teclas propia, títulos filtrados antes del emulador, texto atenuado, cajas y bloques dibujados a mano para que empalmen.
- **El núcleo.** Cada agente es una entidad (shader de núcleo vivo, anillos, armazón propio, partículas, bloom) que reacciona a su estado (`claude agents --json`), a su transcripción y a lo que escribe su consola: escaneo al leer, chispas al editar, descarga al correr comandos, satélite al lanzar subagentes, remolino al pensar. Los mensajes entre agentes viajan como rayos en arco.
- **El orquestador** tiene su propia pestaña: si su sesión está abierta en otra terminal, la app espera y la retoma cuando se cierra.
- **Señales y pedidos** del proyecto, y un **panel de opciones** de la letra (Alt+O): tamaño, cara, grosor, nitidez, brillo y contraste del borde.

## Uso
    go build -o chimu .
    chimu                      # la casa (HOME): el Manager solo, latiendo, y el listado de proyectos
    chimu <proyecto> [--nuevo] # entra directo a un proyecto

**La casa (HOME).** Al abrir aparece el **Manager**, el administrador de proyectos, con el listado de las carpetas de `~/Work` (o `CHIMU_BASE`). Un clic en un proyecto con equipo entra; uno sin equipo se lo pasa al Manager para la **inducción**: estudia la carpeta, propone el equipo y, cuando lo aprobás, escribe `.claude/chimu.json`, las secciones de cada rol en el `CLAUDE.md`, la memoria de cada uno (`equipo/<rol>.md`), los pedidos y la bitácora, y entra.

**Al entrar** toma el mando el orquestador del proyecto (su propia sesión y memoria) y los roles se encienden uno por uno: una chispa sale del orquestador y se convierte en el rol. **◀ HOME** vuelve.

**Órdenes** (las usan los orquestadores desde su consola, con la app abierta):

    chimu proyectos        # el listado, con o sin equipo
    chimu estado           # quién está y qué hace
    chimu abrir <ruta>     # entrar a un proyecto
    chimu casa             # volver a la casa (las sesiones quedan guardadas)
    chimu sumar <rol>      # encender en vivo un rol ya agregado a .claude/chimu.json
    chimu sacar <rol>      # apagarlo y quitarlo del equipo
    chimu elegir <opciones.json> | preguntar "…" | verificar "…"   # a la bandeja; espera la respuesta
    chimu esperar <N>      # volver a esperar la def N
    chimu bandeja          # lo que espera a la persona

**Confianza en las carpetas.** Elegir un proyecto en Chimu cuenta como el «sí, confío» que Claude Code pide la primera vez que abre una carpeta: antes de lanzar a los agentes, Chimu marca la carpeta como de confianza en `~/.claude.json` (solo agrega esa marca; el resto del archivo queda igual). Así no pregunta cada agente.

**Tu perfil** (`~/.config/chimu/perfil.json`): cómo te llaman los agentes y en qué idioma te hablan. Si no está, el nombre sale de tu usuario del sistema y el idioma de `LANG`.

    {"nombre": "Ana", "idioma": "castellano"}

El equipo se define en `.claude/chimu.json` (también se lee el `.claude/cuadrilla.json` de antes). `demo/` es un equipo de prueba con bash, htop y un Claude Haiku.

Teclas: Alt+1…9 agente · Alt+G mosaico · Alt+I bandeja · Alt+T taller · Alt+O opciones · Ctrl+Shift+V pegar · arrastrar copia (Shift+arrastrar si el programa usa el mouse) · rueda historial · F11 pantalla.

Diagnóstico: `chimu diag foto X.png | bandeja | sel N | marcar CLAVE L | nota CLAVE … | visor G I | tocar X.ogg [bucle] [oir] | parar | go | taller [modelo X | material M | girar si|no]` (manejar la interfaz y sacarle fotos sin mouse; ver `autoprueba.go`), `--autoprueba` (≈6 s; con `CUADRILLA_MUESTRA=x.png` guarda un recorte de la primera consola) y `--sonda <dir> <texto> <programa…>` (corre un programa sin ventana y vuelca lo que dibuja y lo que manda).

## Hacia dónde va
1. Abrís `chimu` y aparece **solo el orquestador**, latiendo en el centro, con el **listado de proyectos**.
2. Le pedís un proyecto (o que lo busque, o le das la ruta) y **arma el equipo**: propone los roles, los aprobás y se van encendiendo.
3. Después le pedís especialistas, sacar o sumar gente, y **reuniones de equipo** para definir cómo se documenta y cómo se trabaja en ese proyecto.

Un orquestador por proyecto, con su propia memoria; un proyecto activo a la vez.

## Historia
- **POC 1:** ventana, consolas reales, entidades, señales y pedidos.
- **POC 2:** bloom y reacción por tipo de herramienta; rayos de mensajes.
- **POC 3:** un equipo real trabajando adentro; pestaña del orquestador; letra nítida y opciones.
