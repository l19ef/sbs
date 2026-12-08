package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/fsnotify/fsnotify"
	"github.com/spf13/cobra"
	"github.com/tailscale/hujson"

	"sb-config-manager/internal/builder"
)

type HostConfig struct {
	TemplateFiles []string                     `json:"template_files,omitempty"`
	TLSCert       string                       `json:"tls_cert"`
	TLSKey        string                       `json:"tls_key"`
	Port          int                          `json:"port"`
	Subscriptions []builder.SubscriptionSource `json:"subscriptions,omitempty"`
	Templates     []TemplateConfig             `json:"templates"`
}

type TemplateConfig struct {
	Tag                   string            `json:"tag"`
	Path                  string            `json:"path"`
	Token                 string            `json:"token,omitempty"`
	Subscriptions         []json.RawMessage `json:"subscriptions,omitempty"`
	resolvedSubscriptions []builder.SubscriptionSource
}

func main() {
	configureLogging()
	var (
		port        int
		tlsCert     string
		tlsKey      string
		hostname    string
		tokensFile  string
		consolePort int
	)

	serveCmd := &cobra.Command{
		Use:   "serve <config>",
		Short: "Start config server",
		Long:  "Start the config server. A nonzero --port and nonempty --tls-cert and --tls-key override the corresponding settings in the config file.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runServer(args[0], hostname, tokensFile, consolePort, HostConfig{Port: port, TLSCert: tlsCert, TLSKey: tlsKey})
		},
	}

	serveCmd.Flags().IntVar(&consolePort, "console-port", 13873, "Web console port on 127.0.0.1 (0 disables the console)")
	serveCmd.Flags().StringVar(&tokensFile, "tokens-file", "", "Token storage path (defaults to the state directory)")
	serveCmd.Flags().IntVarP(&port, "port", "p", 0, "Port to listen on")
	serveCmd.Flags().StringVar(&tlsCert, "tls-cert", "", "TLS certificate path")
	serveCmd.Flags().StringVar(&tlsKey, "tls-key", "", "TLS private key path")
	serveCmd.Flags().StringVar(&hostname, "hostname", "", "Hostname to display in printed URLs")

	var outputPath string

	generateCmd := &cobra.Command{
		Use:   "generate <template>",
		Short: "Generate config from template",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return generate(args[0], outputPath, os.Stdout)
		},
	}

	generateCmd.Flags().StringVarP(&outputPath, "out", "o", "", "Output path (defaults to stdout)")

	rootCmd := &cobra.Command{
		Use: "sbs",
		CompletionOptions: cobra.CompletionOptions{
			DisableDefaultCmd: true,
		},
	}
	rootCmd.AddCommand(serveCmd)
	rootCmd.AddCommand(generateCmd)
	rootCmd.SetErr(log.Writer())
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func parseHostConfig(data []byte, overrides HostConfig) (*HostConfig, error) {
	data, err := hujson.Standardize(data)
	if err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	var cfg HostConfig
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	if overrides.TLSCert != "" {
		cfg.TLSCert = overrides.TLSCert
	}
	if overrides.TLSKey != "" {
		cfg.TLSKey = overrides.TLSKey
	}
	if overrides.Port != 0 {
		cfg.Port = overrides.Port
	}
	if err := validateHostConfig(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

type templateEntry struct {
	path          string
	subscriptions []builder.SubscriptionSource
	lastGood      atomic.Pointer[[]byte]
}

type serverConfig struct {
	listenPort int
	host       *HostConfig
	cert       *tls.Certificate
	templates  map[string]*templateEntry
}

func prepareConfig(cfg *HostConfig, previous *serverConfig) (*serverConfig, error) {
	next := &serverConfig{host: cfg, templates: make(map[string]*templateEntry, len(cfg.Templates))}
	if previous != nil && previous.host.TLSCert == cfg.TLSCert && previous.host.TLSKey == cfg.TLSKey {
		next.cert = previous.cert
	} else {
		cert, err := tls.LoadX509KeyPair(cfg.TLSCert, cfg.TLSKey)
		if err != nil {
			return nil, fmt.Errorf("load TLS certificate: %w", err)
		}
		next.cert = &cert
	}
	for _, tmpl := range cfg.Templates {
		subs := tmpl.resolvedSubscriptions
		if previous != nil {
			old := previous.templates[tmpl.Token]
			if old != nil && old.path == tmpl.Path && reflect.DeepEqual(old.subscriptions, subs) {
				next.templates[tmpl.Token] = old
				continue
			}
		}
		next.templates[tmpl.Token] = &templateEntry{path: tmpl.Path, subscriptions: subs}
	}
	return next, nil
}

type configServer struct {
	consoleURL string // empty when the local console is disabled
	tokensFile string // CLI override
	tokenPath  string // active path monitored for changes
	watcher    *fsnotify.Watcher
	current    atomic.Pointer[serverConfig]
	server     *http.Server
	listener   net.Listener
	serveDone  <-chan error
}

func (s *configServer) serveConfig(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	entry, ok := s.current.Load().templates[token]
	if !ok {
		http.Error(w, "Token not found", http.StatusNotFound)
		return
	}

	result, err := builder.BuildFromFileWithOptions(entry.path, builder.BuildOptions{
		Subscriptions: entry.subscriptions,
	})
	if err != nil {
		log.Printf("generation failed: %v", err)
		cached := entry.lastGood.Load()
		if cached == nil {
			http.Error(w, "Generation failed", http.StatusInternalServerError)
			return
		}
		log.Printf("serving last good config for token=%s", token)
		result = *cached
	} else {
		entry.lastGood.Store(&result)
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if _, err := w.Write(result); err != nil {
		log.Printf("write response failed: %v", err)
	}
}

func publicHost(hostname string, port int) string {
	host := strings.Trim(hostname, "[]")
	if host == "" {
		host = "127.0.0.1"
	}
	if port != 443 {
		return net.JoinHostPort(host, strconv.Itoa(port))
	}
	if strings.Contains(host, ":") {
		return "[" + host + "]"
	}
	return host
}

func (s *configServer) logURLs(cfg *HostConfig, hostname string, listenPort int) {
	urlHost := publicHost(hostname, listenPort)
	message := "Config server is listening at https://" + urlHost
	if s.consoleURL != "" {
		message += " (web console at " + s.consoleURL + ")"
	}
	log.Print(message)
	maxTagLen := 0
	for _, tmpl := range cfg.Templates {
		maxTagLen = max(maxTagLen, utf8.RuneCountInString(tmpl.Tag))
	}
	var urls strings.Builder
	urls.WriteString("URLs:")
	for _, tmpl := range cfg.Templates {
		fmt.Fprintf(&urls, "\n  %-*s https://%s/config?token=%s", maxTagLen+1, tmpl.Tag+":", urlHost, url.QueryEscape(tmpl.Token))
	}
	log.Print(urls.String())
}

func newConfigServer() *configServer {
	s := &configServer{}
	mux := http.NewServeMux()
	mux.HandleFunc("/config", s.serveConfig)
	s.server = &http.Server{Handler: mux, TLSConfig: &tls.Config{
		GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			return s.current.Load().cert, nil
		},
	}}
	return s
}

// reload is called serially. Requests keep using the published snapshot
// while the replacement configuration and listener are prepared.
func (s *configServer) reload(path, hostname string, overrides HostConfig) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return s.applyConfig(path, hostname, overrides, data, nil)
}

func (s *configServer) applyConfig(path, hostname string, overrides HostConfig, data []byte, persist func() error) error {
	previous := s.current.Load()
	cfg, err := parseHostConfig(data, overrides)
	if err != nil {
		return err
	}
	if err := s.loadTokens(path, cfg.Templates); err != nil {
		return fmt.Errorf("resolve client tokens: %w", err)
	}
	if previous != nil && reflect.DeepEqual(previous.host, cfg) {
		if persist != nil {
			return persist()
		}
		return nil
	}
	next, err := prepareConfig(cfg, previous)
	if err != nil {
		return err
	}
	changePort := s.listener == nil || (previous.host.Port != cfg.Port && s.listener.Addr().(*net.TCPAddr).Port != cfg.Port)
	var newListener net.Listener
	if changePort {
		newListener, err = net.Listen("tcp", fmt.Sprintf(":%d", cfg.Port))
		if err != nil {
			return fmt.Errorf("listen: %w", err)
		}
	}

	if persist != nil {
		if err := persist(); err != nil {
			if newListener != nil {
				newListener.Close()
			}
			return err
		}
	}
	if newListener != nil {
		next.listenPort = newListener.Addr().(*net.TCPAddr).Port
	} else {
		next.listenPort = previous.listenPort
	}
	s.current.Store(next)
	if changePort {
		old := s.listener
		s.listener = newListener
		done := make(chan error, 1)
		s.serveDone = done
		go func() { done <- s.server.ServeTLS(newListener, "", "") }()
		if old != nil {
			old.Close()
		}
	}
	s.logURLs(cfg, hostname, s.listener.Addr().(*net.TCPAddr).Port)
	return nil
}

func runServer(path, hostname, tokensFile string, consolePort int, overrides HostConfig) error {
	path, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolve config path: %w", err)
	}
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return fmt.Errorf("create config watcher: %w", err)
	}
	defer watcher.Close()
	// Watch the directory so atomic renames and file recreation remain visible.
	if err := watcher.Add(filepath.Dir(path)); err != nil {
		return fmt.Errorf("watch config directory: %w", err)
	}

	shutdownCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	s := newConfigServer()
	s.tokensFile = tokensFile
	var edits <-chan editRequest
	var editorDone <-chan error
	if consolePort != 0 {
		listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", consolePort))
		if err != nil {
			return fmt.Errorf("listen for web console: %w", err)
		}
		defer listener.Close()
		editor := newEditor(path, shutdownCtx, s, hostname)
		httpServer := &http.Server{Handler: editor.handler(), ReadHeaderTimeout: 5 * time.Second}
		defer httpServer.Close()
		done := make(chan error, 1)
		editorDone = done
		edits = editor.edits
		go func() { done <- httpServer.Serve(listener) }()
		s.consoleURL = "http://" + listener.Addr().String()
	}
	s.watcher = watcher
	if err := s.reload(path, hostname, overrides); err != nil {
		return fmt.Errorf("load %s: %w", path, err)
	}

	var reloadAt <-chan time.Time
	var lastError string
