package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEditSharedTemplateFile(t *testing.T) {
	dir := t.TempDir()
	host := filepath.Join(dir, "host.json")
	file := filepath.Join(dir, "shared.json")
	alias := filepath.Join(dir, "alias.json")
	if err := os.WriteFile(file, []byte("{/* original */}"), 0640); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(file, alias); err != nil {
		t.Fatal(err)
	}
	srv := newConfigServer()
	srv.tokensFile = filepath.Join(dir, "tokens.json")
	cfg := &HostConfig{TemplateFiles: []string{alias}, Templates: []TemplateConfig{{Tag: "alice", Path: file}, {Tag: "bob", Path: alias}}}
	srv.current.Store(&serverConfig{host: cfg})
	files, _ := templateFiles(cfg)
	if len(files) != 1 || len(files[0].Clients) != 2 || len(files[0].Registered) != 1 {
		t.Fatalf("catalog: %+v", files)
	}
	original, _, err := srv.templateDocument(host, file)
	if err != nil {
		t.Fatal(err)
	}
	save := func(rev, text string) editResult {
		return srv.saveTemplate(host, editRequest{templatePath: alias, revision: rev, content: []byte(text)})
	}
	for _, bad := range []string{"{", "null", "[]", "{/* comment */}", `{"outbounds": [],}`, `{"outbounds":42}`, `{"subscriptions":[{"tag":"broken"}]}`} {
		if result := save(original.revision(), bad); result.status != 422 {
			t.Fatalf("accepted invalid template %s", bad)
		}
	}
	good := "{\n  \"outbounds\": []\n}\n"
	if result := save(original.revision(), good); result.err != nil {
		t.Fatal(result.err)
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != good {
		t.Fatalf("saved file: %q, %v", data, err)
	}
	info, err := os.Stat(file)
	if err != nil || info.Mode().Perm() != 0640 {
		t.Fatal("mode changed")
	}
	if target, err := os.Readlink(alias); err != nil || target != file {
		t.Fatal("symlink replaced")
	}
	if result := save(original.revision(), "{}"); result.status != 409 {
		t.Fatalf("stale save: %+v", result)
	}
	current, _, _ := srv.templateDocument(host, file)
	cfg.Templates = append(cfg.Templates, TemplateConfig{Tag: "new", Path: file})
	if result := save(current.revision(), "{}"); result.status != 409 {
		t.Fatal("scope change must be reviewed")
	}
	if _, status, _ := srv.templateDocument(host, filepath.Join(dir, "unknown")); status != 404 {
		t.Fatal("unregistered path accepted")
	}
}

func TestCreateTemplateAndProtectedFiles(t *testing.T) {
	dir := t.TempDir()
	host := filepath.Join(dir, "host.json")
	path := filepath.Join(dir, "new.json")
	srv := newConfigServer()
	srv.tokensFile = filepath.Join(dir, "tokens.json")
	cfg := &HostConfig{TemplateFiles: []string{path, host, srv.tokensFile}, TLSKey: filepath.Join(dir, "key.pem")}
	srv.current.Store(&serverConfig{host: cfg})
	doc, _, err := srv.templateDocument(host, path)
	if err != nil || doc.Exists {
		t.Fatalf("new template: %v", err)
	}
	req := editRequest{templatePath: path, revision: doc.revision(), content: []byte("{}")}
	if result := srv.saveTemplate(host, req); result.err != nil {
		t.Fatal(result.err)
	}
	if result := srv.saveTemplate(host, req); result.status != 409 {
		t.Fatal("overwrote a newly created file")
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("incorrect new file permissions")
	}
	for _, p := range []string{host, srv.tokensFile} {
		if _, status, _ := srv.templateDocument(host, p); status != 403 {
			t.Fatalf("unprotected service file: %s", p)
		}
	}
	e := newEditor(host, t.Context(), srv, "")
	for _, tc := range []struct {
		input  string
		status int
		want   string
	}{
		{`{"text":"{\"outbounds\":[] }"}`, 200, "{\n  \"outbounds\": []\n}\n"},
		{`{"text":"{/* comment */}"}`, 422, ""},
		{`{"text":"{\"outbounds\":[],}"}`, 422, ""},
	} {
		r := httptest.NewRequest(http.MethodPost, "http://localhost/api/template/format", strings.NewReader(tc.input))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		e.handler().ServeHTTP(w, r)
		if w.Code != tc.status || (tc.want != "" && w.Body.String() != tc.want) {
			t.Fatalf("format: %d %s", w.Code, w.Body.String())
		}
	}
}
