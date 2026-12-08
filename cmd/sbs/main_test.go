package main

import (
	"bytes"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"sb-config-manager/internal/builder"
)

func TestValidateHostConfig(t *testing.T) {
	base := &HostConfig{
		TLSCert: "cert.pem",
		TLSKey:  "key.pem",
		Port:    443,
		Templates: []TemplateConfig{
			{Tag: "client-a", Path: "template.json", Token: "token-a"},
		},
	}

	tests := []struct {
		name    string
		mutate  func(*HostConfig)
		wantErr bool
	}{
		{name: "valid config", mutate: func(*HostConfig) {}, wantErr: false},
		{name: "missing tls cert", mutate: func(cfg *HostConfig) { cfg.TLSCert = "" }, wantErr: true},
		{name: "missing tls key", mutate: func(cfg *HostConfig) { cfg.TLSKey = "" }, wantErr: true},
		{name: "negative port", mutate: func(cfg *HostConfig) { cfg.Port = -1 }, wantErr: true},
		{name: "port too high", mutate: func(cfg *HostConfig) { cfg.Port = 70000 }, wantErr: true},
		{name: "no templates", mutate: func(cfg *HostConfig) { cfg.Templates = nil }, wantErr: true},
		{name: "empty template tag", mutate: func(cfg *HostConfig) { cfg.Templates[0].Tag = "" }, wantErr: true},
		{name: "empty template path", mutate: func(cfg *HostConfig) { cfg.Templates[0].Path = "" }, wantErr: true},
		{name: "optional template token", mutate: func(cfg *HostConfig) { cfg.Templates[0].Token = "" }},
		{
			name: "duplicate template token",
			mutate: func(cfg *HostConfig) {
				cfg.Templates = append(cfg.Templates, TemplateConfig{Tag: "client-b", Path: "template-2.json", Token: "token-a"})
			},
			wantErr: true,
		},
		{
			name: "duplicate subscription tag",
			mutate: func(cfg *HostConfig) {
				cfg.Subscriptions = []builder.SubscriptionSource{
					{Tag: "sub-a", URL: "https://example.com/a"},
					{Tag: "sub-a", URL: "https://example.com/b"},
				}
			},
			wantErr: true,
		},
		{
			name: "subscription missing url",
			mutate: func(cfg *HostConfig) {
				cfg.Subscriptions = []builder.SubscriptionSource{
					{Tag: "sub-a"},
				}
			},
			wantErr: true,
		},
		{
			name: "valid config with subscriptions",
			mutate: func(cfg *HostConfig) {
				cfg.Subscriptions = []builder.SubscriptionSource{
					{Tag: "sub-a", URL: "https://example.com/a"},
				}
				cfg.Templates[0].Subscriptions = []json.RawMessage{json.RawMessage(`"sub-a"`)}
			},
			wantErr: false,
		},
		{
			name: "subscription tag referenced but not defined",
			mutate: func(cfg *HostConfig) {
				cfg.Templates[0].Subscriptions = []json.RawMessage{json.RawMessage(`"undefined-tag"`)}
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := *base
			cfg.Templates = append([]TemplateConfig(nil), base.Templates...)
			tc.mutate(&cfg)

			err := validateHostConfig(&cfg)
			if tc.wantErr && err == nil {
				t.Fatalf("expected error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestGenerateWritesToOutputPath(t *testing.T) {
	templatePath := writeTemplateFixture(t)
	outputPath := filepath.Join(t.TempDir(), "out.json")

	if err := generate(templatePath, outputPath, nil); err != nil {
		t.Fatalf("generate: %v", err)
	}

	data, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	if len(data) == 0 {
		t.Fatalf("output file is empty")
	}

	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("invalid json output: %v", err)
	}
}

func TestGenerateWritesToStdoutWhenOutputPathIsEmpty(t *testing.T) {
	templatePath := writeTemplateFixture(t)
	var buf bytes.Buffer

	if err := generate(templatePath, "", &buf); err != nil {
		t.Fatalf("generate: %v", err)
	}
	if buf.Len() == 0 {
		t.Fatalf("stdout output is empty")
	}
}

func TestParseHostConfigRejectsUnknownFields(t *testing.T) {
	content := []byte(`{
  "tls_cert": "cert.pem",
  "tls_key": "key.pem",
  "templates": [{"path": "template.json", "token": "t1"}],
  "unknown": true, // unknown fields still fail validation
}`)
	_, err := parseHostConfig(content, HostConfig{})
	if err == nil {
		t.Fatalf("expected error for unknown field")
	}
	if !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("expected unknown field error, got: %v", err)
	}
}

func TestWriteAtomicallyFailsWhenParentDirectoryMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "out.json")
	err := writeAtomically(path, []byte("{}"))
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestValidateHostConfigTrimsWhitespaceValues(t *testing.T) {
	cfg := &HostConfig{
		TLSCert: "  cert.pem  ",
		TLSKey:  "\tkey.pem\n",
		Templates: []TemplateConfig{
			{Tag: " client-a ", Path: "  template.json  ", Token: " token-a "},
		},
	}

	if err := validateHostConfig(cfg); err != nil {
		t.Fatalf("validateHostConfig: %v", err)
	}
	if cfg.TLSCert != "cert.pem" || cfg.TLSKey != "key.pem" {
		t.Fatalf("tls fields were not normalized: %#v", cfg)
	}
	if cfg.Templates[0].Tag != "client-a" || cfg.Templates[0].Path != "template.json" || cfg.Templates[0].Token != "token-a" {
		t.Fatalf("template fields were not normalized: %#v", cfg.Templates[0])
	}
}

func writeTemplateFixture(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "template.json")
	content := []byte(`{
  "outbounds": [
    {"tag": "direct", "type": "direct"}
  ]
}
`)

	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatalf("write template fixture: %v", err)
	}
	return path
}

