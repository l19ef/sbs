package main

import (
	"bytes"
	"log"
	"regexp"
	"strings"
	"testing"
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
		{false, "", "Config server is listening at https://example.test"},
		{true, "http://127.0.0.1:13873", "Config server is listening at https://example.test (web console at http://127.0.0.1:13873)"},
	} {
		var buf bytes.Buffer
		log.SetOutput(timestampWriter{out: &buf, color: tc.color})
		server := configServer{consoleURL: tc.consoleURL}
		server.logURLs(&HostConfig{Templates: []TemplateConfig{
			{Tag: "Алиса", Token: "a"}, {Tag: "Bob", Token: "b"},
		}}, "example.test", 443)
		stamp := `\d{4}/\d\d/\d\d \d\d:\d\d:\d\d\.\d{3}`
		if tc.color {
			stamp = regexp.QuoteMeta("\x1b[90m") + stamp + regexp.QuoteMeta("\x1b[0m")
		}
		lines := strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n")
		if len(lines) != 4 || !regexp.MustCompile("^"+stamp+" "+regexp.QuoteMeta(tc.wantBanner)+"$").MatchString(lines[0]) ||
			!regexp.MustCompile("^"+stamp+" URLs:$").MatchString(lines[1]) {
			t.Fatalf("unexpected timestamps (color=%v): %q", tc.color, buf.String())
		}
		indent := strings.Repeat(" ", 26)
		if lines[2] != indent+"Алиса: https://example.test/config?token=a" || lines[3] != indent+"Bob:   https://example.test/config?token=b" {
			t.Fatalf("unexpected list indentation: %q", lines[2:])
		}
	}
}
