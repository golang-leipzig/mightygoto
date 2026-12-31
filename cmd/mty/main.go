// Command mty is the mightygoto CLI (proof of concept).
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const version = "mty 0.1.0-poc"

type globals struct {
	asJSON  bool
	api     string
	noColor bool
}

func (g *globals) register(fs *flag.FlagSet) {
	fs.BoolVar(&g.asJSON, "json", false, "machine-readable JSON output")
	fs.StringVar(&g.api, "api", envOr("MTY_API", "http://127.0.0.1:8080"), "API base URL")
	fs.BoolVar(&g.noColor, "no-color", false, "disable ANSI colors")
}

// --- colors (minimal, only for humans) ---

const (
	cBold   = "1"
	cScore  = "1;32"
	cDim    = "2"
	cGreen  = "32"
	cYellow = "33"
	cCyan   = "36"
)

// paint wraps s in an ANSI color, unless colors are disabled.
func (g *globals) paint(code, s string) string {
	if g.noColor || !colorEnabled() {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

// colorEnabled follows NO_COLOR and only colors a terminal.
func colorEnabled() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	fi, err := os.Stdout.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	g := &globals{}
	args := os.Args[2:]
	switch os.Args[1] {
	case "login":
		cmdLogin(g, args)
	case "whoami":
		cmdWhoami(g, args)
	case "group":
		cmdGroup(g, args)
	case "event":
		cmdEvent(g, args)
	case "rsvp":
		cmdRSVP(g, args)
	case "feedback":
		cmdFeedback(g, args)
	case "about":
		cmdAbout(g, args)
	case "version", "-v", "--version":
		fmt.Println(version)
	case "help", "-h", "--help":
		usage()
	default:
		die("unknown command %q (try: mty help)", os.Args[1])
	}
}

func usage() {
	fmt.Print(`mty — mightygoto CLI (PoC)

  mty login --email ADDR [--code CODE]
  mty whoami
  mty group create --slug SLUG --name NAME [--description TEXT] [--tz ZONE]
  mty group list
  mty group show SLUG
  mty event create SLUG --title TITLE [--slug SLUG] --start "YYYY-MM-DD HH:MM"
                 [--tz ZONE] [--mode in_person|online|hybrid]
                 [--venue TEXT] [--url URL] [--description TEXT]
  mty event list SLUG
  mty event publish ID
  mty rsvp ID [--no]
  mty feedback add ID [--text TEXT] [--score 1-5]
  mty feedback list ID
  mty about

Global flags (any command): --json  --api URL  --no-color
Environment: MTY_API, MTY_TOKEN, NO_COLOR
`)
}

// --- commands ---

func cmdLogin(g *globals, args []string) {
	fs := flag.NewFlagSet("login", flag.ExitOnError)
	g.register(fs)
	email := fs.String("email", "", "email address")
	code := fs.String("code", "", "login code (fetched automatically in the PoC)")
	must(fs.Parse(args))
	if *email == "" {
		die("--email is required")
	}
	cl := &client{base: g.api}
	if *code == "" {
		var out struct {
			DevCode string `json:"dev_code"`
		}
		call(cl, "POST", "/api/v1/auth/code", map[string]string{"email": *email}, &out)
		if !g.asJSON {
			fmt.Fprintf(os.Stderr, "PoC: code sent to %s is %s\n", *email, out.DevCode)
		}
		*code = out.DevCode
	}
	var v struct {
		Token string         `json:"token"`
		User  map[string]any `json:"user"`
	}
	call(cl, "POST", "/api/v1/auth/verify", map[string]string{
		"email": *email, "code": *code, "tz": localTZ(),
	}, &v)
	if err := saveToken(v.Token); err != nil {
		die("save token: %v", err)
	}
	if g.asJSON {
		printJSON(map[string]any{"token": v.Token, "user": v.User})
		return
	}
	fmt.Printf("logged in as %v (token stored in %s)\n", v.User["email"], tokenPath())
}

// The about screen: a small "mty" wordmark and the short version of what
// mightygoto is. The art is plain ASCII/box drawing so it survives any font.
var aboutArt = []string{`
▄▄▄      ▄▄▄ ▄▄▄▄▄▄▄▄▄ ▄▄▄   ▄▄▄
████▄  ▄████ ▀▀▀███▀▀▀ ███   ███
███▀████▀███    ███    ▀███▄███▀
███  ▀▀  ███    ███      ▀███▀
███      ███    ███       ███
`}

const aboutSource = "https://github.com/golang-leipzig/mightygoto"

var aboutBlurb = []string{
	"Run a Go user group from the terminal: the CLI writes through an API,",
	"every page is written as static HTML (plus a markdown twin) on each",
	"change, and the website only ever reads files.",
	"",
	"This is a proof of concept: the group, the events and the people these",
	"commands show are made up.",
}

func cmdAbout(g *globals, args []string) {
	fs := flag.NewFlagSet("about", flag.ExitOnError)
	g.register(fs)
	must(fs.Parse(args))
	if g.asJSON {
		printJSON(map[string]any{
			"name":      "mightygoto",
			"cli":       "mty",
			"version":   version,
			"tagline":   "a hypothetical user group tool",
			"language":  "Go",
			"generated": true,
			"source":    aboutSource,
		})
		return
	}
	fmt.Println()
	for _, line := range aboutArt {
		fmt.Println("  " + g.paint(cCyan, line))
	}
	fmt.Println()
	fmt.Printf("  %s — %s\n",
		g.paint(cBold, "mightygoto"),
		g.paint(cDim, "a hypothetical user group tool"))
	fmt.Println()
	for _, line := range aboutBlurb {
		if line == "" {
			fmt.Println()
			continue
		}
		fmt.Println("  " + line)
	}
	fmt.Println()
	fmt.Printf("  Written in Go, %s\n", g.paint(cBold, "100% generated"))
	fmt.Printf("  %s\n", g.paint(cCyan, aboutSource))
	fmt.Println()
}

func cmdWhoami(g *globals, args []string) {
	fs := flag.NewFlagSet("whoami", flag.ExitOnError)
	g.register(fs)
	must(fs.Parse(args))
	out := get(g, "/api/v1/me")
	if g.asJSON {
		printRaw(out)
		return
	}
	var u struct{ ID, Email, Name, TZ string }
	must(json.Unmarshal(out, &u))
	fmt.Printf("%s <%s> id=%s tz=%s\n", u.Name, u.Email, u.ID, u.TZ)
}

func cmdGroup(g *globals, args []string) {
	if len(args) == 0 {
		die("usage: mty group create|list|show")
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "create":
		fs := flag.NewFlagSet("group create", flag.ExitOnError)
		g.register(fs)
		slug := fs.String("slug", "", "url slug")
		name := fs.String("name", "", "group name")
		desc := fs.String("description", "", "description")
		tz := fs.String("tz", localTZ(), "timezone")
		must(fs.Parse(rest))
		if *name == "" {
			die("--name is required")
		}
		if *slug == "" {
			*slug = slugify(*name)
		}
		var out struct{ ID, Slug string }
		call(newClient(g), "POST", "/api/v1/groups", map[string]string{
			"slug": *slug, "name": *name, "description": *desc, "tz": *tz,
		}, &out)
		if g.asJSON {
			printJSON(map[string]string{"slug": out.Slug, "id": out.ID})
			return
		}
		fmt.Printf("created group %s\n", out.Slug)
	case "list":
		fs := flag.NewFlagSet("group list", flag.ExitOnError)
		g.register(fs)
		must(fs.Parse(rest))
		out := get(g, "/api/v1/groups")
		if g.asJSON {
			printRaw(out)
			return
		}
		var v struct{ Items []group }
		must(json.Unmarshal(out, &v))
		for _, x := range v.Items {
			fmt.Printf("%-24s %s\n", x.Slug, x.Name)
		}
	case "show":
		fs := flag.NewFlagSet("group show", flag.ExitOnError)
		g.register(fs)
		slug, rest := takeArg(rest)
		must(fs.Parse(rest))
		if slug == "" && fs.NArg() > 0 {
			slug = fs.Arg(0)
		}
		if slug == "" {
			die("usage: mty group show SLUG")
		}
		out := get(g, "/api/v1/groups/"+slug)
		if g.asJSON {
			printRaw(out)
			return
		}
		var v struct {
			Group   group `json:"group"`
			Members int   `json:"member_count"`
		}
		must(json.Unmarshal(out, &v))
		fmt.Printf("%s %s\n%s\n%s\n", g.paint(cBold, v.Group.Name),
			g.paint(cDim, "("+v.Group.Slug+")"), v.Group.Description,
			g.paint(cDim, fmt.Sprintf("%s · %d member(s)", v.Group.TZ, v.Members)))
	default:
		die("unknown group subcommand %q", sub)
	}
}

func cmdEvent(g *globals, args []string) {
	if len(args) == 0 {
		die("usage: mty event create|list|publish")
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "create":
		fs := flag.NewFlagSet("event create", flag.ExitOnError)
		g.register(fs)
		slug := fs.String("slug", "", "event slug (default: from title)")
		title := fs.String("title", "", "event title")
		start := fs.String("start", "", `start, e.g. "2026-02-19 19:00" or RFC3339`)
		tz := fs.String("tz", localTZ(), "timezone")
		mode := fs.String("mode", "in_person", "in_person|online|hybrid")
		venue := fs.String("venue", "", "venue name/address")
		url := fs.String("url", "", "online meeting URL")
		desc := fs.String("description", "", "description")
		groupSlug, rest := takeArg(rest)
		must(fs.Parse(rest))
		if groupSlug == "" && fs.NArg() > 0 {
			groupSlug = fs.Arg(0)
		}
		if groupSlug == "" {
			die("usage: mty event create GROUP_SLUG --title ... --start ...")
		}
		if *title == "" || *start == "" {
			die("--title and --start are required")
		}
		if *slug == "" {
			*slug = slugify(*title)
		}
		startsAt, err := parseStart(*start, *tz)
		if err != nil {
			die("%v", err)
		}
		var out struct{ ID, Slug, Status string }
		call(newClient(g), "POST", "/api/v1/groups/"+groupSlug+"/events", map[string]string{
			"slug": *slug, "title": *title, "description": *desc, "starts_at": startsAt,
			"tz": *tz, "mode": *mode, "venue": *venue, "online_url": *url,
		}, &out)
		if g.asJSON {
			printJSON(map[string]any{"id": out.ID, "slug": out.Slug, "status": out.Status})
			return
		}
		fmt.Printf("created event %s (id %s, %s)\n", out.Slug, out.ID, out.Status)
	case "list":
		fs := flag.NewFlagSet("event list", flag.ExitOnError)
		g.register(fs)
		groupSlug, rest := takeArg(rest)
		must(fs.Parse(rest))
		if groupSlug == "" && fs.NArg() > 0 {
			groupSlug = fs.Arg(0)
		}
		if groupSlug == "" {
			die("usage: mty event list GROUP_SLUG")
		}
		out := get(g, "/api/v1/groups/"+groupSlug+"/events")
		if g.asJSON {
			printRaw(out)
			return
		}
		var v struct{ Items []event }
		must(json.Unmarshal(out, &v))
		for _, e := range v.Items {
			status := fmt.Sprintf("%-11s", "["+e.Status+"]")
			if e.Status == "published" {
				status = g.paint(cGreen, status)
			} else {
				status = g.paint(cYellow, status)
			}
			fmt.Printf("%s  %s  %s  %s\n",
				g.paint(cDim, e.StartsAt.Format("2006-01-02 15:04")),
				status, g.paint(cCyan, fmt.Sprintf("%3d going", e.Going)), e.Title)
		}
	case "publish":
		fs := flag.NewFlagSet("event publish", flag.ExitOnError)
		g.register(fs)
		id, rest := takeArg(rest)
		must(fs.Parse(rest))
		if id == "" && fs.NArg() > 0 {
			id = fs.Arg(0)
		}
		if id == "" {
			die("usage: mty event publish ID")
		}
		var out struct{ ID, Slug, Status string }
		call(newClient(g), "POST", "/api/v1/events/"+id+"/publish", nil, &out)
		if g.asJSON {
			printJSON(out)
			return
		}
		fmt.Printf("published %s (%s)\n", out.Slug, out.ID)
	default:
		die("unknown event subcommand %q", sub)
	}
}

func cmdRSVP(g *globals, args []string) {
	fs := flag.NewFlagSet("rsvp", flag.ExitOnError)
	g.register(fs)
	no := fs.Bool("no", false, "RSVP not_going")
	id, args := takeArg(args)
	must(fs.Parse(args))
	if id == "" && fs.NArg() > 0 {
		id = fs.Arg(0)
	}
	if id == "" {
		die("usage: mty rsvp ID [--no]")
	}
	state := "going"
	if *no {
		state = "not_going"
	}
	var out struct {
		RSVP struct{ State string } `json:"rsvp"`
	}
	call(newClient(g), "PUT", "/api/v1/events/"+id+"/rsvp",
		map[string]string{"state": state}, &out)
	if g.asJSON {
		printJSON(out)
		return
	}
	fmt.Println("rsvp:", out.RSVP.State)
}

func cmdFeedback(g *globals, args []string) {
	if len(args) == 0 {
		die("usage: mty feedback add|list ID")
	}
	sub, rest := args[0], args[1:]
	fs := flag.NewFlagSet("feedback "+sub, flag.ExitOnError)
	g.register(fs)
	text := fs.String("text", "", "feedback text")
	score := fs.Int("score", 0, "score 1-5 (optional)")
	id, rest := takeArg(rest)
	must(fs.Parse(rest))
	if id == "" && fs.NArg() > 0 {
		id = fs.Arg(0)
	}
	if id == "" {
		die("usage: mty feedback %s ID [--text ...] [--score N]", sub)
	}
	switch sub {
	case "add":
		var out struct{ ID string }
		call(newClient(g), "POST", "/api/v1/events/"+id+"/feedback",
			map[string]any{"text": *text, "score": *score}, &out)
		if g.asJSON {
			printJSON(out)
			return
		}
		fmt.Println("feedback added:", out.ID)
	case "list":
		out := get(g, "/api/v1/events/"+id+"/feedback")
		if g.asJSON {
			printRaw(out)
			return
		}
		var v struct {
			Items []struct {
				UserID string `json:"user_id"`
				Author string `json:"author"`
				Text   string
				Score  int
			}
		}
		must(json.Unmarshal(out, &v))
		if len(v.Items) == 0 {
			fmt.Println(g.paint(cDim, "no feedback yet"))
			return
		}
		for i, f := range v.Items {
			if i > 0 {
				fmt.Println()
			}
			g.printFeedback(f.Score, f.Text, f.Author)
		}
	default:
		die("unknown feedback subcommand %q", sub)
	}
}

// --- http client ---

type client struct {
	base  string
	token string
}

func newClient(g *globals) *client {
	return &client{base: g.api, token: loadToken()}
}

func (c *client) do(method, path string, body any) ([]byte, error) {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, strings.TrimRight(c.base, "/")+path, rdr)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if tok := c.token; tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		var p struct {
			Error struct{ Code, Message string }
		}
		if json.Unmarshal(b, &p) == nil && p.Error.Code != "" {
			return nil, fmt.Errorf("%s: %s", p.Error.Code, p.Error.Message)
		}
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return b, nil
}

