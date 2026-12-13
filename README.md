# tomato

a small pomodoro timer for the terminal, built with go and
[bubble tea](https://github.com/charmbracelet/bubbletea) +
[lip gloss](https://github.com/charmbracelet/lipgloss). completely ai slopped by
deepseek i did nothing. maybe ill port this to python someday

## run
download the repo and run:
```sh
go run .
```

or build a binary:

```sh
go build -o tomato .
./tomato
```

## keys

| key | action |
| --- | --- |
| `space` / `enter` / `p` | start, pause, resume |
| `s` / `n` | skip to the next phase (a skipped focus counts toward the set) |
| `r` | reset the current phase |
| `c` / `,` | open settings |
| `esc` | close settings, or quit when settings are closed |
| `q` / `ctrl+c` | quit |

## settings

press `c` (or `,`) to open the settings panel inside the timer card. move with
`↑`/`↓` (or `j`/`k`) and change values with `←`/`→` (or `h`/`l`). durations
change in one-minute steps and counts in single steps. the panel edits:

- **focus**, **short break**, **long break** — phase lengths
- **long break every** — how many focus sessions run between long breaks
- **sessions** — how many focus sessions make up a set
- **sound** — chime on phase changes (`on`/`off`)
- **font** — clock typeface (`classic` or a face from `numbers.txt`)

## fonts

the clock uses the **font** row in settings. `classic` is built in; the rest come
from `numbers.txt`, where each block is a font name followed by the glyph rows
for `1234567890:`. fonts with only 10 glyphs get a simple colon.

the file is read from the current directory or next to the binary, with an
embedded copy as a fallback. `→` cycles to the next font, `←` to the previous
one, and the chosen font is saved in your config.

## sound

when a phase changes (completes or is skipped), a short chime plays if **sound**
is on. it uses the system audio player (`afplay` on macos, `paplay`/`aplay`/
`ffplay` on linux, powershell on windows) and falls back to the terminal bell if
playback fails. some sandboxed or headless terminals block audio entirely; the
settings header then shows `audio failed`.

select the **sound** row and press `→` to turn it on and preview the chime, or
`←` to mute it. the setting is saved with the rest of your config.

## config

the settings file lives at the platform's user config directory:

- macos: `~/library/application support/tomato/config.json`
- linux: `~/.config/tomato/config.json`
- windows: `%appdata%\tomato\config.json`

it is plain json and can be edited by hand:

```json
{
  "work": "25m0s",
  "short_break": "5m0s",
  "long_break": "15m0s",
  "long_break_every": 4,
  "sessions": 4,
  "sound": true,
  "font": "classic"
}
```

invalid or out-of-range values fall back to defaults. durations must be between
1m and 3h, and the session counts between 1 and 12. configs written before
`sessions` existed use `long_break_every` as both the interval and the set size;
configs without `sound` default to on, and unknown font names fall back to
`classic`.

## flags

```text
-work duration              length of a focus session (default 25m)
-short duration             length of a short break (default 5m)
-long duration              length of a long break (default 15m)
-sessions int               focus sessions per set (default 4)
-long-break-every int       focus sessions between long breaks (default 4)
```

flag defaults reflect your saved config. flags override saved settings for that
run without rewriting the file. durations accept go duration strings such as
`50m`, `90s`, or `1h30m`:

```sh
./tomato -work 50m -short 10m -long 20m -sessions 8 -long-break-every 4
```

## test

```sh
go test ./...
```
