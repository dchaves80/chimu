package main

// El perfil de quien usa Chimu: su nombre y en qué idioma le hablan los
// agentes. Vive en ~/.config/chimu/perfil.json; si no está, el nombre sale
// del usuario del sistema y el idioma de LANG.

import (
	"encoding/json"
	"os"
	"os/user"
	"path/filepath"
	"strings"
)

type Perfil struct {
	Nombre string `json:"nombre"`
	Idioma string `json:"idioma"`
}

var perfil = cargarPerfil()

func cargarPerfil() Perfil {
	var p Perfil
	if b, err := os.ReadFile(filepath.Join(dirConfigChimu(), "perfil.json")); err == nil {
		json.Unmarshal(b, &p)
	}
	if p.Nombre == "" {
		if u, err := user.Current(); err == nil {
			p.Nombre = strings.TrimSpace(strings.Split(u.Name, ",")[0])
			if p.Nombre == "" {
				p.Nombre = u.Username
			}
		}
		if p.Nombre != "" {
			p.Nombre = strings.ToUpper(p.Nombre[:1]) + p.Nombre[1:]
		} else {
			p.Nombre = "la persona que usa Chimu"
		}
	}
	if p.Idioma == "" {
		p.Idioma = idiomaDeLang(os.Getenv("LANG"))
	}
	return p
}

func idiomaDeLang(l string) string {
	switch {
	case strings.HasPrefix(l, "es"):
		return "castellano"
	case strings.HasPrefix(l, "pt"):
		return "portugués"
	case strings.HasPrefix(l, "en"):
		return "inglés"
	case strings.HasPrefix(l, "fr"):
		return "francés"
	case strings.HasPrefix(l, "it"):
		return "italiano"
	case strings.HasPrefix(l, "de"):
		return "alemán"
	}
	return "el idioma en que te escriba"
}

// personalizar completa {persona} e {idioma} en las instrucciones.
func personalizar(s string) string {
	return strings.NewReplacer("{persona}", perfil.Nombre, "{idioma}", perfil.Idioma).Replace(s)
}