func call(c *client, method, path string, in, out any) {
	b, err := c.do(method, path, in)
	if err != nil {
		die("%v", err)
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			die("decode response: %v", err)
		}
	}
}

func get(g *globals, path string) []byte {
	b, err := newClient(g).do("GET", path, nil)
	if err != nil {
		die("%v", err)
	}
	return b
}

// --- helpers ---

type group struct {
	ID, Slug, Name, Description, TZ string
	OwnerID                         string `json:"owner_id"`
}

type event struct {
	ID, Slug, Title, Status, Mode, Venue, TZ string
	OnlineURL                                string    `json:"online_url"`
	StartsAt                                 time.Time `json:"starts_at"`
	Going                                    int       `json:"going"`
}

func parseStart(s, tz string) (string, error) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.Format(time.RFC3339), nil
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return "", fmt.Errorf("unknown timezone %q", tz)
	}
	t, err := time.ParseInLocation("2006-01-02 15:04", s, loc)
	if err != nil {
		return "", fmt.Errorf("--start must be RFC3339 or \"2006-01-02 15:04\"")
	}
	return t.Format(time.RFC3339), nil
}

func slugify(s string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		default:
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		out = "x"
	}
	if len(out) > 63 {
		out = out[:63]
	}
	return out
}

// takeArg pulls a leading positional argument so flags may follow it, e.g.
// "mty event create GROUP --title X --start Y".
func takeArg(args []string) (string, []string) {
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		return args[0], args[1:]
	}
	return "", args
}

