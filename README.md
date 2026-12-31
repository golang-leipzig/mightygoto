# mightygoto (proof of concept)

A user group and event platform: API first, Go CLI, read-only static site.
This is the PoC from [DESIGN](../golang-leipzig.github.io/static/2026/DESIGN.md)
and [PLAN](../golang-leipzig.github.io/static/2026/PLAN.md) — small on purpose.

## What works

* email "login" (code is printed to the server log instead of mailed)
* groups, events (draft → publish), RSVP, feedback (requires a `going` RSVP)
* static site rendered on every mutation (`out/`), served by the same process
* every page is also written as markdown, so terminals and agents can read it:
  `glow out/g/leipzig-gophers/<event>/index.md`
* JSON API under `/api/v1`, machine-readable CLI output via `--json`
* `mty about` — what this is, with the obligatory ASCII art

Not here yet: real email, tokens/scopes, photos, markdown in descriptions, phases.

## Quickstart

```console
$ make build
$ ./bin/mtyd                      # http://127.0.0.1:8080, data/ + out/
# in another shell:
$ export MTY_API=http://127.0.0.1:8080
$ ./bin/mty login --email me@example.org     # prints the PoC code, logs in
$ ./bin/mty group create --name "Leipzig Gophers" --slug leipzig-gophers \
      --description "Go user group in Leipzig" --tz Europe/Berlin
$ ./bin/mty event create leipzig-gophers --title "Go + WASM" \
      --start "2026-02-19 19:00" --tz Europe/Berlin \
      --mode hybrid --venue "Basislager, Leipzig" --url https://meet.example/abc \
      --description "Two talks." --json
$ ./bin/mty event publish <id>
$ ./bin/mty rsvp <id>
$ ./bin/mty feedback add <id> --text "great talks" --score 5
$ curl -s localhost:8080/ | head              # the rendered site
$ glow out/g/leipzig-gophers/go-wasm/index.md # the same page, for humans
```

Open <http://127.0.0.1:8080/> for the site, `/api/v1/groups` for the API.

## Demo recordings

`make demo` records two tapes with [VHS](https://github.com/charmbracelet/vhs)
(needs `vhs`, `jq`, `glow`):

- `demo/mightygoto.gif` — the flow: fresh server on :8123, login, group, event,
  publish, RSVP, feedback, the rendered page (as markdown via `glow`), generated
  files, and `mty about` as the outro.
- `demo/year-2026.gif` — the 2026 recap: a store seeded with the real season
  (`demo/data/2026`, see the README there), the six meetups via `mty`, feedback
  for #60, the #60 page with its description and feedback (`glow`), then the year
  in numbers (`demo/year.sh`:
  6 meetups, 147 RSVPs, 152 joins, 800 → 895 members, 14 feedbacks all 5/5), then
  `mty about`.

Both start from scratch in `/tmp/mty-demo` and are safe to run repeatedly.
The setup points `XDG_CONFIG_HOME` at `/tmp/mty-demo/cfg`, so a local `glow.yml`
or `mty` token can't change the recording.
Human-readable output is lightly colored (ANSI); `--no-color` (or `NO_COLOR=1`)
turns that off, and pipes get plain text anyway.

```console
$ make demo                          # -> demo/mightygoto.gif, demo/year-2026.gif
$ vhs demo/year-2026.tape            # just the recap
$ vhs publish demo/year-2026.gif     # optional: shareable URL
```

## Layout

```
cmd/mtyd     server: API + renderer + static file handler
cmd/mty      CLI
internal/store   JSON-file store (mutex, atomic writes)
internal/api     HTTP handlers, auth (in-memory sessions), problem+json
internal/render  html/template views, embedded CSS
```

Storage is a single JSON file (`data/db.json`), the site is plain files in
`out/`. Both are throwaway; the PLAN replaces them with SQLite + object storage.
