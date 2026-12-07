package builder

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildExpandsSubscriptions(t *testing.T) {
	template := []byte(`{
  "outbounds": [
    {
      "tag": "proxy",
      "type": "selector",
      "subscriptions": ["abc"]
    },
    {
      "tag": "fastest",
      "type": "urltest",
      "subscriptions": ["abc"],
      "url": "http://cp.cloudflare.com/generate_204"
    },
    {
      "tag": "direct",
      "type": "direct"
    }
  ],
  "subscriptions": [
    {
      "tag": "abc",
      "url": "https://example.com/abc"
    }
  ]
}`)

	result, err := Build(template, t.TempDir(), stubLoader{
		payloads: map[string]string{
			"abc": stringsJoinLines(
				"vmess://eyJhZGQiOiJ2bWVzcy5leGFtcGxlLmNvbSIsImFpZCI6IjAiLCJob3N0IjoiY2RuLmV4YW1wbGUuY29tIiwiaWQiOiIxMTExMTExMS0xMTExLTExMTEtMTExMS0xMTExMTExMTExMTExIiwibmV0Ijoid3MiLCJwYXRoIjoiL3dzIiwicG9ydCI6IjQ0MyIsInBzIjoibm9kZS1hIiwic2N5IjoiYXV0byIsInNuaSI6InZtZXNzLmV4YW1wbGUuY29tIiwidGxzIjoidGxzIn0=",
				"trojan://secret@example.com:443#node-b",
			),
		},
	})
	if err != nil {
		t.Fatalf("build config: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(result, &decoded); err != nil {
		t.Fatalf("decode result: %v", err)
	}

	if _, ok := decoded["subscriptions"]; ok {
		t.Fatalf("subscriptions should be removed from output")
	}

	outbounds := decoded["outbounds"].([]any)
	if len(outbounds) != 5 {
		t.Fatalf("unexpected outbound count: got %d want 5", len(outbounds))
	}

	proxy := outbounds[0].(map[string]any)
	if _, ok := proxy["subscriptions"]; ok {
		t.Fatalf("subscriptions key should be removed from selector")
	}
	if got := proxy["outbounds"].([]any); len(got) != 2 || got[0].(string) != "node-a" || got[1].(string) != "node-b" {
		t.Fatalf("selector outbounds mismatch: %#v", got)
	}

	fastest := outbounds[1].(map[string]any)
	if got := fastest["outbounds"].([]any); len(got) != 2 {
		t.Fatalf("urltest outbounds mismatch: %#v", got)
	}
}

func TestBuildMergesExistingOutbounds(t *testing.T) {
	template := []byte(`{
  "outbounds": [
    {
      "tag": "proxy",
      "type": "selector",
      "outbounds": ["manual"],
      "subscriptions": ["abc"]
    }
  ],
  "subscriptions": [
    {
      "tag": "abc",
      "url": "https://example.com/abc"
    }
  ]
}`)

	result, err := Build(template, t.TempDir(), stubLoader{
		payloads: map[string]string{
			"abc": "vmess://eyJhZGQiOiJ2bWVzcy5leGFtcGxlLmNvbSIsImFpZCI6IjAiLCJob3N0IjoiY2RuLmV4YW1wbGUuY29tIiwiaWQiOiIxMTExMTExMS0xMTExLTExMTEtMTExMS0xMTExMTExMTExMTExIiwibmV0Ijoid3MiLCJwYXRoIjoiL3dzIiwicG9ydCI6IjQ0MyIsInBzIjoibm9kZS1hIiwic2N5IjoiYXV0byIsInNuaSI6InZtZXNzLmV4YW1wbGUuY29tIiwidGxzIjoidGxzIn0=",
		},
	})
	if err != nil {
		t.Fatalf("build config: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(result, &decoded); err != nil {
		t.Fatalf("decode result: %v", err)
	}

	outbounds := decoded["outbounds"].([]any)
	proxy := outbounds[0].(map[string]any)
	got := proxy["outbounds"].([]any)
	if len(got) != 2 || got[0].(string) != "manual" || got[1].(string) != "node-a" {
		t.Fatalf("merged selector outbounds mismatch: %#v", got)
	}
}

func TestBuildExpandsRealURLSubscription(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, stringsJoinLines(
			"ss://Y2hhY2hhMjAtaWV0Zi1wb2x5MTMwNTpwYXNz@server.example.com:9000#Node%20SS",
			"trojan://secret@example.com:443?type=ws&host=cdn.example.com&path=%2Fws&sni=example.com#Node%20Trojan",
		))
	}))
	defer server.Close()

	template := []byte(`{
  "outbounds": [
    {
      "tag": "proxy",
      "type": "selector",
      "subscriptions": ["remote"]
    }
  ],
  "subscriptions": [
    {
      "tag": "remote",
      "url": "` + server.URL + `"
    }
  ]
}`)

	result, err := Build(template, t.TempDir(), DefaultLoader())
	if err != nil {
		t.Fatalf("build config: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(result, &decoded); err != nil {
		t.Fatalf("decode result: %v", err)
	}

	outbounds := decoded["outbounds"].([]any)
	if len(outbounds) != 3 {
		t.Fatalf("unexpected outbound count: got %d want 3", len(outbounds))
	}

	selector := outbounds[0].(map[string]any)
	got := selector["outbounds"].([]any)
	if len(got) != 2 || got[0].(string) != "Node SS" || got[1].(string) != "Node Trojan" {
		t.Fatalf("selector outbounds mismatch: %#v", got)
	}

	ssOutbound := outbounds[1].(map[string]any)
	if ssOutbound["type"].(string) != "shadowsocks" || ssOutbound["tag"].(string) != "Node SS" {
		t.Fatalf("unexpected shadowsocks outbound: %#v", ssOutbound)
	}

	trojanOutbound := outbounds[2].(map[string]any)
	if trojanOutbound["type"].(string) != "trojan" || trojanOutbound["tag"].(string) != "Node Trojan" {
		t.Fatalf("unexpected trojan outbound: %#v", trojanOutbound)
	}
}

