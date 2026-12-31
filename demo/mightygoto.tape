# Records the mightygoto PoC end to end.
# Run from the repository root:  make demo   (or: vhs demo/mightygoto.tape)

Output demo/mightygoto.gif

Require jq
Require glow

Set Shell "bash"
Set FontFamily "DejaVu Sans Mono"
Set FontSize 19
Set Width 1300
Set Height 820
Set Padding 20
Set Theme "Catppuccin Mocha"
Set TypingSpeed 60ms
Set WindowBar Colorful
Set WindowBarSize 36
Set BorderRadius 8
Set MarginFill "#1e1e2e"
Set Margin 24

# --- one-time setup, not recorded ---
Hide
Type "export REPO=$PWD PATH=$PWD/bin:$PATH PS1='❯ '"
Enter
Type "pkill -x mtyd 2>/dev/null; rm -rf /tmp/mty-demo; mkdir -p /tmp/mty-demo"
Enter
Type "cd /tmp/mty-demo && export XDG_CONFIG_HOME=/tmp/mty-demo/cfg MTY_API=http://127.0.0.1:8123"
Enter
Type "mtyd --addr 127.0.0.1:8123 --data /tmp/mty-demo/data --out /tmp/mty-demo/out >/tmp/mty-demo/server.log 2>&1 &"
Enter
Sleep 1s
Type "clear"
Enter
Sleep 500ms
Show

# --- login (PoC: the one-time code is printed, not mailed) ---
Type "mty login --email gopher@example.org"
Enter
Sleep 3s

# --- create a group ---
Type "mty group create --name 'Leipzig Gophers' --slug leipzig-gophers --description 'Go user group in Leipzig' --tz Europe/Berlin"
Enter
Sleep 2.5s

# --- create an event as a draft ---
Type "mty event create leipzig-gophers --title 'Go + WASM' --start '2026-02-19 19:00' --tz Europe/Berlin --mode hybrid --venue 'Basislager, Leipzig' --url https://meet.example/abc --description 'Two talks and pizza.' --json"
Enter
Sleep 3.5s

# --- drafts are visible to the owner only ---
Type "mty event list leipzig-gophers"
Enter
Sleep 3s
Type "ID=$(mty event list leipzig-gophers --json | jq -r '.items[0].id')"
Enter
Sleep 2s

# --- publish, RSVP, feedback ---
Type "mty event publish $ID"
Enter
Sleep 2.5s
Type "mty rsvp $ID"
Enter
Sleep 2s
Type "mty feedback add $ID --text 'great talks, would come again' --score 5"
Enter
Sleep 2.5s
Type "mty feedback list $ID"
Enter
Sleep 3.5s

# --- the site is static HTML, rendered on every write ---
Type "find out -type f | sort"
Enter
Sleep 4s
Type "clear"
Enter
Sleep 300ms
Type "glow -w 100 out/g/leipzig-gophers/go-wasm/index.md"
Enter
Sleep 7s

# --- what this is ---
Type "clear"
Enter
Sleep 300ms
Type "mty about"
Enter
Sleep 13s
