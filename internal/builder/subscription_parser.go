package builder

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
)

var countryPrefixPattern = regexp.MustCompile(`^([A-Z]{2})(?:$|[^A-Za-z])`)
var errNoValidSubscriptionNodes = errors.New("no valid subscription nodes found")

func parseSubscriptionContent(data []byte, tagPrefix string, options BuildOptions) ([]Outbound, error) {
	items, err := parseSourceContent(data, tagPrefix, options)
	if err != nil {
		return nil, err
	}
	return postProcessOutbounds(items, options), nil
}

func parseSourceContent(data []byte, tagPrefix string, options BuildOptions) ([]Outbound, error) {
	format := strings.ToLower(strings.TrimSpace(options.Format))
	if format == "" {
		format = "auto"
	}

	switch format {
	case "uri":
		return parseURIContent(data, tagPrefix, options)
	case "clash":
		return parseClashContent(data, tagPrefix)
	case "auto":
		outbounds, err := parseURIContent(data, tagPrefix, options)
		if err == nil {
			return outbounds, nil
		}
		if !errors.Is(err, errNoValidSubscriptionNodes) {
			return nil, err
		}

		clashOutbounds, clashErr := parseClashContent(data, tagPrefix)
		if clashErr == nil {
			return clashOutbounds, nil
		}
		return nil, err
	default:
		return nil, fmt.Errorf("unsupported format %q (expected auto, uri, or clash)", options.Format)
	}
}

func parseURIContent(data []byte, tagPrefix string, options BuildOptions) ([]Outbound, error) {
	encoding := strings.ToLower(strings.TrimSpace(options.Encoding))
	if encoding == "" {
		encoding = "auto"
	}

	plainText := normalizeSubscriptionText(string(data))

	switch encoding {
	case "plain":
		return parseSubscriptionText(plainText, tagPrefix, options)
	case "base64":
		decoded, err := decodeBase64(data)
		if err != nil {
			return nil, fmt.Errorf("decode base64 subscription: %w", err)
		}
		return parseSubscriptionText(normalizeSubscriptionText(string(decoded)), tagPrefix, options)
	case "auto":
		outbounds, err := parseSubscriptionText(plainText, tagPrefix, options)
		if err == nil {
			return outbounds, nil
		}
		if !errors.Is(err, errNoValidSubscriptionNodes) {
			return nil, err
		}

		decoded, decodeErr := decodeBase64(data)
		if decodeErr != nil {
			return nil, err
		}
		return parseSubscriptionText(normalizeSubscriptionText(string(decoded)), tagPrefix, options)
	default:
		return nil, fmt.Errorf("unsupported encoding %q (expected auto, plain, or base64)", options.Encoding)
	}
}

func parseSubscriptionText(text, tagPrefix string, options BuildOptions) ([]Outbound, error) {
	if text == "" {
		return nil, fmt.Errorf("subscription is empty")
	}

	lines := strings.Split(text, "\n")
	outbounds := make([]Outbound, 0, len(lines))

	for index, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		outbound, recognized, err := parseSubscriptionLine(line, tagPrefix, index)
		if err != nil {
			log.Printf("[%s] line %d: parse error: %v", tagPrefix, index+1, err)
			continue
		}
		if !recognized {
			log.Printf("[%s] line %d: unknown protocol: %q", tagPrefix, index+1, truncateForLog(line, 50))
			continue
		}
		outbound.sourceID = nodeID([]byte(line))
		outbounds = append(outbounds, outbound)
	}

	if len(outbounds) == 0 {
		return nil, errNoValidSubscriptionNodes
	}

	return outbounds, nil
}

func parseSubscriptionLine(line, tagPrefix string, index int) (Outbound, bool, error) {
	switch {
	case strings.HasPrefix(line, "ss://"):
		outbound, err := parseShadowsocksLine(line, fallbackTag(tagPrefix, "ss", index))
		if err != nil {
			return Outbound{}, true, fmt.Errorf("shadowsocks: %w", err)
		}
		return outbound, true, nil
	case strings.HasPrefix(line, "trojan://"):
		outbound, err := parseTrojanLine(line, fallbackTag(tagPrefix, "trojan", index))
		if err != nil {
			return Outbound{}, true, fmt.Errorf("trojan: %w", err)
		}
		return outbound, true, nil
	case strings.HasPrefix(line, "vless://"):
		outbound, err := parseVLESSLine(line, fallbackTag(tagPrefix, "vless", index))
		if err != nil {
			return Outbound{}, true, fmt.Errorf("vless: %w", err)
		}
		return outbound, true, nil
	case strings.HasPrefix(line, "vmess://"):
		outbound, err := parseVMessLine(line, fallbackTag(tagPrefix, "vmess", index))
		if err != nil {
			return Outbound{}, true, fmt.Errorf("vmess: %w", err)
		}
		return outbound, true, nil
	case strings.HasPrefix(line, "hysteria2://"), strings.HasPrefix(line, "hy2://"):
		outbound, err := parseHysteria2Line(line, fallbackTag(tagPrefix, "hysteria2", index))
		if err != nil {
			return Outbound{}, true, fmt.Errorf("hysteria2: %w", err)
		}
		return outbound, true, nil
	case strings.HasPrefix(line, "http2://"):
		outbound, err := parseNaiveLine(line, fallbackTag(tagPrefix, "naive", index))
		if err != nil {
			return Outbound{}, true, fmt.Errorf("naive: %w", err)
		}
		return outbound, true, nil
	case strings.HasPrefix(line, "socks5://"), strings.HasPrefix(line, "socks://"):
		outbound, err := parseSocks5Line(line, fallbackTag(tagPrefix, "socks5", index))
		if err != nil {
			return Outbound{}, true, fmt.Errorf("socks5: %w", err)
		}
		return outbound, true, nil
	case strings.HasPrefix(line, "http://"), strings.HasPrefix(line, "https://"):
		outbound, err := parseHTTPLine(line, fallbackTag(tagPrefix, "http", index))
		if err != nil {
			return Outbound{}, true, fmt.Errorf("http: %w", err)
		}
		return outbound, true, nil
	default:
		return Outbound{}, false, nil
	}
}