func TestBuildExpandsMultipleSubscriptions(t *testing.T) {
	template := []byte(`{
  "outbounds": [
    {
      "tag": "proxy",
      "type": "selector",
      "subscriptions": ["one", "two"]
    }
  ],
  "subscriptions": [
    {
      "tag": "one",
      "url": "https://example.com/one"
    },
    {
      "tag": "two",
      "url": "https://example.com/two"
    }
  ]
}`)

	result, err := Build(template, t.TempDir(), stubLoader{
		payloads: map[string]string{
			"one": "vmess://eyJhZGQiOiJ2bWVzcy5leGFtcGxlLmNvbSIsImFpZCI6IjAiLCJob3N0IjoiY2RuLmV4YW1wbGUuY29tIiwiaWQiOiIxMTExMTExMS0xMTExLTExMTEtMTExMS0xMTExMTExMTExMTExIiwibmV0Ijoid3MiLCJwYXRoIjoiL3dzIiwicG9ydCI6IjQ0MyIsInBzIjoibm9kZS1hIiwic2N5IjoiYXV0byIsInNuaSI6InZtZXNzLmV4YW1wbGUuY29tIiwidGxzIjoidGxzIn0=",
			"two": "trojan://secret@example.com:443#node-b",
		},
	})
	if err != nil {
		t.Fatalf("build config: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(result, &decoded); err != nil {
		t.Fatalf("decode result: %v", err)
	}

	outbounds := decoded["outbounds"].([]any)
	selector := outbounds[0].(map[string]any)
	got := selector["outbounds"].([]any)
	if len(got) != 2 || got[0].(string) != "node-a" || got[1].(string) != "node-b" {
		t.Fatalf("selector outbounds mismatch: %#v", got)
	}
}

func TestBuildExpandsLink(t *testing.T) {
	template := []byte(`{
  "outbounds": [
    { "link": "hysteria2://password@example.com:443?sni=example.com#Node%20HY2" },
    { "link": "trojan://secret@example.com:443#Node%20Trojan" },
    { "tag": "direct", "type": "direct" }
  ]
}`)

	result, err := Build(template, t.TempDir(), stubLoader{})
	if err != nil {
		t.Fatalf("build config: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(result, &decoded); err != nil {
		t.Fatalf("decode result: %v", err)
	}

	outbounds := decoded["outbounds"].([]any)
	if len(outbounds) != 3 {
		t.Fatalf("unexpected outbound count: got %d want 3", len(outbounds))
	}

	hy2 := outbounds[0].(map[string]any)
	if hy2["type"] != "hysteria2" || hy2["tag"] != "Node HY2" {
		t.Fatalf("unexpected hysteria2 outbound: %#v", hy2)
	}
	if hy2["server"] != "example.com" || hy2["server_port"].(float64) != 443 {
		t.Fatalf("unexpected server fields: %#v", hy2)
	}

	trojan := outbounds[1].(map[string]any)
	if trojan["type"] != "trojan" || trojan["tag"] != "Node Trojan" {
		t.Fatalf("unexpected trojan outbound: %#v", trojan)
	}

	direct := outbounds[2].(map[string]any)
	if direct["tag"] != "direct" || direct["type"] != "direct" {
		t.Fatalf("unexpected direct outbound: %#v", direct)
	}
}

func TestBuildExpandsLinkWithAllProtocols(t *testing.T) {
	template := []byte(`{
  "outbounds": [
    { "link": "ss://Y2hhY2hhMjAtaWV0Zi1wb2x5MTMwNTpwYXNz@server.example.com:9000#Node%20SS" },
    { "link": "vless://11111111-1111-1111-1111-111111111111@example.com:443#Node%20VLESS" },
    { "link": "vmess://eyJhZGQiOiJ2bWVzcy5leGFtcGxlLmNvbSIsImFpZCI6IjAiLCJob3N0IjoiY2RuLmV4YW1wbGUuY29tIiwiaWQiOiIxMTExMTExMS0xMTExLTExMTEtMTExMS0xMTExMTExMTExMTExIiwibmV0Ijoid3MiLCJwYXRoIjoiL3dzIiwicG9ydCI6IjQ0MyIsInBzIjoibm9kZS1hIiwic2N5IjoiYXV0byIsInNuaSI6InZtZXNzLmV4YW1wbGUuY29tIiwidGxzIjoidGxzIn0=" },
    { "link": "hy2://password@example.com:443?sni=example.com#Node%20HY2" }
  ]
}`)

	result, err := Build(template, t.TempDir(), stubLoader{})
	if err != nil {
		t.Fatalf("build config: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(result, &decoded); err != nil {
		t.Fatalf("decode result: %v", err)
	}

	outbounds := decoded["outbounds"].([]any)
	if len(outbounds) != 4 {
		t.Fatalf("unexpected outbound count: got %d want 4", len(outbounds))
	}

	protocols := []string{"shadowsocks", "vless", "vmess", "hysteria2"}
	for i, protocol := range protocols {
		outbound := outbounds[i].(map[string]any)
		if outbound["type"] != protocol {
			t.Fatalf("outbound[%d] type: got %q want %q", i, outbound["type"], protocol)
		}
	}
}

func TestBuildRejectsInvalidLink(t *testing.T) {
	template := []byte(`{
  "outbounds": [
    { "link": "invalid://something" }
  ]
}`)

	_, err := Build(template, t.TempDir(), stubLoader{})
	if err == nil {
		t.Fatalf("expected error for invalid link")
	}
}

type stubLoader struct {
	payloads map[string]string
}

func (l stubLoader) Load(_ context.Context, source SubscriptionSource) ([]byte, error) {
	payload, ok := l.payloads[source.Tag]
	if !ok {
		return nil, fmt.Errorf("unexpected subscription tag %q", source.Tag)
	}
	return []byte(payload), nil
}

func TestBuildWildcardExpandsExternalSubscriptions(t *testing.T) {
	template := []byte(`{
  "outbounds": [
    {
      "tag": "proxy",
      "type": "selector",
      "subscriptions": ["*"]
    }
  ]
}`)

	result, err := BuildWithOptions(template, t.TempDir(), stubLoader{
		payloads: map[string]string{
			"personal-2": "trojan://secret@a.example.com:443#node-a",
			"personal-1": "trojan://secret@b.example.com:443#node-b",
			"personal-3": "trojan://secret@c.example.com:443#node-c",
		},
	}, BuildOptions{
		Subscriptions: []SubscriptionSource{
			{URL: "https://example.com/a"},
			{Tag: "personal-1", URL: "https://example.com/b"},
			{URL: "https://example.com/c"},
		},
	})
	if err != nil {
		t.Fatalf("build config: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(result, &decoded); err != nil {
		t.Fatalf("decode result: %v", err)
	}

	outbounds := decoded["outbounds"].([]any)
	proxy := outbounds[0].(map[string]any)
	got := proxy["outbounds"].([]any)
	if len(got) != 3 {
		t.Fatalf("expected 3 outbound tags in selector, got %d: %#v", len(got), got)
	}
	if got[0] != "node-a" || got[1] != "node-b" || got[2] != "node-c" {
		t.Fatalf("selector outbounds mismatch: %#v", got)
	}
}

func TestBuildRejectsDuplicateTagAcrossTemplateAndClient(t *testing.T) {
	template := []byte(`{
  "outbounds": [
    {
      "tag": "proxy",
      "type": "selector",
      "subscriptions": ["main"]
    }
  ],
  "subscriptions": [
    {"tag": "main", "url": "https://template.example.com/sub"}
  ]
}`)

	_, err := BuildWithOptions(template, t.TempDir(), stubLoader{}, BuildOptions{
		Subscriptions: []SubscriptionSource{
			{Tag: "main", URL: "https://client.example.com/sub"},
		},
	})
	if err == nil {
		t.Fatalf("expected error for duplicate subscription tag")
	}
}

func TestParseSubscriptionContentParsesSupportedProtocols(t *testing.T) {
	content := stringsJoinLines(
		"ss://Y2hhY2hhMjAtaWV0Zi1wb2x5MTMwNTpwYXNz@server.example.com:9000#Node%20SS",
		"trojan://secret@example.com:443?type=ws&host=cdn.example.com&path=%2Fws&sni=example.com#Node%20Trojan",
		"vless://11111111-1111-1111-1111-111111111111@example.com:443/ws?type=ws&security=tls&sni=example.com&host=cdn.example.com&path=%2Fws#Node%20VLESS",
		"vmess://eyJhZGQiOiJ2bWVzcy5leGFtcGxlLmNvbSIsImFpZCI6IjAiLCJob3N0IjoiY2RuLmV4YW1wbGUuY29tIiwiaWQiOiIyMjIyMjIyMi0yMjIyLTIyMjItMjIyMi0yMjIyMjIyMjIyMjIiLCJuZXQiOiJ3cyIsInBhdGgiOiIvd2MiLCJwb3J0IjoiNDQzIiwicHMiOiJOb2RlIFZNZXNzIiwic2N5IjoiYXV0byIsInNuaSI6InZtZXNzLmV4YW1wbGUuY29tIiwidGxzIjoidGxzIn0=",
		"hysteria2://password@example.com:443?sni=example.com#Node%20HY2",
		"http2://dGVzdHVzZXI6dGVzdHBhc3NAdGVzdC5leGFtcGxlLmNvbToxMjM0NQ==?padding=1&tfo=0#%F0%9F%87%B1%F0%9F%87%B9%20test%20node%20(Naive)",
	)

	outbounds, err := parseSubscriptionContent([]byte(content), "remote", BuildOptions{})
	if err != nil {
		t.Fatalf("parse subscription content: %v", err)
	}

	if len(outbounds) != 6 {
		t.Fatalf("unexpected outbound count: got %d want 6", len(outbounds))
	}

	if got := outbounds[0].Type; got != "shadowsocks" {
		t.Fatalf("unexpected ss type: %#v", got)
	}
	if got := outbounds[1].Type; got != "trojan" {
		t.Fatalf("unexpected trojan type: %#v", got)
	}
	if got := outbounds[2].Type; got != "vless" {
		t.Fatalf("unexpected vless type: %#v", got)
	}
	if got := outbounds[3].Type; got != "vmess" {
		t.Fatalf("unexpected vmess type: %#v", got)
	}
	if got := outbounds[4].Type; got != "hysteria2" {
		t.Fatalf("unexpected hysteria2 type: %#v", got)
	}
	if got := outbounds[5].Type; got != "naive" {
		t.Fatalf("unexpected naive type: %#v", got)
	}

	naive := outbounds[5]
	if naive.Username != "testuser" {
		t.Fatalf("unexpected naive username: %#v", naive.Username)
	}
	if naive.Password != "testpass" {
		t.Fatalf("unexpected naive password: %#v", naive.Password)
	}
	if naive.Server != "test.example.com" {
		t.Fatalf("unexpected naive server: %#v", naive.Server)
	}
	if naive.ServerPort != 12345 {
		t.Fatalf("unexpected naive server_port: %#v", naive.ServerPort)
	}
	if naive.Tag != "🇱🇹 test node (Naive)" {
		t.Fatalf("unexpected naive tag: %#v", naive.Tag)
	}
}

func TestParseSubscriptionContentEmojifiesTags(t *testing.T) {
	outbounds, err := parseSubscriptionContent([]byte(stringsJoinLines(
		"trojan://secret@example.com:443#US-SLC%20/%20Trojan",
		"trojan://secret@example.com:443#Node%20Trojan",
		"trojan://secret@example.com:443#UK%20/%20Trojan",
		"trojan://secret@other.test:443#🏳️‍🌈%20Node%20Trojan",
	)), "remote", BuildOptions{Emojify: true})
	if err != nil {
		t.Fatalf("parse subscription content: %v", err)
	}

	if got := outbounds[0].Tag; got != "🇺🇸 US-SLC / Trojan" {
		t.Fatalf("unexpected emojified US tag: %#v", got)
	}
	if got := outbounds[1].Tag; got != "🏳️‍🌈 Node Trojan" {
		t.Fatalf("unexpected non-country tag: %#v", got)
	}
	if got := outbounds[2].Tag; got != "🇬🇧 UK / Trojan" {
		t.Fatalf("unexpected emojified UK tag: %#v", got)
	}
	if got := outbounds[3].Tag; got != "🏳️‍🌈 Node Trojan (2)" {
		t.Fatalf("unexpected tag for already flagged node: %q", got)
	}
}

func TestParseSubscriptionContentDecodesBase64Payload(t *testing.T) {
	content := base64.StdEncoding.EncodeToString([]byte(
		"vmess://eyJhZGQiOiJ2bWVzcy5leGFtcGxlLmNvbSIsImFpZCI6IjAiLCJob3N0IjoiY2RuLmV4YW1wbGUuY29tIiwiaWQiOiIxMTExMTExMS0xMTExLTExMTEtMTExMS0xMTExMTExMTExMTExIiwibmV0Ijoid3MiLCJwYXRoIjoiL3dzIiwicG9ydCI6IjQ0MyIsInBzIjoibm9kZS1hIiwic2N5IjoiYXV0byIsInNuaSI6InZtZXNzLmV4YW1wbGUuY29tIiwidGxzIjoidGxzIn0=\n" +
			"trojan://secret@example.com:443#node-b\n",
	))

	outbounds, err := parseSubscriptionContent([]byte(content), "remote", BuildOptions{Encoding: "base64"})
	if err != nil {
		t.Fatalf("parse subscription content: %v", err)
	}

	if len(outbounds) != 2 {
		t.Fatalf("unexpected outbound count: got %d want 2", len(outbounds))
	}
	if outbounds[0].Type != "vmess" || outbounds[1].Type != "trojan" {
		t.Fatalf("unexpected outbound types: %#v", outbounds)
	}
}

func TestParseSubscriptionContentExcludesByPatternAndProtocol(t *testing.T) {
	outbounds, err := parseSubscriptionContent([]byte(stringsJoinLines(
		"trojan://secret@example.com:443#US-SLC%20/%20Trojan",
		"vmess://eyJhZGQiOiJ2bWVzcy5leGFtcGxlLmNvbSIsImFpZCI6IjAiLCJob3N0IjoiY2RuLmV4YW1wbGUuY29tIiwiaWQiOiIyMjIyMjIyMi0yMjIyLTIyMjItMjIyMi0yMjIyMjIyMjIyMjIiLCJuZXQiOiJ3cyIsInBhdGgiOiIvd2MiLCJwb3J0IjoiNDQzIiwicHMiOiJOT0RFIExFR0FDWSIsInNjeSI6ImF1dG8iLCJzbmkiOiJ2bWVzcy5leGFtcGxlLmNvbSIsInRscyI6InRscyJ9",
		"ss://Y2hhY2hhMjAtaWV0Zi1wb2x5MTMwNTpwYXNz@server.example.com:9000#Keep%20SS",
	)), "remote", BuildOptions{
		ExcludePatterns:  []string{"LEGACY", "US-SLC"},
		ExcludeProtocols: []string{"vmess"},
	})
	if err != nil {
		t.Fatalf("parse subscription content: %v", err)
	}

	if len(outbounds) != 1 {
		t.Fatalf("unexpected outbound count: got %d want 1", len(outbounds))
	}
	if got := outbounds[0].Tag; got != "Keep SS" {
		t.Fatalf("unexpected remaining outbound: %#v", got)
	}
}

func TestParseSubscriptionContentUniquifiesDuplicateTags(t *testing.T) {
	outbounds, err := parseSubscriptionContent([]byte(stringsJoinLines(
		"vless://uuid@1.1.1.1:443?sni=example.com&security=reality&pbk=key1&sid=abc#%F0%9F%9A%80%20Marz%20%28max%29%20%5BVLESS%20-%20tcp%5D",
		"vless://uuid@1.1.1.1:444?sni=example2.com&security=reality&pbk=key2&sid=def#%F0%9F%9A%80%20Marz%20%28max%29%20%5BVLESS%20-%20tcp%5D",
		"trojan://pass@2.2.2.2:443#Node%20A",
		"trojan://pass@2.2.2.2:444#Node%20A",
		"trojan://pass@2.2.2.2:445#Node%20A",
	)), "remote", BuildOptions{})
	if err != nil {
		t.Fatalf("parse subscription content: %v", err)
	}

	if len(outbounds) != 5 {
		t.Fatalf("unexpected outbound count: got %d want 5", len(outbounds))
	}

	expectedTags := []string{
		"🚀 Marz (max) [VLESS - tcp]",
		"🚀 Marz (max) [VLESS - tcp] (2)",
		"Node A",
		"Node A (2)",
		"Node A (3)",
	}
	for i, outbound := range outbounds {
		if got := outbound.Tag; got != expectedTags[i] {
			t.Fatalf("outbound[%d] tag: got %q want %q", i, got, expectedTags[i])
		}
	}
}

func TestParseSubscriptionContentSkipsExactDuplicates(t *testing.T) {
	outbounds, err := parseSubscriptionContent([]byte(stringsJoinLines(
		"trojan://pass@2.2.2.2:443#Node%20A",
		"trojan://pass@2.2.2.2:443#Node%20A",
		"trojan://pass@2.2.2.2:444#Node%20A",
	)), "remote", BuildOptions{})
	if err != nil {
		t.Fatalf("parse subscription content: %v", err)
	}

	if len(outbounds) != 2 {
		t.Fatalf("unexpected outbound count: got %d want 2", len(outbounds))
	}

	if outbounds[0].Tag != "Node A" {
		t.Fatalf("unexpected first tag: %q", outbounds[0].Tag)
	}
	if outbounds[1].Tag != "Node A (2)" {
		t.Fatalf("unexpected second tag: %q", outbounds[1].Tag)
	}
}

func TestParseSubscriptionContentAutoDecodesBase64Payload(t *testing.T) {
	content := base64.StdEncoding.EncodeToString([]byte(
		"vmess://eyJhZGQiOiJ2bWVzcy5leGFtcGxlLmNvbSIsImFpZCI6IjAiLCJob3N0IjoiY2RuLmV4YW1wbGUuY29tIiwiaWQiOiIxMTExMTExMS0xMTExLTExMTEtMTExMS0xMTExMTExMTExMTExIiwibmV0Ijoid3MiLCJwYXRoIjoiL3dzIiwicG9ydCI6IjQ0MyIsInBzIjoibm9kZS1hIiwic2N5IjoiYXV0byIsInNuaSI6InZtZXNzLmV4YW1wbGUuY29tIiwidGxzIjoidGxzIn0=\n" +
			"trojan://secret@example.com:443#node-b\n",
	))

	outbounds, err := parseSubscriptionContent([]byte(content), "remote", BuildOptions{})
	if err != nil {
		t.Fatalf("parse subscription content: %v", err)
	}

	if len(outbounds) != 2 {
		t.Fatalf("unexpected outbound count: got %d want 2", len(outbounds))
	}
	if outbounds[0].Type != "vmess" || outbounds[1].Type != "trojan" {
		t.Fatalf("unexpected outbound types: %#v", outbounds)
	}
}

func TestParseSubscriptionContentRejectsInvalidEncodingOption(t *testing.T) {
	_, err := parseSubscriptionContent([]byte("trojan://secret@example.com:443#n1\n"), "remote", BuildOptions{Encoding: "gzip"})
	if err == nil {
		t.Fatalf("expected unsupported encoding error")
	}
}

func TestParseSubscriptionContentParsesClashFormat(t *testing.T) {
	fixturePath := filepath.Join("testdata", "subscriptions", "xeovo_clash_sample.yaml")
	content, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("read clash fixture: %v", err)
	}

	outbounds, err := parseSubscriptionContent(content, "remote", BuildOptions{Format: "clash"})
	if err != nil {
		t.Fatalf("parse clash content: %v", err)
	}

	if len(outbounds) != 10 {
		t.Fatalf("unexpected outbound count: got %d want 10", len(outbounds))
	}

	if outbounds[0].Type != "hysteria2" || outbounds[0].Tag != "🇺🇸 xeovo us-slc-hysteria1 (Hysteria2)" {
		t.Fatalf("unexpected first outbound: %#v", outbounds[0])
	}
	if outbounds[1].Type != "vless" || outbounds[1].Transport == nil {
		t.Fatalf("unexpected vless outbound: %#v", outbounds[1])
	}
	if outbounds[2].Type != "shadowsocks" || outbounds[2].Method != "chacha20-ietf-poly1305" {
		t.Fatalf("unexpected shadowsocks outbound: %#v", outbounds[2])
	}
	if outbounds[4].Type != "vmess" || outbounds[4].AlterID == nil || *outbounds[4].AlterID != 0 {
		t.Fatalf("unexpected vmess outbound: %#v", outbounds[4])
	}
}

func TestParseSubscriptionContentAutoDetectsClashFormat(t *testing.T) {
	fixturePath := filepath.Join("testdata", "subscriptions", "xeovo_clash_sample.yaml")
	content, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("read clash fixture: %v", err)
	}

	outbounds, err := parseSubscriptionContent(content, "remote", BuildOptions{})
	if err != nil {
		t.Fatalf("auto parse clash content: %v", err)
	}
	if len(outbounds) != 10 {
		t.Fatalf("unexpected outbound count: got %d want 10", len(outbounds))
	}
}

func TestClashSelectGroupWithRealityNode(t *testing.T) {
	const group = `proxy-groups:
- name: First
  proxies: [DIRECT]
  type: select
- name: xeo - VLESS (TCP + REALITY)
  proxies:
  - 🇺🇸 xeo us-slc-global3 (VLESS (TCP + REALITY))
  type: select
`
	const proxies = `proxies:
- name: 🇺🇸 xeo us-slc-global3 (VLESS (TCP + REALITY))
  type: vless
  network: tcp
  server: us.example.test
  port: 443
  uuid: 11111111-1111-1111-1111-111111111111
  flow: xtls-rprx-vision
  servername: example.test
  client-fingerprint: chrome
  reality-opts:
    public-key: example-key
    short-id: 0012
`
	var logs bytes.Buffer
	original := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(original) })

	nodes, err := parseSubscriptionContent([]byte(proxies+group), "xeo", BuildOptions{})
	if err != nil || len(nodes) != 1 {
		t.Fatalf("select group: got %d nodes, error %v", len(nodes), err)
	}
	node := nodes[0]
	if node.Tag != "🇺🇸 xeo us-slc-global3 (VLESS (TCP + REALITY))" || node.Flow != "xtls-rprx-vision" || node.TLS["server_name"] != "example.test" {
		t.Fatalf("unexpected VLESS node: %+v", node)
	}
	reality, _ := node.TLS["reality"].(map[string]any)
	utls, _ := node.TLS["utls"].(map[string]any)
	if reality["public_key"] != "example-key" || reality["short_id"] != "0012" || utls["fingerprint"] != "chrome" {
		t.Fatalf("unexpected TLS options: %+v", node.TLS)
	}
	for _, tc := range []struct{ feed, format, want string }{
		{group, "auto", "proxy definitions"},
		{proxies + group, "uri", "select format clash or auto"},
		{"type: select\n- name: xeo\n  proxies:\n  - 🇺🇸 xeo", "auto", "parse clash yaml"},
	} {
		_, err := parseSubscriptionContent([]byte(tc.feed), "xeo", BuildOptions{Format: tc.format})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("error = %v, want %q", err, tc.want)
		}
	}
	if logs.Len() != 0 {
		t.Fatalf("unexpected line diagnostics for Clash YAML: %s", &logs)
	}
}

