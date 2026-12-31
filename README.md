# mightygoto (proof of concept)

A user group and event platform: API first, Go CLI, read-only static site.
This is the PoC from [DESIGN](../golang-leipzig.github.io/static/2026/DESIGN.md)
and [PLAN](../golang-leipzig.github.io/static/2026/PLAN.md) — small on purpose.

## What works

* email "login" (code is printed to the server log instead of mailed)
* groups, events (draft → publish), RSVP, feedback (requires a `going` RSVP)
* static site rendered on every mutation (`out/`), served by the same process
* JSON API under `/api/v1`, machine-readable CLI output via `--json`

Not here yet: real email, tokens/scopes, photos, markdown, phases.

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
```

Open <http://127.0.0.1:8080/> for the site, `/api/v1/groups` for the API.

## Demo recording

`make demo` records the whole flow with [VHS](https://github.com/charmbracelet/vhs)
into `demo/mightygoto.gif` (needs `vhs`, `jq`, `python3`). The tape starts a
fresh server on port 8123, logs in, creates a group and an event, publishes,
RSVPs, leaves feedback, then prints the rendered page as text and lists the
generated static files. It is safe to run repeatedly.

```console
$ make demo            # -> demo/mightygoto.gif
$ vhs publish demo/mightygoto.gif   # optional: shareable URL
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
