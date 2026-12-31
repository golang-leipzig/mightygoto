// Package render writes the read-only static site from the store.
package render

import (
	"embed"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"time"

	"github.com/golang-leipzig/mightygoto/internal/store"
)

//go:embed templates/*.html templates/*.css
var assets embed.FS

var funcs = template.FuncMap{
	"fmtTime": func(t time.Time, tz string) string {
		loc, err := time.LoadLocation(tz)
		if err != nil {
			loc = time.UTC
		}
		return t.In(loc).Format("Mon 02 Jan 2006 15:04 MST")
	},
	"date": func(t time.Time) string { return t.Format("2006-01-02") },
}

func parse(page string) (*template.Template, error) {
	return template.New("").Funcs(funcs).ParseFS(assets, "templates/partials.html", "templates/"+page)
}

type IndexData struct {
	Groups   []*store.Group
	Events   []*store.Event
	GroupsOf map[string]*store.Group
}

type GroupData struct {
	Group   *store.Group
	Events  []*store.Event
	Members int
}

type FeedbackView struct {
	Author string
	Text   string
	Score  int
	At     time.Time
}

type EventData struct {
	Event    *store.Event
	Group    *store.Group
	Going    int
	Feedback []FeedbackView
}

// Write renders the whole site into dir. It returns the list of written paths.
func Write(db *store.DB, dir string) ([]string, error) {
	var paths []string
	mk := func(rel string) string { return filepath.Join(dir, rel) }
	write := func(rel string, t *template.Template, name string, data any) error {
		p := mk(rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		f, err := os.Create(p)
		if err != nil {
			return err
		}
		defer f.Close()
		if err := t.ExecuteTemplate(f, name, data); err != nil {
			return fmt.Errorf("render %s: %w", rel, err)
		}
		paths = append(paths, rel)
		return nil
	}

	css, err := assets.ReadFile("templates/style.css")
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(mk("style.css"), css, 0o644); err != nil {
		return nil, err
	}
	paths = append(paths, "style.css")

	idx, err := parse("index.html")
	if err != nil {
		return nil, err
	}
	grp, err := parse("group.html")
	if err != nil {
		return nil, err
	}
	evt, err := parse("event.html")
	if err != nil {
		return nil, err
	}

	groups := db.AllGroups()
	groupsOf := map[string]*store.Group{}
	for _, g := range groups {
		groupsOf[g.ID] = g
	}
	if err := write("index.html", idx, "index.html", IndexData{
		Groups: groups, Events: db.PublishedEvents(), GroupsOf: groupsOf,
	}); err != nil {
		return nil, err
	}

	for _, g := range groups {
		events := db.EventsByGroup(g.ID)
		published := events[:0:0]
		for _, e := range events {
			if e.Status == "published" {
				published = append(published, e)
			}
		}
		if err := write(filepath.Join("g", g.Slug, "index.html"), grp, "group.html", GroupData{
			Group: g, Events: published, Members: db.MemberCount(g.ID),
		}); err != nil {
			return nil, err
		}
		for _, e := range published {
			var fb []FeedbackView
			for _, f := range db.FeedbackForEvent(e.ID) {
				author := "anonymous"
				if u, ok := db.UserByID(f.UserID); ok {
					author = u.Name
					if author == "" {
						author = u.Email
					}
				}
				fb = append(fb, FeedbackView{Author: author, Text: f.Text, Score: f.Score, At: f.CreatedAt})
			}
			if err := write(filepath.Join("g", g.Slug, e.Slug, "index.html"), evt, "event.html", EventData{
				Event: e, Group: g, Going: db.GoingCount(e.ID), Feedback: fb,
			}); err != nil {
				return nil, err
			}
		}
	}
	return paths, nil
}
