# Backlog

Ideas para Chimu, sin orden de compromiso. Se charlan antes de construirlas.

## Las más útiles
1. ~~**Bandeja de «espera tu OK».**~~ **Hecho (2026-12-13):** ◆ INBOX, con `chimu elegir | preguntar | verificar`. Falta: que los pedidos que salen de una reunión lleguen solos a la bandeja. Un panel con todo lo que espera la decisión de la persona: pedidos que salieron de una reunión, preguntas que le dejaron los roles, entregas para verificar. Cada cosa con ✓ / ✗; lo resuelto le llega al orquestador.
2. **«Mientras no estabas».** Al abrir un proyecto, una tarjeta con lo que pasó desde la última vez: bitácora, commits y pedidos que cambiaron de estado.
3. **Pausar el equipo y ver el gasto.** Un botón ▮▮ que frena a todos los agentes de un proyecto sin cerrarlos, y un medidor de cuánto gasta cada agente y cada reunión.

## Útiles
4. **Plantillas de reunión.** Diaria rápida (una ronda: qué hice, qué hago, qué me traba), retro al cerrar una etapa, inducción de un equipo nuevo.
5. **Avisos fuera de Chimu.** Cuando un agente necesita a la persona o le toca hablar en una reunión: notificación del escritorio o indicador en la barra.

## La más espectacular
6. **Voz en las reuniones.** La persona habla con el micrófono en vez de escribir, y cada agente contesta con su propia voz mientras su entidad late al hablar.

8. ~~**Las lunas del agente (idea de David, 2026-12-14).**~~ **Hecho (2026-12-14):** `lunas.go`; solo los comandos que la transcripción confirma en segundo plano (Claude Code manda a archivo también la salida de los comunes). Cada proceso que un agente lanza aparte o en segundo plano (una compilación, el juego corriendo, un servidor, un test) es una esferita que orbita su entidad, **del mismo color del agente**. Nace con un destello en el agente y un rayo que sale de él hasta donde aparece la esfera, que entra en órbita; con varios procesos, cada una en su órbita (otra altura, otra velocidad). Al pasar el mouse dice qué es («mvn package · hace 2 min»). Al terminar bien se apaga suave y vuelve al agente; si falló, parpadea en rojo y se va. Así se ve de un vistazo quién tiene cosas corriendo. Cómo saberlo: la transcripción de su sesión (`~/.claude/projects/…/<sesión>.jsonl`: cada comando con `run_in_background`, su descripción y su resultado) dice qué lanzó y para qué; sus procesos hijos (`/proc`) confirman si sigue vivo. Leer el «shell» de su pantalla también andaría, pero se rompe si Claude Code cambia ese texto.

## Arreglos
7. **Orquestador heredado de otra carpeta.** Un proyecto que viene del `cuadrilla` de tmux puede tener guardado como orquestador una sesión de otra carpeta (la de quien lo orquestaba antes). Al abrirlo, Chimu debería avisarlo y ofrecer crearle un orquestador propio.