func TestParseSubscriptionContentClashDedupesEquivalentWSPathForms(t *testing.T) {
	content := []byte(`proxies:
- name: "🇺🇰 xeovo uk-global2 (VLESS (WS+TLS))"
  network: ws
  port: 443
  server: uk-global2.xeovo.net
  servername: uk-global2.xeovo.net
  tls: true
  type: vless
  uuid: ffe8ae49-05d7-4f56-a82b-dd618108c270
  ws-opts:
    path: /potos
- name: "🇺🇰 xeovo uk-global2 (VLESS (WS+TLS))"
  network: ws
  port: 443
  server: uk-global2.xeovo.net
  servername: uk-global2.xeovo.net
  tls: true
  type: vless
  uuid: ffe8ae49-05d7-4f56-a82b-dd618108c270
  ws-path: /potos
`)

	outbounds, err := parseSubscriptionContent(content, "remote", BuildOptions{Format: "clash"})
	if err != nil {
		t.Fatalf("parse clash content: %v", err)
	}
	if len(outbounds) != 1 {
		t.Fatalf("unexpected outbound count: got %d want 1", len(outbounds))
	}
}

func TestParseSubscriptionContentRejectsInvalidFormatOption(t *testing.T) {
	_, err := parseSubscriptionContent([]byte("trojan://secret@example.com:443#n1\n"), "remote", BuildOptions{Format: "wireguard"})
	if err == nil {
		t.Fatalf("expected unsupported format error")
	}
}

