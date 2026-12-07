package builder

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

var errClashGroupsOnly = errors.New("Clash proxy groups reference nodes by name; the subscription must include proxy definitions in proxies")

type clashRealityOptions struct {
	PublicKey string `yaml:"public-key"`
	ShortID   string `yaml:"short-id"`
}

type clashProxy struct {
	Reality     *clashRealityOptions `yaml:"reality-opts"`
	Flow        string               `yaml:"flow"`
	Fingerprint string               `yaml:"client-fingerprint"`
	Name        string               `yaml:"name"`
	Type        string               `yaml:"type"`
	Server      string               `yaml:"server"`
	Port        int                  `yaml:"port"`
	Username    string               `yaml:"username"`
	Password    string               `yaml:"password"`
	Cipher      string               `yaml:"cipher"`
	UUID        string               `yaml:"uuid"`
	Network     string               `yaml:"network"`
	TLS         bool                 `yaml:"tls"`
	SNI         string               `yaml:"sni"`
	ServerName  string               `yaml:"servername"`
	WSPath      string               `yaml:"ws-path"`
	WSOpts      clashWSOptions       `yaml:"ws-opts"`
	AlterID     int                  `yaml:"alterId"`
	Plugin      string               `yaml:"plugin"`
}

type clashWSOptions struct {
	Path    string            `yaml:"path"`
	Headers map[string]string `yaml:"headers"`
}

// clashProxyList selects only proxy definitions, even if other sections contain
// node names or URLs that resemble individual subscription links.
func clashProxyList(data []byte) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parse clash yaml: %w", err)
	}
	if len(doc.Content) == 0 {
		return nil, errNoValidSubscriptionNodes
	}
	root := doc.Content[0]
	switch root.Kind {
	case yaml.SequenceNode:
		return root, nil
	case yaml.MappingNode:
		var config struct {
			Proxies yaml.Node `yaml:"proxies"`
			Groups  yaml.Node `yaml:"proxy-groups"`
			Type    string    `yaml:"type"`
		}
		if err := root.Decode(&config); err != nil {
			return nil, fmt.Errorf("parse clash yaml: %w", err)
		}
		if config.Type == "select" || (config.Groups.Kind != 0 && config.Proxies.Kind == 0) {
			return nil, errClashGroupsOnly
		}
		if config.Proxies.Kind != 0 {
			return &config.Proxies, nil
		}
	}
	return nil, errNoValidSubscriptionNodes
}

func parseClashProxies(list *yaml.Node, tagPrefix string) ([]Outbound, error) {
	var proxies []clashProxy
	if err := list.Decode(&proxies); err != nil {
		return nil, fmt.Errorf("parse clash proxies: %w", err)
	}
	outbounds := make([]Outbound, 0, len(proxies))
	firstVariant := make(map[string]string)
	for index, proxy := range proxies {
		outbound, recognized, err := parseClashProxy(proxy, fallbackTag(tagPrefix, "clash", index))
		if err != nil {
			name := strings.TrimSpace(proxy.Name)
			if name == "" {
				name = fmt.Sprintf("proxy #%d", index+1)
			}
			return nil, fmt.Errorf("clash %s: %w", name, err)
		}
		if recognized {
			outbound.variant = outbound.protocolVariant(proxy.Network, proxy.Plugin)
			// Hash the parsed connection before a generated fallback name is attached.
			identity := outbound
			identity.Tag = strings.TrimSpace(proxy.Name)
			data, err := json.Marshal(identity)
			if err != nil {
				return nil, err
			}
			outbound.sourceID = nodeID(data)
			if prev, ok := firstVariant[outbound.sourceID]; !ok || outbound.variant < prev {
				firstVariant[outbound.sourceID] = outbound.variant
			}
			outbounds = append(outbounds, outbound)
		}
	}

	if len(outbounds) == 0 {
		return nil, errNoValidSubscriptionNodes
	}

	// Keep existing exact-node exclusions stable. Disambiguate only entries that
	// used to share an ID but have different source transport or plugin details.
	for i, o := range outbounds {
		if o.variant != firstVariant[o.sourceID] {
			outbounds[i].sourceID = nodeID([]byte(o.sourceID + "\x00" + o.variant))
		}
	}
	return outbounds, nil
}

