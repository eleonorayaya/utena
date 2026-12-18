# Product requirements

What utena has to do. The design and the specs follow from this file.

## Now

- Drive coding agents that run in Rex panes: give an agent work, and know when it has finished, is blocked or has failed.
- See the activity of every agent in a Rex session at once.
- Answer an approval question from `utena tui` as the person: approve, request changes or reject, with one line of text where one is needed, after a confirm that shows the equivalent command. Any answer closes the question and lets the work that waits go on; utena gives the answer no other meaning, and records the answer, the text and who sent it on the question (`docs/api.md` T16).
- Make a goal or a task from `utena tui`, as `utena work new` does: a key opens a one-line title prompt, then a confirm that shows the equivalent command; the new item is selected after the list is read again, and the approver defaults to the caller, as in the CLI (`docs/api.md` T19).
- Change the title of a goal or task from `utena tui`, as `utena work edit ID --title` does: a key opens a one-line prompt holding the current title, then a confirm that shows the equivalent command; the list is read again after it is sent, and an empty or unchanged title is refused (`docs/api.md` T20).
- Cancel a goal or task from `utena tui`, as `utena work cancel ID [--reason]` does: a key asks for an optional reason, then a confirm that shows the equivalent command and says that cancelling closes the item without approval; the server decides what may be cancelled and its refusal is shown (`docs/api.md` T21).
- Show the owner the goals in the `utena tui` Goals list, one row each; a goal's tasks are on its Goal page, so the list has no expand or collapse (`docs/api.md` T11).
- Show each goal's state as a word on the `utena tui` Goals list (waiting on you, blocked, working, ready, no tasks), the same states `utena work ls` prints, so the owner sees which goals are in progress and which are blocked, with or without colour (`docs/api.md` T11).
- Comment on lines of a document attached to a work item: a person or a reviewer writes comments on a line range of any version of an attachment, sends them as one review (with or without sending the item back), and the agent reads the open ones, replies and resolves them when it uploads the next version. A comment stays with its lines as new versions arrive, or is shown as outdated when they changed, and a resolved one can be reopened (`docs/api.md` C1 to C6).
- Work for agents on any host Rex can reach, through Rex's own `-S` and `REX_SERVER`.
- Support a team of agents splitting a goal into tasks.

## How it's built

- Use Rex as the transport, runtime and supervisor wherever it can do the job, rather than reinventing it. Tight coupling to Rex is fine.
- The CLI mirrors Rex's command structure, flags, target rules and exit codes as closely as possible, unless that causes a problem. Any difference is written down, with why.
- Agents are addressed by pane label.
- All product code reaches Rex only through `internal/rex`, which always passes `--autostart=false`.
- Packages outside the standard library need the person's approval. Approved so far: chi, GORM, testify, OpenTelemetry, golangci-lint, `gorm.io/driver/postgres`, `jackc/pgx`, `github.com/glebarez/sqlite` (SQLite without cgo, on a fork of `modernc.org/sqlite`; it brings `glebarez/go-sqlite`, `modernc.org/sqlite`, `libc`, `mathutil` and `memory`, `dustin/go-humanize`, `google/uuid`, `mattn/go-isatty`, `remyoudompheng/bigfft` and `golang.org/x/sys` as indirect modules) and `spf13/cobra` (with `pflag` and `mousetrap`). For `utena tui` (approved, including the direct imports of `x/term` and `x/ansi`): `charm.land/bubbletea/v2`, `charm.land/bubbles/v2` (`key`, `help`, `textinput` and `textarea` are imported), `charm.land/lipgloss/v2` and, imported directly, `github.com/charmbracelet/x/term` and `github.com/charmbracelet/x/ansi`; with their indirect modules `colorprofile`, `ultraviolet` (untagged), `x/termios`, `x/windows`, `displaywidth`, `uax29`, `go-colorful`, `go-runewidth`, `cancelreader`, `uniseg` (a pseudo-version) and `xo/terminfo`, and `github.com/atotto/clipboard` v0.1.4 (BSD-3-Clause, standard library only), imported by bubbles' `textinput` and `textarea`, as an indirect module. Adding them raised `golang.org/x/sys`, `golang.org/x/sync` and `dustin/go-humanize`. For the tests of `utena tui` (approved by the person): `github.com/charmbracelet/x/exp/teatest/v2`, with its indirect modules `x/exp/golden` and `aymanbagabas/go-udiff`. Most were approved for the central-server design, so check they still fit before using them. For the document viewer of `utena tui`: `charm.land/glamour/v2`, imported directly (MIT), with the indirect modules `alecthomas/chroma/v2` (MIT), `yuin/goldmark` (MIT), `yuin/goldmark-emoji` (MIT), `microcosm-cc/bluemonday` (BSD-3-Clause), `aymerick/douceur` (MIT), `gorilla/css` (BSD-3-Clause), `dlclark/regexp2` (MIT), `bits-and-blooms/bitset` (BSD-3-Clause), `srwiley/oksvg` and `srwiley/rasterx` (BSD-3-Clause), `charmbracelet/x/exp/slice` (MIT) and, from the Go project (BSD-3-Clause, licence files read), `golang.org/x/image`, `golang.org/x/net`; adding them raised `golang.org/x/crypto` (v0.17.0 to v0.53.0) and `golang.org/x/text` (v0.20.0 to v0.41.0), which the PostgreSQL driver and the other modules already used. Eight of these serve images and HTML sanitising, which the viewer turns off. For the S3 artifact store: `github.com/minio/minio-go/v7` at v7.1.0, imported only by `internal/s3objects`, with the indirect modules `cespare/xxhash/v2`, `go-ini/ini`, `klauspost/compress`, `klauspost/crc32`, `minio/crc64nvme`, `minio/md5-simd`, `philhofer/fwd`, `rs/xid`, `tinylib/msgp` and `zeebo/xxh3`; adding it raised `google/uuid` (v1.3.0 to v1.6.0) and `klauspost/cpuid/v2` (v2.2.3 to v2.2.11). v7.2.0 and later declare golangci-lint as a `tool` in their go.mod, which pulls its tree into the module graph and raises `alecthomas/chroma/v2` past what the viewer builds with, so the pin stays below v7.2.0 until that changes.
- The utena server runs on Postgres or SQLite, chosen by which of `server.database_url` and `server.sqlite` is set (see `docs/design.md`, "Utena server database").
- Remote hosts are part of the design from the start, reached through Rex, even before utena builds anything specific for them. utena never treats the machine it runs on specially.

## Wanted later, added only when a real need shows up

- Sessions that utena sets up itself, with their repo checkouts and branches, and removes when they're done.
- Stopping a session and starting it again, with its agents resumed in their conversations.
- Notifications on your own device when an agent somewhere is blocked or finished.
- A central utena server that holds the sessions across hosts.
- A UI, most likely Rex command-palette actions that call utena.
- History or backup of work in progress outside git: when work in progress is lost.