func TestParseShadowsocksLineSupportsSIP002Formats(t *testing.T) {
	tests := []string{
		"ss://Y2hhY2hhMjAtaWV0Zi1wb2x5MTMwNTpwYXNz@server.example.com:9000#NodeA",
		"ss://Y2hhY2hhMjAtaWV0Zi1wb2x5MTMwNTpwYXNzQHNlcnZlci5leGFtcGxlLmNvbTo5MDAw#NodeB",
		"ss://chacha20-ietf-poly1305:pass@server.example.com:9000#NodeC",
	}

	for _, line := range tests {
		outbound, err := parseShadowsocksLine(line, "fallback")
		if err != nil {
			t.Fatalf("parseShadowsocksLine(%q): %v", line, err)
		}
		got := outboundAsMap(t, outbound)
		if got["type"] != "shadowsocks" {
			t.Fatalf("unexpected type for %q: %#v", line, got)
		}
		if got["server"] != "server.example.com" || asInt(t, got["server_port"]) != 9000 {
			t.Fatalf("unexpected server for %q: %#v", line, got)
		}
		if got["method"] != "chacha20-ietf-poly1305" || got["password"] != "pass" {
			t.Fatalf("unexpected auth fields for %q: %#v", line, got)
		}
	}
}

func TestOutboundToMapIncludesProtocolFields(t *testing.T) {
	outbound := Outbound{
		Tag:            "node-a",
		Type:           "vless",
		Server:         "example.com",
		ServerPort:     443,
		UUID:           "11111111-1111-1111-1111-111111111111",
		PacketEncoding: "xudp",
		Password:       "secret",
		Method:         "chacha20-ietf-poly1305",
		Plugin:         "obfs-local",
		PluginOpts:     "obfs=http;",
		Flow:           "xtls-rprx-vision",
		Security:       "auto",
		AlterID:        intPtr(0),
		UpMbps:         intPtr(10),
		DownMbps:       intPtr(100),
		Obfs: map[string]any{
			"type": "salamander",
		},
		TLS: map[string]any{
			"enabled": true,
		},
		Transport: map[string]any{
			"type": "ws",
		},
	}

	got := outboundAsMap(t, outbound)
	if got["type"] != "vless" || got["server"] != "example.com" || asInt(t, got["server_port"]) != 443 {
		t.Fatalf("missing common fields: %#v", got)
	}
	if got["uuid"] != "11111111-1111-1111-1111-111111111111" || got["packet_encoding"] != "xudp" || got["password"] != "secret" {
		t.Fatalf("missing protocol fields: %#v", got)
	}
}

