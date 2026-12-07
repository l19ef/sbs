package builder

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"slices"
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

func TestClashFlagCountryExclusions(t *testing.T) {
	const proxies = `- name: 🇺🇸 xeo us-slc-hysteria2 (Hysteria2)
  type: hysteria2
  server: us.example.test
  port: 443
  password: test
- name: 🇨🇦 xeo ca-global2 (Hysteria2)
  type: hysteria2
  server: ca.example.test
  port: 443
  password: test
`
	const groups = `proxy-groups:
- name: Select
  type: select
  proxies:
  - 🇺🇸 xeo us-slc-hysteria2 (Hysteria2)
  - 🇨🇦 xeo ca-global2 (Hysteria2)
`
	for _, tc := range []struct{ name, feed string }{
		{"full config", groups + "proxies:\n" + proxies},
		{"base64 config", base64.StdEncoding.EncodeToString([]byte("proxies:\n" + proxies + groups))},
		{"bare list", proxies},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			original := log.Writer()
			log.SetOutput(&logs)
			t.Cleanup(func() { log.SetOutput(original) })

			loader := stubLoader{payloads: map[string]string{"feed": tc.feed}}
			source := SubscriptionSource{Tag: "feed", URL: "https://example.test"}
			nodes, err := PreviewSubscription(t.Context(), loader, source)
			if err != nil {
				t.Fatal(err)
			}
			if len(nodes) != 2 || nodes[0].Country != "US" || nodes[1].Country != "CA" {
				t.Fatalf("unexpected preview: %+v", nodes)
			}
			filtered, err := parseSubscriptionContent([]byte(tc.feed), source.Tag, BuildOptions{ExcludeCountries: []string{"US"}, Emojify: true})
			if err != nil {
				t.Fatal(err)
			}
			if len(filtered) != 1 || filtered[0].Tag != "🇨🇦 xeo ca-global2 (Hysteria2)" {
				t.Fatalf("unexpected filtered nodes: %+v", filtered)
			}
			if logs.Len() != 0 {
				t.Fatalf("unexpected logs for valid YAML: %s", &logs)
			}
		})
	}
}

func TestUSCityFilters(t *testing.T) {
	const feed = `proxies:
- {name: 🇺🇸 xeo us-slc-global1 (VLESS), type: socks5, server: a.test, port: 1080}
- {name: 🇺🇸 xeo us-nyc-GlobalCDN1, type: socks5, server: b.test, port: 1080}
- {name: 🇺🇸 xeo US-NYC-global7, type: socks5, server: c.test, port: 1080}
- {name: 🇺🇸 xeo us-lv-GlobalCDN2, type: socks5, server: d.test, port: 1080}
- {name: 🇺🇸 xeo global1, type: socks5, server: us-nyc-global.example, port: 1080}
- {name: 🇨🇦 xeo us-nyc-global1, type: socks5, server: f.test, port: 1080}
- {name: US-ABC-global1, type: socks5, server: g.test, port: 1080}
`
	source := SubscriptionSource{Tag: "feed", URL: "https://example.test"}
	loader := stubLoader{payloads: map[string]string{"feed": feed}}
	nodes, err := PreviewSubscription(t.Context(), loader, source)
	if err != nil {
		t.Fatal(err)
	}
	var cities []string
	for _, n := range nodes {
		cities = append(cities, n.City)
	}
	if !slices.Equal(cities, []string{"us-slc", "us-nyc", "us-nyc", "us-lv", "", "", "us-abc"}) {
		t.Fatalf("unexpected preview cities: %q", cities)
	}
	source.ExcludeCities = []string{" US-NYC ", "us-lv"}
	for _, tc := range []struct {
		name                 string
		countries, remaining []string
	}{
		{"two cities", nil, []string{"a.test", "us-nyc-global.example", "f.test", "g.test"}},
		{"whole country", []string{"US"}, []string{"f.test"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source.ExcludeCountries = tc.countries
			data, err := BuildWithOptions([]byte(`{"outbounds":[{"type":"selector","tag":"all","subscriptions":["*"]}]}`), "", loader, BuildOptions{Subscriptions: []SubscriptionSource{source}})
			if err != nil {
				t.Fatal(err)
			}
			var doc struct{ Outbounds []Outbound }
			if err := json.Unmarshal(data, &doc); err != nil {
				t.Fatal(err)
			}
			var servers []string
			for _, o := range doc.Outbounds {
				if o.Type == "socks" {
					servers = append(servers, o.Server)
				}
			}
			if !slices.Equal(servers, tc.remaining) {
				t.Fatalf("got servers %q, want %q", servers, tc.remaining)
			}
		})
	}
}

func TestPersonalPreviewTag(t *testing.T) {
	path := filepath.Join(t.TempDir(), "template.json")
	if err := os.WriteFile(path, []byte(`{"subscriptions":[{"tag":"personal-1"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	tag, err := PersonalPreviewTag(path, []string{"", "personal-3", ""}, 2)
	if err != nil || tag != "personal-4" {
		t.Fatalf("tag=%q error=%v", tag, err)
	}
}
