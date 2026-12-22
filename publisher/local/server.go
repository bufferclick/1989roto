package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

type plan struct {
	id      string
	a       archive
	base    head
	expiry  time.Time
	changed int
}
type publisher struct {
	host, origin, session string
	gh                    github
	page                  []byte
	mu                    sync.Mutex
	pending               *plan
}

func nonce() string {
	var b [32]byte
	if _, e := rand.Read(b[:]); e != nil {
		panic(e)
	}
	return base64.RawURLEncoding.EncodeToString(b[:])
}
func newPublisher(host string, g github, page []byte) *publisher {
	return &publisher{host: host, origin: "http://" + host, session: nonce(), gh: g, page: page}
}
func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func problem(w http.ResponseWriter, status int, s string) {
	reply(w, status, map[string]string{"error": s})
}
func (p *publisher) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; form-action 'none'; frame-ancestors 'none'; base-uri 'none'")
	if r.Host != p.host {
		problem(w, 403, "Wrong local host.")
		return
	}
	if r.URL.Path == "/" && r.Method == "GET" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(p.page)
		return
	}
	if r.Method != "POST" {
		problem(w, 405, "Method not allowed.")
		return
	}
	if r.Header.Get("Origin") != p.origin || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-1989-Session")), []byte(p.session)) != 1 {
		problem(w, 403, "Open the publisher from its local launcher.")
		return
	}
	if !p.mu.TryLock() {
		problem(w, 409, "An operation is already in progress.")
		return
	}
	defer p.mu.Unlock()
	if p.pending != nil && time.Now().After(p.pending.expiry) {
		p.pending = nil
	}
	ctx := r.Context()
	switch r.URL.Path {
	case "/api/login":
		p.pending = nil
		if e := p.gh.Login(ctx); e != nil {
			problem(w, 403, e.Error())
			return
		}
		reply(w, 200, map[string]string{"status": "GitHub sign-in complete."})
	case "/api/review":
		p.review(ctx, w, r)
	case "/api/publish":
		p.publish(ctx, w, r)
	case "/api/discard":
		p.pending = nil
		reply(w, 200, map[string]bool{"ok": true})
	default:
		problem(w, 404, "Unknown operation.")
	}
}
func (p *publisher) review(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	p.pending = nil
	account := strings.ToLower(strings.TrimSpace(r.Header.Get("X-1989-Account")))
	target := strings.TrimSuffix(strings.TrimSpace(r.Header.Get("X-1989-Repo")), "/")
	if (account != "bufferclick" && account != "bufferclick@github.com") || target != repoURL {
		problem(w, 400, "Enter bufferclick@github.com and https://github.com/bufferclick/1989roto. This publisher cannot write to another repository.")
		return
	}
	if r.Header.Get("Content-Type") != "application/zip" {
		problem(w, 415, "Select a ZIP.")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxZIP))
	if err != nil {
		problem(w, 413, "The ZIP was not received or exceeds 32 MiB.")
		return
	}
	a, err := unpack(body)
	if err != nil {
		problem(w, 400, err.Error())
		return
	}
	h, err := p.gh.Head(ctx)
	if err != nil {
		problem(w, 409, err.Error())
		return
	}
	rows, err := p.gh.Tree(ctx, h.Tree)
	if err != nil {
		problem(w, 409, err.Error())
		return
	}
	if err = labelChanges(a.items, rows); err != nil {
		problem(w, 409, err.Error())
		return
	}
	changed := 0
	for _, f := range a.items {
		if f.Action != "unchanged" {
			changed++
		}
	}
	pl := &plan{id: nonce(), a: a, base: h, expiry: time.Now().Add(10 * time.Minute), changed: changed}
	p.pending = pl
	reply(w, 200, map[string]any{"id": pl.id, "base": h.Commit, "sha256": a.digest, "files": a.items, "bytes": a.total, "changed": changed, "repository": repo, "branch": branch})
}
func (p *publisher) publish(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Content-Type") != "application/json" {
		problem(w, 415, "Expected review confirmation.")
		return
	}
	var input struct {
		ID      string `json:"id"`
		Confirm bool   `json:"confirm"`
	}
	if e := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512)).Decode(&input); e != nil || !input.Confirm || p.pending == nil || subtle.ConstantTimeCompare([]byte(input.ID), []byte(p.pending.id)) != 1 {
		problem(w, 409, "Choose Review files and confirm the current plan first.")
		return
	}
	pl := p.pending
	p.pending = nil
	h, e := p.gh.Head(ctx)
	if e != nil {
		problem(w, 409, e.Error())
		return
	}
	if h != pl.base {
		problem(w, 409, "The repository changed after review. Nothing was pushed. Review again.")
		return
	}
	if pl.changed == 0 {
		reply(w, 200, map[string]any{"created": false, "verified": true, "commit": h.Commit, "url": repoURL + "/commit/" + h.Commit})
		return
	}
	// A double click or a retry cannot replay this plan. GitHub checks expectedHeadOid atomically as well.
	receipt, e := p.gh.Commit(ctx, pl.base.Commit, pl.a.items)
	if e != nil {
		problem(w, 409, e.Error())
		return
	}
	tree, e := p.gh.Tree(ctx, receipt.Tree)
	if e == nil {
		e = verifyPublished(pl.a.items, tree)
	}
	reply(w, 200, map[string]any{"created": true, "verified": e == nil, "commit": receipt.Commit, "url": repoURL + "/commit/" + receipt.Commit, "count": pl.changed})
}
func verifyPublished(files []item, tree []treeEntry) error {
	m := map[string]treeEntry{}
	for _, v := range tree {
		m[v.Path] = v
	}
	for _, f := range files {
		v := m[f.Path]
		if v.Type != "blob" || v.SHA != f.oid {
			return errors.New("commit tree does not match reviewed bytes")
		}
	}
	return nil
}
