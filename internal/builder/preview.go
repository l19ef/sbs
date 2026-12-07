package builder

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/tailscale/hujson"
)

// SubscriptionNode contains only the fields needed to identify and filter a node.
type SubscriptionNode struct {
	ID       string `json:"id"`
	Tag      string `json:"tag"`
	Protocol string `json:"protocol"`
	Country  string `json:"country"`
	Server   string `json:"server"`
	Port     int    `json:"port"`
}

func PreviewSubscription(ctx context.Context, loader SubscriptionContentLoader, source SubscriptionSource) ([]SubscriptionNode, error) {
	data, err := loader.Load(ctx, source)
	if err != nil {
		return nil, err
	}
	items, err := parseSourceContent(data, source.Tag, BuildOptions{Format: source.Format, Encoding: source.Encoding})
	if err != nil {
		return nil, err
	}
	nodes := make([]SubscriptionNode, 0, len(items))
	for _, o := range dedupeOutbounds(items) {
		nodes = append(nodes, SubscriptionNode{ID: o.sourceID, Tag: o.Tag, Protocol: o.Type, Country: tagCountry(o.Tag), Server: o.Server, Port: o.ServerPort})
	}
	return nodes, nil
}

// PersonalPreviewTag accounts for names reserved by the client and the template,
// so substring exclusions also match generated fallback node names in the preview.
func PersonalPreviewTag(path string, tags []string, index int) (string, error) {
	if index < 0 || index >= len(tags) {
		return "", fmt.Errorf("invalid personal subscription index")
	}
	var reserved []string
	if path != "" {
		info, err := os.Stat(path)
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("template must be a regular file")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		data, err = hujson.Standardize(data)
		if err != nil {
			return "", err
		}
		var tmpl struct{ Subscriptions []struct{ Tag string } }
		if err := json.Unmarshal(data, &tmpl); err != nil {
			return "", err
		}
		for _, sub := range tmpl.Subscriptions {
			reserved = append(reserved, sub.Tag)
		}
	}
	if err := assignSubscriptionTags(tags, reserved); err != nil {
		return "", err
	}
	return tags[index], nil
}
