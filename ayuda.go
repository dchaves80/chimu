package main

// La ayuda de Chimu: la única fuente para los agentes. Todos (Manager, orquestador, roles) tienen en su base
// «para cualquier cosa de Chimu, chimu help». TestAyudaCompleta falla si un comando de ordenesCliente no está acá:
// un comando nuevo no se puede quedar sin ayuda.

import (
	"fmt"
	"strings"
)

var ayudaGeneral = `Chimu (チーム): your team of Claude agents in one window. Every command here works from any agent's terminal.

  chimu help [topic]                  this help; topics: team, meet, inbox, lab
  chimu <command> --help              the same, for one command

Projects and the team (chimu help team)
  chimu                               opens home: the Manager and your projects
  chimu <project> [--nuevo]           opens a project directly (a folder with no team opens with only the orchestrator)
  chimu proyectos                     the projects: with a team or not
  chimu abrir <path>                  opens a project; any folder, even an empty one
  chimu casa                          back home (the team closes; sessions are kept)
  chimu estado                        who is on the team, what each one is doing, the meeting if there is one
  chimu sumar <role> · sacar <role>   turn a role on (add it to .claude/chimu.json first) · turn it off

Meetings (chimu help meet)
  chimu meet ["topic"] [--con id,id] [--rondas N]   a team meeting, right away (same as: reunion, junta, sala, planning)
  chimu decir "…" [--a id]            speak when you have the floor · chimu pasar: pass
  chimu terminar                      ends the meeting (only the person, from Chimu)

The person's inbox (chimu help inbox)
  chimu elegir <opciones.json>        options to pick from, with images and sounds (waits for the answer)
  chimu preguntar "…" [--opciones "A|B"]   a question · chimu verificar "…": something to try and confirm
  chimu esperar <N> · chimu bandeja   wait again for def N · what is waiting in the inbox
  (pick, ask, verify, wait, inbox: the same in English)

The shader lab (chimu help lab)
  chimu taller [command …]            the shader lab by command: materials, knobs, models, photos, node graphs (same as: lab)

  chimu diag …                        Chimu's own diagnostics (for whoever works on Chimu itself)

Missing something? Chimu may not have it yet. Don't invent it or work around it: tell the person (a role tells the
orchestrator) and suggest it: the command, what it would do and what you need it for.
`

var ayudaEquipo = `Projects and the team

A project is any folder. Its team lives in .claude/chimu.json (an old .claude/cuadrilla.json also works):
  {"id": "short-id", "titulo": "Title", "pedidos": "doc/pedidos.md", "bitacora": "doc/bitacora.md",
   "roles": [{"id": "programador", "nombre": "Programador", "modelo": "claude-opus-5-5", "modelo_txt": "Opus 5.5",
              "color": "cian", "seccion": "Rol · Programador"}]}
"roles" can be empty: the team is then only the orchestrator. A folder with no chimu.json (even an empty one)
opens like that: Chimu writes the minimal file and the orchestrator builds the rest with the person, little by little.

  chimu proyectos                     the list (● with a team, ○ without)
  chimu abrir <path>                  opens it: the orchestrator of that project takes over
  chimu <project> [--nuevo]           opens it from the shell (--nuevo: fresh sessions, not resumed)
  chimu casa                          back home
  chimu estado                        who is on the team and what each one is doing
  chimu sumar <id>                    turns on a role you already added to chimu.json (and its section in CLAUDE.md)
  chimu sacar <id>                    turns it off and takes it out of the team (its session is kept)

The orchestrator talks to the person; the roles talk to the orchestrator (SendMessage; reply to the message's from).
Each role's memory is equipo/<id>.md; the team's, the log (bitácora) and the requests (pedidos).
`

var ayudaReunion = `Meetings

  chimu meet ["topic"] [--con id,id] [--rondas N]
      Starts a team meeting right away (reunion, junta, sala, planning: the same). Without a topic it is an open
      meeting. --con: only those roles. --rondas: a limit of rounds (default: none). If one is going on, it says so.
  chimu decir "…" [--a id]            speak when Chimu gives you the floor (--a: to someone in particular);
                                      the text can also come by standard input
  chimu pasar                         pass your turn
  chimu terminar                      ends it: only the person (■ END in Chimu)

Whoever calls it speaks first; Chimu gives the floor in turns and writes the minutes (reuniones/). The person has
their own chat and speaks in their turn. Only what the person approves is decided: the rest are proposals.
Only Chimu knows if a meeting is going on (chimu estado): old minutes are history.
`

func ayudaDe(tema string) (string, bool) {
	switch strings.ToLower(tema) {
	case "", "help", "ayuda", "todo", "all":
		return ayudaGeneral, true
	case "team", "equipo", "proyectos", "projects", "abrir", "casa", "estado", "sumar", "sacar":
		return ayudaEquipo, true
	case "meet", "reunion", "reunión", "junta", "sala", "planning", "decir", "pasar", "terminar":
		return ayudaReunion, true
	case "inbox", "bandeja", "elegir", "pick", "preguntar", "ask", "verificar", "verify", "esperar", "wait":
		return ayudaElegir, true
	case "lab", "taller", "shaders":
		return ayudaTaller, true
	}
	return "", false
}

// imprimirAyuda: chimu help [tema], chimu --help, chimu <comando> --help.
func imprimirAyuda(tema string) int {
	s, ok := ayudaDe(tema)
	if !ok {
		fmt.Printf("No help topic «%s». Topics: team, meet, inbox, lab.\n\n", tema)
		s = ayudaGeneral
	}
	fmt.Print(strings.TrimRight(s, "\n") + "\n")
	return 0
}

// La línea que va en la base de todos los agentes.
const ayudaEnLaBase = "**Chimu siempre a mano.** Para cualquier cosa de Chimu (el equipo, las reuniones, la bandeja de {persona}, el taller de shaders) " +
	"está `chimu help` (y `chimu help <tema>`, `chimu <comando> --help`): siempre está al día. Si no sabés cómo se hace algo, consultalo ahí antes " +
	"de suponer o de decir que no se puede. **Tu proyecto es tu carpeta:** no leas ni toques otros proyectos de `~/Work` (son de " +
	"otros equipos, aunque te sirvan de ejemplo) ni el código de Chimu, salvo que {persona} te lo pida. **Y puede que Chimu no lo tenga:** si lo que necesitás no está en " +
	"`chimu help`, no lo inventes ni lo rodees con un parche; decíselo a {persona} (si sos un rol, al orquestador, que se lo pasa) y " +
	"sugerí cómo sería: el comando, qué haría y para qué lo necesitás (si te falta un ejemplo o un dato, pedilo igual). Así se suma a Chimu.\n\n"
