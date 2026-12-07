package builder

import (
	"regexp"
	"strings"
)

// Xeovo appends labels such as "(VLESS (TCP + REALITY))" to Clash names
// and "/ VLESS (TCP + REALITY)" to URI tags.
var variantSuffix = regexp.MustCompile(`(?i)(?:^|[( /])(vless|vmess|trojan|shadowsocks)\s*\(\s*(tcp|ws|grpc|http|h2|quic|tls|v2ray)(?:\s*\+\s*(tls|reality))?\s*\)\s*\)?\s*$`)

func (o Outbound) protocolVariant(network, plugin string) string {
	switch o.Type {
	case "vless", "vmess", "trojan", "shadowsocks":
	default:
		return ""
	}

	label := variantSuffix.FindStringSubmatch(o.Tag)
	if label != nil && !strings.EqualFold(label[1], o.Type) {
		label = nil
	}
	if o.Type == "shadowsocks" {
		plugin = strings.ToLower(strings.TrimSpace(plugin))
		if plugin == "v2ray-plugin" || (plugin == "" && label != nil && strings.EqualFold(label[2], "v2ray")) {
			plugin = "v2ray"
		}
		return "shadowsocks/" + firstNonEmpty(plugin, "plain")
	}

	network = strings.ToLower(strings.TrimSpace(network))
	security := ""
	if label != nil {
		hint := strings.ToLower(label[2])
		if hint == "tls" {
			security = "tls"
		} else if hint != "v2ray" {
			network = firstNonEmpty(network, hint)
			security = strings.ToLower(label[3])
		}
	}
	if reality, _ := o.TLS["reality"].(map[string]any); reality["enabled"] == true {
		security = "reality"
	} else if o.TLS["enabled"] == true && security == "" {
		security = "tls"
	}
	if security != "" {
		security = "+" + security
	}
	return o.Type + "/" + firstNonEmpty(network, "tcp") + security
}
