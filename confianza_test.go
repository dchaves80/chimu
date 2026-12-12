package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestConfiarCarpeta(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", tmp)
	// sin archivo: no se crea
	if c, err := confiarCarpeta("/x/proyecto"); c || err != nil {
		t.Fatal("sin ~/.claude.json no tendría que hacer nada")
	}
	orig := `{"numStartups": 1797113895123456789, "oauthAccount": {"email": "a@b.c"}, "projects": {"/x/otro": {"hasTrustDialogAccepted": true, "allowedTools": []}}}`
	os.WriteFile(tmp+"/.claude.json", []byte(orig), 0o600)
	c, err := confiarCarpeta("/x/proyecto")
	if !c || err != nil {
		t.Fatal(c, err)
	}
	b, _ := os.ReadFile(tmp + "/.claude.json")
	if !strings.Contains(string(b), "1797113895123456789") {
		t.Fatal("se redondeó un número")
	}
	var cfg struct {
		OAuth    map[string]any            `json:"oauthAccount"`
		Projects map[string]map[string]any `json:"projects"`
	}
	json.Unmarshal(b, &cfg)
	if cfg.OAuth["email"] != "a@b.c" || cfg.Projects["/x/otro"]["hasTrustDialogAccepted"] != true || cfg.Projects["/x/proyecto"]["hasTrustDialogAccepted"] != true {
		t.Fatalf("se perdió algo: %s", b)
	}
	if st, _ := os.Stat(tmp + "/.claude.json"); st.Mode().Perm() != 0o600 {
		t.Fatal("cambiaron los permisos")
	}
	if c, _ := confiarCarpeta("/x/proyecto"); c {
		t.Fatal("ya era de confianza: no tendría que reescribir")
	}
}
