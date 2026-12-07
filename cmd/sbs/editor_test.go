package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEditorAccess(t *testing.T) {
	e := newEditor(filepath.Join(t.TempDir(), "host.json"), t.Context(), newConfigServer(), "")
	for _, tc := range []struct {
		method, path, host, origin, contentType string
		want                                    int
	}{
		{"GET", "/", "localhost:8765", "", "", 200},
		{"GET", "/", "another.example", "", "", 403},
		{"GET", "/api/config", "localhost:8765", "https://other.example", "", 403},
		{"POST", "/api/preview", "127.0.0.1:8765", "", "text/plain", 403},
		{"PATCH", "/api/config", "localhost:8765", "http://localhost:9000", "application/json", 403},
	} {
		r := httptest.NewRequest(tc.method, "http://"+tc.host+tc.path, nil)
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Content-Type", tc.contentType)
		w := httptest.NewRecorder()
		e.handler().ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("%s %s: got %d", tc.method, tc.path, w.Code)
		}
	}
	r := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	w := httptest.NewRecorder()
	e.server.server.Handler.ServeHTTP(w, r)
	if w.Code != 404 {
		t.Fatal("editor route available on public listener")
	}
}

func TestSaveEditPreservesCommentsAndRejectsStaleOrInvalidEdits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	original := []byte(`{ // keep this comment
 "templates":[{"tag":"alice","path":"client.json","token":"explicit"},],
 }`)
	if err := os.WriteFile(path, original, 0640); err != nil {
		t.Fatal(err)
	}
	overrides := HostConfig{TLSCert: "cert", TLSKey: "key"}
	cfg, err := parseHostConfig(bytes.Clone(original), overrides)
	if err != nil {
		t.Fatal(err)
	}
	s := newConfigServer()
	// The running server already loaded this certificate. Reuse it as on a reload.
	s.current.Store(&serverConfig{host: cfg})
	defer s.server.Close()
	save := func(rev, patch string) editResult {
		return s.saveEdit(path, "", overrides, editRequest{revision: rev, patch: []byte(patch)})
	}
	result := save(revision(original), `[{"op":"replace","path":"/templates/0/tag","value":"bob"}]`)
	if result.err != nil {
		t.Fatal(result.err)
	}
	if s.current.Load().host.Templates[0].Tag != "bob" || !strings.Contains(string(result.data), "keep this comment") {
		t.Fatal("saved edit lost comments or failed to publish")
	}
	if got := save(revision(original), `[]`); got.status != 409 {
		t.Fatalf("stale edit: %+v", got)
	}
	if got := save(revision(result.data), `[{"op":"remove","path":"/templates/0"}]`); got.status != 422 {
		t.Fatalf("invalid edit: %+v", got)
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(data, result.data) {
		t.Fatal("rejected edit changed file")
	}
	stat, err := os.Stat(path)
	if err != nil || stat.Mode().Perm() != 0640 {
		t.Fatal("lost file mode")
	}
}