running:
	for {
		select {
		case req := <-edits:
			req.result <- s.saveEdit(path, hostname, overrides, req)
		case err := <-editorDone:
			return fmt.Errorf("web console: %w", err)
		case err := <-s.serveDone:
			return err
		case <-shutdownCtx.Done():
			log.Println("shutdown signal received, stopping server")
			break running
		case event, ok := <-watcher.Events:
			if !ok {
				return errors.New("config watcher closed")
			}
			if event.Name == path || event.Name == s.tokenPath {
				// Editors can emit several events during a single save.
				reloadAt = time.After(50 * time.Millisecond)
			}
		case err, ok := <-watcher.Errors:
			if !ok {
				return errors.New("config watcher closed")
			}
			log.Printf("watch %s: %v", path, err)
			// Resync in case the OS dropped events.
			reloadAt = time.After(50 * time.Millisecond)
		case <-reloadAt:
			reloadAt = nil
			if err := s.reload(path, hostname, overrides); err != nil {
				reloadAt = time.After(time.Second)
				if err.Error() != lastError {
					log.Printf("reload %s failed, keeping previous config: %v", path, err)
					lastError = err.Error()
				}
			} else {
				lastError = ""
			}
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.server.Shutdown(ctx); err != nil {
		return fmt.Errorf("shutdown server: %w", err)
	}

	serveErr := <-s.serveDone
	if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		return serveErr
	}
	return nil
}

