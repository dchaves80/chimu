package main

// Confianza: Claude Code pregunta "¿confiás en esta carpeta?" la primera vez
// que abre una. Elegir un proyecto en Chimu cuenta como ese sí (decisión de
// David, 2026-12-12): antes de lanzar a los agentes se marca la carpeta como
// de confianza en ~/.claude.json, para que no pregunte cada uno.
//
// Con cuidado: solo se agrega projects[<carpeta>].hasTrustDialogAccepted; el
// resto del archivo queda igual (los números se leen sin redondear), se
// escribe en un temporal y se reemplaza de golpe, y si la carpeta ya era de
// confianza no se toca nada. Si el archivo no existe, no se crea.

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
)

func rutaConfigClaude() string {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return filepath.Join(d, ".claude.json")
	}
	return filepath.Join(os.Getenv("HOME"), ".claude.json")
}

// confiarCarpeta marca la carpeta como de confianza; devuelve si cambió algo.
func confiarCarpeta(dir string) (bool, error) {
	dir, _ = filepath.Abs(dir)
	ruta := rutaConfigClaude()
	b, err := os.ReadFile(ruta)
	if err != nil {
		return false, nil // sin configuración de Claude: no se crea
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var cfg map[string]any
	if err := dec.Decode(&cfg); err != nil {
		return false, err
	}
	proys, _ := cfg["projects"].(map[string]any)
	if proys == nil {
		proys = map[string]any{}
		cfg["projects"] = proys
	}
	p, _ := proys[dir].(map[string]any)
	if p == nil {
		p = map[string]any{}
		proys[dir] = p
	}
	if v, _ := p["hasTrustDialogAccepted"].(bool); v {
		return false, nil
	}
	p["hasTrustDialogAccepted"] = true
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(cfg); err != nil {
		return false, err
	}
	st, _ := os.Stat(ruta)
	tmp := ruta + ".chimu.tmp"
	if err := os.WriteFile(tmp, out.Bytes(), st.Mode().Perm()); err != nil {
		return false, err
	}
	return true, os.Rename(tmp, ruta)
}
