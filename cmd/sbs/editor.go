package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/tailscale/hujson"

	"sb-config-manager/internal/builder"
)

//go:embed web/*
var editorFiles embed.FS

type editor struct {
	server   *configServer
	hostname string
	path     string
	ctx      context.Context
	edits    chan editRequest
	loader   builder.SubscriptionContentLoader
}

type editRequest struct {
	templatePath string
	content      []byte
	revision     string
	patch        []byte
	result       chan editResult
}

type editResult struct {
	data   []byte
	err    error
	status int
}

func newEditor(path string, ctx context.Context, server *configServer, hostname string) *editor {
	return &editor{server: server, hostname: hostname, path: path, ctx: ctx, edits: make(chan editRequest), loader: builder.DefaultLoader()}
}

func revision(data []byte) string { return fmt.Sprintf(`"%x"`, sha256.Sum256(data)) }

const consoleCSP = "default-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'; object-src 'none'"

func consoleIndex(w http.ResponseWriter, r *http.Request) {
	index, err := editorFiles.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	var random [16]byte
	rand.Read(random[:])
	nonce := base64.StdEncoding.EncodeToString(random[:])
	w.Header().Set("Content-Security-Policy", consoleCSP+"; style-src 'self' 'nonce-"+nonce+"'")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(bytes.ReplaceAll(index, []byte("SBS_STYLE_NONCE"), []byte(nonce)))
}

func (e *editor) handler() http.Handler {
	mux := http.NewServeMux()
	assets, _ := fs.Sub(editorFiles, "web")
	mux.HandleFunc("GET /{$}", consoleIndex)
	mux.Handle("GET /", http.FileServer(http.FS(assets)))
	mux.HandleFunc("GET /api/config", func(w http.ResponseWriter, r *http.Request) {
		data, err := os.ReadFile(e.path)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		sendDocument(w, data)
	})
	mux.HandleFunc("GET /api/templates", e.listTemplates)
	mux.HandleFunc("GET /api/template", e.readTemplate)
	mux.HandleFunc("POST /api/template/format", formatTemplate)
	mux.HandleFunc("POST /api/template", e.writeTemplate)
	mux.HandleFunc("GET /api/client-url", e.clientURL)
	mux.HandleFunc("PATCH /api/config", e.patch)
	mux.HandleFunc("POST /api/preview", e.preview)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", consoleCSP)
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if host != "localhost" && host != "127.0.0.1" && host != "::1" {
			http.Error(w, "local host required", 403)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+r.Host {
			http.Error(w, "cross-origin request", 403)
			return
		}
		if r.Method == "POST" || r.Method == "PATCH" {
			if strings.Split(r.Header.Get("Content-Type"), ";")[0] != "application/json" || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				http.Error(w, "same-origin JSON request required", 403)
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func (e *editor) clientURL(w http.ResponseWriter, r *http.Request) {
	cfg := e.server.current.Load()
	query := r.URL.Query()
	i, err := strconv.Atoi(query.Get("index"))
	if cfg == nil || err != nil || i < 0 || i >= len(cfg.host.Templates) || cfg.host.Templates[i].Tag != query.Get("tag") {
		http.Error(w, errEditConflict.Error(), 409)
		return
	}
	tmpl := cfg.host.Templates[i]
	link := "https://" + publicHost(e.hostname, cfg.listenPort) + "/config?token=" + url.QueryEscape(tmpl.Token)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(link)
}

func sendDocument(w http.ResponseWriter, data []byte) {
	etag := revision(data)
	standard, err := hujson.Standardize(data)
	if err != nil {
		http.Error(w, err.Error(), 422)
		return
	}
	w.Header().Set("ETag", etag)
	w.Header().Set("Content-Type", "application/json")
	w.Write(standard)
}

func (e *editor) patch(w http.ResponseWriter, r *http.Request) {
	patch, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
	if err != nil {
		http.Error(w, err.Error(), 413)
		return
	}
	e.submit(w, r, editRequest{patch: patch})
}

func (e *editor) submit(w http.ResponseWriter, r *http.Request, req editRequest) {
	req.revision = r.Header.Get("If-Match")
	req.result = make(chan editResult, 1)
	select {
	case e.edits <- req:
	case <-r.Context().Done():
		return
	case <-e.ctx.Done():
		http.Error(w, "editor stopped", 503)
		return
	}
	select {
	case reply := <-req.result:
		if reply.err != nil {
			http.Error(w, reply.err.Error(), reply.status)
			return
		}
		if req.templatePath != "" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		sendDocument(w, reply.data)
	case <-r.Context().Done():
	case <-e.ctx.Done():
		http.Error(w, "editor stopped", 503)
	}
}

var errEditConflict = errors.New("Файл изменился. Обновите страницу перед сохранением.")

func (s *configServer) saveEdit(path, hostname string, overrides HostConfig, req editRequest) editResult {
	if req.templatePath != "" {
		return s.saveTemplate(path, req)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return editResult{err: err, status: 500}
	}
	if req.revision != revision(data) {
		return editResult{err: errEditConflict, status: 409}
	}
	doc, err := hujson.Parse(data)
	if err == nil {
		err = doc.Patch(req.patch)
	}
	if err != nil {
		return editResult{err: err, status: 422}
	}
	doc.Format()
	updated := doc.Pack()
	persist := func() error {
		dest, err := filepath.EvalSymlinks(path)
		if err != nil {
			return err
		}
		stat, err := os.Stat(dest)
		if err != nil {
			return err
		}
		current, err := os.ReadFile(dest)
		if err != nil {
			return err
		}
		if revision(current) != req.revision {
			return errEditConflict
		}
		return writeAtomicallyWithMode(dest, updated, stat.Mode().Perm())
	}
	// Validation, listener replacement and publication are serialized with fsnotify reloads.
	err = s.applyConfig(path, hostname, overrides, bytes.Clone(updated), persist, "web console save")
	if errors.Is(err, errEditConflict) {
		return editResult{err: err, status: 409}
	}
	if err != nil {
		return editResult{err: err, status: 422}
	}
	return editResult{data: updated}
}

func (e *editor) preview(w http.ResponseWriter, r *http.Request) {
	var input struct {
		builder.SubscriptionSource
		Client *struct {
			Path  string   `json:"path"`
			Tags  []string `json:"tags"`
			Index int      `json:"index"`
		} `json:"client"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	source := input.SubscriptionSource
	if input.Client != nil && source.Tag == "" {
		client := input.Client
		tag, err := builder.PersonalPreviewTag(client.Path, client.Tags, client.Index)
		if err != nil {
			http.Error(w, err.Error(), 422)
			return
		}
		source.Tag = tag
	}
	nodes, err := builder.PreviewSubscription(r.Context(), e.loader, source)
	if err != nil {
		http.Error(w, err.Error(), 422)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(nodes)
}