func generate(templatePath, outputPath string, stdout io.Writer) error {
	result, err := builder.BuildFromFile(templatePath)
	if err != nil {
		return fmt.Errorf("build config: %w", err)
	}

	if outputPath != "" {
		if err := writeAtomically(outputPath, result); err != nil {
			return fmt.Errorf("write output: %w", err)
		}
		return nil
	}

	if stdout == nil {
		stdout = os.Stdout
	}

	if _, err := stdout.Write(result); err != nil {
		return fmt.Errorf("write stdout: %w", err)
	}
	return nil
}

func writeAtomically(path string, data []byte) error {
	return writeAtomicallyWithMode(path, data, 0600)
}

func writeAtomicallyWithMode(path string, data []byte, mode os.FileMode) error {
	return installAtomically(path, data, mode, os.Rename)
}

func installAtomically(path string, data []byte, mode os.FileMode, install func(string, string) error) error {
	dir := filepath.Dir(path)
	tmpFile, err := os.CreateTemp(dir, ".sbs-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmpFile.Chmod(mode); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("sync temp file: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}

	return install(tmpPath, path)
}

func validateHostConfig(cfg *HostConfig) error {
	if cfg == nil {
		return fmt.Errorf("host config is nil")
	}
	cfg.TLSCert = strings.TrimSpace(cfg.TLSCert)
	if cfg.TLSCert == "" {
		return fmt.Errorf("tls_cert is required")
	}
	cfg.TLSKey = strings.TrimSpace(cfg.TLSKey)
	if cfg.TLSKey == "" {
		return fmt.Errorf("tls_key is required")
	}
	if cfg.Port < 0 || cfg.Port > 65535 {
		return fmt.Errorf("port must be in range 0..65535")
	}
	if len(cfg.Templates) == 0 {
		return fmt.Errorf("at least one template is required")
	}

	seenFiles := make(map[string]bool, len(cfg.TemplateFiles))
	for i, path := range cfg.TemplateFiles {
		path = strings.TrimSpace(path)
		if path == "" || seenFiles[path] {
			return fmt.Errorf("template_files[%d]: expected a distinct, non-empty template path", i)
		}
		cfg.TemplateFiles[i] = path
		seenFiles[path] = true
	}

	subsByTag := make(map[string]builder.SubscriptionSource, len(cfg.Subscriptions))
	for i := range cfg.Subscriptions {
		sub := &cfg.Subscriptions[i]
		if err := validateSubscription(sub); err != nil {
			return err
		}
		if sub.Tag == "" {
			return fmt.Errorf("shared subscription tag cannot be empty")
		}
		if _, exists := subsByTag[sub.Tag]; exists {
			return fmt.Errorf("duplicate subscription tag %q", sub.Tag)
		}
		subsByTag[sub.Tag] = *sub
	}

	seenTokens := make(map[string]struct{}, len(cfg.Templates))
	for i := range cfg.Templates {
		tmpl := &cfg.Templates[i]
		tmpl.Tag = strings.TrimSpace(tmpl.Tag)
		tmpl.Path = strings.TrimSpace(tmpl.Path)
		tmpl.Token = strings.TrimSpace(tmpl.Token)

		if tmpl.Tag == "" {
			return fmt.Errorf("template tag is required")
		}
		if tmpl.Path == "" {
			return fmt.Errorf("template %q: path is required", tmpl.Tag)
		}
		if tmpl.Token != "" {
			if _, exists := seenTokens[tmpl.Token]; exists {
				return fmt.Errorf("duplicate token for template %q", tmpl.Tag)
			}
			seenTokens[tmpl.Token] = struct{}{}
		}

		subs, err := resolveClientSubscriptions(tmpl.Subscriptions, subsByTag)
		if err != nil {
			return fmt.Errorf("template %q: %w", tmpl.Tag, err)
		}
		tmpl.resolvedSubscriptions = subs
	}

	return nil
}
