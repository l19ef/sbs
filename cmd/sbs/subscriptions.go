package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"sb-config-manager/internal/builder"
)

func validateSubscription(sub *builder.SubscriptionSource) error {
	sub.Tag = strings.TrimSpace(sub.Tag)
	sub.URL = strings.TrimSpace(sub.URL)
	if sub.URL == "" {
		return fmt.Errorf("subscription %q must define url", sub.Tag)
	}
	return nil
}

func resolveClientSubscriptions(entries []json.RawMessage, shared map[string]builder.SubscriptionSource) ([]builder.SubscriptionSource, error) {
	subs := make([]builder.SubscriptionSource, 0, len(entries))
	seen := make(map[string]bool, len(entries))
	for i, raw := range entries {
		// RawMessage contains a complete JSON value from the host config decoder.
		var sub builder.SubscriptionSource
		switch raw[0] {
		case '"':
			var tag string
			if err := json.Unmarshal(raw, &tag); err != nil {
				return nil, err
			}
			var ok bool
			sub, ok = shared[tag]
			if !ok {
				return nil, fmt.Errorf("subscription tag %q is not defined", tag)
			}
		case '{':
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&sub); err != nil {
				return nil, fmt.Errorf("subscriptions[%d]: %w", i, err)
			}
			if err := validateSubscription(&sub); err != nil {
				return nil, fmt.Errorf("subscriptions[%d]: %w", i, err)
			}
		default:
			return nil, fmt.Errorf("subscriptions[%d]: expected a tag string or subscription object", i)
		}
		if sub.Tag != "" && seen[sub.Tag] {
			return nil, fmt.Errorf("duplicate subscription tag %q", sub.Tag)
		}
		seen[sub.Tag] = true
		subs = append(subs, sub)
	}
	return subs, nil
}
