package builder

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func BuildFromFile(path string) ([]byte, error) {
	return BuildFromFileWithOptions(path, BuildOptions{})
}

func BuildFromFileWithOptions(path string, options BuildOptions) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read template: %w", err)
	}

	baseDir := filepath.Dir(path)
	return BuildWithOptions(data, baseDir, DefaultLoader(), options)
}

func Build(templateData []byte, baseDir string, loader SubscriptionContentLoader) ([]byte, error) {
	return BuildWithOptions(templateData, baseDir, loader, BuildOptions{})
}

func parseTemplateObject(templateData []byte) (map[string]any, error) {
	var raw map[string]any
	if err := json.Unmarshal(templateData, &raw); err != nil {
		return nil, fmt.Errorf("parse template json: %w", err)
	}

	if raw == nil {
		return nil, fmt.Errorf("template must contain a JSON object")
	}
	return raw, nil
}

// ValidateTemplate checks the local template structure without fetching client subscriptions.
func ValidateTemplate(data []byte) error {
	raw, err := parseTemplateObject(data)
	if err != nil {
		return err
	}
	if _, _, err := extractRootSubscriptions(raw); err != nil {
		return err
	}
	outbounds, err := ensureObjectArray(raw, "outbounds")
	if err != nil {
		return err
	}
	return expandLinks(outbounds)
}

func BuildWithOptions(templateData []byte, baseDir string, loader SubscriptionContentLoader, options BuildOptions) ([]byte, error) {
	raw, err := parseTemplateObject(templateData)
	if err != nil {
		return nil, err
	}

	subscriptionByTag, tagOrder, err := extractRootSubscriptions(raw)
	if err != nil {
		return nil, err
	}

	clientTags := make([]string, len(options.Subscriptions))
	for i, sub := range options.Subscriptions {
		clientTags[i] = sub.Tag
	}
	if err := assignSubscriptionTags(clientTags, tagOrder); err != nil {
		return nil, err
	}
	for i, sub := range options.Subscriptions {
		sub.Tag = clientTags[i]
		subscriptionByTag[sub.Tag] = sub
	}
	tagOrder = append(tagOrder, clientTags...)

	rootOutbounds, err := ensureObjectArray(raw, "outbounds")
	if err != nil {
		return nil, err
	}

	if err := expandLinks(rootOutbounds); err != nil {
		return nil, err
	}

	resolver := &subscriptionResolver{
		byTag:   subscriptionByTag,
		allTags: tagOrder,
		cache:   map[string][]Outbound{},
		loader:  loader,
	}

	if err := expandSubscriptions(raw, resolver); err != nil {
		return nil, err
	}

	seenTopLevelTags := make(map[string]struct{}, len(rootOutbounds))
	for _, outbound := range rootOutbounds {
		tag, _ := outbound["tag"].(string)
		if tag != "" {
			seenTopLevelTags[tag] = struct{}{}
		}
	}

	resolvedOutbounds := make([]Outbound, 0)
	for _, items := range resolver.cache {
		for _, outbound := range items {
			tag := outbound.Tag
			if tag == "" {
				return nil, fmt.Errorf("resolved outbound without tag")
			}
			if _, exists := seenTopLevelTags[tag]; exists {
				continue
			}
			resolvedOutbounds = append(resolvedOutbounds, outbound)
			seenTopLevelTags[tag] = struct{}{}
		}
	}

	finalOutbounds := make([]any, 0, len(rootOutbounds)+len(resolvedOutbounds))
	for _, outbound := range rootOutbounds {
		finalOutbounds = append(finalOutbounds, outbound)
	}
	for _, outbound := range resolvedOutbounds {
		finalOutbounds = append(finalOutbounds, outbound)
	}
	raw["outbounds"] = finalOutbounds

	result, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode result json: %w", err)
	}
	return append(result, '\n'), nil
}

// Reserve all explicit names before allocating tags for anonymous client sources.
func assignSubscriptionTags(clientTags, templateTags []string) error {
	used := make(map[string]bool, len(templateTags)+len(clientTags))
	for _, tag := range templateTags {
		used[tag] = true
	}
	for _, tag := range clientTags {
		if tag == "" {
			continue
		}
		if used[tag] {
			return fmt.Errorf("subscription tag %q is defined in both template and client config", tag)
		}
		used[tag] = true
	}
	next := 1
	for i, tag := range clientTags {
		if tag != "" {
			continue
		}
		for {
			tag = fmt.Sprintf("personal-%d", next)
			next++
			if !used[tag] {
				break
			}
		}
		clientTags[i] = tag
	}
	return nil
}

func extractRootSubscriptions(root map[string]any) (map[string]SubscriptionSource, []string, error) {
	rawSubscriptions, exists := root["subscriptions"]
	if !exists {
		return map[string]SubscriptionSource{}, nil, nil
	}
	delete(root, "subscriptions")

	data, err := json.Marshal(rawSubscriptions)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal subscriptions: %w", err)
	}

	var items []SubscriptionSource
	if err := json.Unmarshal(data, &items); err != nil {
		return nil, nil, fmt.Errorf("unmarshal subscriptions: %w", err)
	}

	subscriptionByTag := make(map[string]SubscriptionSource, len(items))
	tagOrder := make([]string, 0, len(items))
	for _, item := range items {
		if item.Tag == "" {
			return nil, nil, fmt.Errorf("subscription tag cannot be empty")
		}
		if item.URL == "" {
			return nil, nil, fmt.Errorf("subscription %q must define url", item.Tag)
		}
		if _, exists := subscriptionByTag[item.Tag]; exists {
			return nil, nil, fmt.Errorf("duplicate subscription tag %q", item.Tag)
		}
		subscriptionByTag[item.Tag] = item
		tagOrder = append(tagOrder, item.Tag)
	}

	return subscriptionByTag, tagOrder, nil
}