func TestServerReloadKeepsLastWorkingConfig(t *testing.T) {
	fixture := httptest.NewTLSServer(http.NotFoundHandler())
	defer fixture.Close()
	pair := fixture.TLS.Certificates[0]
	key, err := x509.MarshalPKCS8PrivateKey(pair.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	certPath := filepath.Join(dir, "cert.pem")
	keyPath := filepath.Join(dir, "key.pem")
	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: pair.Certificate[0]}), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key}), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := HostConfig{TLSKey: keyPath, Templates: []TemplateConfig{{Tag: "alice", Token: "old", Path: writeTemplateFixture(t)}}}
	overrides := HostConfig{TLSCert: certPath}
	path := filepath.Join(dir, "config.json")
	save := func() {
		t.Helper()
		data, err := json.Marshal(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if err := writeAtomically(path, data); err != nil {
			t.Fatal(err)
		}
	}
	save()
	s := newConfigServer()
	s.tokensFile = filepath.Join(t.TempDir(), "tokens.json")
	reload := func() error { return s.reload(path, "", overrides, "config file changed") }
	if err := reload(); err != nil {
		t.Fatal(err)
	}
	defer s.server.Close()
	client := fixture.Client()
	check := func(token string, status int) {
		t.Helper()
		url := "https://127.0.0.1:" + strconv.Itoa(s.listener.Addr().(*net.TCPAddr).Port) + "/config?token="
		resp, err := client.Get(url + token)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != status {
			t.Fatalf("token %s: got %d, want %d", token, resp.StatusCode, status)
		}
	}
	check("old", http.StatusOK)
	checkRejected := func() {
		t.Helper()
		if err := reload(); err == nil {
			t.Fatal("expected reload error")
		}
		check("old", http.StatusOK)
		check("new", http.StatusNotFound)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	checkRejected()
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	checkRejected()
	cfg.Templates[0].Token = ""
	save()
	if err := reload(); err != nil {
		t.Fatal(err)
	}
	generated := s.current.Load().host.Templates[0].Token
	check(generated, http.StatusOK)
	check("old", http.StatusNotFound)
	listener, serving := s.listener, s.serveDone
	store := s.tokensFile
	if err := writeAtomically(store, []byte(`{/* manual rotation */ "alice":"custom",}`)); err != nil {
		t.Fatal(err)
	}
	if err := reload(); err != nil {
		t.Fatal(err)
	}
	if s.listener != listener || s.serveDone != serving {
		t.Fatal("token change replaced the running HTTPS listener")
	}
	check("custom", http.StatusOK)
	check(generated, http.StatusNotFound)
	if err := writeAtomically(store, []byte("{")); err != nil {
		t.Fatal(err)
	}
	if err := reload(); err == nil {
		t.Fatal("expected invalid token store to fail")
	}
	check("custom", http.StatusOK)
	cfg.Templates[0].Token = "old"
	save()
	if err := reload(); err != nil {
		t.Fatal(err)
	}
	check("custom", http.StatusNotFound)
	cfg.Templates[0].Token = "new"
	cfg.TLSKey = filepath.Join(dir, "missing-key")
	save()
	checkRejected()
	cfg.TLSKey = keyPath
	cfg.Port = fixture.Listener.Addr().(*net.TCPAddr).Port
	save()
	checkRejected()
	// The same file should succeed once the requested port becomes available.
	fixture.Close()
	if err := reload(); err != nil {
		t.Fatal(err)
	}
	if port := s.listener.Addr().(*net.TCPAddr).Port; port != cfg.Port {
		t.Fatalf("got port %d, want %d", port, cfg.Port)
	}
	check("new", http.StatusOK)
	check("old", http.StatusNotFound)
}

func TestClientSubscriptions(t *testing.T) {
	cfg, err := parseHostConfig([]byte(`{
        /* Available to both clients */
        "subscriptions":[{"tag":"common","url":"https://example.com/shared",},],
        "templates":[
            {"tag":"Alice","path":"client.json","token":"a","subscriptions":["common",{"tag":" own ","url":" https://example.com/a ","emojify":true,"exclude":["ads"]}]},
            {"tag":"Bob","path":"client.json","token":"b","subscriptions":[{"tag":"own","url":"https://example.com/b"},"common",{"url":"https://example.com/c"},{"url":"https://example.com/d"}]}
        ]
    }`), HostConfig{TLSCert: "cert", TLSKey: "key"})
	if err != nil {
		t.Fatal(err)
	}
	shared := builder.SubscriptionSource{Tag: "common", URL: "https://example.com/shared"}
	want := [][]builder.SubscriptionSource{
		{shared, {Tag: "own", URL: "https://example.com/a", Emojify: true, Exclude: []string{"ads"}}},
		{{Tag: "own", URL: "https://example.com/b"}, shared, {URL: "https://example.com/c"}, {URL: "https://example.com/d"}},
	}
	for i, tmpl := range cfg.Templates {
		if !reflect.DeepEqual(tmpl.resolvedSubscriptions, want[i]) {
			t.Errorf("%s subscriptions = %#v, want %#v", tmpl.Tag, tmpl.resolvedSubscriptions, want[i])
		}
	}
}

func TestRejectInvalidClientSubscriptions(t *testing.T) {
	for _, entries := range []string{
		`[null]`, `[5]`, `[{}]`, `[{"tag":"own"}]`, `[{"url":" " }]`,
		`[{"tag":"own","url":"u","typo":1}]`,
		`["common",{"tag":"common","url":"another"}]`,
		`[{"tag":"own","url":"a"},{"tag":"own","url":"b"}]`,
		`["own"]`, // An inline tag from a different client is not a shared tag.
	} {
		t.Run(entries, func(t *testing.T) {
			data := `{"subscriptions":[{"tag":"common","url":"shared"}],"templates":[
                {"tag":"first","token":"a","path":"t","subscriptions":[{"tag":"own","url":"a"}]},
                {"tag":"second","token":"b","path":"t","subscriptions":` + entries + `}]}`
			if _, err := parseHostConfig([]byte(data), HostConfig{TLSCert: "cert", TLSKey: "key"}); err == nil {
				t.Fatal("expected invalid client subscription to fail")
			}
		})
	}
}
