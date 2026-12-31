// Package api is the HTTP surface of the PoC: JSON API + static site.
package api

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-leipzig/mightygoto/internal/render"
	"github.com/golang-leipzig/mightygoto/internal/store"
)

type Server struct {
	db  *store.DB
	out string

	mu       sync.Mutex
	sessions map[string]string // token -> user id
	codes    map[string]pendingCode
}

type pendingCode struct {
	Code     string
	Expires  time.Time
	Attempts int
}

func New(db *store.DB, outDir string) *Server {
	return &Server{
		db: db, out: outDir,
		sessions: map[string]string{},
		codes:    map[string]pendingCode{},
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /api/v1/auth/code", s.handleCode)
	mux.HandleFunc("POST /api/v1/auth/verify", s.handleVerify)
	mux.HandleFunc("GET /api/v1/me", s.auth(s.handleMe))
	mux.HandleFunc("GET /api/v1/groups", s.handleGroups)
	mux.HandleFunc("POST /api/v1/groups", s.auth(s.handleGroupCreate))
	mux.HandleFunc("GET /api/v1/groups/{slug}", s.handleGroup)
	mux.HandleFunc("GET /api/v1/groups/{slug}/events", s.handleGroupEvents)
	mux.HandleFunc("POST /api/v1/groups/{slug}/events", s.auth(s.handleEventCreate))
	mux.HandleFunc("GET /api/v1/events/{id}", s.handleEvent)
	mux.HandleFunc("POST /api/v1/events/{id}/publish", s.auth(s.handleEventPublish))
	mux.HandleFunc("PUT /api/v1/events/{id}/rsvp", s.auth(s.handleRSVP))
	mux.HandleFunc("GET /api/v1/events/{id}/feedback", s.handleFeedbackList)
	mux.HandleFunc("POST /api/v1/events/{id}/feedback", s.auth(s.handleFeedbackCreate))
	mux.HandleFunc("POST /api/v1/site/render", s.auth(s.handleRender))
	mux.Handle("GET /", http.FileServer(http.Dir(s.out)))
	return s.logging(mux)
}

func (s *Server) logging(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: 200}
		h.ServeHTTP(sw, r)
		slog.Info("request", "method", r.Method, "path", r.URL.Path,
			"status", sw.status, "ms", time.Since(start).Milliseconds())
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

// --- auth ---

func (s *Server) handleCode(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email string }
	if !readJSON(w, r, &in) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if !strings.Contains(email, "@") {
		fail(w, 422, "invalid_email", "a valid email is required")
		return
	}
	code := fmt.Sprintf("%06d", randInt(1_000_000))
	s.mu.Lock()
	s.codes[email] = pendingCode{Code: code, Expires: time.Now().Add(10 * time.Minute)}
	s.mu.Unlock()
	slog.Info("login code issued (PoC: printed instead of mailed)", "email", email, "code", code)
	writeJSON(w, 202, map[string]any{
		"status":   "sent",
		"dev_code": code, // PoC only: stands in for the email
	})
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string
		Code  string
		TZ    string
	}
	if !readJSON(w, r, &in) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	s.mu.Lock()
	pc, ok := s.codes[email]
	if ok {
		pc.Attempts++
		s.codes[email] = pc
	}
	s.mu.Unlock()
	if !ok || time.Now().After(pc.Expires) || pc.Attempts > 5 || pc.Code != in.Code {
		fail(w, 401, "invalid_code", "code is invalid or expired")
		return
	}
	s.mu.Lock()
	delete(s.codes, email)
	s.mu.Unlock()

	u, err := s.db.CreateUser(email, defaultName(email), in.TZ)
	if err != nil {
		s.problem(w, err)
		return
	}
	token := randomHex(32)
	s.mu.Lock()
	s.sessions[token] = u.ID
	s.mu.Unlock()
	writeJSON(w, 200, map[string]any{"token": token, "user": u})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request, u *store.User) {
	writeJSON(w, 200, u)
}

func (s *Server) auth(h func(http.ResponseWriter, *http.Request, *store.User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		token := strings.TrimPrefix(auth, "Bearer ")
		s.mu.Lock()
		uid, ok := s.sessions[token]
		s.mu.Unlock()
		if !ok || token == "" {
			fail(w, 401, "unauthorized", "missing or invalid bearer token")
			return
		}
		u, ok := s.db.UserByID(uid)
		if !ok {
			fail(w, 401, "unauthorized", "unknown user")
			return
		}
		h(w, r, u)
	}
}

// --- groups ---

func (s *Server) handleGroups(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"items": s.db.AllGroups()})
}

func (s *Server) handleGroup(w http.ResponseWriter, r *http.Request) {
	g, ok := s.db.GroupBySlug(r.PathValue("slug"))
	if !ok {
		fail(w, 404, "not_found", "group not found")
		return
	}
	writeJSON(w, 200, map[string]any{"group": g, "member_count": s.db.MemberCount(g.ID)})
}

func (s *Server) handleGroupCreate(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct{ Slug, Name, Description, TZ string }
	if !readJSON(w, r, &in) {
		return
	}
	if in.TZ == "" {
		in.TZ = u.TZ
	}
	g, err := s.db.CreateGroup(u.ID, in.Slug, in.Name, in.Description, in.TZ)
	if err != nil {
		s.problem(w, err)
		return
	}
	s.render()
	writeJSON(w, 201, g)
}

