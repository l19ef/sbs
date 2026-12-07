package main

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"log"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gofrs/flock"
	"github.com/tailscale/hujson"
)

// configPath is the absolute host config path. Its digest keeps independent
// configurations isolated even when they have the same filename or client tags.
func defaultTokenPath(configPath string) (string, error) {
	var dir string
	if dirs := filepath.SplitList(os.Getenv("STATE_DIRECTORY")); len(dirs) > 0 && filepath.IsAbs(dirs[0]) {
		dir = dirs[0]
	} else {
		base := os.Getenv("XDG_STATE_HOME")
		if !filepath.IsAbs(base) {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", fmt.Errorf("locate state directory: %w", err)
			}
			base = filepath.Join(home, ".local", "state")
		}
		dir = filepath.Join(base, "sbs")
	}
	digest := sha256.Sum256([]byte(configPath))
	return filepath.Join(dir, fmt.Sprintf("%x.tokens.json", digest[:12])), nil
}

func (s *configServer) loadTokens(configPath string, templates []TemplateConfig) error {
	if !slices.ContainsFunc(templates, func(t TemplateConfig) bool { return t.Token == "" }) {
		return nil
	}
	var path, legacy string
	var err error
	if s.tokensFile != "" {
		path, err = filepath.Abs(s.tokensFile)
	} else {
		path, err = defaultTokenPath(configPath)
		legacy = configPath + ".tokens.json"
	}
	if err != nil {
		return err
	}
	if path == configPath {
		return fmt.Errorf("token file and host config must have distinct paths")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	// Register before reading to also catch edits during the first load.
	if s.watcher != nil && dir != filepath.Dir(configPath) {
		if err := s.watcher.Add(dir); err != nil {
			return fmt.Errorf("watch token directory: %w", err)
		}
	}
	if path != s.tokenPath {
		log.Printf("token file: %s", path)
		s.tokenPath = path
	}
	return resolveTokens(path, legacy, templates)
}

func generateToken() (string, error) {
	const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	limit := big.NewInt(int64(len(alphabet)))
	var token [32]byte
	for i := range token {
		n, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return "", err
		}
		token[i] = alphabet[n.Int64()]
	}
	return string(token[:]), nil
}

// Keep the syntax tree as well as the lookup map so adding a token
// preserves comments in a user-edited file.
func readTokens(path string) (map[string]string, hujson.Value, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, hujson.Value{}, nil
	}
	if err != nil {
		return nil, hujson.Value{}, err
	}
	doc, err := hujson.Parse(data)
	if err != nil {
		return nil, doc, fmt.Errorf("parse %s: %w", path, err)
	}
	obj, ok := doc.Value.(*hujson.Object)
	if !ok {
		return nil, doc, fmt.Errorf("%s must contain a JSON object", path)
	}
	tokens := make(map[string]string, len(obj.Members))
	for _, member := range obj.Members {
		tag := member.Name.Value.(hujson.Literal).String()
		token, ok := member.Value.Value.(hujson.Literal)
		if !ok || token.Kind() != '"' {
			return nil, doc, fmt.Errorf("token for template %q in %s must be a string", tag, path)
		}
		tokens[tag] = token.String()
	}
	return tokens, doc, nil
}

func resolveTokens(path, legacy string, templates []TemplateConfig) error {
	var managed []*TemplateConfig
	used := make(map[string]bool)
	for i := range templates {
		t := &templates[i]
		if t.Token != "" {
			used[t.Token] = true // Explicit tokens have already been checked for duplicates.
		} else {
			managed = append(managed, t)
		}
	}
	if len(managed) == 0 {
		return nil
	}

	tokens, doc, err := readTokens(path)
	if err != nil {
		return err
	}
	changed := false
	for _, t := range managed {
		if _, exists := tokens[t.Tag]; exists {
			continue
		}
		// Concurrent servers must agree on newly generated tokens. Lock a
		// separate file because atomic replacement changes the store's inode.
		lock := flock.New(path + ".lock")
		if err := lock.Lock(); err != nil {
			return fmt.Errorf("lock token store: %w", err)
		}
		defer lock.Unlock()
		tokens, doc, err = readTokens(path)
		if err != nil {
			return err
		}
		if tokens == nil && legacy != "" {
			tokens, doc, err = readTokens(legacy)
			if err != nil {
				return err
			}
			changed = tokens != nil
		}
		if tokens == nil {
			tokens = make(map[string]string)
			doc = hujson.Value{Value: &hujson.Object{}}
		}
		break
	}

	for _, t := range managed {
		token, exists := tokens[t.Tag]
		if !exists {
			token, err = generateToken()
			if err != nil {
				return fmt.Errorf("generate token: %w", err)
			}
			tokens[t.Tag] = token
			obj := doc.Value.(*hujson.Object)
			obj.Members = append(obj.Members, hujson.ObjectMember{
				Name:  hujson.Value{BeforeExtra: hujson.Extra("\n"), Value: hujson.String(t.Tag)},
				Value: hujson.Value{Value: hujson.String(token)},
			})
			changed = true
		}
		if strings.TrimSpace(token) == "" {
			return fmt.Errorf("empty token for template %q in %s", t.Tag, path)
		}
		if used[token] {
			return fmt.Errorf("duplicate token for template %q", t.Tag)
		}
		used[token] = true
		t.Token = token
	}
	if changed {
		doc.Format()
		if err := writeAtomically(path, doc.Pack()); err != nil {
			return fmt.Errorf("save %s: %w", path, err)
		}
	}
	return nil
}
