package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"unicode/utf8"

	"sb-config-manager/internal/builder"
)

type templateFile struct {
	Path       string   `json:"path"`
	Registered []string `json:"registered"`
	Clients    []string `json:"clients"`
	dest       string
}

// Group alternate spellings and symlinks to the same target. Keep the configured
// spelling for display. Generation interprets relative paths from the working directory.
func resolveTemplatePath(path string) (string, error) {
	// Resolve before cleaning: a symlink followed by ".." is interpreted by the filesystem.
	dest, err := filepath.EvalSymlinks(path)
	if errors.Is(err, os.ErrNotExist) {
		// Allow a new leaf, but never replace a dangling symlink or silently skip a missing directory.
		if _, linkErr := os.Lstat(path); !errors.Is(linkErr, os.ErrNotExist) {
			return "", err
		}
		parent, name := filepath.Split(path)
		if name == "" || name == "." || name == ".." {
			return "", err
		}
		if parent == "" {
			parent = "."
		}
		parent, err = filepath.EvalSymlinks(parent)
		if err == nil {
			dest = filepath.Join(parent, name)
		}
	}
	if err != nil {
		return "", err
	}
	return filepath.Abs(dest)
}

func templateFiles(cfg *HostConfig) ([]*templateFile, map[string]*templateFile) {
	files := make([]*templateFile, 0)
	byDest := make(map[string]*templateFile)
	byPath := make(map[string]*templateFile)
	entry := func(path string) *templateFile {
		if f := byPath[path]; f != nil {
			return f
		}
		dest, err := resolveTemplatePath(path)
		if err != nil {
			dest = path
		} // Keep inaccessible configured files visible in the list.
		f := byDest[dest]
		if f == nil {
			f = &templateFile{Path: path, dest: dest, Clients: []string{}, Registered: []string{}}
			byDest[dest] = f
			files = append(files, f)
		}
		byPath[path] = f
		return f
	}
	for _, path := range cfg.TemplateFiles {
		f := entry(path)
		f.Registered = append(f.Registered, path)
	}
	for _, c := range cfg.Templates {
		f := entry(c.Path)
		f.Clients = append(f.Clients, c.Tag)
	}
	return files, byPath
}

func (e *editor) listTemplates(w http.ResponseWriter, r *http.Request) {
	cfg := e.server.current.Load()
	if cfg == nil {
		http.Error(w, "configuration is loading", 503)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	files, _ := templateFiles(cfg.host)
	json.NewEncoder(w).Encode(files)
}

const maxTemplateBytes = 8 << 20

type templateDocument struct {
	Path    string   `json:"path"`
	Clients []string `json:"clients"`
	Text    string   `json:"text"`
	Exists  bool     `json:"exists"`
	dest    string
	mode    os.FileMode
}

func (d *templateDocument) revision() string {
	// The same text at a different target or with a different set of clients
	// requires reviewing the new scope before saving.
	data, _ := json.Marshal([]any{d.dest, d.Exists, d.Clients, d.Text})
	return revision(data)
}

func (s *configServer) templateDocument(hostPath, requested string) (*templateDocument, int, error) {
	cfg := s.current.Load()
	if cfg == nil {
		return nil, 503, errors.New("configuration is loading")
	}
	// Only exact, configured spellings are accepted by the file API.
	_, byPath := templateFiles(cfg.host)
	entry := byPath[requested]
	if entry == nil {
		return nil, 404, errors.New("Шаблон отсутствует в текущей конфигурации.")
	}
	dest, err := resolveTemplatePath(requested)
	if err != nil {
		return nil, 422, err
	}
	tokenPath := s.tokensFile
	if tokenPath == "" {
		var err error
		tokenPath, err = defaultTokenPath(hostPath)
		if err != nil {
			return nil, 500, err
		}
	}
	protected := []string{hostPath, cfg.host.TLSCert, cfg.host.TLSKey, tokenPath, tokenPath + ".lock", hostPath + ".tokens.json"}
	info, err := os.Stat(dest)
	for _, p := range protected {
		if p == "" {
			continue
		}
		if reserved, err := resolveTemplatePath(p); err == nil && reserved == dest {
			return nil, 403, errors.New("Служебный файл нельзя открыть как шаблон.")
		}
		if info != nil {
			if other, err := os.Stat(p); err == nil && os.SameFile(info, other) {
				return nil, 403, errors.New("Служебный файл нельзя открыть как шаблон.")
			}
		}
	}
	doc := &templateDocument{Path: requested, Clients: entry.Clients, dest: dest, mode: 0600}
	if errors.Is(err, os.ErrNotExist) {
		if !strings.EqualFold(filepath.Ext(dest), ".json") {
			return nil, 422, errors.New("Для нового шаблона используйте расширение .json.")
		}
		return doc, 200, nil
	}
	if err != nil {
		return nil, 422, err
	}
	if !info.Mode().IsRegular() {
		return nil, 422, errors.New("Ожидается обычный файл шаблона.")
	}
	file, err := os.Open(dest)
	if err != nil {
		return nil, 422, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxTemplateBytes+1))
	if err != nil {
		return nil, 422, err
	}
	if len(data) > maxTemplateBytes {
		return nil, 413, errors.New("Шаблон превышает 8 МиБ.")
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return nil, 422, errors.New("Шаблон должен содержать текст UTF-8.")
	}
	// A mistaken path must not turn an unrelated text file into a template.
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] != '{' && !bytes.HasPrefix(trimmed, []byte("//")) && !bytes.HasPrefix(trimmed, []byte("/*")) {
		return nil, 422, errors.New("Файл не похож на JSON-объект шаблона.")
	}
	doc.Exists = true
	doc.Text = string(data)
	doc.mode = info.Mode().Perm()
	return doc, 200, nil
}

