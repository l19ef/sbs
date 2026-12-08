package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"regexp"
	"strings"
	"testing"

	"sb-config-manager/internal/builder"
)

func TestProfileListIsOneLogEntry(t *testing.T) {
	out, flags := log.Writer(), log.Flags()
	t.Cleanup(func() {
		log.SetOutput(out)
		log.SetFlags(flags)
	})
	log.SetFlags(0)
	for _, tc := range []struct {
		color      bool
		consoleURL string
		wantBanner string
	}{
		{false, "", "SBS started (PID %d), listening at https://example.test"},
		{true, "http://127.0.0.1:13873", "SBS started (PID %d), listening at https://example.test (web console at http://127.0.0.1:13873)"},
	} {
		var buf bytes.Buffer
		log.SetOutput(timestampWriter{out: &buf, color: tc.color})
		server := configServer{consoleURL: tc.consoleURL}
		server.logConfigApplied(nil, &serverConfig{listenPort: 443, host: &HostConfig{Templates: []TemplateConfig{
			{Tag: "Renée", Token: "a"}, {Tag: "Bob", Token: "b"},
		}}}, "example.test", "process startup")
		stamp := `\d{4}/\d\d/\d\d \d\d:\d\d:\d\d\.\d{3}`
		if tc.color {
			stamp = regexp.QuoteMeta("\x1b[90m") + stamp + regexp.QuoteMeta("\x1b[0m")
		}
		lines := strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n")
		if len(lines) != 4 || !regexp.MustCompile("^"+stamp+" "+regexp.QuoteMeta(fmt.Sprintf(tc.wantBanner, os.Getpid()))+"$").MatchString(lines[0]) ||
			!regexp.MustCompile("^"+stamp+" URLs:$").MatchString(lines[1]) {
			t.Fatalf("unexpected timestamps (color=%v): %q", tc.color, buf.String())
		}
		indent := strings.Repeat(" ", 26)
		if lines[2] != indent+"Renée: https://example.test/config?token=a" || lines[3] != indent+"Bob:   https://example.test/config?token=b" {
			t.Fatalf("unexpected list indentation: %q", lines[2:])
		}
	}
}

func TestLogConfigAppliedPrintsOnlyChangedLinks(t *testing.T) {
	out, flags := log.Writer(), log.Flags()
	t.Cleanup(func() { log.SetOutput(out); log.SetFlags(flags) })
	var buf bytes.Buffer
	log.SetFlags(0)
	log.SetOutput(&buf)
	alice := TemplateConfig{Tag: "Alice", Path: "one.json", Token: "first"}
	bob := TemplateConfig{Tag: "Bob", Path: "two.json", Token: "second"}
	config := func(port int, clients ...TemplateConfig) *serverConfig {
		return &serverConfig{listenPort: port, host: &HostConfig{Templates: clients}}
	}
	s := newConfigServer()
	before := config(443, alice)
	after := config(443, alice, bob)
	s.logConfigApplied(before, after, "example.test", "web console save")
	if got, want := buf.String(), "Applied configuration changes (web console save): added client \"Bob\"\nURLs:\n  Bob: https://example.test/config?token=second\n"; got != want {
		t.Fatalf("adding a client: %q", got)
	}

	buf.Reset()
	sub := builder.SubscriptionSource{Tag: "shared", URL: "https://private.test/feed"}
	before = config(443, alice, bob)
	before.host.Subscriptions = []builder.SubscriptionSource{sub}
	sub.ExcludeProtocols = []string{"http"}
	after.host.Subscriptions = []builder.SubscriptionSource{sub}
	s.logConfigApplied(before, after, "example.test", "config file changed")
	if got := buf.String(); got != "Applied configuration changes (config file changed): subscription \"shared\" (exclude_protocols)\n" {
		t.Fatalf("updating a subscription: %q", got)
	}

	buf.Reset()
	alice.Token = "replacement"
	before, after = after, config(443, alice, bob)
	after.host.Subscriptions = before.host.Subscriptions
	s.logConfigApplied(before, after, "example.test", "token file changed")
	if got := buf.String(); !strings.Contains(got, "client \"Alice\" (token)") || !strings.Contains(got, "token=replacement") || strings.Contains(got, "Bob") || strings.Contains(got, "token=first") {
		t.Fatalf("rotating a token: %q", got)
	}

	buf.Reset()
	before, after = after, config(8443, alice, bob)
	after.host.Subscriptions = before.host.Subscriptions
	s.logConfigApplied(before, after, "example.test", "config file changed")
	if got := buf.String(); !strings.Contains(got, "HTTPS listener moved from port 443 to 8443") || strings.Count(got, "https://example.test:8443/config?") != 2 || strings.Contains(got, "SBS started") {
		t.Fatalf("changing port: %q", got)
	}

	buf.Reset()
	alice.Subscriptions = []json.RawMessage{json.RawMessage(`{"url":"https://example.test","emojify":true}`)}
	before = config(443, alice)
	alice.Subscriptions = []json.RawMessage{json.RawMessage(`{ "emojify": true, "url": "https://example.test" }`)}
	after = config(443, alice)
	s.logConfigApplied(before, after, "example.test", "config file changed")
	if buf.Len() != 0 {
		t.Fatalf("formatting-only edit: %q", buf.String())
	}
}
