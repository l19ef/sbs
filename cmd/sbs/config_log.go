package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"sb-config-manager/internal/builder"
)

func (s *configServer) logConfigApplied(previous, next *serverConfig, hostname, reason string) {
	host := publicHost(hostname, next.listenPort)
	if previous == nil {
		message := fmt.Sprintf("SBS started (PID %d), listening at https://%s", os.Getpid(), host)
		if s.consoleURL != "" {
			message += " (web console at " + s.consoleURL + ")"
		}
		log.Print(message)
		logProfileURLs(next.host.Templates, host)
		return
	}

	old, cfg := previous.host, next.host
	var changes []string
	if previous.listenPort != next.listenPort {
		changes = append(changes, fmt.Sprintf("HTTPS listener moved from port %d to %d", previous.listenPort, next.listenPort))
	} else if old.Port != cfg.Port {
		changes = append(changes, fmt.Sprintf("configured port %d", cfg.Port))
	}
	if old.TLSCert != cfg.TLSCert {
		changes = append(changes, "TLS certificate path")
	}
	if old.TLSKey != cfg.TLSKey {
		changes = append(changes, "TLS key path")
	}
	if !slices.Equal(old.TemplateFiles, cfg.TemplateFiles) {
		changes = append(changes, "template file list")
	}
	changes = append(changes, subscriptionChanges(old.Subscriptions, cfg.Subscriptions)...)
	clients, links := clientChanges(old.Templates, cfg.Templates)
	changes = append(changes, clients...)
	if len(changes) == 0 {
		return
	}
	log.Printf("Applied configuration changes (%s): %s", reason, strings.Join(changes, "; "))
	if previous.listenPort != next.listenPort {
		links = cfg.Templates
	}
	if len(links) > 0 {
		logProfileURLs(links, host)
	}
}

// Compare the JSON settings the operator edits. This ignores Go-only resolved
// subscriptions and formatting or member order inside inline JSON subscriptions.
func changedFields(old, next any) []string {
	if reflect.DeepEqual(old, next) {
		return nil
	}
	fields := func(v any) map[string]any {
		// Both values are validated, JSON-encodable config structs.
		data, _ := json.Marshal(v)
		var m map[string]any
		_ = json.Unmarshal(data, &m)
		return m
	}
	a, b := fields(old), fields(next)
	var changed []string
	for k, v := range a {
		if !reflect.DeepEqual(v, b[k]) {
			changed = append(changed, k)
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			changed = append(changed, k)
		}
	}
	slices.Sort(changed)
	return changed
}

func subscriptionChanges(old, next []builder.SubscriptionSource) []string {
	byTag := make(map[string]builder.SubscriptionSource, len(old))
	for _, sub := range old {
		byTag[sub.Tag] = sub
	}
	var changes []string
	for _, sub := range next {
		prev, ok := byTag[sub.Tag]
		delete(byTag, sub.Tag)
		if !ok {
			changes = append(changes, fmt.Sprintf("added subscription %q", sub.Tag))
		} else if fields := changedFields(prev, sub); len(fields) > 0 {
			changes = append(changes, fmt.Sprintf("subscription %q (%s)", sub.Tag, strings.Join(fields, ", ")))
		}
	}
	for _, sub := range old {
		if _, ok := byTag[sub.Tag]; ok {
			changes = append(changes, fmt.Sprintf("removed subscription %q", sub.Tag))
		}
	}
	if len(changes) == 0 && !slices.EqualFunc(old, next, func(a, b builder.SubscriptionSource) bool { return a.Tag == b.Tag }) {
		changes = append(changes, "subscription order")
	}
	return changes
}

func clientChanges(old, next []TemplateConfig) (changes []string, links []TemplateConfig) {
	// Tokens are unique even when display names coincide. Match those first,
	// then pair remaining clients by name to recognize token rotations.
	byToken := make(map[string]TemplateConfig, len(old))
	for _, c := range old {
		byToken[c.Token] = c
	}
	newTokens := make(map[string]bool, len(next))
	for _, c := range next {
		newTokens[c.Token] = true
	}
	byTag := make(map[string][]TemplateConfig)
	for _, c := range old {
		if !newTokens[c.Token] {
			byTag[c.Tag] = append(byTag[c.Tag], c)
		}
	}
	for _, c := range next {
		prev, ok := byToken[c.Token]
		if candidates := byTag[c.Tag]; !ok && len(candidates) > 0 {
			prev, ok = candidates[0], true
			byTag[c.Tag] = candidates[1:]
		}
		if !ok {
			changes = append(changes, fmt.Sprintf("added client %q", c.Tag))
			links = append(links, c)
			continue
		}
		delete(byToken, prev.Token)
		if fields := changedFields(prev, c); len(fields) > 0 {
			changes = append(changes, fmt.Sprintf("client %q (%s)", c.Tag, strings.Join(fields, ", ")))
		}
		if prev.Token != c.Token {
			links = append(links, c)
		}
	}
	for _, c := range old {
		if _, ok := byToken[c.Token]; ok {
			changes = append(changes, fmt.Sprintf("removed client %q", c.Tag))
		}
	}
	if len(changes) == 0 && !slices.EqualFunc(old, next, func(a, b TemplateConfig) bool { return a.Token == b.Token }) {
		changes = append(changes, "client order")
	}
	return changes, links
}

func logProfileURLs(clients []TemplateConfig, host string) {
	maxTagLen := 0
	for _, tmpl := range clients {
		maxTagLen = max(maxTagLen, utf8.RuneCountInString(tmpl.Tag))
	}
	var urls strings.Builder
	urls.WriteString("URLs:")
	for _, tmpl := range clients {
		fmt.Fprintf(&urls, "\n  %-*s https://%s/config?token=%s", maxTagLen+1, tmpl.Tag+":", host, url.QueryEscape(tmpl.Token))
	}
	log.Print(urls.String())
}
