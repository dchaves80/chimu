package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Un proceso hijo con la salida en …/tasks/<id>.output es una luna, con su comando.
func TestLunasDe(t *testing.T) {
	d := filepath.Join(t.TempDir(), "tasks")
	os.MkdirAll(d, 0o755)
	f, _ := os.Create(filepath.Join(d, "b5oa0mfz2.output"))
	defer f.Close()
	c := exec.Command("bash", "-c", "source /dev/null && eval 'sleep 3 && echo '\"'\"'hola'\"'\"'' < /dev/null && pwd -P >| /tmp/x")
	c.Stdout = f
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer c.Process.Kill()
	time.Sleep(200 * time.Millisecond)
	ls := lunasDe(os.Getpid())
	if len(ls) != 1 || ls[0].ID != "b5oa0mfz2" || ls[0].Que != "sleep 3 && echo 'hola'" {
		t.Fatalf("lunas: %+v", ls)
	}
}

// La descripción sale del tool_use; el final, de la notificación de la tarea.
func TestTareasEnTranscripcion(t *testing.T) {
	arch := filepath.Join(t.TempDir(), "s.jsonl")
	os.WriteFile(arch, []byte(`{"message":{"content":[{"type":"tool_use","id":"toolu_1","input":{"command":"mvn package","description":"Compilar el motor","run_in_background":true}}]}}
{"message":{"content":[{"type":"tool_result","tool_use_id":"toolu_1","content":"Command running in background with ID: aaa1. Output is being written to: /x/tasks/aaa1.output"}]}}
{"message":{"content":"<task-notification><task-id>aaa1</task-id><status>completed</status><summary>Background command completed (exit code 1)</summary></task-notification>"}}
`), 0o644)
	fondo, desc, fin := tareasEnTranscripcion(arch, map[string]bool{"aaa1": true, "comun": true})
	if !fondo["aaa1"] || fondo["comun"] || desc["aaa1"] != "Compilar el motor" || fin["aaa1"] != "fail" {
		t.Fatalf("desc %v fin %v", desc, fin)
	}
}
