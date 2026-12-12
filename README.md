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
  "sessions": 4
}
```

invalid or out-of-range values fall back to defaults. durations must be between
1m and 3h, and the session counts between 1 and 12. configs written before
`sessions` existed use `long_break_every` as both the interval and the set size.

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