func (e *editor) readTemplate(w http.ResponseWriter, r *http.Request) {
	doc, status, err := e.server.templateDocument(e.path, r.URL.Query().Get("path"))
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}
	w.Header().Set("ETag", doc.revision())
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(doc)
}

func (e *editor) writeTemplate(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	if path == "" {
		http.Error(w, "Укажите путь шаблона.", 400)
		return
	}
	data, ok := readTemplateInput(w, r)
	if ok {
		e.submit(w, r, editRequest{templatePath: path, content: data})
	}
}

func readTemplateInput(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	var input struct {
		Text *string `json:"text"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 6*maxTemplateBytes+64)).Decode(&input); err != nil || input.Text == nil {
		http.Error(w, "Ожидается JSON с текстом шаблона.", 400)
		return nil, false
	}
	if len(*input.Text) > maxTemplateBytes {
		http.Error(w, "Шаблон превышает 8 МиБ.", 413)
		return nil, false
	}
	return []byte(*input.Text), true
}

func formatTemplate(w http.ResponseWriter, r *http.Request) {
	data, ok := readTemplateInput(w, r)
	if !ok {
		return
	}
	var formatted bytes.Buffer
	if err := json.Indent(&formatted, bytes.TrimSpace(data), "", "  "); err != nil {
		http.Error(w, err.Error(), 422)
		return
	}
	formatted.WriteByte('\n')
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Write(formatted.Bytes())
}

func (s *configServer) saveTemplate(hostPath string, req editRequest) editResult {
	if err := builder.ValidateTemplate(req.content); err != nil {
		return editResult{err: fmt.Errorf("Шаблон: %w", err), status: 422}
	}
	doc, status, err := s.templateDocument(hostPath, req.templatePath)
	if err != nil {
		return editResult{err: err, status: status}
	}
	if req.revision != doc.revision() {
		return editResult{err: errEditConflict, status: 409}
	}
	if doc.Exists {
		err = writeAtomicallyWithMode(doc.dest, req.content, doc.mode)
	} else {
		err = installAtomically(doc.dest, req.content, 0600, os.Link)
	}
	if errors.Is(err, os.ErrExist) {
		return editResult{err: errEditConflict, status: 409}
	}
	if err != nil {
		return editResult{err: err, status: 422}
	}
	return editResult{}
}
