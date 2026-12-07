package builder

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestProtocolVariantExclusions(t *testing.T) {
	const clash = `proxies:
- {name: "🇺🇸 xeo us-slc-global1 (VLESS (WS+TLS))", type: vless, server: a.test, port: 443, uuid: test}
- {name: "🇨🇦 xeo ca-global0 (VLESS (TCP + REALITY))", type: vless, server: b.test, port: 443, uuid: test}
- {name: node, type: ss, server: c.test, port: 443, cipher: aes-128-gcm, password: test}
- {name: node, type: ss, server: c.test, port: 443, cipher: aes-128-gcm, password: test, plugin: v2ray-plugin}
- {name: "xeo bg-global3 (Trojan (TLS))", type: trojan, server: e.test, port: 443, password: test}
- {name: ws-trojan, type: trojan, server: f.test, port: 443, password: test, network: ws, tls: true}
- {name: "xeo us-slc-global1 (VMess (WS+TLS))", type: vmess, server: g.test, port: 443, uuid: test}
- {name: "xeo us-slc-global1 (Shadowsocks (v2ray))", type: ss, server: h.test, port: 443, cipher: aes-128-gcm, password: test}
`
	source := SubscriptionSource{Tag: "feed", URL: "https://example.test"}
	loader := stubLoader{payloads: map[string]string{"feed": clash}}
	nodes, err := PreviewSubscription(t.Context(), loader, source)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, n := range nodes {
		got = append(got, n.Variant)
	}
	want := []string{"vless/ws+tls", "vless/tcp+reality", "shadowsocks/plain", "shadowsocks/v2ray", "trojan/tcp+tls", "trojan/ws+tls", "vmess/ws+tls", "shadowsocks/v2ray"}
	if !slices.Equal(got, want) || nodes[2].ID == nodes[3].ID {
		t.Fatalf("unexpected preview: %+v", nodes)
	}
	source.ExcludeProtocols = []string{" VLESS/WS+TLS ", "shadowsocks/plain", "trojan/ws+tls", "vmess"}
	data, err := BuildWithOptions([]byte(`{"outbounds":[{"type":"selector","tag":"all","subscriptions":["*"]}]}`), "", loader, BuildOptions{Subscriptions: []SubscriptionSource{source}})
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct{ Outbounds []Outbound }
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	var servers []string
	for _, o := range cfg.Outbounds {
		if o.Server != "" {
			servers = append(servers, o.Server)
		}
	}
	if !slices.Equal(servers, []string{"b.test", "c.test", "e.test", "h.test"}) {
		t.Fatalf("unexpected generated servers: %v", servers)
	}
}

func TestURIProtocolVariants(t *testing.T) {
	feed := "vless://test@a.test:443?type=ws&security=tls#A\nvless://test@b.test:443?type=tcp&security=reality&pbk=test#B\nss://aes-128-gcm:test@c.test:443?plugin=v2ray-plugin%3Btls#C"
	items, err := parseSourceContent([]byte(feed), "feed", BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var variants []string
	for _, o := range items {
		variants = append(variants, o.variant)
	}
	if !slices.Equal(variants, []string{"vless/ws+tls", "vless/tcp+reality", "shadowsocks/v2ray"}) {
		t.Fatalf("unexpected variants: %v", variants)
	}
}