func parseClashProxy(proxy clashProxy, fallback string) (Outbound, bool, error) {
	typeName := strings.ToLower(strings.TrimSpace(proxy.Type))
	tag := firstNonEmpty(strings.TrimSpace(proxy.Name), fallback)

	switch typeName {
	case "ss", "shadowsocks":
		if proxy.Server == "" || proxy.Port == 0 {
			return Outbound{}, true, fmt.Errorf("shadowsocks requires server and port")
		}
		if proxy.Cipher == "" || proxy.Password == "" {
			return Outbound{}, true, fmt.Errorf("shadowsocks requires cipher and password")
		}
		return Outbound{
			Tag:        tag,
			Type:       "shadowsocks",
			Server:     proxy.Server,
			ServerPort: proxy.Port,
			Method:     normalizeShadowsocksMethod(proxy.Cipher),
			Password:   proxy.Password,
		}, true, nil
	case "trojan":
		if proxy.Server == "" || proxy.Port == 0 {
			return Outbound{}, true, fmt.Errorf("trojan requires server and port")
		}
		if proxy.Password == "" {
			return Outbound{}, true, fmt.Errorf("trojan requires password")
		}
		outbound := Outbound{
			Tag:        tag,
			Type:       "trojan",
			Server:     proxy.Server,
			ServerPort: proxy.Port,
			Password:   proxy.Password,
		}
		if proxy.TLS || proxy.SNI != "" || proxy.ServerName != "" {
			outbound.TLS = map[string]any{
				"enabled":  true,
				"insecure": false,
			}
			if serverName := firstNonEmpty(proxy.SNI, proxy.ServerName); serverName != "" {
				outbound.TLS["server_name"] = serverName
			}
		}
		outbound.Transport = buildClashTransport(proxy)
		return outbound, true, nil
	case "vless":
		if proxy.Server == "" || proxy.Port == 0 {
			return Outbound{}, true, fmt.Errorf("vless requires server and port")
		}
		if proxy.UUID == "" {
			return Outbound{}, true, fmt.Errorf("vless requires uuid")
		}
		outbound := Outbound{
			Tag:            tag,
			Type:           "vless",
			Server:         proxy.Server,
			ServerPort:     proxy.Port,
			UUID:           proxy.UUID,
			Flow:           proxy.Flow,
			PacketEncoding: "xudp",
		}
		if proxy.Reality != nil || proxy.TLS || proxy.SNI != "" || proxy.ServerName != "" {
			outbound.TLS = map[string]any{
				"enabled":  true,
				"insecure": false,
			}
			if serverName := firstNonEmpty(proxy.SNI, proxy.ServerName); serverName != "" {
				outbound.TLS["server_name"] = serverName
			}
			if opts := proxy.Reality; opts != nil {
				if opts.PublicKey == "" {
					return Outbound{}, true, fmt.Errorf("VLESS REALITY requires a public-key")
				}
				setRealityTLS(outbound.TLS, opts.PublicKey, opts.ShortID, proxy.Fingerprint)
			}
		}
		outbound.Transport = buildClashTransport(proxy)
		return outbound, true, nil
	case "vmess":
		if proxy.Server == "" || proxy.Port == 0 {
			return Outbound{}, true, fmt.Errorf("vmess requires server and port")
		}
		if proxy.UUID == "" {
			return Outbound{}, true, fmt.Errorf("vmess requires uuid")
		}
		outbound := Outbound{
			Tag:            tag,
			Type:           "vmess",
			Server:         proxy.Server,
			ServerPort:     proxy.Port,
			UUID:           proxy.UUID,
			PacketEncoding: "xudp",
			Security:       normalizeVMessSecurity(proxy.Cipher),
			AlterID:        intPtr(proxy.AlterID),
		}
		if proxy.TLS || proxy.SNI != "" || proxy.ServerName != "" {
			outbound.TLS = map[string]any{
				"enabled":  true,
				"insecure": true,
			}
			if serverName := firstNonEmpty(proxy.SNI, proxy.ServerName); serverName != "" {
				outbound.TLS["server_name"] = serverName
			}
		}
		outbound.Transport = buildClashTransport(proxy)
		return outbound, true, nil
	case "socks5":
		if proxy.Server == "" || proxy.Port == 0 {
			return Outbound{}, true, fmt.Errorf("socks5 requires server and port")
		}
		return Outbound{
			Tag:        tag,
			Type:       "socks",
			Server:     proxy.Server,
			ServerPort: proxy.Port,
			Username:   proxy.Username,
			Password:   proxy.Password,
		}, true, nil
	case "http":
		if proxy.Server == "" || proxy.Port == 0 {
			return Outbound{}, true, fmt.Errorf("http requires server and port")
		}
		outbound := Outbound{
			Tag:        tag,
			Type:       "http",
			Server:     proxy.Server,
			ServerPort: proxy.Port,
			Username:   proxy.Username,
			Password:   proxy.Password,
		}
		if proxy.TLS || proxy.SNI != "" || proxy.ServerName != "" {
			outbound.TLS = map[string]any{
				"enabled":  true,
				"insecure": false,
			}
			if serverName := firstNonEmpty(proxy.SNI, proxy.ServerName); serverName != "" {
				outbound.TLS["server_name"] = serverName
			}
		}
		return outbound, true, nil
	case "hysteria2", "hy2":
		if proxy.Server == "" || proxy.Port == 0 {
			return Outbound{}, true, fmt.Errorf("hysteria2 requires server and port")
		}
		if proxy.Password == "" {
			return Outbound{}, true, fmt.Errorf("hysteria2 requires password")
		}
		outbound := Outbound{
			Tag:        tag,
			Type:       "hysteria2",
			Server:     proxy.Server,
			ServerPort: proxy.Port,
			Password:   proxy.Password,
			TLS: map[string]any{
				"enabled":  true,
				"insecure": false,
			},
		}
		if serverName := firstNonEmpty(proxy.SNI, proxy.ServerName); serverName != "" {
			outbound.TLS["server_name"] = serverName
			outbound.TLS["insecure"] = false
		} else {
			outbound.TLS["insecure"] = true
		}
		outbound.TLS["alpn"] = []string{"h3"}
		return outbound, true, nil
	default:
		return Outbound{}, false, nil
	}
}

func buildClashTransport(proxy clashProxy) map[string]any {
	if !strings.EqualFold(proxy.Network, "ws") {
		return nil
	}

	path := firstNonEmpty(proxy.WSOpts.Path, proxy.WSPath, "/")
	transport := map[string]any{
		"type": "ws",
		"path": path,
	}

	host := firstNonEmpty(proxy.WSOpts.Headers["Host"], proxy.WSOpts.Headers["host"], proxy.ServerName)
	if host != "" {
		transport["headers"] = map[string]any{"Host": host}
	}

	return transport
}