func TestParseVLESSLineBuildsExpectedOutbound(t *testing.T) {
	line := "vless://11111111-1111-1111-1111-111111111111@example.com:443?type=ws&security=tls&sni=example.com&host=cdn.example.com&path=%2Fws&packetEncoding=packetaddr#Node%20VLESS"

	outbound, err := parseVLESSLine(line, "fallback")
	if err != nil {
		t.Fatalf("parseVLESSLine: %v", err)
	}
	got := outboundAsMap(t, outbound)

	if got["type"] != "vless" || got["tag"] != "Node VLESS" {
		t.Fatalf("unexpected base fields: %#v", got)
	}
	if got["server"] != "example.com" || asInt(t, got["server_port"]) != 443 {
		t.Fatalf("unexpected server fields: %#v", got)
	}
	if got["uuid"] != "11111111-1111-1111-1111-111111111111" {
		t.Fatalf("unexpected uuid: %#v", got)
	}
	if got["packet_encoding"] != "packetaddr" {
		t.Fatalf("unexpected packet_encoding: %#v", got)
	}

	tls, ok := got["tls"].(map[string]any)
	if !ok || tls["enabled"] != true || tls["server_name"] != "example.com" {
		t.Fatalf("unexpected tls: %#v", got["tls"])
	}

	transport, ok := got["transport"].(map[string]any)
	if !ok || transport["type"] != "ws" || transport["path"] != "/ws" {
		t.Fatalf("unexpected transport: %#v", got["transport"])
	}
	headers, ok := transport["headers"].(map[string]any)
	if !ok || headers["Host"] != "cdn.example.com" {
		t.Fatalf("unexpected transport headers: %#v", transport)
	}
}

