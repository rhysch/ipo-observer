package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkflow(t *testing.T) {
	t.Setenv("OLLAMA_MODEL", "")
	b, err := os.ReadFile("inbox/example.txt")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, bad := range []string{s + "Total debt 2 3", strings.ReplaceAll(s, "FY2026", "FY2027"), strings.ReplaceAll(s, "127", "1,27"), strings.ReplaceAll(s, "INR", "USD")} {
		r := analyze("bad", bad)
		if len(r.Issues) == 0 || len(r.Notes) > 0 {
			t.Fatal(r)
		}
	}
	body, _ := json.Marshal(map[string]string{"raw": s, "name": "Test"})
	q := httptest.NewRequest("POST", "http://localhost:8787/analyze", bytes.NewReader(body))
	q.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handle(w, q)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "32.3%") || !strings.Contains(w.Body.String(), "negative operating cash flow") {
		t.Fatal(w.Body)
	}
	w = httptest.NewRecorder()
	handle(w, httptest.NewRequest("GET", "http://localhost:8787/", nil))
	if !strings.Contains(w.Body.String(), "Morning brief") {
		t.Fatal("dashboard missing")
	}
	cwd, _ := os.Getwd()
	defer os.Chdir(cwd)
	if err = os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	os.Mkdir("inbox", 0700)
	os.Mkdir("runs", 0700)
	os.WriteFile("inbox/test.txt", b, 0600)
	scan()
	paths, _ := filepath.Glob("runs/*.json")
	if len(paths) != 1 {
		t.Fatal("missing report")
	}
	path := paths[0]
	checkpoint := strings.TrimSuffix(path, ".json") + ".checkpoint"
	os.Remove(path)
	scan()
	if _, err = os.Stat(path); err != nil {
		t.Fatal(err)
	}
	os.Remove(checkpoint)
	scan()
	if _, err = os.Stat(checkpoint); err == nil {
		t.Fatal("duplicate scan")
	}
}
