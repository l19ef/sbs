package builder

type SubscriptionSource struct {
	Tag              string   `json:"tag"`
	URL              string   `json:"url"`
	Emojify          bool     `json:"emojify"`
	Exclude          []string `json:"exclude"`
	ExcludeProtocols []string `json:"exclude_protocols"`
	ExcludeCountries []string `json:"exclude_countries,omitempty"`
	ExcludeCities    []string `json:"exclude_cities,omitempty"`
	ExcludeServers   []string `json:"exclude_servers,omitempty"`
	ExcludeNodes     []string `json:"exclude_nodes,omitempty"`
	Encoding         string   `json:"encoding"`
	Format           string   `json:"format"`
}

type outboundContainer struct {
	Outbounds []map[string]any `json:"outbounds"`
}

type BuildOptions struct {
	Emojify          bool
	ExcludeCountries []string
	ExcludeCities    []string
	ExcludeServers   []string
	ExcludeNodes     []string
	ExcludePatterns  []string
	ExcludeProtocols []string
	Encoding         string
	Format           string
	Subscriptions    []SubscriptionSource
}