func TestParseVLESSLineRealityAddsTLSBlocks(t *testing.T) {
	line := "vless://11111111-1111-1111-1111-111111111111@reality.example:443?security=reality&pbk=pubkey123&sid=abcd&fp=chrome#Reality"

	outbound, err := parseVLESSLine(line, "fallback")
	if err != nil {
		t.Fatalf("parseVLESSLine: %v", err)
	}
	got := outboundAsMap(t, outbound)

	tls, ok := got["tls"].(map[string]any)
	if !ok {
		t.Fatalf("tls block missing: %#v", got)
	}
	reality, ok := tls["reality"].(map[string]any)
	if !ok || reality["enabled"] != true || reality["public_key"] != "pubkey123" || reality["short_id"] != "abcd" {
		t.Fatalf("unexpected reality block: %#v", tls)
	}
	utls, ok := tls["utls"].(map[string]any)
	if !ok || utls["enabled"] != true || utls["fingerprint"] != "chrome" {
		t.Fatalf("unexpected utls block: %#v", tls)
	}
}

func TestParseShadowsocksPlugin(t *testing.T) {
	plugin, pluginOpts := parseShadowsocksPlugin("obfs-local;obfs=http;obfs-host=example.com")
	if plugin != "obfs-local" {
		t.Fatalf("unexpected plugin field: %q", plugin)
	}
	if pluginOpts != "obfs=http;obfs-host=example.com;" {
		t.Fatalf("unexpected plugin_opts field: %q", pluginOpts)
	}
}

func TestBuildVMessTransportWSWithEarlyData(t *testing.T) {
	transport := buildVMessTransport("ws", map[string]any{
		"host": "cdn.example.com",
		"path": "/ws?ed=2048",
	})
	if transport == nil || transport["type"] != "ws" {
		t.Fatalf("unexpected transport: %#v", transport)
	}
	if transport["path"] != "/ws" || transport["max_early_data"] != 2048 {
		t.Fatalf("unexpected ws transport fields: %#v", transport)
	}
	headers, ok := transport["headers"].(map[string]any)
	if !ok || headers["Host"] != "cdn.example.com" {
		t.Fatalf("unexpected ws headers: %#v", transport)
	}
}

func TestParseHysteria2LineSetsInsecureWhenSNIMissing(t *testing.T) {
	outbound, err := parseHysteria2Line("hysteria2://pass@example.com:443#Node", "fallback")
	if err != nil {
		t.Fatalf("parseHysteria2Line: %v", err)
	}
	tls, ok := outboundAsMap(t, outbound)["tls"].(map[string]any)
	if !ok {
		t.Fatalf("tls block missing: %#v", outbound)
	}
	if tls["insecure"] != true {
		t.Fatalf("expected insecure=true when SNI missing: %#v", tls)
	}
}

