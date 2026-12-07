package builder

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPreviewMatchesSubscriptionFiltering(t *testing.T) {
	for _, tc := range []struct{ name, feed string }{
		{"uri", "trojan://secret@a.test:443#UK-1\ntrojan://secret@b.test:443#FR-1\ntrojan://secret@c.test:443#FR-1\nsocks5://d.test:1080#DE-1"},
		{"clash", `proxies:
- {type: trojan, name: UK-1, server: a.test, port: 443, password: secret}
- {type: trojan, name: FR-1, server: b.test, port: 443, password: secret}
- {type: trojan, name: FR-1, server: c.test, port: 443, password: secret}
- {type: socks5, name: DE-1, server: d.test, port: 1080}
`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			loader := stubLoader{payloads: map[string]string{"feed": tc.feed}}
			source := SubscriptionSource{Tag: "feed", URL: "https://example.test", Emojify: true, Format: tc.name, ExcludeCountries: []string{"gb"}, ExcludeProtocols: []string{"socks"}}
			nodes, err := PreviewSubscription(t.Context(), loader, source)
			if err != nil {
				t.Fatal(err)
			}
			if len(nodes) != 4 || nodes[0].Country != "GB" || nodes[1].ID == nodes[2].ID {
				t.Fatalf("incorrect preview: %+v", nodes)
			}
			preview, _ := json.Marshal(nodes)
			if strings.Contains(string(preview), "secret") {
				t.Fatal("preview exposed credentials")
			}
			source.ExcludeNodes = []string{nodes[1].ID}
			result, err := BuildWithOptions([]byte(`{"outbounds":[{"type":"selector","tag":"all","subscriptions":["*"]}]}`), "", loader, BuildOptions{Subscriptions: []SubscriptionSource{source}})
			if err != nil {
				t.Fatal(err)
			}
			var doc struct{ Outbounds []Outbound }
			if err := json.Unmarshal(result, &doc); err != nil {
				t.Fatal(err)
			}
			if len(doc.Outbounds) != 2 || doc.Outbounds[1].Tag != "🇫🇷 FR-1" || doc.Outbounds[1].Server != "c.test" {
				t.Fatalf("unexpected generated nodes: %s", result)
			}
		})
	}
}

func TestPersonalPreviewTag(t *testing.T) {
	path := filepath.Join(t.TempDir(), "template.json")
	if err := os.WriteFile(path, []byte(`{ /* reserved */ "subscriptions":[{"tag":"personal-1"},], }`), 0600); err != nil {
		t.Fatal(err)
	}
	tag, err := PersonalPreviewTag(path, []string{"", "personal-3", ""}, 2)
	if err != nil || tag != "personal-4" {
		t.Fatalf("tag=%q error=%v", tag, err)
	}
}