func (s *Server) handleGroupEvents(w http.ResponseWriter, r *http.Request) {
	g, ok := s.db.GroupBySlug(r.PathValue("slug"))
	if !ok {
		fail(w, 404, "not_found", "group not found")
		return
	}
	// Drafts are visible to the group owner (the CLI needs to see what it created).
	u, _ := s.userFor(r)
	items := []eventView{}
	for _, e := range s.db.EventsByGroup(g.ID) {
		if e.Status == "published" || (u != nil && g.OwnerID == u.ID) {
			items = append(items, eventView{e, s.db.GoingCount(e.ID)})
		}
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

// userFor resolves the bearer token if present, without failing the request.
func (s *Server) userFor(r *http.Request) (*store.User, bool) {
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if token == "" {
		return nil, false
	}
	s.mu.Lock()
	uid, ok := s.sessions[token]
	s.mu.Unlock()
	if !ok {
		return nil, false
	}
	return s.db.UserByID(uid)
}

// --- events ---

func (s *Server) handleEventCreate(w http.ResponseWriter, r *http.Request, u *store.User) {
	g, ok := s.db.GroupBySlug(r.PathValue("slug"))
	if !ok {
		fail(w, 404, "not_found", "group not found")
		return
	}
	if g.OwnerID != u.ID {
		fail(w, 403, "forbidden", "only the group owner can create events")
		return
	}
	var in struct {
		Slug        string
		Title       string
		Description string
		StartsAt    string `json:"starts_at"`
		TZ          string
		Mode        string
		Venue       string
		OnlineURL   string `json:"online_url"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.TZ == "" {
		in.TZ = g.TZ
	}
	start, err := time.Parse(time.RFC3339, in.StartsAt)
	if err != nil {
		fail(w, 422, "invalid_starts_at", "starts_at must be RFC3339, e.g. 2026-02-19T19:00:00Z")
		return
	}
	e, err := s.db.CreateEvent(&store.Event{
		GroupID: g.ID, Slug: in.Slug, Title: in.Title, Description: in.Description,
		StartsAt: start, TZ: in.TZ, Mode: in.Mode, Venue: in.Venue, OnlineURL: in.OnlineURL,
	})
	if err != nil {
		s.problem(w, err)
		return
	}
	s.render()
	writeJSON(w, 201, e)
}

func (s *Server) handleEvent(w http.ResponseWriter, r *http.Request) {
	e, ok := s.db.EventByID(r.PathValue("id"))
	if !ok {
		fail(w, 404, "not_found", "event not found")
		return
	}
	writeJSON(w, 200, map[string]any{"event": e, "going": s.db.GoingCount(e.ID)})
}

func (s *Server) handleEventPublish(w http.ResponseWriter, r *http.Request, u *store.User) {
	e, ok := s.db.EventByID(r.PathValue("id"))
	if !ok {
		fail(w, 404, "not_found", "event not found")
		return
	}
	g, ok := s.db.GroupByID(e.GroupID)
	if !ok || g.OwnerID != u.ID {
		fail(w, 403, "forbidden", "only the group owner can publish")
		return
	}
	e, err := s.db.PublishEvent(e.ID)
	if err != nil {
		s.problem(w, err)
		return
	}
	s.render()
	writeJSON(w, 200, e)
}

func (s *Server) handleRSVP(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct{ State string }
	if !readJSON(w, r, &in) {
		return
	}
	if in.State == "" {
		in.State = "going"
	}
	rs, err := s.db.SetRSVP(r.PathValue("id"), u.ID, in.State)
	if err != nil {
		s.problem(w, err)
		return
	}
	s.render()
	writeJSON(w, 200, map[string]any{"rsvp": rs, "suggest_join": false})
}

// eventView is an event plus the public "going" count.
type eventView struct {
	*store.Event
	Going int `json:"going"`
}

func (s *Server) handleFeedbackList(w http.ResponseWriter, r *http.Request) {
	items := []feedbackView{}
	for _, f := range s.db.FeedbackForEvent(r.PathValue("id")) {
		items = append(items, feedbackView{f, s.author(f.UserID)})
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

// feedbackView keeps the author pseudonymous: display name if set, else email.
type feedbackView struct {
	*store.Feedback
	Author string `json:"author"`
}

func (s *Server) author(userID string) string {
	u, ok := s.db.UserByID(userID)
	if !ok {
		return "anonymous"
	}
	if u.Name != "" {
		return u.Name
	}
	return u.Email
}

func (s *Server) handleFeedbackCreate(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Text  string
		Score int
	}
	if !readJSON(w, r, &in) {
		return
	}
	f, err := s.db.AddFeedback(&store.Feedback{
		EventID: r.PathValue("id"), UserID: u.ID, Text: in.Text, Score: in.Score,
	})
	if err != nil {
		s.problem(w, err)
		return
	}
	s.render()
	writeJSON(w, 201, f)
}

func (s *Server) handleRender(w http.ResponseWriter, r *http.Request, u *store.User) {
	paths, err := render.Write(s.db, s.out)
	if err != nil {
		fail(w, 500, "render_failed", err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"paths": paths})
}

func (s *Server) render() {
	if _, err := render.Write(s.db, s.out); err != nil {
		slog.Error("render failed", "err", err)
	}
}

// --- helpers ---

func (s *Server) problem(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		fail(w, 404, "not_found", err.Error())
	case errors.Is(err, store.ErrConflict):
		fail(w, 409, "conflict", err.Error())
	case errors.Is(err, store.ErrInvalid):
		fail(w, 422, "invalid", err.Error())
	default:
		fail(w, 500, "internal", err.Error())
	}
}

func fail(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{"code": code, "message": msg},
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
		fail(w, 400, "invalid_json", "request body must be JSON: "+err.Error())
		return false
	}
	return true
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%x", b)
}

func randInt(max int64) int64 {
	n, err := rand.Int(rand.Reader, big.NewInt(max))
	if err != nil {
		return 0
	}
	return n.Int64()
}

func defaultName(email string) string {
	if i := strings.IndexByte(email, '@'); i > 0 {
		return email[:i]
	}
	return email
}
