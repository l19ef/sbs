package builder

import (
	"regexp"
	"strings"
)

// Xeovo names Clash nodes "🇹🇷 xeo tr-global0 (Trojan (TLS))". URI
// labels may contain only a location; the server hostname then identifies it.
const xeovoServerID = `[a-z]{2}(?:-[a-z0-9]+)+`

var xeovoServerName = regexp.MustCompile(`(?i)(?:^|\s)(?:xeo|xeovo)\s+(` + xeovoServerID + `)(?:$|\s|\()`)
var xeovoServerHost = regexp.MustCompile(`^(` + xeovoServerID + `)\.xeovo\.(?:eu|net)$`)

func (o Outbound) serverGroup() string {
	if match := xeovoServerName.FindStringSubmatch(o.Tag); match != nil {
		return strings.ToLower(match[1])
	}
	host := strings.TrimSuffix(strings.ToLower(o.Server), ".")
	if match := xeovoServerHost.FindStringSubmatch(host); match != nil {
		return match[1]
	}
	return host
}
