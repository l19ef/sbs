package builder

import (
	"context"
	"fmt"
)

type subscriptionResolver struct {
	byTag   map[string]SubscriptionSource
	allTags []string
	cache   map[string][]Outbound
	loader  SubscriptionContentLoader
}

func (r *subscriptionResolver) knownTags() []string {
	return r.allTags
}

func (r *subscriptionResolver) resolve(tag string) ([]Outbound, error) {
	if items, ok := r.cache[tag]; ok {
		return cloneTypedOutboundList(items), nil
	}

	source, ok := r.byTag[tag]
	if !ok {
		return nil, fmt.Errorf("subscription %q is not defined", tag)
	}

	if r.loader == nil {
		return nil, fmt.Errorf("no subscription loader configured")
	}

	data, err := r.loader.Load(context.Background(), source)
	if err != nil {
		return nil, fmt.Errorf("load subscription %q: %w", tag, err)
	}

	options := BuildOptions{
		Emojify:          source.Emojify,
		ExcludePatterns:  source.Exclude,
		ExcludeProtocols: source.ExcludeProtocols,
		ExcludeNodes:     source.ExcludeNodes,
		ExcludeCountries: source.ExcludeCountries,
		ExcludeCities:    source.ExcludeCities,
		ExcludeServers:   source.ExcludeServers,
		Encoding:         source.Encoding,
		Format:           source.Format,
	}

	items, err := parseSubscriptionContent(data, tag, options)
	if err != nil {
		return nil, fmt.Errorf("parse subscription %q: %w", tag, err)
	}

	for _, outbound := range items {
		if outbound.Tag == "" {
			return nil, fmt.Errorf("subscription %q contains outbound without string tag", tag)
		}
	}

	r.cache[tag] = cloneTypedOutboundList(items)
	return cloneTypedOutboundList(items), nil
}
