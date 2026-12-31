package server

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"mime"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/reeper316099/worldloom/internal/shared"
)

// AppCSP is the Content-Security-Policy of the web UI shell.
const AppCSP = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

var mimeTypes = map[string]string{".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8", ".json": "application/json",
	".svg": "image/svg+xml", ".png": "image/png", ".woff2": "font/woff2", ".woff": "font/woff", ".ico": "image/x-icon", ".map": "application/json"}

// AppOptions configure the HTTP API.
type AppOptions struct {
	Token   string
	Manager *WorldManager
	Log     func(map[string]any)
	Static  fs.FS // built web UI, served same-origin with a strict CSP (nil = API only)
}

// App is the /api/v1 HTTP handler.
type App struct {
	opts   AppOptions
	mux    *http.ServeMux
	Routes []string
	events *eventLog
	unsub  func()
}

const defaultBodyLimit = 5 << 20

type reqCtx struct {
	w      http.ResponseWriter
	r      *http.Request
	id     string
	status int
	q      url.Values
}

func (c *reqCtx) param(name string) string { return c.r.PathValue(name) }

type handler func(c *reqCtx) (any, error)

// rawBody marks a response that is not JSON.
type rawBody struct {
	contentType string
	headers     map[string]string
	data        []byte
}

type noContent struct{}

// NewApp builds the handler. Close it to detach from the manager's event stream.
func NewApp(o AppOptions) *App {
	a := &App{opts: o, mux: http.NewServeMux(), events: newEventLog(1000)}
	a.unsub = o.Manager.Subscribe(a.events.add)
	a.routes()
	return a
}

func (a *App) Close() { a.unsub() }

func (a *App) handle(method, pattern string, limit int64, h handler) {
	a.Routes = append(a.Routes, method+" "+pattern)
	a.mux.HandleFunc(method+" "+pattern, func(w http.ResponseWriter, r *http.Request) {
		max := limit // never write the captured variable: handlers run concurrently
		if max == 0 {
			max = defaultBodyLimit
		}
		r.Body = http.MaxBytesReader(w, r.Body, max)
		c := &reqCtx{w: w, r: r, id: r.Header.Get("X-Request-Id"), status: 200, q: r.URL.Query()}
		out, err := h(c)
		if err != nil {
			a.writeError(w, c.id, r, err)
			return
		}
		switch v := out.(type) {
		case noContent:
			w.WriteHeader(204)
		case *rawBody:
			w.Header().Set("Content-Type", v.contentType)
			for k, val := range v.headers {
				w.Header().Set(k, val)
			}
			w.WriteHeader(c.status)
			_, _ = w.Write(v.data)
		case streamed:
		default:
			writeJSON(w, c.status, v)
		}
	})
}

type streamed struct{}

func writeJSON(w http.ResponseWriter, status int, v any) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		http.Error(w, `{"error":{"code":"internal","message":"internal error"}}`, 500)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(bytes.TrimSuffix(b.Bytes(), []byte("\n")))
}

func (a *App) writeError(w http.ResponseWriter, reqID string, r *http.Request, err error) {
	status, code, msg := 500, "internal", "internal error"
	var details any
	var ae *APIError
	var ve *shared.ValidationError
	var mbe *http.MaxBytesError
	switch {
	case errors.As(err, &ae):
		status, code, msg, details = ae.Status, ae.Code, ae.Message, ae.Details
	case errors.As(err, &ve):
		status, code, msg, details = 400, "bad_request", "validation failed", []map[string]string{{"path": ve.Path, "message": ve.Message}}
	case errors.As(err, &mbe):
		status, code, msg = 413, "bad_request", "Request body is too large"
	default:
		if a.opts.Log != nil {
			a.opts.Log(map[string]any{"id": reqID, "level": "error", "route": r.Pattern, "error": err.Error()})
		}
	}
	e := map[string]any{"code": code, "message": msg, "requestId": reqID}
	if details != nil {
		e["details"] = details
	}
	writeJSON(w, status, map[string]any{"error": e})
}

func validation(path, msg string) error {
	return &APIError{Status: 400, Code: "bad_request", Message: "validation failed", Details: []map[string]string{{"path": path, "message": msg}}}
}

// ServeHTTP applies security headers, auth, logging and routing.
func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	reqID := randHex(6)
	r.Header.Set("X-Request-Id", reqID)
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	sw := &statusWriter{ResponseWriter: w, status: 200}
	defer func() {
		if a.opts.Log != nil {
			a.opts.Log(map[string]any{"id": reqID, "method": r.Method, "route": r.Pattern, "status": sw.status, "ms": time.Since(start).Milliseconds()})
		}
	}()
	p := r.URL.Path
	if p == "/healthz" {
		writeJSON(sw, 200, map[string]bool{"ok": true})
		return
	}
	if !strings.HasPrefix(p, "/api/") {
		if a.opts.Static != nil && (r.Method == "GET" || r.Method == "HEAD") {
			a.serveStatic(sw, r) // the UI shell itself carries no data; every data route requires the token
			return
		}
	}
	if !a.authorized(r) {
		a.writeError(sw, reqID, r, &APIError{Status: 401, Code: "unauthorized", Message: "missing or invalid token"})
		return
	}
	if _, pattern := a.mux.Handler(r); pattern == "" {
		writeJSON(sw, 404, map[string]any{"error": map[string]any{"code": "not_found", "message": "route not found", "requestId": reqID}})
		return
	}
	a.mux.ServeHTTP(sw, r)
}

var queryTokenRoute = regexp.MustCompile(`/(events|events/poll|assets/[^/]+)$`)

func (a *App) authorized(r *http.Request) bool {
	got := r.Header.Get("Authorization")
	if len(got) >= 7 && strings.EqualFold(got[:7], "bearer ") {
		got = strings.TrimLeft(got[7:], " \t")
	}
	// EventSource and <img> cannot set headers; allow a query token only on those GET routes.
	if got == "" && r.Method == "GET" && queryTokenRoute.MatchString(r.URL.Path) {
		got = r.URL.Query().Get("access_token")
	}
	return len(got) == len(a.opts.Token) && subtle.ConstantTimeCompare([]byte(got), []byte(a.opts.Token)) == 1
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *statusWriter) WriteHeader(code int) { s.status = code; s.ResponseWriter.WriteHeader(code) }
func (s *statusWriter) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (a *App) serveStatic(w http.ResponseWriter, r *http.Request) {
	rel := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if rel == "" || strings.HasSuffix(r.URL.Path, "/") {
		rel = path.Join(rel, "index.html")
	}
	data, err := fs.ReadFile(a.opts.Static, rel)
	if err != nil {
		rel = "index.html"
		if data, err = fs.ReadFile(a.opts.Static, rel); err != nil {
			writeJSON(w, 404, map[string]any{"error": map[string]any{"code": "not_found", "message": "not found"}})
			return
		}
	}
	ct := mimeTypes[path.Ext(rel)]
	if ct == "" {
		ct = "application/octet-stream"
	}
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("Content-Security-Policy", AppCSP)
	h.Set("X-Frame-Options", "DENY")
	if strings.HasPrefix(rel, "assets/") {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	w.WriteHeader(200)
	if r.Method != "HEAD" {
		_, _ = w.Write(data)
	}
}

// ---------------------------------------------------------------- request helpers

func decodeBody(c *reqCtx, v any) error {
	b, err := io.ReadAll(c.r.Body)
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(b)) == 0 {
		b = []byte("{}")
	}
	if err := json.Unmarshal(b, v); err != nil {
		var se *json.SyntaxError
		if errors.As(err, &se) {
			return &APIError{Status: 400, Code: "bad_request", Message: "Body is not valid JSON"}
		}
		var te *json.UnmarshalTypeError
		if errors.As(err, &te) {
			return validation(te.Field, "expected "+te.Type.String())
		}
		var ve *shared.ValidationError
		if errors.As(err, &ve) {
			return err
		}
		return validation("", err.Error())
	}
	return nil
}

type modeQ struct {
	ViewerQuery
	Cont    string
	HasCont bool
}

