package api

import (
	"bytes"
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/golang-leipzig/mightygoto/internal/store"
)

func TestEndToEnd(t *testing.T) {
	db, err := store.Load(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	srv := httptest.NewServer(New(db, out).Handler())
	defer srv.Close()

	var email struct {
		DevCode string `json:"dev_code"`
	}
	do(t, "POST", srv.URL+"/api/v1/auth/code", "", map[string]string{"email": "a@b.c"}, &email)
	if email.DevCode == "" {
		t.Fatal("no dev code")
	}
	var auth struct {
		Token string         `json:"token"`
		User  map[string]any `json:"user"`
	}
	do(t, "POST", srv.URL+"/api/v1/auth/verify", "", map[string]string{
		"email": "a@b.c", "code": email.DevCode, "tz": "Europe/Berlin",
	}, &auth)

	// wrong code is rejected
	resp, _ := http.Post(srv.URL+"/api/v1/auth/verify", "application/json",
		strings.NewReader(`{"email":"a@b.c","code":"000000"}`))
	if resp.StatusCode != 401 {
		t.Fatalf("bad code: got %d", resp.StatusCode)
	}

	var g struct{ ID, Slug string }
	do(t, "POST", srv.URL+"/api/v1/groups", auth.Token, map[string]string{
		"slug": "leipzig-gophers", "name": "Leipzig Gophers", "tz": "Europe/Berlin",
	}, &g)

	var e struct{ ID, Slug, Status string }
	do(t, "POST", srv.URL+"/api/v1/groups/"+g.Slug+"/events", auth.Token, map[string]string{
		"slug": "go-wasm", "title": "Go + WASM",
		"starts_at": "2026-02-19T18:00:00Z", "tz": "Europe/Berlin",
		"mode": "in_person", "venue": "Basislager",
	}, &e)
	if e.Status != "draft" {
		t.Fatalf("new event status = %q", e.Status)
	}

	// drafts are not public
	if b, _ := os.ReadFile(filepath.Join(out, "g", g.Slug, "index.html")); strings.Contains(string(b), "Go + WASM") {
		t.Fatal("draft leaked into public page")
	}

	do(t, "POST", srv.URL+"/api/v1/events/"+e.ID+"/publish", auth.Token, nil, nil)

	// feedback before RSVP is refused
	resp, _ = doRaw("POST", srv.URL+"/api/v1/events/"+e.ID+"/feedback", auth.Token,
		`{"text":"great"}`)
	if resp.StatusCode != 422 {
		t.Fatalf("feedback without rsvp: got %d", resp.StatusCode)
	}

	do(t, "PUT", srv.URL+"/api/v1/events/"+e.ID+"/rsvp", auth.Token,
		map[string]string{"state": "going"}, nil)
	do(t, "POST", srv.URL+"/api/v1/events/"+e.ID+"/feedback", auth.Token,
		map[string]any{"text": "great talks", "score": 5}, nil)

	// site is rendered
	page, err := os.ReadFile(filepath.Join(out, "g", g.Slug, e.Slug, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	pageHTML := html.UnescapeString(string(page))
	for _, want := range []string{"Go + WASM", "19:00 CET", "1 going", "great talks", "Basislager"} {
		if !strings.Contains(pageHTML, want) {
			t.Errorf("event page missing %q", want)
		}
	}
	// absolute time is machine-readable
	if !strings.Contains(pageHTML, `<time datetime="2026-02-19T18:00:00Z">`) {
		t.Error("event page missing <time datetime>")
	}
}

func TestAuthRequired(t *testing.T) {
	db := store.New()
	srv := httptest.NewServer(New(db, t.TempDir()).Handler())
	defer srv.Close()
	resp, _ := http.Post(srv.URL+"/api/v1/groups", "application/json", strings.NewReader(`{}`))
	if resp.StatusCode != 401 {
		t.Fatalf("got %d, want 401", resp.StatusCode)
	}
}

func do(t *testing.T, method, url, token string, in, out any) {
	t.Helper()
	var body string
	if in != nil {
		b, _ := json.Marshal(in)
		body = string(b)
	}
	resp, b := doRaw(method, url, token, body)
	if resp.StatusCode >= 400 {
		t.Fatalf("%s %s: %d %s", method, url, resp.StatusCode, b)
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			t.Fatalf("decode %s: %v", b, err)
		}
	}
}

func doRaw(method, url, token, body string) (*http.Response, []byte) {
	req, _ := http.NewRequest(method, url, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(resp.Body)
	return resp, buf.Bytes()
}
