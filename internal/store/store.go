// Package store is the PoC persistence layer: one JSON file, one mutex.
package store

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"sync"
	"time"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
	ErrInvalid  = errors.New("invalid")
)

type User struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	TZ        string    `json:"tz"`
	CreatedAt time.Time `json:"created_at"`
}

type Group struct {
	ID          string    `json:"id"`
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	TZ          string    `json:"tz"`
	OwnerID     string    `json:"owner_id"`
	CreatedAt   time.Time `json:"created_at"`
}

type Event struct {
	ID          string    `json:"id"`
	GroupID     string    `json:"group_id"`
	Slug        string    `json:"slug"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	StartsAt    time.Time `json:"starts_at"`
	TZ          string    `json:"tz"`
	Mode        string    `json:"mode"` // in_person, online, hybrid
	Venue       string    `json:"venue"`
	OnlineURL   string    `json:"online_url"`
	Status      string    `json:"status"` // draft, published
	CreatedAt   time.Time `json:"created_at"`
}

type RSVP struct {
	EventID   string    `json:"event_id"`
	UserID    string    `json:"user_id"`
	State     string    `json:"state"` // going, not_going
	CreatedAt time.Time `json:"created_at"`
}

type Feedback struct {
	ID        string    `json:"id"`
	EventID   string    `json:"event_id"`
	UserID    string    `json:"user_id"`
	Text      string    `json:"text"`
	Score     int       `json:"score"`
	CreatedAt time.Time `json:"created_at"`
}

type DB struct {
	mu       sync.Mutex
	Path     string               `json:"-"`
	Users    map[string]*User     `json:"users"`
	Emails   map[string]string    `json:"emails"` // email -> user id
	Groups   map[string]*Group    `json:"groups"`
	Events   map[string]*Event    `json:"events"`
	RSVPs    map[string]*RSVP     `json:"rsvps"` // eventID + "/" + userID
	Feedback map[string]*Feedback `json:"feedback"`
}

func New() *DB {
	return &DB{
		Users: map[string]*User{}, Emails: map[string]string{},
		Groups: map[string]*Group{}, Events: map[string]*Event{},
		RSVPs: map[string]*RSVP{}, Feedback: map[string]*Feedback{},
	}
}

func Load(path string) (*DB, error) {
	d := New()
	d.Path = path
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return d, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, d); err != nil {
		return nil, fmt.Errorf("load %s: %w", path, err)
	}
	d.Path = path
	return d, nil
}

func (d *DB) Save() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.saveLocked()
}

func (d *DB) saveLocked() error {
	if d.Path == "" {
		return nil
	}
	b, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	tmp := d.Path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, d.Path)
}

func NewID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%x", b[:])
}

func (d *DB) CreateUser(email, name, tz string) (*User, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if email == "" {
		return nil, fmt.Errorf("%w: email required", ErrInvalid)
	}
	if id, ok := d.Emails[email]; ok {
		return d.Users[id], nil
	}
	u := &User{ID: NewID(), Email: email, Name: name, TZ: tz, CreatedAt: time.Now().UTC()}
	d.Users[u.ID] = u
	d.Emails[email] = u.ID
	return u, d.saveLocked()
}

func (d *DB) UserByEmail(email string) (*User, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	id, ok := d.Emails[email]
	if !ok {
		return nil, false
	}
	return d.Users[id], true
}

func (d *DB) UserByID(id string) (*User, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	u, ok := d.Users[id]
	return u, ok
}

func (d *DB) CreateGroup(ownerID, slug, name, desc, tz string) (*Group, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !ValidSlug(slug) {
		return nil, fmt.Errorf("%w: slug must match [a-z0-9-]", ErrInvalid)
	}
	if name == "" {
		return nil, fmt.Errorf("%w: name required", ErrInvalid)
	}
	for _, g := range d.Groups {
		if g.Slug == slug {
			return nil, fmt.Errorf("%w: slug %q in use", ErrConflict, slug)
		}
	}
	g := &Group{ID: NewID(), Slug: slug, Name: name, Description: desc, TZ: tz, OwnerID: ownerID, CreatedAt: time.Now().UTC()}
	d.Groups[g.ID] = g
	return g, d.saveLocked()
}

func (d *DB) AllGroups() []*Group {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]*Group, 0, len(d.Groups))
	for _, g := range d.Groups {
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (d *DB) GroupBySlug(slug string) (*Group, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, g := range d.Groups {
		if g.Slug == slug {
			return g, true
		}
	}
	return nil, false
}

func (d *DB) GroupByID(id string) (*Group, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	g, ok := d.Groups[id]
	return g, ok
}

func (d *DB) CreateEvent(e *Event) (*Event, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.Groups[e.GroupID]; !ok {
		return nil, ErrNotFound
	}
	if !ValidSlug(e.Slug) {
		return nil, fmt.Errorf("%w: slug must match [a-z0-9-]", ErrInvalid)
	}
	if e.Title == "" {
		return nil, fmt.Errorf("%w: title required", ErrInvalid)
	}
	if _, err := time.LoadLocation(e.TZ); err != nil {
		return nil, fmt.Errorf("%w: unknown timezone %q", ErrInvalid, e.TZ)
	}
	if e.Mode == "" {
		e.Mode = "in_person"
	}
	switch e.Mode {
	case "in_person":
		if e.Venue == "" {
			return nil, fmt.Errorf("%w: venue required for in_person", ErrInvalid)
		}
	case "online":
		if e.OnlineURL == "" {
			return nil, fmt.Errorf("%w: online_url required for online", ErrInvalid)
		}
	}
	for _, other := range d.Events {
		if other.GroupID == e.GroupID && other.Slug == e.Slug {
			return nil, fmt.Errorf("%w: event slug %q in use", ErrConflict, e.Slug)
		}
	}
	e.ID = NewID()
	if e.Status == "" {
		e.Status = "draft"
	}
	e.CreatedAt = time.Now().UTC()
	d.Events[e.ID] = e
	return e, d.saveLocked()
}

func (d *DB) EventByID(id string) (*Event, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	e, ok := d.Events[id]
	return e, ok
}

func (d *DB) EventsByGroup(groupID string) []*Event {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := []*Event{}
	for _, e := range d.Events {
		if e.GroupID == groupID {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StartsAt.Before(out[j].StartsAt) })
	return out
}

func (d *DB) PublishedEvents() []*Event {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := []*Event{}
	for _, e := range d.Events {
		if e.Status == "published" {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StartsAt.Before(out[j].StartsAt) })
	return out
}

func (d *DB) PublishEvent(id string) (*Event, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	e, ok := d.Events[id]
	if !ok {
		return nil, ErrNotFound
	}
	if e.Status == "published" {
		return e, nil
	}
	e.Status = "published"
	return e, d.saveLocked()
}

func (d *DB) SetRSVP(eventID, userID, state string) (*RSVP, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.Events[eventID]; !ok {
		return nil, ErrNotFound
	}
	if state != "going" && state != "not_going" {
		return nil, fmt.Errorf("%w: state must be going or not_going", ErrInvalid)
	}
	key := eventID + "/" + userID
	rs, ok := d.RSVPs[key]
	if !ok {
		rs = &RSVP{EventID: eventID, UserID: userID, CreatedAt: time.Now().UTC()}
		d.RSVPs[key] = rs
	}
	rs.State = state
	return rs, d.saveLocked()
}

func (d *DB) GoingCount(eventID string) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	n := 0
	for _, r := range d.RSVPs {
		if r.EventID == eventID && r.State == "going" {
			n++
		}
	}
	return n
}

func (d *DB) HasGoing(eventID, userID string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	r, ok := d.RSVPs[eventID+"/"+userID]
	return ok && r.State == "going"
}

func (d *DB) AddFeedback(f *Feedback) (*Feedback, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	e, ok := d.Events[f.EventID]
	if !ok {
		return nil, ErrNotFound
	}
	if !d.hasGoingLocked(f.EventID, f.UserID) {
		return nil, fmt.Errorf("%w: feedback requires a going RSVP", ErrInvalid)
	}
	if f.Score < 0 || f.Score > 5 {
		return nil, fmt.Errorf("%w: score must be 1-5", ErrInvalid)
	}
	if f.Score == 0 && f.Text == "" {
		return nil, fmt.Errorf("%w: score or text required", ErrInvalid)
	}
	for _, other := range d.Feedback {
		if other.EventID == e.ID && other.UserID == f.UserID {
			return nil, fmt.Errorf("%w: feedback already given", ErrConflict)
		}
	}
	f.ID = NewID()
	f.CreatedAt = time.Now().UTC()
	d.Feedback[f.ID] = f
	return f, d.saveLocked()
}

func (d *DB) hasGoingLocked(eventID, userID string) bool {
	r, ok := d.RSVPs[eventID+"/"+userID]
	return ok && r.State == "going"
}

func (d *DB) FeedbackForEvent(eventID string) []*Feedback {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := []*Feedback{}
	for _, f := range d.Feedback {
		if f.EventID == eventID {
			out = append(out, f)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}

func (d *DB) MemberCount(groupID string) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	seen := map[string]bool{}
	for _, r := range d.RSVPs {
		e := d.Events[r.EventID]
		if e != nil && e.GroupID == groupID {
			seen[r.UserID] = true
		}
	}
	return len(seen)
}

func ValidSlug(s string) bool {
	if len(s) < 1 || len(s) > 63 {
		return false
	}
	for i, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
		case r == '-' && i > 0 && i < len(s)-1:
		default:
			return false
		}
	}
	return true
}