func parseMode(c *reqCtx) (modeQ, error) {
	m := c.q.Get("mode")
	if c.q.Has("mode") && m != "reader" && m != "author" {
		return modeQ{}, validation("mode", "Invalid enum value. Expected 'reader' | 'author'")
	}
	return modeQ{ViewerQuery: ViewerQuery{Mode: m, Player: c.q.Get("player")}, Cont: c.q.Get("cont"), HasCont: c.q.Has("cont")}, nil
}

func authorOnly(q modeQ) error {
	if q.Mode != "author" {
		return &APIError{Status: 403, Code: "forbidden", Message: "this endpoint requires mode=author"}
	}
	return nil
}

func intQuery(c *reqCtx, name string, lo, hi int) (int, error) {
	if !c.q.Has(name) {
		return 0, nil
	}
	f, err := strconv.ParseFloat(c.q.Get(name), 64)
	if err != nil || f != math.Trunc(f) || f < float64(lo) || f > float64(hi) {
		return 0, validation(name, fmt.Sprintf("expected an integer from %d to %d", lo, hi))
	}
	return int(f), nil
}

func csvList(s string) []string {
	var out []string
	for _, x := range strings.Split(s, ",") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

func (a *App) repo(c *reqCtx) (*WorldRepo, error) { return a.opts.Manager.Get(c.param("w")) }

func (a *App) viewerOf(rp *WorldRepo, q modeQ) Viewer {
	vq := q.ViewerQuery
	vq.HideTitles = a.opts.Manager.CurrentSettings().HideTitles
	return rp.Viewer(vq)
}

func (a *App) publicSettings() map[string]any {
	s := a.opts.Manager.CurrentSettings()
	var m map[string]any
	_ = json.Unmarshal([]byte(jsonCompact(s)), &m)
	lk := s.Integrations.Lorekeeper
	m["integrations"] = map[string]any{"lorekeeper": map[string]any{"enabled": lk.Enabled, "baseUrl": lk.BaseURL, "hasToken": lk.Token != ""}}
	return m
}

func attachment(ct, name string, data []byte) *rawBody {
	return &rawBody{contentType: ct, headers: map[string]string{"Content-Disposition": `attachment; filename="` + name + `"`}, data: data}
}

func requireMin(path, s string) error {
	if s == "" {
		return validation(path, "String must contain at least 1 character(s)")
	}
	return nil
}

// ---------------------------------------------------------------- routes

func (a *App) routes() {
	m := a.opts.Manager
	const r = shared.APIPrefix
	const W = r + "/worlds/{w}"
	const big = 128 << 20

	// ----- settings -----
	a.handle("GET", r+"/settings", 0, func(c *reqCtx) (any, error) { return a.publicSettings(), nil })
	a.handle("PUT", r+"/settings", 0, func(c *reqCtx) (any, error) {
		var in map[string]json.RawMessage
		if err := decodeBody(c, &in); err != nil {
			return nil, err
		}
		cur := m.CurrentSettings()
		var base map[string]json.RawMessage
		_ = json.Unmarshal([]byte(jsonCompact(cur)), &base)
		for k, v := range in {
			if _, known := base[k]; known && k != "integrations" {
				base[k] = v
			}
		}
		next, err := shared.Decode[Settings]([]byte(jsonCompact(base)))
		if err != nil {
			var ve *shared.ValidationError
			if errors.As(err, &ve) {
				return nil, err
			}
			return nil, validation("", err.Error())
		}
		if err := m.Settings.Save(next); err != nil {
			return nil, err
		}
		return a.publicSettings(), nil
	})
	a.handle("GET", r+"/info", 0, func(c *reqCtx) (any, error) {
		return map[string]any{"dataDir": m.DataDir, "defaultDataDir": DefaultDataDir()}, nil
	})

	// ----- worlds -----
	a.handle("GET", r+"/worlds", 0, func(c *reqCtx) (any, error) { return m.Summaries() })
	a.handle("POST", r+"/worlds", 0, func(c *reqCtx) (any, error) {
		var in CreateWorldInput
		if err := decodeBody(c, &in); err != nil {
			return nil, err
		}
		if err := requireMin("name", in.Name); err != nil {
			return nil, err
		}
		rp, err := m.Create(in)
		if err != nil {
			return nil, err
		}
		c.status = 201
		return rp.World(), nil
	})
	a.handle("GET", W, 0, func(c *reqCtx) (any, error) {
		rp, q, err := a.repoMode(c)
		if err != nil {
			return nil, err
		}
		return rp.WorldView(a.viewerOf(rp, q)), nil
	})
	a.handle("PATCH", W, 0, func(c *reqCtx) (any, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		var in struct {
			Name        *string   `json:"name"`
			Description *string   `json:"description"`
			Accent      *string   `json:"accent"`
			Cover       *string   `json:"cover"`
			HomePage    *string   `json:"homePage"`
			Featured    *[]string `json:"featured"`
			Icon        *string   `json:"icon"`
			Category    *string   `json:"category"`
			Skin        *string   `json:"skin"`
			EmblemShape *string   `json:"emblemShape"`
			EmblemGlyph *string   `json:"emblemGlyph"`
			Tags        *[]string `json:"tags"`
			Theme       *struct {
				ReadingFont string `json:"readingFont"`
			} `json:"theme"`
		}
		if err := decodeBody(c, &in); err != nil {
			return nil, err
		}
		if in.Name != nil && *in.Name == "" {
			return nil, validation("name", "String must contain at least 1 character(s)")
		}
		if in.Theme != nil && in.Theme.ReadingFont != "serif" && in.Theme.ReadingFont != "sans" {
			return nil, validation("theme.readingFont", "Invalid enum value. Expected 'serif' | 'sans'")
		}
		if err := shared.CheckLook(deref(in.Skin), deref(in.EmblemShape), deref(in.EmblemGlyph)); err != nil {
			return nil, err
		}
		return rp.UpdateWorld(func(w *shared.World) error {
			if in.Skin != nil {
				w.Skin = *in.Skin
			}
			if in.EmblemShape != nil {
				w.EmblemShape = *in.EmblemShape
			}
			if in.EmblemGlyph != nil {
				w.EmblemGlyph = *in.EmblemGlyph
			}
			if in.Name != nil {
				w.Name = *in.Name
			}
			if in.Description != nil {
				w.Description = *in.Description
			}
			if in.Accent != nil {
				w.Accent = *in.Accent
			}
			if in.Cover != nil {
				w.Cover = *in.Cover
			}
			if in.HomePage != nil {
				w.HomePage = *in.HomePage
			}
			if in.Featured != nil {
				w.Featured = *in.Featured
			}
			if in.Icon != nil {
				w.Icon = strings.TrimSpace(*in.Icon)
			}
			if in.Category != nil {
				w.Category = strings.TrimSpace(*in.Category)
			}
			if in.Tags != nil {
				w.Tags = shared.CleanTags(*in.Tags)
			}
			if in.Theme != nil {
				w.Theme.ReadingFont = in.Theme.ReadingFont
			}
			return nil
		})
	})
	a.handle("DELETE", W, 0, func(c *reqCtx) (any, error) {
		if c.q.Get("confirm") != "yes" {
			return nil, validation("confirm", `Invalid literal value, expected "yes"`)
		}
		if err := m.Remove(c.param("w")); err != nil {
			return nil, err
		}
		return noContent{}, nil
	})

	// ----- backups -----
	a.handle("GET", r+"/backups", 0, func(c *reqCtx) (any, error) { return m.Backups() })
	a.handle("POST", r+"/backups/restore", 0, func(c *reqCtx) (any, error) {
		var in struct {
			ID    string `json:"id"`
			World string `json:"world"`
		}
		if err := decodeBody(c, &in); err != nil {
			return nil, err
		}
		slug, err := m.RestoreBackup(in.ID, in.World)
		if err != nil {
			return nil, err
		}
		c.status = 201
		return map[string]any{"slug": slug}, nil
	})
	a.handle("POST", r+"/backups/delete", 0, func(c *reqCtx) (any, error) {
		var in struct {
			ID string `json:"id"`
		}
		if err := decodeBody(c, &in); err != nil {
			return nil, err
		}
		if err := m.DeleteBackup(in.ID); err != nil {
			return nil, err
		}
		return noContent{}, nil
	})
	a.handle("POST", r+"/backups/prune", 0, func(c *reqCtx) (any, error) {
		var in struct {
			Keep int `json:"keep"`
		}
		if err := decodeBody(c, &in); err != nil {
			return nil, err
		}
		removed, freed, err := m.PruneBackups(in.Keep)
		if err != nil {
			return nil, err
		}
		return map[string]any{"removed": removed, "freedBytes": freed}, nil
	})

	// ----- world folders (virtual: worlds stay flat on disk) -----
	a.handle("GET", r+"/folders", 0, func(c *reqCtx) (any, error) { return m.FoldersView(), nil })
	readFolder := func(c *reqCtx) (FolderInput, error) {
		var in FolderInput
		if err := decodeBody(c, &in); err != nil {
			return in, err
		}
		if in.Name != nil && (strings.TrimSpace(*in.Name) == "" || len([]rune(strings.TrimSpace(*in.Name))) > 80) {
			return in, validation("name", "A folder name needs 1 to 80 characters")
		}
		return in, nil
	}
	a.handle("POST", r+"/folders", 0, func(c *reqCtx) (any, error) {
		in, err := readFolder(c)
		if err != nil {
			return nil, err
		}
		fo, err := m.CreateFolder(in)
		if err != nil {
			return nil, err
		}
		c.status = 201
		return fo, nil
	})
	a.handle("PATCH", r+"/folders/{id}", 0, func(c *reqCtx) (any, error) {
		in, err := readFolder(c)
		if err != nil {
			return nil, err
		}
		return m.UpdateFolder(c.param("id"), in)
	})
	a.handle("DELETE", r+"/folders/{id}", 0, func(c *reqCtx) (any, error) {
		if err := m.DeleteFolder(c.param("id")); err != nil {
			return nil, err
		}
		return noContent{}, nil
	})
	a.handle("PUT", W+"/folder", 0, func(c *reqCtx) (any, error) {
		var in struct {
			FolderID *string `json:"folderId"`
		}
		if err := decodeBody(c, &in); err != nil {
			return nil, err
		}
		id := ""
		if in.FolderID != nil {
			id = *in.FolderID
		}
		if err := m.MoveWorld(c.param("w"), id); err != nil {
			return nil, err
		}
		return map[string]any{"slug": c.param("w"), "folderId": id}, nil
	})

	// ----- sync & sharing -----
	type bundleBody struct {
		Bundle     json.RawMessage `json:"bundle"`
		Passphrase string          `json:"passphrase"`
		Resolution string          `json:"resolution"`
	}
	resolution := func(s string) (string, error) {
		switch s {
		case "":
			return "newer", nil
		case "newer", "local", "remote", "both":
			return s, nil
		}
		return "", validation("resolution", "Invalid enum value. Expected 'newer' | 'local' | 'remote' | 'both'")
	}
	readBundle := func(c *reqCtx) (*WorldRepo, Bundle, string, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, Bundle{}, "", err
		}
		var in bundleBody
		if err := decodeBody(c, &in); err != nil {
			return nil, Bundle{}, "", err
		}
		res, err := resolution(in.Resolution)
		if err != nil {
			return nil, Bundle{}, "", err
		}
		raw := []byte(in.Bundle)
		if len(raw) > 0 && raw[0] == '"' {
			var s string
			_ = json.Unmarshal(raw, &s)
			raw = []byte(s)
		} else if len(raw) == 0 || raw[0] != '{' {
			return nil, Bundle{}, "", validation("bundle", "Expected string or object")
		}
		b, err := DecodeBundle(raw, in.Passphrase)
		return rp, b, res, err
	}
	isEncrypted := func(slug string) bool {
		st, err := m.EncryptionStatus(slug)
		return err == nil && st["encrypted"] == true
	}
	a.handle("POST", W+"/sync/export", 0, func(c *reqCtx) (any, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		var in struct {
			Spoilers   bool    `json:"spoilers"`
			Passphrase *string `json:"passphrase"`
		}
		if err := decodeBody(c, &in); err != nil {
			return nil, err
		}
		pass := ""
		if in.Passphrase != nil {
			if *in.Passphrase == "" {
				return nil, validation("passphrase", "String must contain at least 1 character(s)")
			}
			pass = *in.Passphrase
		}
		if isEncrypted(c.param("w")) && pass == "" {
			return nil, badRequest("This world is encrypted: sealing the file with a passphrase is required.")
		}
		bundle, err := rp.MakeBundle(m.CurrentSettings().DeviceID, in.Spoilers)
		if err != nil {
			return nil, err
		}
		if in.Spoilers { // what we shared = the base for the next merge
			if err := rp.MarkSynced("bundle:" + bundle.Origin.WorldID); err != nil {
				return nil, err
			}
		}
		text, err := EncodeBundle(bundle, pass)
		if err != nil {
			return nil, err
		}
		suffix := ""
		if !in.Spoilers {
			suffix = "-nospoilers"
		}
		return attachment("application/json", c.param("w")+suffix+".worldloom-bundle", []byte(text)), nil
	})
	a.handle("POST", W+"/sync/preview", big, func(c *reqCtx) (any, error) {
		rp, b, res, err := readBundle(c)
		if err != nil {
			return nil, err
		}
		plan := rp.PlanMerge(b, "bundle:"+b.Origin.WorldID, res).Plan
		return map[string]any{"origin": b.Origin, "includesSpoilers": b.IncludesSpoilers, "items": plan.Items, "counts": plan.Counts, "extras": plan.Extras}, nil
	})
	a.handle("POST", W+"/sync/apply", big, func(c *reqCtx) (any, error) {
		rp, b, res, err := readBundle(c)
		if err != nil {
			return nil, err
		}
		mg := rp.PlanMerge(b, "bundle:"+b.Origin.WorldID, res)
		txID, err := mg.Apply()
		if err != nil {
			return nil, err
		}
		return map[string]any{"plan": mg.Plan, "txId": txID}, nil
	})
	a.handle("POST", W+"/sync/folder", big, func(c *reqCtx) (any, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		var in struct {
			Path       string  `json:"path"`
			Passphrase *string `json:"passphrase"`
			Resolution string  `json:"resolution"`
			Apply      bool    `json:"apply"`
		}
		if err := decodeBody(c, &in); err != nil {
			return nil, err
		}
		if in.Path == "" || len(in.Path) > 1000 {
			return nil, validation("path", "String must contain 1 to 1000 character(s)")
		}
		res, err := resolution(in.Resolution)
		if err != nil {
			return nil, err
		}
		pass := ""
		if in.Passphrase != nil {
			if *in.Passphrase == "" {
				return nil, validation("passphrase", "String must contain at least 1 character(s)")
			}
			pass = *in.Passphrase
		}
		return rp.FolderSync(m.CurrentSettings().DeviceID, FolderSyncOpts{Folder: in.Path, Passphrase: pass, Resolution: res, Apply: in.Apply, Encrypted: isEncrypted(c.param("w"))})
	})
	a.handle("GET", r+"/sync/folder-files", 0, func(c *reqCtx) (any, error) {
		if err := requireMin("path", c.q.Get("path")); err != nil {
			return nil, err
		}
		return ListSyncFiles(c.q.Get("path"))
	})
	a.handle("POST", r+"/sync/join", big, func(c *reqCtx) (any, error) {
		var in struct{ Path, File, Passphrase, Name string }
		if err := decodeBody(c, &in); err != nil {
			return nil, err
		}
		if err := requireMin("path", in.Path); err != nil {
			return nil, err
		}
		if err := requireMin("file", in.File); err != nil {
			return nil, err
		}
		rp, err := m.JoinFromFolder(in.Path, in.File, in.Passphrase, in.Name)
		if err != nil {
			return nil, err
		}
		c.status = 201
		return rp.World(), nil
	})

	// ----- Lorekeeper integration (opt-in, loopback only) -----
	lk := func() *LorekeeperClient { return NewLorekeeperClient(m.CurrentSettings().Integrations.Lorekeeper) }
	lkPublic := func() any { return a.publicSettings()["integrations"].(map[string]any)["lorekeeper"] }
	a.handle("GET", r+"/integrations/lorekeeper", 0, func(c *reqCtx) (any, error) { return lkPublic(), nil })
	a.handle("PUT", r+"/integrations/lorekeeper", 0, func(c *reqCtx) (any, error) {
		var in struct {
			Enabled *bool   `json:"enabled"`
			BaseURL *string `json:"baseUrl"`
			Token   *string `json:"token"`
		}
		if err := decodeBody(c, &in); err != nil {
			return nil, err
		}
		if in.Enabled == nil || in.BaseURL == nil || len(*in.BaseURL) > 200 || in.Token != nil && len(*in.Token) > 500 {
			return nil, validation("", "enabled and baseUrl are required")
		}
		if _, err := assertLoopback(*in.BaseURL); err != nil {
			return nil, err
		}
		s := m.CurrentSettings()
		token := s.Integrations.Lorekeeper.Token
		if in.Token != nil {
			token = *in.Token
		}
		s.Integrations.Lorekeeper = LorekeeperConfig{Enabled: *in.Enabled, BaseURL: *in.BaseURL, Token: token}
		if err := m.Settings.Save(s); err != nil {
			return nil, err
		}
		return lkPublic(), nil
	})
	a.handle("POST", r+"/integrations/lorekeeper/test", 0, func(c *reqCtx) (any, error) { return lk().Status() })
	a.handle("GET", r+"/integrations/lorekeeper/search", 0, func(c *reqCtx) (any, error) {
		q := c.q.Get("q")
		if q == "" || len(q) > 200 {
			return nil, validation("q", "String must contain 1 to 200 character(s)")
		}
		return lk().Search(q, 20)
	})
	a.handle("POST", W+"/integrations/lorekeeper/sync", 0, func(c *reqCtx) (any, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		var in struct {
			Mode   string `json:"mode"`
			DryRun bool   `json:"dryRun"`
		}
		if err := decodeBody(c, &in); err != nil {
			return nil, err
		}
		if in.Mode == "" {
			in.Mode = "max"
		}
		if in.Mode != "max" && in.Mode != "follow" {
			return nil, validation("mode", "Invalid enum value. Expected 'max' | 'follow'")
		}
		if !m.CurrentSettings().Integrations.Lorekeeper.Enabled {
			return nil, badRequest("The Lorekeeper integration is turned off.")
		}
		client := lk()
		report := []map[string]any{}
		updates := map[string]float64{}
		w := rp.World()
		for _, s := range w.Sources {
			if s.Link == nil || s.Link.App != "lorekeeper" {
				continue
			}
			from, hasFrom := w.Progress.Sources[s.ID]
			item := map[string]any{"sourceId": s.ID, "name": s.Name}
			if hasFrom {
				item["from"] = from
			}
			e, err := client.Entry(s.Link.EntryID)
			if err != nil {
				var ae *APIError
				if errors.As(err, &ae) && ae.Code == "lorekeeper_unreachable" {
					return nil, err // stop early: nothing else will work either
				}
				entry := s.Link.Title
				if entry == "" {
					entry = s.Link.EntryID
				}
				item["entry"], item["action"], item["message"] = entry, "error", err.Error()
				report = append(report, item)
				continue
			}
			item["entry"] = e.Title
			n := progressOf(e, s.Link.Field)
			if n == nil {
				item["action"], item["message"] = "no-progress", "Lorekeeper has no progress number for this entry"
				report = append(report, item)
				continue
			}
			to := *n
			if in.Mode == "max" && hasFrom {
				to = math.Max(from, *n)
			}
			action := "unchanged"
			switch {
			case !hasFrom || to > from:
				action = "raised"
			case to < from:
				action = "lowered"
			}
			if action != "unchanged" {
				updates[s.ID] = to
			}
			item["to"], item["action"] = to, action
			report = append(report, item)
		}
		if !in.DryRun && len(updates) > 0 {
			if _, err := rp.UpdateWorld(func(w *shared.World) error {
				for k, v := range updates {
					w.Progress.Sources[k] = v
				}
				return nil
			}); err != nil {
				return nil, err
			}
		}
		return map[string]any{"applied": !in.DryRun, "report": report}, nil
	})

	// ----- encryption -----
	type passBody struct {
		Passphrase    string  `json:"passphrase"`
		NewPassphrase string  `json:"newPassphrase"`
		Label         *string `json:"label"`
		PurgeBackups  *bool   `json:"purgeBackups"`
	}
	readPass := func(c *reqCtx) (passBody, error) {
		var in passBody
		if err := decodeBody(c, &in); err != nil {
			return in, err
		}
		if in.Passphrase == "" || len(in.Passphrase) > 1024 {
			return in, validation("passphrase", "String must contain 1 to 1024 character(s)")
		}
		return in, nil
	}
	a.handle("GET", W+"/encryption", 0, func(c *reqCtx) (any, error) { return m.EncryptionStatus(c.param("w")) })
	a.handle("POST", W+"/unlock", 0, func(c *reqCtx) (any, error) {
		in, err := readPass(c)
		if err != nil {
			return nil, err
		}
		rp, err := m.Unlock(c.param("w"), in.Passphrase)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "name": rp.World().Name}, nil
	})
	a.handle("POST", W+"/lock", 0, func(c *reqCtx) (any, error) {
		if err := m.Lock(c.param("w")); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	})
	a.handle("POST", W+"/encryption/enable", 0, func(c *reqCtx) (any, error) {
		in, err := readPass(c)
		if err != nil {
			return nil, err
		}
		label := ""
		if in.Label != nil {
			if len(*in.Label) > 80 {
				return nil, validation("label", "String must contain at most 80 character(s)")
			}
			label = *in.Label
		}
		return m.EnableEncryption(c.param("w"), in.Passphrase, label, in.PurgeBackups == nil || *in.PurgeBackups)
	})
	a.handle("POST", W+"/encryption/disable", 0, func(c *reqCtx) (any, error) {
		in, err := readPass(c)
		if err != nil {
			return nil, err
		}
		return m.DisableEncryption(c.param("w"), in.Passphrase)
	})
	a.handle("POST", W+"/encryption/change", 0, func(c *reqCtx) (any, error) {
		in, err := readPass(c)
		if err != nil {
			return nil, err
		}
		if in.NewPassphrase == "" || len(in.NewPassphrase) > 1024 {
			return nil, validation("newPassphrase", "String must contain 1 to 1024 character(s)")
		}
		if err := m.ChangePassphrase(c.param("w"), in.Passphrase, in.NewPassphrase); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	})

	// ----- starter worlds & type packs -----
	a.handle("GET", r+"/starter-worlds", 0, func(c *reqCtx) (any, error) { return m.Starters(), nil })
	a.handle("POST", r+"/starter-worlds/{id}/install", 0, func(c *reqCtx) (any, error) {
		rp, err := m.InstallStarter(c.param("id"))
		if err != nil {
			return nil, err
		}
		c.status = 201
		return rp.World(), nil
	})
	a.handle("GET", r+"/type-packs", 0, func(c *reqCtx) (any, error) {
		out := []map[string]any{}
		for _, id := range BuiltinPackIDs() {
			p := BuiltinPacks[id]
			out = append(out, map[string]any{"id": id, "name": p.Name, "description": p.Description, "types": len(p.Types)})
		}
		return out, nil
	})
	a.handle("GET", r+"/type-packs/{id}", 0, func(c *reqCtx) (any, error) {
		p, ok := BuiltinPacks[c.param("id")]
		if !ok {
			return nil, notFound("type pack")
		}
		return p, nil
	})
	a.handle("GET", W+"/type-pack/export", 0, func(c *reqCtx) (any, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		p := shared.TypePack{Name: rp.World().Name + " types", Description: "Exported from Worldloom", Types: rp.Types()}
		p.Normalize()
		return p, nil
	})
	a.handle("POST", W+"/type-pack/import", 0, func(c *reqCtx) (any, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		var in struct {
			Pack json.RawMessage `json:"pack"`
			Mode string          `json:"mode"`
		}
		if err := decodeBody(c, &in); err != nil {
			return nil, err
		}
		if in.Mode == "" {
			in.Mode = "add"
		}
		if in.Mode != "add" && in.Mode != "overwrite" && in.Mode != "replace" {
			return nil, validation("mode", "Invalid enum value. Expected 'add' | 'overwrite' | 'replace'")
		}
		pack, err := shared.Decode[shared.TypePack](in.Pack)
		if err != nil {
			return nil, validation("pack", err.Error())
		}
		cur := rp.Types()
		have := map[string]bool{}
		for _, t := range cur {
			have[t.Slug] = true
		}
		added, updated, skipped := []string{}, []string{}, []string{}
		next := cur
		if in.Mode == "replace" {
			next = nil
		}
		for _, t := range pack.Types {
			switch {
			case in.Mode == "replace" || !have[t.Slug]:
				next = append(next, t)
				added = append(added, t.Slug)
			case in.Mode == "overwrite":
				for i := range next {
					if next[i].Slug == t.Slug {
						next[i] = t
					}
				}
				updated = append(updated, t.Slug)
			default:
				skipped = append(skipped, t.Slug)
			}
		}
		if err := typesStillUsed(rp, next); err != nil {
			return nil, err
		}
		if err := rp.SetTypes(next); err != nil {
			return nil, err
		}
		return map[string]any{"added": added, "updated": updated, "skipped": skipped}, nil
	})

	// ----- entity types, continuities, sources, arcs -----
	a.handle("GET", W+"/entity-types", 0, func(c *reqCtx) (any, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		return rp.Types(), nil
	})
	a.handle("PUT", W+"/entity-types", 0, func(c *reqCtx) (any, error) {
		var types []shared.EntityType
		if err := decodeBody(c, &types); err != nil {
			return nil, err
		}
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		if err := typesStillUsed(rp, types); err != nil {
			return nil, err
		}
		if err := rp.SetTypes(types); err != nil {
			return nil, err
		}
		return rp.Types(), nil
	})
	for _, key := range []string{"continuities", "sources", "arcs"} {
		key := key
		pick := func(w shared.World) any {
			switch key {
			case "continuities":
				return w.Continuities
			case "sources":
				return w.Sources
			}
			return w.Arcs
		}
		a.handle("GET", W+"/"+key, 0, func(c *reqCtx) (any, error) {
			rp, q, err := a.repoMode(c)
			if err != nil {
				return nil, err
			}
			return pick(rp.WorldView(a.viewerOf(rp, q))), nil
		})
		a.handle("PUT", W+"/"+key, 0, func(c *reqCtx) (any, error) {
			var raw []json.RawMessage
			if err := decodeBody(c, &raw); err != nil {
				return nil, err
			}
			seen := map[string]bool{}
			for _, item := range raw {
				var x struct {
					ID string `json:"id"`
				}
				_ = json.Unmarshal(item, &x)
				if seen[x.ID] {
					return nil, badRequest("duplicate ids")
				}
				seen[x.ID] = true
			}
			rp, err := a.repo(c)
			if err != nil {
				return nil, err
			}
			body, _ := json.Marshal(raw)
			w, err := rp.SetCanon(key, body)
			if err != nil {
				return nil, err
			}
			return pick(w), nil
		})
	}

	// ----- progress / spoilers -----
	a.handle("GET", W+"/progress", 0, func(c *reqCtx) (any, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		return rp.World().Progress, nil
	})
	a.handle("PUT", W+"/progress", 0, func(c *reqCtx) (any, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		var in struct {
			Sources       map[string]float64 `json:"sources"`
			ArcCheckpoint json.RawMessage    `json:"arcCheckpoint"`
			ShowAll       *bool              `json:"showAll"`
			ImpliedFloor  *string            `json:"impliedFloor"`
		}
		if err := decodeBody(c, &in); err != nil {
			return nil, err
		}
		if in.ImpliedFloor != nil && *in.ImpliedFloor != "conservative" && *in.ImpliedFloor != "full" {
			return nil, validation("impliedFloor", "Invalid enum value. Expected 'conservative' | 'full'")
		}
		var cp *string
		if len(in.ArcCheckpoint) > 0 && string(in.ArcCheckpoint) != "null" {
			var s string
			if json.Unmarshal(in.ArcCheckpoint, &s) != nil || !shared.IsSlug(s) {
				return nil, validation("arcCheckpoint", "Invalid id")
			}
			cp = &s
		}
		w, err := rp.UpdateWorld(func(w *shared.World) error {
			for k, v := range in.Sources {
				w.Progress.Sources[k] = v
			}
			if cp != nil {
				w.Progress.ArcCheckpoint = *cp
			} else if string(in.ArcCheckpoint) == "null" {
				w.Progress.ArcCheckpoint = ""
			}
			if in.ShowAll != nil {
				w.Progress.ShowAll = *in.ShowAll
			}
			if in.ImpliedFloor != nil {
				w.Progress.ImpliedFloor = *in.ImpliedFloor
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		return w.Progress, nil
	})
	a.handle("POST", W+"/progress/reveal", 0, func(c *reqCtx) (any, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		var in struct {
			Key         *string `json:"key"`
			Undo, Clear bool
		}
		if err := decodeBody(c, &in); err != nil {
			return nil, err
		}
		if in.Key != nil && *in.Key == "" {
			return nil, validation("key", "String must contain at least 1 character(s)")
		}
		if in.Key == nil && !in.Clear {
			return nil, badRequest("key or clear required")
		}
		w, err := rp.UpdateWorld(func(w *shared.World) error {
			var out []string
			switch {
			case in.Clear:
				out = []string{}
			case in.Undo:
				out = []string{}
				for _, k := range w.Progress.Revealed {
					if k != *in.Key {
						out = append(out, k)
					}
				}
			default:
				out = w.Progress.Revealed
				if !shared.Contains(out, *in.Key) {
					out = append(out, *in.Key)
				}
			}
			w.Progress.Revealed = out
			return nil
		})
		if err != nil {
			return nil, err
		}
		return w.Progress, nil
	})

	// ----- pages -----
	a.handle("GET", W+"/pages", 0, func(c *reqCtx) (any, error) {
		rp, q, err := a.repoMode(c)
		if err != nil {
			return nil, err
		}
		off, err := intQuery(c, "offset", 0, math.MaxInt32)
		if err != nil {
			return nil, err
		}
		lim, err := intQuery(c, "limit", 1, 1000)
		if err != nil {
			return nil, err
		}
		return rp.List(a.viewerOf(rp, q), ListFilter{Type: c.q.Get("type"), Tag: c.q.Get("tag"), Category: c.q.Get("category"), Status: c.q.Get("status"),
			Sort: c.q.Get("sort"), Order: c.q.Get("order"), Cont: q.Cont, Offset: off, Limit: lim}), nil
	})
	a.handle("POST", W+"/pages", 0, func(c *reqCtx) (any, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		t := c.q.Get("template")
		if c.q.Has("template") && t != "0" && t != "1" {
			return nil, validation("template", "Invalid enum value. Expected '0' | '1'")
		}
		var in PageInput
		if err := decodeBody(c, &in); err != nil {
			return nil, err
		}
		if in.Type == nil {
			return nil, validation("type", "Required")
		}
		if in.Title == nil || *in.Title == "" {
			return nil, validation("title", "String must contain at least 1 character(s)")
		}
		p, err := rp.Create(in, t == "1")
		if err != nil {
			return nil, err
		}
		c.status = 201
		return p, nil
	})
	a.handle("POST", W+"/pages/bulk", 0, func(c *reqCtx) (any, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		var in struct {
			Op  string   `json:"op"`
			IDs []string `json:"ids"`
		}
		if err := decodeBody(c, &in); err != nil {
			return nil, err
		}
		if in.Op != "delete" || len(in.IDs) < 1 || len(in.IDs) > 1000 {
			return nil, validation("", `op must be "delete" with 1 to 1000 ids`)
		}
		txID, err := rp.BulkDelete(in.IDs)
		if err != nil {
			return nil, err
		}
		return map[string]any{"txId": txID}, nil
	})
	a.handle("GET", W+"/pages/{ref}", 0, func(c *reqCtx) (any, error) {
		rp, q, err := a.repoMode(c)
		if err != nil {
			return nil, err
		}
		return rp.View(c.param("ref"), a.viewerOf(rp, q), q.Cont, q.HasCont)
	})
	a.handle("GET", W+"/pages/{ref}/compare", 0, func(c *reqCtx) (any, error) {
		rp, q, err := a.repoMode(c)
		if err != nil {
			return nil, err
		}
		if !c.q.Has("a") || !c.q.Has("b") {
			return nil, validation("a", "Required")
		}
		return rp.Compare(c.param("ref"), a.viewerOf(rp, q), c.q.Get("a"), c.q.Get("b"))
	})
	a.handle("GET", W+"/pages/{ref}/raw", 0, func(c *reqCtx) (any, error) {
		rp, q, err := a.repoMode(c)
		if err != nil {
			return nil, err
		}
		if err := authorOnly(q); err != nil {
			return nil, err
		}
		return rp.Raw(c.param("ref"))
	})
	a.handle("PATCH", W+"/pages/{ref}", 0, func(c *reqCtx) (any, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		cur, err := rp.Raw(c.param("ref"))
		if err != nil {
			return nil, err
		}
		var in PageInput
		if err := decodeBody(c, &in); err != nil {
			return nil, err
		}
		return rp.Patch(cur.ID, in, "")
	})
	a.handle("DELETE", W+"/pages/{ref}", 0, func(c *reqCtx) (any, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		cur, err := rp.Raw(c.param("ref"))
		if err != nil {
			return nil, err
		}
		txID, err := rp.DeleteWithTx(cur.ID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"txId": txID}, nil
	})
	a.handle("POST", W+"/pages/{ref}/rename", 0, func(c *reqCtx) (any, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		cur, err := rp.Raw(c.param("ref"))
		if err != nil {
			return nil, err
		}
		var in struct{ Title, Links string }
		if err := decodeBody(c, &in); err != nil {
			return nil, err
		}
		if err := requireMin("title", in.Title); err != nil {
			return nil, err
		}
		if in.Links != "" && in.Links != "rewrite" && in.Links != "redirect" && in.Links != "none" {
			return nil, validation("links", "Invalid enum value. Expected 'rewrite' | 'redirect' | 'none'")
		}
		return rp.Rename(cur.ID, in.Title, in.Links)
	})
	a.handle("POST", W+"/tx/{id}/undo", 0, func(c *reqCtx) (any, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		n, err := rp.UndoTx(c.param("id"))
		if err != nil {
			return nil, err
		}
		return map[string]any{"restoredFiles": n}, nil
	})
	a.handle("POST", W+"/render", 0, func(c *reqCtx) (any, error) {
		q, err := parseMode(c)
		if err != nil {
			return nil, err
		}
		if err := authorOnly(q); err != nil {
			return nil, err
		}
		var in struct {
			Body       *string `json:"body"`
			PageID     string  `json:"pageId"`
			Continuity string  `json:"continuity"`
		}
		if err := decodeBody(c, &in); err != nil {
			return nil, err
		}
		if in.Body == nil || len(*in.Body) > 2_000_000 {
			return nil, validation("body", "Required (at most 2,000,000 characters)")
		}
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		return rp.Preview(*in.Body, in.PageID, in.Continuity), nil
	})

	// ----- search / links / categories -----
	a.handle("GET", W+"/search", 0, func(c *reqCtx) (any, error) {
		rp, q, err := a.repoMode(c)
		if err != nil {
			return nil, err
		}
		if !c.q.Has("q") || len(c.q.Get("q")) > 200 {
			return nil, validation("q", "Required (at most 200 characters)")
		}
		lim, err := intQuery(c, "limit", 1, 100)
		if err != nil {
			return nil, err
		}
		return rp.SearchPages(c.q.Get("q"), a.viewerOf(rp, q), lim), nil
	})
	a.handle("GET", W+"/suggest", 0, func(c *reqCtx) (any, error) {
		rp, q, err := a.repoMode(c)
		if err != nil {
			return nil, err
		}
		if !c.q.Has("q") || len(c.q.Get("q")) > 100 {
			return nil, validation("q", "Required (at most 100 characters)")
		}
		return rp.Suggest(c.q.Get("q"), a.viewerOf(rp, q), 0), nil
	})
	a.handle("GET", W+"/backlinks/{ref}", 0, func(c *reqCtx) (any, error) {
		rp, q, err := a.repoMode(c)
		if err != nil {
			return nil, err
		}
		return rp.Backlinks(c.param("ref"), a.viewerOf(rp, q))
	})
	a.handle("GET", W+"/relations", 0, func(c *reqCtx) (any, error) {
		rp, q, err := a.repoMode(c)
		if err != nil {
			return nil, err
		}
		return rp.Relations(a.viewerOf(rp, q), q.Cont), nil
	})
	a.handle("GET", W+"/relations/explicit", 0, func(c *reqCtx) (any, error) {
		rp, q, err := a.repoMode(c)
		if err != nil {
			return nil, err
		}
		if err := authorOnly(q); err != nil {
			return nil, err
		}
		return rp.ExplicitRelations(), nil
	})
	a.handle("PUT", W+"/relations/explicit", 0, func(c *reqCtx) (any, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		var raw json.RawMessage
		if err := decodeBody(c, &raw); err != nil {
			return nil, err
		}
		f, err := shared.Decode[shared.RelationsFile]([]byte(`{"relations":` + string(raw) + `}`))
		if err != nil {
			return nil, validation("", err.Error())
		}
		return rp.SetRelations(f.Relations)
	})
	a.handle("GET", W+"/card/{ref}", 0, func(c *reqCtx) (any, error) {
		rp, q, err := a.repoMode(c)
		if err != nil {
			return nil, err
		}
		return rp.Card(c.param("ref"), a.viewerOf(rp, q), q.Cont)
	})

	// ----- visual tools -----
	a.handle("GET", W+"/graph", 0, func(c *reqCtx) (any, error) {
		rp, q, err := a.repoMode(c)
		if err != nil {
			return nil, err
		}
		hops, err := intQuery(c, "hops", 1, 6)
		if err != nil {
			return nil, err
		}
		return rp.Graph(a.viewerOf(rp, q), GraphOpts{Cont: q.Cont, Types: csvList(c.q.Get("types")), Kinds: csvList(c.q.Get("kinds")), Focus: c.q.Get("focus"), Hops: hops, Arc: c.q.Get("arc")}), nil
	})
	a.handle("GET", W+"/tree", 0, func(c *reqCtx) (any, error) {
		rp, q, err := a.repoMode(c)
		if err != nil {
			return nil, err
		}
		par := c.q.Get("parent")
		if c.q.Has("parent") && par != "from" && par != "to" {
			return nil, validation("parent", "Invalid enum value. Expected 'from' | 'to'")
		}
		o := TreeOpts{Cont: q.Cont, Type: c.q.Get("type"), Field: c.q.Get("field"), Kind: c.q.Get("kind"), Parent: par, Root: c.q.Get("root")}
		if o.Field == "" && o.Kind == "" {
			return nil, badRequest("field or kind is required")
		}
		return rp.Tree(a.viewerOf(rp, q), o), nil
	})
	a.handle("GET", W+"/timeline", 0, func(c *reqCtx) (any, error) {
		rp, q, err := a.repoMode(c)
		if err != nil {
			return nil, err
		}
		return rp.Timeline(a.viewerOf(rp, q), TimelineQuery{Cont: q.Cont, Arc: c.q.Get("arc"), Page: c.q.Get("page")}), nil
	})
	a.handle("GET", W+"/timeline/events", 0, func(c *reqCtx) (any, error) {
		rp, q, err := a.repoMode(c)
		if err != nil {
			return nil, err
		}
		if err := authorOnly(q); err != nil {
			return nil, err
		}
		return rp.TimelineEvents(), nil
	})
	a.handle("PUT", W+"/timeline/events", 0, func(c *reqCtx) (any, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		var raw json.RawMessage
		if err := decodeBody(c, &raw); err != nil {
			return nil, err
		}
		f, err := shared.Decode[shared.TimelineFile]([]byte(`{"events":` + string(raw) + `}`))
		if err != nil {
			return nil, validation("", err.Error())
		}
		return rp.SetTimeline(f.Events)
	})
	a.handle("GET", W+"/tiers", 0, func(c *reqCtx) (any, error) {
		rp, q, err := a.repoMode(c)
		if err != nil {
			return nil, err
		}
		return rp.TierSystems(a.viewerOf(rp, q)), nil
	})
	a.handle("GET", W+"/tiers/{sid}/ladder", 0, func(c *reqCtx) (any, error) {
		rp, q, err := a.repoMode(c)
		if err != nil {
			return nil, err
		}
		return rp.Ladder(a.viewerOf(rp, q), c.param("sid"), q.Cont, c.q.Get("arc"))
	})
	a.handle("GET", W+"/compare", 0, func(c *reqCtx) (any, error) {
		rp, q, err := a.repoMode(c)
		if err != nil {
			return nil, err
		}
		if err := requireMin("ids", c.q.Get("ids")); err != nil {
			return nil, err
		}
		return rp.CompareMany(a.viewerOf(rp, q), csvList(c.q.Get("ids")), q.Cont), nil
	})
	a.handle("GET", W+"/boards", 0, func(c *reqCtx) (any, error) {
		rp, q, err := a.repoMode(c)
		if err != nil {
			return nil, err
		}
		return rp.ListBoards(a.viewerOf(rp, q)), nil
	})
	a.handle("GET", W+"/boards/{bid}", 0, func(c *reqCtx) (any, error) {
		rp, q, err := a.repoMode(c)
		if err != nil {
			return nil, err
		}
		b, err := rp.ReadBoard(c.param("bid"))
		if err != nil {
			return nil, err
		}
		return rp.BoardView(b, a.viewerOf(rp, q)), nil
	})
	a.handle("PUT", W+"/boards/{bid}", 0, func(c *reqCtx) (any, error) {
		rp, q, err := a.repoMode(c)
		if err != nil {
			return nil, err
		}
		var b shared.Board
		if err := decodeBody(c, &b); err != nil {
			return nil, err
		}
		b.ID = c.param("bid")
		v := a.viewerOf(rp, q)
		saved, err := rp.SaveBoard(b, v)
		if err != nil {
			return nil, err
		}
		return rp.BoardView(saved, v), nil
	})
	a.handle("DELETE", W+"/boards/{bid}", 0, func(c *reqCtx) (any, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		if err := rp.DeleteBoard(c.param("bid")); err != nil {
			return nil, err
		}
		return noContent{}, nil
	})

	// ----- export / import -----
	a.handle("GET", W+"/export/{format}", 0, func(c *reqCtx) (any, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		for _, k := range []string{"spoilers", "player"} {
			if v := c.q.Get(k); c.q.Has(k) && v != "0" && v != "1" {
				return nil, validation(k, "Invalid enum value. Expected '0' | '1'")
			}
		}
		o := ExportOpts{Spoilers: c.q.Get("spoilers") == "1", Player: c.q.Get("player") == "1"}
		slug := c.param("w")
		switch c.param("format") {
		case "json":
			return attachment("application/json", slug+"-backup.json", []byte(jsonIndent(rp.ExportJSON(o), "  "))), nil
		case "markdown":
			return attachment("application/zip", slug+"-vault.zip", rp.ExportMarkdownZip(o)), nil
		case "csv":
			t := c.q.Get("type")
			if t == "" {
				return nil, badRequest("type is required")
			}
			text, err := rp.ExportCSV(o, t)
			if err != nil {
				return nil, err
			}
			return attachment("text/csv; charset=utf-8", slug+"-"+t+".csv", []byte(text)), nil
		case "html":
			if pg := c.q.Get("page"); pg != "" {
				text, err := rp.ExportHTMLPage(o, pg)
				if err != nil {
					return nil, err
				}
				return attachment("text/html; charset=utf-8", slug+"-"+pg+".html", []byte(text)), nil
			}
			return attachment("text/html; charset=utf-8", slug+".html", []byte(rp.ExportHTMLWorld(o))), nil
		case "site":
			return attachment("application/zip", slug+"-site.zip", rp.ExportSiteZip(o)), nil
		}
		return nil, badRequest("unknown export format")
	})
	type importBody struct {
		Format string   `json:"format"`
		Files  []MDFile `json:"files"`
		Type   string   `json:"type"`
		Mode   string   `json:"mode"`
	}
	parseImport := func(c *reqCtx) (*WorldRepo, []ImportItem, string, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, nil, "", err
		}
		var in importBody
		if err := decodeBody(c, &in); err != nil {
			return nil, nil, "", err
		}
		if in.Format != "markdown" && in.Format != "csv" {
			return nil, nil, "", validation("format", "Invalid enum value. Expected 'markdown' | 'csv'")
		}
		if len(in.Files) < 1 || len(in.Files) > 5000 {
			return nil, nil, "", validation("files", "Array must contain 1 to 5000 element(s)")
		}
		for _, f := range in.Files {
			if len(f.Path) > 500 || len(f.Text) > 5_000_000 {
				return nil, nil, "", validation("files", "file too large")
			}
		}
		if in.Mode == "" {
			in.Mode = "skip"
		}
		if in.Mode != "skip" && in.Mode != "overwrite" && in.Mode != "rename" {
			return nil, nil, "", validation("mode", "Invalid enum value. Expected 'skip' | 'overwrite' | 'rename'")
		}
		var items []ImportItem
		if in.Format == "csv" {
			items, err = ParseCsvImport(in.Files[0].Text, rp.Types(), in.Type)
			if err != nil {
				return nil, nil, "", err
			}
		} else {
			items = ParseMarkdownFiles(in.Files, rp.Types(), in.Type)
		}
		return rp, items, in.Mode, nil
	}
	a.handle("POST", W+"/import/preview", 64<<20, func(c *reqCtx) (any, error) {
		rp, items, mode, err := parseImport(c)
		if err != nil {
			return nil, err
		}
		plan := rp.PlanImport(items, mode)
		counts := map[string]int{"create": 0, "overwrite": 0, "rename": 0, "skip": 0}
		out := []map[string]any{}
		for i, it := range plan {
			counts[it.Action]++
			if i < 500 {
				out = append(out, map[string]any{"title": it.Title, "type": it.Type, "action": it.Action, "source": it.Source, "warnings": it.Warnings})
			}
		}
		return map[string]any{"counts": counts, "items": out}, nil
	})
	a.handle("POST", W+"/import/commit", 64<<20, func(c *reqCtx) (any, error) {
		rp, items, mode, err := parseImport(c)
		if err != nil {
			return nil, err
		}
		return rp.CommitImport(items, mode)
	})
	a.handle("POST", W+"/import/fandom", 128<<20, func(c *reqCtx) (any, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		var in FandomInput
		if err := decodeBody(c, &in); err != nil {
			return nil, err
		}
		return rp.FandomImport(in)
	})
	a.handle("POST", r+"/import/backup", big, func(c *reqCtx) (any, error) {
		var in struct {
			Backup json.RawMessage `json:"backup"`
			Name   string          `json:"name"`
		}
		if err := decodeBody(c, &in); err != nil {
			return nil, err
		}
		rp, err := m.ImportBackup(in.Backup, in.Name)
		if err != nil {
			return nil, err
		}
		c.status = 201
		return rp.World(), nil
	})
	a.handle("GET", W+"/categories", 0, func(c *reqCtx) (any, error) {
		rp, q, err := a.repoMode(c)
		if err != nil {
			return nil, err
		}
		return rp.Categories(a.viewerOf(rp, q)), nil
	})
	a.handle("GET", W+"/health-report", 0, func(c *reqCtx) (any, error) {
		q, err := parseMode(c)
		if err != nil {
			return nil, err
		}
		if err := authorOnly(q); err != nil {
			return nil, err
		}
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		return rp.Health(), nil
	})

	// ----- history -----
	a.handle("GET", W+"/history/{ref}", 0, func(c *reqCtx) (any, error) {
		rp, q, err := a.repoMode(c)
		if err != nil {
			return nil, err
		}
		cur, err := rp.Raw(c.param("ref"))
		if err != nil {
			return nil, err
		}
		if err := authorOnly(q); err != nil {
			return nil, err
		}
		return rp.History(cur.ID)
	})
	a.handle("GET", W+"/history/{ref}/diff", 0, func(c *reqCtx) (any, error) {
		rp, q, err := a.repoMode(c)
		if err != nil {
			return nil, err
		}
		cur, err := rp.Raw(c.param("ref"))
		if err != nil {
			return nil, err
		}
		if !c.q.Has("from") {
			return nil, validation("from", "Required")
		}
		if err := authorOnly(q); err != nil {
			return nil, err
		}
		to := c.q.Get("to")
		if !c.q.Has("to") {
			to = "current"
		}
		return rp.Diff(cur.ID, c.q.Get("from"), to)
	})
	a.handle("POST", W+"/history/{ref}/restore", 0, func(c *reqCtx) (any, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		cur, err := rp.Raw(c.param("ref"))
		if err != nil {
			return nil, err
		}
		var in struct {
			TS *string `json:"ts"`
		}
		if err := decodeBody(c, &in); err != nil {
			return nil, err
		}
		if in.TS == nil {
			return nil, validation("ts", "Required")
		}
		return rp.Restore(cur.ID, *in.TS)
	})
	a.handle("POST", W+"/history/{ref}/snapshot", 0, func(c *reqCtx) (any, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		cur, err := rp.Raw(c.param("ref"))
		if err != nil {
			return nil, err
		}
		var in struct{ Name string }
		if err := decodeBody(c, &in); err != nil {
			return nil, err
		}
		if err := requireMin("name", in.Name); err != nil {
			return nil, err
		}
		if err := rp.Snapshot(cur.ID, in.Name); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	})

	// ----- assets -----
	a.handle("POST", W+"/assets", MaxAssetBytes+1024, func(c *reqCtx) (any, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		ct, _, _ := mime.ParseMediaType(c.r.Header.Get("Content-Type"))
		switch ct {
		case "image/png", "image/jpeg", "image/gif", "image/webp", "image/svg+xml", "application/octet-stream":
		default:
			return nil, badRequest("send the file as the raw request body with an image content-type")
		}
		data, err := io.ReadAll(c.r.Body)
		if err != nil {
			return nil, err
		}
		file, n, err := storeAsset(filepath.Join(rp.Dir, "assets"), data, c.r.Header.Get("Content-Type"), rp.Codec())
		if err != nil {
			return nil, err
		}
		c.status = 201
		return map[string]any{"file": file, "bytes": n}, nil
	})
	a.handle("GET", W+"/assets/{name}", 0, func(c *reqCtx) (any, error) {
		rp, err := a.repo(c)
		if err != nil {
			return nil, err
		}
		data, typ, err := readAsset(filepath.Join(rp.Dir, "assets"), c.param("name"), rp.Codec())
		if err != nil {
			return nil, err
		}
		return &rawBody{contentType: typ, data: data, headers: map[string]string{
			"Content-Security-Policy": "default-src 'none'; style-src 'unsafe-inline'; sandbox", "Cache-Control": "private, max-age=31536000, immutable"}}, nil
	})

	// ----- live events: SSE (browser) and long-poll (desktop shell) -----
	a.handle("GET", r+"/events", 0, func(c *reqCtx) (any, error) {
		w := c.w
		fl, _ := w.(http.Flusher)
		h := w.Header()
		h.Set("Content-Type", "text/event-stream")
		h.Set("Cache-Control", "no-store")
		h.Set("Connection", "keep-alive")
		w.WriteHeader(200)
		_, _ = io.WriteString(w, ": ok\n\n")
		if fl != nil {
			fl.Flush()
		}
		ch := make(chan map[string]any, 64)
		unsub := m.Subscribe(func(e map[string]any) {
			select {
			case ch <- e:
			default: // a stalled client drops events rather than blocking the server
			}
		})
		defer unsub()
		ping := time.NewTicker(25 * time.Second)
		defer ping.Stop()
		for {
			select {
			case <-c.r.Context().Done():
				return streamed{}, nil
			case e := <-ch:
				_, _ = io.WriteString(w, "data: "+jsonCompact(e)+"\n\n")
			case <-ping.C:
				_, _ = io.WriteString(w, ": ping\n\n")
			}
			if fl != nil {
				fl.Flush()
			}
		}
	})
	a.handle("GET", r+"/events/poll", 0, func(c *reqCtx) (any, error) {
		since, err := intQuery(c, "since", 0, math.MaxInt32)
		if err != nil {
			return nil, err
		}
		wait, err := intQuery(c, "wait", 0, 60)
		if err != nil {
			return nil, err
		}
		if !c.q.Has("wait") {
			wait = 25
		}
		if !c.q.Has("since") {
			since = -1
		}
		return a.events.poll(c.r, since, time.Duration(wait)*time.Second), nil
	})
}

func (a *App) repoMode(c *reqCtx) (*WorldRepo, modeQ, error) {
	q, err := parseMode(c)
	if err != nil {
		return nil, q, err
	}
	rp, err := a.repo(c)
	if err == nil {
		a.opts.Manager.Touch(c.param("w"))
	}
	return rp, q, err
}

func typesStillUsed(rp *WorldRepo, next []shared.EntityType) error {
	have := map[string]bool{}
	for _, t := range next {
		have[t.Slug] = true
	}
	used := rp.PageTypes()
	var missing []string
	for u := range used {
		if !have[u] {
			missing = append(missing, u)
		}
	}
	if len(missing) > 0 {
		sortStrings(missing)
		return badRequest("entity type %q is still used by pages", missing[0])
	}
	return nil
}

// ---------------------------------------------------------------- event log for long-polling

type eventLog struct {
	mu     sync.Mutex
	cond   *sync.Cond
	seq    int
	buf    []loggedEvent
	maxLen int
}

type loggedEvent struct {
	Seq   int            `json:"seq"`
	Event map[string]any `json:"event"`
}

func newEventLog(n int) *eventLog {
	l := &eventLog{maxLen: n}
	l.cond = sync.NewCond(&l.mu)
	return l
}

func (l *eventLog) add(e map[string]any) {
	l.mu.Lock()
	l.seq++
	l.buf = append(l.buf, loggedEvent{l.seq, e})
	if len(l.buf) > l.maxLen {
		l.buf = l.buf[len(l.buf)-l.maxLen:]
	}
	l.mu.Unlock()
	l.cond.Broadcast()
}

// poll returns events after `since` (waiting up to `wait` for one). since<0 only returns the current cursor.
// reset=true tells the client it missed events (cursor older than the buffer) and should refetch.
func (l *eventLog) poll(r *http.Request, since int, wait time.Duration) map[string]any {
	deadline := time.Now().Add(wait)
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-r.Context().Done():
		case <-time.After(wait):
		case <-done:
			return
		}
		l.cond.Broadcast()
	}()
	l.mu.Lock()
	defer l.mu.Unlock()
	for since >= 0 && l.seq <= since && time.Now().Before(deadline) && r.Context().Err() == nil {
		l.cond.Wait()
	}
	out := map[string]any{"seq": l.seq, "events": []map[string]any{}, "reset": false}
	if since < 0 {
		return out
	}
	if len(l.buf) > 0 && l.buf[0].Seq > since+1 {
		out["reset"] = true
	}
	evs := []map[string]any{}
	for _, e := range l.buf {
		if e.Seq > since {
			evs = append(evs, e.Event)
		}
	}
	out["events"] = evs
	return out
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
