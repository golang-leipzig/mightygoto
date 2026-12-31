// Package render writes the read-only static site from the store.
package render

import (
	"embed"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"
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

// writeText writes a plain text file (the markdown twin of each page).
func writeText(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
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
	indexData := IndexData{Groups: groups, Events: db.PublishedEvents(), GroupsOf: groupsOf}
	if err := write("index.html", idx, "index.html", indexData); err != nil {
		return nil, err
	}
	if err := writeText(mk("index.md"), mdIndex(indexData)); err != nil {
		return nil, err
	}
	paths = append(paths, "index.md")

	for _, g := range groups {
		events := db.EventsByGroup(g.ID)
		published := events[:0:0]
		for _, e := range events {
			if e.Status == "published" {
				published = append(published, e)
			}
		}
		groupData := GroupData{Group: g, Events: published, Members: db.MemberCount(g.ID)}
		if err := write(filepath.Join("g", g.Slug, "index.html"), grp, "group.html", groupData); err != nil {
			return nil, err
		}
		rel := filepath.Join("g", g.Slug, "index.md")
		if err := writeText(mk(rel), mdGroup(groupData)); err != nil {
			return nil, err
		}
		paths = append(paths, rel)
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
			eventData := EventData{Event: e, Group: g, Going: db.GoingCount(e.ID), Feedback: fb}
			if err := write(filepath.Join("g", g.Slug, e.Slug, "index.html"), evt, "event.html", eventData); err != nil {
				return nil, err
			}
			rel := filepath.Join("g", g.Slug, e.Slug, "index.md")
			if err := writeText(mk(rel), mdEvent(eventData)); err != nil {
				return nil, err
			}
			paths = append(paths, rel)
		}
	}
	return paths, nil
}

// --- markdown twins ---
//
// Every page is also written as markdown, so terminals (and agents) can read
// the same content without an HTML parser:  glow -s dark out/g/.../index.md

func mdTime(t time.Time, tz string) string {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
	}
	return t.In(loc).Format("Mon 02 Jan 2006 15:04 MST")
}

func mdIndex(d IndexData) string {
	var b strings.Builder
	b.WriteString("# mightygoto — user groups & events\n\n## Upcoming events\n\n")
	if len(d.Events) == 0 {
		b.WriteString("_No published events yet._\n")
	}
	for _, e := range d.Events {
		g := d.GroupsOf[e.GroupID]
		fmt.Fprintf(&b, "- %s — %s · %s\n", e.Title, g.Name, mdTime(e.StartsAt, e.TZ))
	}
	b.WriteString("\n## Groups\n\n")
	if len(d.Groups) == 0 {
		b.WriteString("_No groups yet._\n")
	}
	for _, g := range d.Groups {
		fmt.Fprintf(&b, "- %s (`%s`) — %s\n", g.Name, g.Slug, g.TZ)
	}
	return b.String()
}

func mdGroup(d GroupData) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n*%s · %d interested member(s)*\n", d.Group.Name, d.Group.TZ, d.Members)
	if d.Group.Description != "" {
		fmt.Fprintf(&b, "\n%s\n", d.Group.Description)
	}
	b.WriteString("\n## Events\n\n")
	if len(d.Events) == 0 {
		b.WriteString("_No published events yet._\n")
	}
	for _, e := range d.Events {
		fmt.Fprintf(&b, "- %s — %s · %s\n", e.Title, mdTime(e.StartsAt, e.TZ), e.Mode)
	}
	return b.String()
}

func mdEvent(d EventData) string {
	var b strings.Builder
	e := d.Event
	fmt.Fprintf(&b, "# %s\n\n**%s** · %s (%s) · %s\n", e.Title, d.Group.Name, mdTime(e.StartsAt, e.TZ), e.TZ, e.Mode)
	if e.Venue != "" {
		fmt.Fprintf(&b, "\n%s\n", e.Venue)
	}
	if e.OnlineURL != "" {
		fmt.Fprintf(&b, "\n[Join online](%s)\n", e.OnlineURL)
	}
	fmt.Fprintf(&b, "\n**%d going**\n", d.Going)
	if e.Description != "" {
		fmt.Fprintf(&b, "\n%s\n", e.Description)
	}
	b.WriteString("\n## Feedback\n\n")
	if len(d.Feedback) == 0 {
		b.WriteString("_No feedback yet._\n")
	}
	for _, f := range d.Feedback {
		text := f.Text
		if text == "" {
			text = "(no comment)"
		}
		if f.Score > 0 {
			fmt.Fprintf(&b, "- **%d/5** %s — %s\n", f.Score, text, f.Author)
		} else {
			fmt.Fprintf(&b, "- %s — %s\n", text, f.Author)
		}
	}
	return b.String()
}