func localTZ() string {
	if tz := os.Getenv("TZ"); tz != "" {
		return tz
	}
	return time.Local.String()
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func tokenPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "mty", "token")
}

func loadToken() string {
	if v := os.Getenv("MTY_TOKEN"); v != "" {
		return v
	}
	b, err := os.ReadFile(tokenPath())
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func saveToken(tok string) error {
	p := tokenPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(tok+"\n"), 0o600)
}

func printJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func printRaw(b []byte) {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		fmt.Print(string(b))
		return
	}
	printJSON(v)
}

func must(err error) {
	if err != nil {
		die("%v", err)
	}
}

func die(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", a...)
	os.Exit(1)
}

// printFeedback prints one entry with the score, the text wrapped to a
// readable width and the (pseudonymous) author on its own line.
func (g *globals) printFeedback(score int, text, author string) {
	const width = 84
	indent := strings.Repeat(" ", 7)

	if text == "" {
		fmt.Printf("  %s  %s\n", g.paint(cScore, fmt.Sprintf("%d/5", score)), g.paint(cDim, "(no comment)"))
	} else {
		line, first := "", true
		flush := func() {
			if line == "" {
				return
			}
			if first {
				fmt.Printf("  %s  %s\n", g.paint(cScore, fmt.Sprintf("%d/5", score)), line)
				first = false
			} else {
				fmt.Printf("%s%s\n", indent, line)
			}
			line = ""
		}
		for _, word := range strings.Fields(text) {
			switch {
			case line == "":
				line = word
			case len(line)+1+len(word) <= width:
				line += " " + word
			default:
				flush()
				line = word
			}
		}
		flush()
	}
	fmt.Printf("%s%s\n", indent, g.paint(cDim, "— "+author))
}