func TestProtocolParsingFixture(t *testing.T) {
	content := stringsJoinLines(
		"ss://Y2hhY2hhMjAtaWV0Zi1wb2x5MTMwNTpwYXNz@server.example.com:9000?plugin=obfs-local%3Bobfs%3Dhttp%3Bobfs-host%3Dcdn.example.com#Node%20SS",
		"trojan://secret@example.com:443?type=ws&host=cdn.example.com&path=%2Fws&sni=example.com#Node%20Trojan",
		"vless://11111111-1111-1111-1111-111111111111@example.com:443?type=grpc&security=reality&pbk=pubkey123&sid=abcd&fp=chrome&serviceName=grpc-vless#Node%20VLESS",
		"vmess://eyJhZGQiOiJ2bWVzcy5leGFtcGxlLmNvbSIsImFpZCI6IjAiLCJob3N0IjoiY2RuLmV4YW1wbGUuY29tIiwiaWQiOiIyMjIyMjIyMi0yMjIyLTIyMjItMjIyMi0yMjIyMjIyMjIyMjIiLCJuZXQiOiJ3cyIsInBhdGgiOiIvd2M/ZWQ9MTAyNCIsInBvcnQiOiI0NDMiLCJwcyI6Ik5vZGUgVk1lc3MiLCJzY3kiOiJhdXRvIiwic25pIjoidm1lc3MuZXhhbXBsZS5jb20iLCJ0bHMiOiJ0bHMifQ==",
		"hysteria2://password@example.com:443?sni=example.com&obfs=salamander&obfs-password=obfspass#Node%20HY2",
	)

	outbounds, err := parseSubscriptionContent([]byte(content), "remote", BuildOptions{})
	if err != nil {
		t.Fatalf("parse subscription content: %v", err)
	}

	actual, err := json.MarshalIndent(toOutboundMaps(outbounds), "", "  ")
	if err != nil {
		t.Fatalf("marshal actual: %v", err)
	}
	actual = append(actual, '\n')

	expectedPath := filepath.Join("testdata", "expected", "protocol_parsing.json")
	expected, err := os.ReadFile(expectedPath)
	if err != nil {
		t.Fatalf("read expected fixture: %v", err)
	}
	if string(actual) != string(expected) {
		t.Fatalf("protocol parsing output mismatch with fixture")
	}
}

func TestXeovoSampleFixture(t *testing.T) {
	samplePath := filepath.Join("testdata", "subscriptions", "xeovo_sample.txt")
	content, err := os.ReadFile(samplePath)
	if err != nil {
		t.Fatalf("read sample subscription: %v", err)
	}

	outbounds, err := parseSubscriptionContent(content, "remote", BuildOptions{})
	if err != nil {
		t.Fatalf("parse sample subscription: %v", err)
	}

	actual, err := json.MarshalIndent(toOutboundMaps(outbounds), "", "  ")
	if err != nil {
		t.Fatalf("marshal sample output: %v", err)
	}
	actual = append(actual, '\n')

	expectedPath := filepath.Join("testdata", "expected", "xeovo_sample.json")
	expected, err := os.ReadFile(expectedPath)
	if err != nil {
		t.Fatalf("read expected fixture: %v", err)
	}
	if string(actual) != string(expected) {
		t.Fatalf("xeovo sample output mismatch with fixture")
	}
}

func TestParseSocks5Line(t *testing.T) {
	tests := []struct {
		name       string
		line       string
		wantTag    string
		wantServer string
		wantPort   int
		wantUser   string
		wantPass   string
		wantErr    bool
	}{
		{
			name:       "with credentials and tag",
			line:       "socks5://user:pass@proxy.example.com:1080#My%20Proxy",
			wantTag:    "My Proxy",
			wantServer: "proxy.example.com",
			wantPort:   1080,
			wantUser:   "user",
			wantPass:   "pass",
		},
		{
			name:       "without credentials",
			line:       "socks5://proxy.example.com:1080",
			wantTag:    "fallback",
			wantServer: "proxy.example.com",
			wantPort:   1080,
		},
		{
			name:       "socks:// alias",
			line:       "socks://proxy.example.com:1080#Alias",
			wantTag:    "Alias",
			wantServer: "proxy.example.com",
			wantPort:   1080,
		},
		{
			name:    "missing port",
			line:    "socks5://proxy.example.com",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			outbound, err := parseSocks5Line(tc.line, "fallback")
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("parseSocks5Line: %v", err)
			}
			if outbound.Type != "socks" {
				t.Fatalf("unexpected type: %q", outbound.Type)
			}
			if outbound.Tag != tc.wantTag {
				t.Fatalf("unexpected tag: got %q want %q", outbound.Tag, tc.wantTag)
			}
			if outbound.Server != tc.wantServer || outbound.ServerPort != tc.wantPort {
				t.Fatalf("unexpected server: got %s:%d", outbound.Server, outbound.ServerPort)
			}
			if outbound.Username != tc.wantUser || outbound.Password != tc.wantPass {
				t.Fatalf("unexpected credentials: got %q/%q", outbound.Username, outbound.Password)
			}
		})
	}
}

func TestParseSubscriptionContentParsesSocks5(t *testing.T) {
	outbounds, err := parseSubscriptionContent([]byte(stringsJoinLines(
		"socks5://user:pass@proxy.example.com:1080#SOCKS5%20Node",
		"trojan://secret@example.com:443#Trojan%20Node",
	)), "remote", BuildOptions{})
	if err != nil {
		t.Fatalf("parse subscription content: %v", err)
	}

	if len(outbounds) != 2 {
		t.Fatalf("unexpected outbound count: got %d want 2", len(outbounds))
	}
	if outbounds[0].Type != "socks" || outbounds[0].Tag != "SOCKS5 Node" {
		t.Fatalf("unexpected socks5 outbound: %#v", outbounds[0])
	}
}

