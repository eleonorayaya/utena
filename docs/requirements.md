# Product requirements

The rules a reviewer checks every PR against. Anything more specific belongs in a goal or a task, the design and the code.

## What utena must do

- Drive coding agents that run in Rex panes: give an agent work, and know when it has finished, is blocked or has failed.
- Show the activity of every agent in a Rex session at once.
- Work for agents on any host Rex can reach, through Rex's own `-S` and `REX_SERVER`.
- Support a team of agents splitting a goal into tasks.
- Let a person answer an approval question: approve, request changes or reject. Any answer closes the question and lets the work that waits go on; utena gives it no other meaning, and records the answer, its text and who sent it.
- Let a person or a reviewer comment on lines of any version of a document attached to a work item, send the comments as one review (with or without sending the item back), and let the agent reply and resolve them. A comment stays with its lines as versions arrive, or is shown as outdated.
- Let `utena tui` do what a person does with the CLI. Every change it makes asks for a confirm that shows the equivalent command.

## How it's built

- Use Rex as the transport, runtime and supervisor wherever it can do the job, rather than reinventing it. Tight coupling to Rex is fine.
- All product code reaches Rex only through `internal/rex`, which always passes `--autostart=false`.
- utena reaches agents only through Rex (panes, keys, capture, events), so it works for agents on any host.
- Agents are addressed by pane label.
- The CLI mirrors Rex's command structure, flags, target rules and exit codes as closely as possible, unless that causes a problem.
- Remote hosts are part of the design, reached through Rex. utena never treats the machine it runs on specially.
- Keep it simple: build the smallest thing that meets the requirement (`docs/review/simplicity.md`).
- The utena server runs on Postgres or SQLite, chosen by which of `server.database_url` and `server.sqlite` is set.
- A package outside the standard library needs the person's approval, and this list changes only with it. Approved:
  - Direct: `chi`, `GORM`, `testify`, `OpenTelemetry`, `golangci-lint`, `gorm.io/driver/postgres`, `jackc/pgx`, `github.com/glebarez/sqlite`, `spf13/cobra`, `charm.land/bubbletea/v2`, `charm.land/bubbles/v2`, `charm.land/lipgloss/v2`, `charm.land/glamour/v2`, `github.com/charmbracelet/x/term`, `github.com/charmbracelet/x/ansi`, `github.com/charmbracelet/x/exp/teatest/v2`, `github.com/minio/minio-go/v7`.
  - Indirect: `github.com/atotto/clipboard`, `glebarez/go-sqlite`, `modernc.org/sqlite`, `libc`, `mathutil`, `memory`, `dustin/go-humanize`, `google/uuid`, `mattn/go-isatty`, `remyoudompheng/bigfft`, `golang.org/x/sys`, `pflag`, `mousetrap`, `colorprofile`, `ultraviolet`, `x/termios`, `x/windows`, `displaywidth`, `uax29`, `go-colorful`, `go-runewidth`, `cancelreader`, `uniseg`, `xo/terminfo`, `x/exp/golden`, `aymanbagabas/go-udiff`, `alecthomas/chroma/v2`, `yuin/goldmark`, `yuin/goldmark-emoji`, `microcosm-cc/bluemonday`, `aymerick/douceur`, `gorilla/css`, `dlclark/regexp2`, `bits-and-blooms/bitset`, `srwiley/oksvg`, `srwiley/rasterx`, `charmbracelet/x/exp/slice`, `golang.org/x/image`, `golang.org/x/net`, `golang.org/x/crypto`, `golang.org/x/text`, `golang.org/x/sync`, `cespare/xxhash/v2`, `go-ini/ini`, `klauspost/compress`, `klauspost/crc32`, `klauspost/cpuid/v2`, `minio/crc64nvme`, `minio/md5-simd`, `philhofer/fwd`, `rs/xid`, `tinylib/msgp`, `zeebo/xxh3`.
  - Keep `github.com/minio/minio-go/v7` below v7.2.0: later versions pull golangci-lint into the module graph and raise `alecthomas/chroma/v2` past what the viewer builds with.

## Wanted later, added only when a real need shows up

- Sessions that utena sets up itself, with their repo checkouts and branches, and removes when they're done.
- Stopping a session and starting it again, with its agents resumed in their conversations.
- Notifications on your own device when an agent somewhere is blocked or finished.
- A central utena server that holds the sessions across hosts.
- A UI, most likely Rex command-palette actions that call utena.
- History or backup of work in progress outside git.
