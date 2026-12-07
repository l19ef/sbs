package builder

import (
	"slices"
	"testing"
)

func TestServerGroupExclusions(t *testing.T) {
	const feed = `proxies:
- {name: "🇹🇷 xeo tr-global0 (VLESS (WS+TLS))", type: vless, server: 192.0.2.1, port: 443, uuid: test}
- {name: "xeovo TR-GLOBAL0 (Trojan (TLS))", type: trojan, server: 192.0.2.2, port: 444, password: test}
- {name: "TR / Shadowsocks", type: ss, server: TR-GLOBAL0.xeovo.eu, port: 9000, cipher: aes-128-gcm, password: test}
- {name: "xeo tr-global01 (Trojan)", type: trojan, server: 192.0.2.1, port: 443, password: test}
- {name: "xeo ca-global0 (Trojan)", type: trojan, server: 192.0.2.2, port: 443, password: test}
- {name: "first", type: trojan, server: Other.Example, port: 443, password: test}
- {name: "second", type: trojan, server: other.example, port: 444, password: test}
`
	source := SubscriptionSource{Tag: "feed", ExcludeServers: []string{" TR-Global0 ", "other.example"}}
	loader := stubLoader{payloads: map[string]string{"feed": feed}}
	nodes, err := PreviewSubscription(t.Context(), loader, source)
	if err != nil {
		t.Fatal(err)
	}
	var groups []string
	for _, node := range nodes {
		groups = append(groups, node.ServerGroup)
	}
	if !slices.Equal(groups, []string{"tr-global0", "tr-global0", "tr-global0", "tr-global01", "ca-global0", "other.example", "other.example"}) {
		t.Fatalf("preview groups: %v", groups)
	}
	resolver := subscriptionResolver{byTag: map[string]SubscriptionSource{"feed": source}, cache: make(map[string][]Outbound), loader: loader}
	items, err := resolver.resolve("feed")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Tag != nodes[3].Tag || items[1].Tag != nodes[4].Tag {
		t.Fatalf("unexpected retained nodes: %v", items)
	}
}