func TestParseClashProxyParsesSocks5(t *testing.T) {
	content := []byte(`proxies:
- name: "SOCKS5 Proxy"
  type: socks5
  server: proxy.example.com
  port: 1080
  username: user
  password: pass
`)

	outbounds, err := parseSubscriptionContent(content, "remote", BuildOptions{Format: "clash"})
	if err != nil {
		t.Fatalf("parse clash content: %v", err)
	}
	if len(outbounds) != 1 {
		t.Fatalf("unexpected outbound count: got %d want 1", len(outbounds))
	}
	o := outbounds[0]
	if o.Type != "socks" || o.Tag != "SOCKS5 Proxy" {
		t.Fatalf("unexpected type/tag: %#v", o)
	}
	if o.Server != "proxy.example.com" || o.ServerPort != 1080 {
		t.Fatalf("unexpected server: %s:%d", o.Server, o.ServerPort)
	}
	if o.Username != "user" || o.Password != "pass" {
		t.Fatalf("unexpected credentials: %q/%q", o.Username, o.Password)
	}
}

func TestParseHTTPLine(t *testing.T) {
	tests := []struct {
		name       string
		line       string
		wantTag    string
		wantServer string
		wantPort   int
		wantUser   string
		wantPass   string
		wantTLS    bool
		wantErr    bool
	}{
		{
			name:       "http with credentials and tag",
			line:       "http://user:pass@proxy.example.com:8080#My%20Proxy",
			wantTag:    "My Proxy",
			wantServer: "proxy.example.com",
			wantPort:   8080,
			wantUser:   "user",
			wantPass:   "pass",
			wantTLS:    false,
		},
		{
			name:       "https with credentials",
			line:       "https://user:pass@proxy.example.com:8443#Secure",
			wantTag:    "Secure",
			wantServer: "proxy.example.com",
			wantPort:   8443,
			wantUser:   "user",
			wantPass:   "pass",
			wantTLS:    true,
		},
		{
			name:       "http without credentials",
			line:       "http://proxy.example.com:8080",
			wantTag:    "fallback",
			wantServer: "proxy.example.com",
			wantPort:   8080,
			wantTLS:    false,
		},
		{
			name:    "missing port",
			line:    "http://proxy.example.com",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outbound, err := parseHTTPLine(tt.line, "fallback")
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got none")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if outbound.Type != "http" {
				t.Fatalf("unexpected type: %q", outbound.Type)
			}
			if outbound.Tag != tt.wantTag {
				t.Fatalf("unexpected tag: got %q want %q", outbound.Tag, tt.wantTag)
			}
			if outbound.Server != tt.wantServer || outbound.ServerPort != tt.wantPort {
				t.Fatalf("unexpected server: %s:%d", outbound.Server, outbound.ServerPort)
			}
			if outbound.Username != tt.wantUser || outbound.Password != tt.wantPass {
				t.Fatalf("unexpected credentials: %q/%q", outbound.Username, outbound.Password)
			}
			gotTLS := outbound.TLS != nil && outbound.TLS["enabled"] == true
			if gotTLS != tt.wantTLS {
				t.Fatalf("unexpected tls: got %v want %v", outbound.TLS, tt.wantTLS)
			}
		})
	}
}

func TestParseSubscriptionContentParsesHTTP(t *testing.T) {
	outbounds, err := parseSubscriptionContent([]byte(stringsJoinLines(
		"http://user:pass@proxy.example.com:8080#HTTP%20Node",
		"https://user:pass@proxy.example.com:8443#HTTPS%20Node",
	)), "remote", BuildOptions{})
	if err != nil {
		t.Fatalf("parse subscription content: %v", err)
	}

	if len(outbounds) != 2 {
		t.Fatalf("unexpected outbound count: got %d want 2", len(outbounds))
	}
	if outbounds[0].Type != "http" || outbounds[0].Tag != "HTTP Node" || outbounds[0].TLS != nil {
		t.Fatalf("unexpected http outbound: %#v", outbounds[0])
	}
	if outbounds[1].Type != "http" || outbounds[1].Tag != "HTTPS Node" {
		t.Fatalf("unexpected https outbound: %#v", outbounds[1])
	}
	if outbounds[1].TLS == nil || outbounds[1].TLS["enabled"] != true {
		t.Fatalf("expected tls enabled for https outbound: %#v", outbounds[1].TLS)
	}
}

func TestParseClashProxyParsesHTTP(t *testing.T) {
	content := []byte(`proxies:
- name: "HTTP Proxy"
  type: http
  server: proxy.example.com
  port: 8080
  username: user
  password: pass
  tls: true
`)

	outbounds, err := parseSubscriptionContent(content, "remote", BuildOptions{Format: "clash"})
	if err != nil {
		t.Fatalf("parse clash content: %v", err)
	}
	if len(outbounds) != 1 {
		t.Fatalf("unexpected outbound count: got %d want 1", len(outbounds))
	}
	o := outbounds[0]
	if o.Type != "http" || o.Tag != "HTTP Proxy" {
		t.Fatalf("unexpected type/tag: %#v", o)
	}
	if o.Server != "proxy.example.com" || o.ServerPort != 8080 {
		t.Fatalf("unexpected server: %s:%d", o.Server, o.ServerPort)
	}
	if o.Username != "user" || o.Password != "pass" {
		t.Fatalf("unexpected credentials: %q/%q", o.Username, o.Password)
	}
	if o.TLS == nil || o.TLS["enabled"] != true {
		t.Fatalf("expected tls enabled: %#v", o.TLS)
	}
}

func stringsJoinLines(lines ...string) string {
	return fmt.Sprintf("%s\n", strings.Join(lines, "\n"))
}

func toOutboundMaps(items []Outbound) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		data, err := json.Marshal(item)
		if err != nil {
			panic(err)
		}
		entry := map[string]any{}
		if err := json.Unmarshal(data, &entry); err != nil {
			panic(err)
		}
		out = append(out, entry)
	}
	return out
}

func outboundAsMap(t *testing.T, item Outbound) map[string]any {
	t.Helper()
	data, err := json.Marshal(item)
	if err != nil {
		t.Fatalf("marshal outbound: %v", err)
	}
	entry := map[string]any{}
	if err := json.Unmarshal(data, &entry); err != nil {
		t.Fatalf("unmarshal outbound: %v", err)
	}
	return entry
}

func asInt(t *testing.T, value any) int {
	t.Helper()
	switch typed := value.(type) {
	case float64:
		return int(typed)
	case int:
		return typed
	default:
		t.Fatalf("expected numeric value, got %T (%v)", value, value)
		return 0
	}
}