func fallbackTag(prefix, protocol string, index int) string {
	if prefix == "" {
		prefix = "subscription"
	}
	return fmt.Sprintf("%s-%s-%d", prefix, protocol, index+1)
}

func truncateForLog(s string, maxLen int) string {
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	return string(r[:maxLen]) + "..."
}

func postProcessOutbounds(outbounds []Outbound, options BuildOptions) []Outbound {
	filtered := dedupeOutbounds(outbounds)
	filtered = filterOutbounds(filtered, options)
	filtered = ensureTagUniqueness(filtered)
	if !options.Emojify {
		return filtered
	}

	for i, outbound := range filtered {
		tag := outbound.Tag
		if tag == "" {
			continue
		}
		if emojified, ok := emojifyTag(tag); ok {
			filtered[i].Tag = emojified
		}
	}
	return filtered
}

func dedupeOutbounds(outbounds []Outbound) []Outbound {
	if len(outbounds) < 2 {
		return outbounds
	}

	seen := make(map[string]struct{}, len(outbounds))
	result := make([]Outbound, 0, len(outbounds))
	for _, outbound := range outbounds {
		fingerprint, err := outboundFingerprint(outbound)
		if err != nil {
			result = append(result, outbound)
			continue
		}
		if _, exists := seen[fingerprint]; exists {
			continue
		}
		seen[fingerprint] = struct{}{}
		result = append(result, outbound)
	}

	return result
}

func nodeID(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func normalizedSet(values []string, normalize func(string) string) map[string]bool {
	set := make(map[string]bool, len(values))
	for _, v := range values {
		if v = normalize(strings.TrimSpace(v)); v != "" {
			set[v] = true
		}
	}
	return set
}

func filterOutbounds(outbounds []Outbound, options BuildOptions) []Outbound {
	if len(options.ExcludePatterns) == 0 && len(options.ExcludeProtocols) == 0 && len(options.ExcludeCountries) == 0 && len(options.ExcludeNodes) == 0 {
		return outbounds
	}

	excludedProtocols := normalizedSet(options.ExcludeProtocols, strings.ToLower)
	excludedCountries := normalizedSet(options.ExcludeCountries, normalizeCountry)
	excludedNodes := normalizedSet(options.ExcludeNodes, strings.ToLower)
	filtered := make([]Outbound, 0, len(outbounds))
	for _, outbound := range outbounds {
		tag := outbound.Tag
		outboundType := outbound.Type

		if excludedProtocols[strings.ToLower(outboundType)] || excludedNodes[outbound.sourceID] || excludedCountries[tagCountry(tag)] {
			continue
		}
		if matchesAnyExcludePattern(tag, options.ExcludePatterns) {
			continue
		}

		filtered = append(filtered, outbound)
	}
	return filtered
}

func ensureTagUniqueness(outbounds []Outbound) []Outbound {
	seen := make(map[string]int, len(outbounds))
	for _, outbound := range outbounds {
		tag := outbound.Tag
		seen[tag]++
	}

	renamed := make(map[string]int, len(outbounds))
	for i := range outbounds {
		tag := outbounds[i].Tag
		if seen[tag] > 1 {
			if renamed[tag] == 0 {
				renamed[tag] = 1
				continue
			}
			for n := renamed[tag] + 1; ; n++ {
				newTag := fmt.Sprintf("%s (%d)", tag, n)
				if seen[newTag] == 0 {
					outbounds[i].Tag = newTag
					seen[newTag] = 1
					renamed[tag] = n
					break
				}
			}
		} else {
			renamed[tag] = 0
		}
	}
	return outbounds
}

func matchesAnyExcludePattern(tag string, patterns []string) bool {
	for _, pattern := range patterns {
		pattern = strings.TrimSpace(pattern)
		if pattern == "" {
			continue
		}
		if strings.Contains(tag, pattern) {
			return true
		}
	}
	return false
}

func normalizeCountry(code string) string {
	code = strings.ToUpper(code)
	if code == "UK" {
		return "GB"
	}
	return code
}

func tagCountry(tag string) string {
	match := countryPrefixPattern.FindStringSubmatch(tag)
	if match == nil {
		return ""
	}
	return normalizeCountry(match[1])
}

func emojifyTag(tag string) (string, bool) {
	flag, ok := countryCodeToFlag(tagCountry(tag))
	if !ok {
		return "", false
	}
	return flag + " " + tag, true
}

func countryCodeToFlag(code string) (string, bool) {
	code = strings.ToUpper(code)
	if len(code) != 2 {
		return "", false
	}
	if code == "UK" {
		code = "GB"
	}
	for _, r := range code {
		if r < 'A' || r > 'Z' {
			return "", false
		}
	}
	return string([]rune{
		rune(0x1F1E6 + rune(code[0]) - 'A'),
		rune(0x1F1E6 + rune(code[1]) - 'A'),
	}), true
}
