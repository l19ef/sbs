package main

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func TestPersistGeneratedTokens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.json")
	type result struct {
		templates []TemplateConfig
		err       error
	}
	results := make(chan result, 2)
	for range 2 {
		go func() {
			templates := []TemplateConfig{{Tag: "alice"}, {Tag: "bob"}, {Tag: "manual", Token: "my token&more"}}
			err := resolveTokens(path, "", templates)
			results <- result{templates, err}
		}()
	}
	first, second := <-results, <-results
	if first.err != nil || second.err != nil {
		t.Fatalf("token generation failed: %v / %v", first.err, second.err)
	}
	stored, _, err := readTokens(path)
	if err != nil {
		t.Fatal(err)
	}
	valid := regexp.MustCompile("^[A-Za-z0-9]{32}$")
	if len(stored) != 2 || stored["alice"] == stored["bob"] {
		t.Fatal("expected two distinct stored tokens")
	}
	for i, t1 := range first.templates[:2] {
		if t1.Token != second.templates[i].Token || t1.Token != stored[t1.Tag] || !valid.MatchString(t1.Token) {
			t.Errorf("wrong token format or inconsistent token for %q", t1.Tag)
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Errorf("store permissions: %v", info.Mode().Perm())
	}
	reordered := []TemplateConfig{{Tag: "bob"}, {Tag: "alice", Token: "manual"}}
	if err := resolveTokens(path, "", reordered); err != nil {
		t.Fatal(err)
	}
	if reordered[0].Token != stored["bob"] || reordered[1].Token != "manual" {
		t.Fatal("unexpected tokens after reordering")
	}
}

func TestConflictingStoredToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.json")
	data := []byte(`{"alice":"already-in-use"}`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	clients := []TemplateConfig{{Tag: "new"}, {Tag: "alice"}, {Tag: "bob", Token: "already-in-use"}}
	if err := resolveTokens(path, "", clients); err == nil {
		t.Fatal("expected duplicate effective token to fail")
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(data) {
		t.Fatal("failed resolution modified token file")
	}
}

func TestDefaultTokenPath(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("STATE_DIRECTORY", "")
	t.Setenv("XDG_STATE_HOME", "relative")
	firstConfig := filepath.Join(dir, "a", "host.json")
	check := func(wantDir string) string {
		t.Helper()
		path, err := defaultTokenPath(firstConfig)
		if err != nil || filepath.Dir(path) != wantDir {
			t.Fatalf("default path = %q, err = %v, want directory %q", path, err, wantDir)
		}
		return path
	}
	check(filepath.Join(dir, ".local", "state", "sbs"))
	t.Setenv("XDG_STATE_HOME", dir)
	first := check(filepath.Join(dir, "sbs"))
	other, err := defaultTokenPath(filepath.Join(dir, "b", "host.json"))
	if err != nil || other == first {
		t.Fatal("different configs should have different token paths")
	}
	serviceDir := filepath.Join(dir, "service")
	t.Setenv("STATE_DIRECTORY", serviceDir)
	check(serviceDir)
}

func TestMigrateAndOverrideTokenFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "host.json")
	legacy := path + ".tokens.json"
	if err := os.WriteFile(legacy, []byte(`{"alice":"legacy","inactive":"keep"}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("STATE_DIRECTORY", filepath.Join(dir, "service"))
	server := newConfigServer()
	clients := []TemplateConfig{{Tag: "alice"}}
	if err := server.loadTokens(path, clients); err != nil {
		t.Fatal(err)
	}
	stored, _, err := readTokens(server.tokenPath)
	if err != nil || clients[0].Token != "legacy" || stored["inactive"] != "keep" {
		t.Fatal("expected all legacy entries in state file")
	}
	if err := os.WriteFile(legacy, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	clients = []TemplateConfig{{Tag: "alice"}, {Tag: "bob"}}
	if err := server.loadTokens(path, clients); err != nil || clients[0].Token != "legacy" {
		t.Fatal("existing state file must take priority", err)
	}

	t.Chdir(dir)
	server.tokensFile = "tokens.json"
	clients = []TemplateConfig{{Tag: "alice"}}
	if err := server.loadTokens(path, clients); err != nil {
		t.Fatal(err)
	}
	if clients[0].Token == "legacy" || server.tokenPath != filepath.Join(dir, "tokens.json") {
		t.Fatal("expected independent portable token file in working directory")
	}
}

func TestAddingTokenPreservesComments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.json")
	data := `// managed clients
{
    "alice": "a//b/*literal*/,}", /* Alice's token */
}
`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	clients := []TemplateConfig{{Tag: "alice"}, {Tag: "bob"}}
	if err := resolveTokens(path, "", clients); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, comment := range []string{"// managed clients", "/* Alice's token */"} {
		if !strings.Contains(string(saved), comment) {
			t.Errorf("lost comment %q", comment)
		}
	}
	tokens, _, err := readTokens(path)
	if err != nil || tokens["alice"] != "a//b/*literal*/,}" || tokens["bob"] == "" {
		t.Fatal("failed to preserve existing token or save generated one", err)
	}
}
