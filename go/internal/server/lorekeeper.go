package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// LorekeeperConfig: optional, user-enabled, read-only bridge to the sibling "Lorekeeper" tracker's local API.
// It is the ONLY outbound request this app can make, and it is restricted to loopback addresses.
type LorekeeperConfig struct {
	Enabled bool   `json:"enabled"`
	BaseURL string `json:"baseUrl"`
	Token   string `json:"token"`
}

var DefaultLorekeeper = LorekeeperConfig{BaseURL: "http://127.0.0.1:4317"}

// assertLoopback accepts only plain-http loopback URLs: no other host, no credentials.
func assertLoopback(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, badRequest("Enter a URL like http://127.0.0.1:4317")
	}
	host := strings.Trim(u.Hostname(), "[]")
	if u.Scheme != "http" || u.User != nil || (host != "127.0.0.1" && host != "localhost" && host != "::1") {
		return nil, badRequest("Only local addresses are allowed (http://127.0.0.1 or http://localhost). Worldloom makes no other network calls.")
	}
	return &url.URL{Scheme: "http", Host: u.Host}, nil
}

type LorekeeperClient struct {
	cfg    LorekeeperConfig
	client *http.Client
}

func NewLorekeeperClient(cfg LorekeeperConfig) *LorekeeperClient {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	tr := &http.Transport{Proxy: nil, DialContext: dialer.DialContext}
	return &LorekeeperClient{cfg: cfg, client: &http.Client{Timeout: 5 * time.Second, Transport: tr,
		CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("redirects are not allowed") }}}
}

func (c *LorekeeperClient) get(path string, out any) error {
	if !c.cfg.Enabled {
		return badRequest("The Lorekeeper integration is turned off.")
	}
	base, err := assertLoopback(c.cfg.BaseURL)
	if err != nil {
		return err
	}
	origin := base.String()
	req, _ := http.NewRequest("GET", origin+"/api/v1"+path, nil)
	req.Header.Set("Authorization", "Bearer "+c.cfg.Token)
	req.Header.Set("Accept", "application/json")
	res, err := c.client.Do(req)
	if err != nil {
		suffix := ""
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			suffix = " Timed out."
		}
		return &APIError{Status: 502, Code: "lorekeeper_unreachable", Message: fmt.Sprintf("Could not reach Lorekeeper at %s. Is it running (its API must be reachable on that address)?%s", origin, suffix)}
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == 401:
		return &APIError{Status: 502, Code: "lorekeeper_unauthorized", Message: "Lorekeeper rejected the token."}
	case res.StatusCode == 404:
		return &APIError{Status: 404, Code: "lorekeeper_not_found", Message: "Not found in Lorekeeper."}
	case res.StatusCode < 200 || res.StatusCode > 299:
		return &APIError{Status: 502, Code: "lorekeeper_error", Message: fmt.Sprintf("Lorekeeper answered %d.", res.StatusCode)}
	}
	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		return incompatible()
	}
	return nil
}

func incompatible() error {
	return &APIError{Status: 502, Code: "lorekeeper_incompatible", Message: "Unexpected response from Lorekeeper (is this the right app/version?)."}
}

// LkEntry is a Lorekeeper entry; unknown fields are kept in Raw.
type LkEntry struct {
	ID           string
	Title        string
	Library      *string
	Status       *string
	TotalUnits   *float64
	Current      map[string]any
	ConsumedUpTo map[string]any
	Raw          map[string]any
}

func toEntry(m map[string]any) (LkEntry, error) {
	id, ok1 := m["id"].(string)
	title, ok2 := m["title"].(string)
	if !ok1 || !ok2 {
		return LkEntry{}, incompatible()
	}
	e := LkEntry{ID: id, Title: title, Raw: m}
	if s, ok := m["library"].(string); ok {
		e.Library = &s
	}
	if s, ok := m["status"].(string); ok {
		e.Status = &s
	}
	if n, ok := m["totalUnits"].(float64); ok {
		e.TotalUnits = &n
	}
	e.Current, _ = m["current"].(map[string]any)
	e.ConsumedUpTo, _ = m["consumedUpTo"].(map[string]any)
	return e, nil
}

func (c *LorekeeperClient) Status() (map[string]any, error) {
	var h map[string]any
	if err := c.get("/health", &h); err != nil {
		return nil, err
	}
	if _, ok := h["ok"].(bool); !ok {
		return nil, incompatible()
	}
	out := map[string]any{"ok": true}
	var meta map[string]any
	if c.get("/meta", &meta) == nil {
		if n, ok := meta["entries"].(float64); ok {
			out["entries"] = n
		}
	}
	return out, nil
}

func (c *LorekeeperClient) Search(q string, limit int) ([]map[string]any, error) {
	var res struct {
		Items []map[string]any `json:"items"`
		Total *float64         `json:"total"`
	}
	if err := c.get(fmt.Sprintf("/entries?q=%s&limit=%d", encodeURIComponent(q), limit), &res); err != nil {
		return nil, err
	}
	if res.Items == nil || res.Total == nil {
		return nil, incompatible()
	}
	out := []map[string]any{}
	for _, it := range res.Items {
		e, err := toEntry(it)
		if err != nil {
			return nil, err
		}
		out = append(out, summarize(e))
	}
	return out, nil
}

func (c *LorekeeperClient) Entry(id string) (LkEntry, error) {
	var m map[string]any
	if err := c.get("/entries/"+encodeURIComponent(id), &m); err != nil {
		return LkEntry{}, err
	}
	return toEntry(m)
}

func numOf(m map[string]any) any {
	if n, ok := m["number"].(float64); ok {
		return n
	}
	return nil
}

func summarize(e LkEntry) map[string]any {
	out := map[string]any{"id": e.ID, "title": e.Title, "status": nil, "totalUnits": nil, "current": numOf(e.Current), "consumedUpTo": numOf(e.ConsumedUpTo)}
	if e.Library != nil {
		out["library"] = *e.Library
	}
	if e.Status != nil {
		out["status"] = *e.Status
	}
	if e.TotalUnits != nil {
		out["totalUnits"] = *e.TotalUnits
	}
	return out
}

// progressOf is the position to use for spoiler progress, or nil when Lorekeeper has no usable number.
func progressOf(e LkEntry, field string) *float64 {
	p := e.Current
	if field == "consumedUpTo" {
		p = e.ConsumedUpTo
	}
	if p != nil && p["kind"] == "complete" && e.TotalUnits != nil {
		v := *e.TotalUnits
		return &v
	}
	if n, ok := p["number"].(float64); ok && n >= 0 {
		return &n
	}
	return nil
}
