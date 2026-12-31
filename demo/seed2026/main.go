// Command seed2026 fills a mightygoto store with the real Leipzig Gophers
// 2026 season: events from the meetup posts, RSVP counts and membership
// numbers from a meetup stats export, and (anonymized) feedback.
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/golang-leipzig/mightygoto/internal/store"
)

func main() {
	data := flag.String("data", "data", "store directory (contains db.json)")
	src := flag.String("src", "demo/data/2026", "seed data directory")
	flag.Parse()

	if err := os.MkdirAll(*data, 0o755); err != nil {
		log.Fatal(err)
	}
	db, err := store.Load(filepath.Join(*data, "db.json"))
	if err != nil {
		log.Fatal(err)
	}
	owner, err := db.CreateUser("gopher@example.org", "gopher", "Europe/Berlin")
	if err != nil {
		log.Fatal(err)
	}
	g, err := db.CreateGroup(owner.ID, "leipzig-gophers", "Leipzig Gophers",
		"Go user group in Leipzig. Hybrid meetups at Basislager, occasional trips to Halle.",
		"Europe/Berlin")
	if err != nil {
		log.Fatal(err)
	}

	// Anonymized attendee pool; a few of them keep showing up.
	const poolSize = 90
	pool := make([]*store.User, poolSize)
	for i := range pool {
		name := fmt.Sprintf("gopher-%02d", i+1)
		u, err := db.CreateUser(fmt.Sprintf("gopher%02d@example.org", i+1), name, "Europe/Berlin")
		if err != nil {
			log.Fatal(err)
		}
		pool[i] = u
	}

	type ev struct {
		id     string
		start  time.Time
		idx    int
		fbUsed int
	}
	bySlug := map[string]*ev{}
	rsvps, feedbacks := 0, 0

	for i, row := range readTSV(filepath.Join(*src, "events.tsv")) {
		start, err := time.Parse(time.RFC3339, row[1])
		if err != nil {
			log.Fatalf("event %s: %v", row[0], err)
		}
		going, err := strconv.Atoi(row[6])
		if err != nil {
			log.Fatalf("event %s: %v", row[0], err)
		}
		e, err := db.CreateEvent(&store.Event{
			GroupID: g.ID, Slug: row[0], Title: row[2], Description: row[7],
			StartsAt: start, TZ: "Europe/Berlin", Mode: row[3], Venue: row[4], OnlineURL: row[5],
		})
		if err != nil {
			log.Fatalf("event %s: %v", row[0], err)
		}
		if _, err := db.PublishEvent(e.ID); err != nil {
			log.Fatal(err)
		}
		bySlug[row[0]] = &ev{id: e.ID, start: start, idx: i}

		// One RSVP per anonymized attendee, spread over the weeks before.
		for j := 0; j < going; j++ {
			u := pool[(i*5+j)%poolSize]
			if _, err := db.SetRSVP(e.ID, u.ID, "going"); err != nil {
				log.Fatal(err)
			}
			rsvps++
		}
	}

	for _, row := range readTSV(filepath.Join(*src, "feedback.tsv")) {
		e, ok := bySlug[row[0]]
		if !ok {
			log.Fatalf("feedback for unknown event %q", row[0])
		}
		score, err := strconv.Atoi(row[1])
		if err != nil {
			log.Fatal(err)
		}
		attendee := pool[(e.idx*5+e.fbUsed)%poolSize]
		e.fbUsed++
		if _, err := db.AddFeedback(&store.Feedback{
			EventID: e.id, UserID: attendee.ID, Text: row[2], Score: score,
			CreatedAt: e.start.Add(20 * time.Hour),
		}); err != nil {
			log.Fatal(err)
		}
		feedbacks++
	}

	if err := db.Save(); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("seeded %s: 1 group, %d events, %d RSVPs, %d feedback\n",
		filepath.Join(*data, "db.json"), len(bySlug), rsvps, feedbacks)
}

func readTSV(path string) [][]string {
	f, err := os.Open(path)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.Comma = '\t'
	rows, err := r.ReadAll()
	if err != nil {
		log.Fatal(err)
	}
	return rows[1:] // drop header
}
