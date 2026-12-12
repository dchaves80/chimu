package main

// --simular: actividad inventada para ver todas las reacciones sin gastar
// Claude. Cambia estados, usa herramientas y se manda mensajes.

import (
	"math/rand"
	"time"
)

var detallesSim = map[string][]string{
	"Read":        {"doc/94-bitacora.md", "pruebas/poc6/Nave.java", "arte/NOTAS.md"},
	"Grep":        {"buscar «holograma» en el código", "dónde se usa PrimeraPersona"},
	"Edit":        {"pruebas/poc6/Pantalla.java", "doc/93-pedidos.md", "sonido/NOTAS.md"},
	"Write":       {"arte/blender/modulo_v6.py", "pruebas/poc7/Cielo.java"},
	"Bash":        {"Compilar el POC 6", "Autoprueba corta de la muñeca", "Exportar el .glb desde Blender"},
	"Agent":       {"Buscar referencias de cielos"},
	"WebSearch":   {"sonidos CC0 de viento"},
	"SendMessage": {"Listo el PD-021, queda para verificar.", "¿Me confirmás la escala del módulo?", "Arranco con el cielo dinámico."},
}

func (v *Vigia) Simular() {
	v.mu.Lock()
	v.sim = true
	v.mu.Unlock()
	herrs := []string{"Read", "Grep", "Edit", "Write", "Bash", "Bash", "Agent", "WebSearch", "SendMessage", "SendMessage", "texto"}
	for {
		time.Sleep(time.Duration(600+rand.Intn(1600)) * time.Millisecond)
		v.mu.Lock()
		// estados: casi todos trabajan, alguno espera, de vez en cuando uno se apaga
		for _, m := range v.Miembros {
			if rand.Float32() < 0.08 {
				switch r := rand.Float32(); {
				case r < 0.6:
					m.Estado = "busy"
				case r < 0.92:
					m.Estado = "idle"
				default:
					m.Estado = "apagado"
				}
			}
			if m.Estado == "" {
				m.Estado = "busy"
			}
		}
		m := v.Miembros[rand.Intn(len(v.Miembros))]
		if m.Estado == "apagado" {
			v.mu.Unlock()
			continue
		}
		h := herrs[rand.Intn(len(herrs))]
		e := Evento{Cuando: time.Now(), Quien: m.ID, Tipo: "herramienta", Herr: h}
		switch h {
		case "texto":
			e.Tipo, e.Herr, e.Detalle = "texto", "", "Pienso cómo encarar el pedido…"
		case "SendMessage":
			otro := v.Miembros[rand.Intn(len(v.Miembros))]
			if otro == m {
				otro = v.Miembros[0]
				if otro == m {
					otro = v.Miembros[1]
				}
			}
			e.Tipo, e.Para = "mensaje", otro.ID
			e.Detalle = detallesSim[h][rand.Intn(len(detallesSim[h]))]
		default:
			d := detallesSim[h]
			e.Detalle = d[rand.Intn(len(d))]
		}
		v.Eventos = append(v.Eventos, e)
		if len(v.Eventos) > 300 {
			v.Eventos = v.Eventos[len(v.Eventos)-300:]
		}
		v.nuevos = append(v.nuevos, e)
		v.mu.Unlock()
	}
}
