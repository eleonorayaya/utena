# Product requirements

What utena has to do, as decided with the owner. The design and the specs follow from this file.

## Now

- Drive coding agents that run in Rex panes: give an agent work, and know when it has finished, is blocked or has failed.
- See the activity of every agent in a Rex session at once.
- Answer a sign-off from `utena tui` as the owner: approve, request changes or reject, with one line of text where one is needed, after a confirm that shows the equivalent command. Any answer closes the question and lets the work that waits go on; utena gives the answer no other meaning, and records the answer, the text and who sent it on the question (`docs/api.md` T16).
- Work for agents on any host Rex can reach, through Rex's own `-S` and `REX_SERVER`.
- Support the task process in `docs/rules.md`: each task's roles live in one Rex session, as panes labelled by role. The orchestrator drives them through utena.
- Give task roles one shared place for work in progress, outside version control: the artifacts directory (`artifacts/` next to the repo checkout), which each role is started with access to. Settled documents are copied into the repo deliberately.

## How it's built

- Use Rex as the transport, runtime and supervisor wherever it can do the job, rather than reinventing it. Tight coupling to Rex is fine.
- The CLI mirrors Rex's command structure, flags, target rules and exit codes as closely as possible, unless that causes a problem. Any difference is written down, with why.
- Agents are addressed by pane label. A role's label is its role name.
- All product code reaches Rex only through `internal/rex`, which always passes `--autostart=false`.
- Packages outside the standard library need the owner's approval. Approved so far: chi, GORM, testify, OpenTelemetry, golangci-lint, `gorm.io/driver/postgres`, `jackc/pgx`, `github.com/glebarez/sqlite` (SQLite without cgo, on a fork of `modernc.org/sqlite`; it brings `glebarez/go-sqlite`, `modernc.org/sqlite`, `libc`, `mathutil` and `memory`, `dustin/go-humanize`, `google/uuid`, `mattn/go-isatty`, `remyoudompheng/bigfft` and `golang.org/x/sys` as indirect modules) and `spf13/cobra` (with `pflag` and `mousetrap`). For `utena tui` (approved by the owner, including the direct imports of `x/term` and `x/ansi`): `charm.land/bubbletea/v2`, `charm.land/bubbles/v2` (only `key` is imported), `charm.land/lipgloss/v2` and, imported directly, `github.com/charmbracelet/x/term` and `github.com/charmbracelet/x/ansi`; with their indirect modules `colorprofile`, `ultraviolet` (untagged), `x/termios`, `x/windows`, `displaywidth`, `uax29`, `go-colorful`, `go-runewidth`, `cancelreader`, `uniseg` (a pseudo-version) and `xo/terminfo`. Adding them raised `golang.org/x/sys`, `golang.org/x/sync` and `dustin/go-humanize`. Most were approved for the central-server design, so check they still fit before using them. For the document viewer of `utena tui` (approved by the owner): `charm.land/glamour/v2`, imported directly (MIT), with the indirect modules `alecthomas/chroma/v2` (MIT), `yuin/goldmark` (MIT), `yuin/goldmark-emoji` (MIT), `microcosm-cc/bluemonday` (BSD-3-Clause), `aymerick/douceur` (MIT), `gorilla/css` (BSD-3-Clause), `dlclark/regexp2` (MIT), `bits-and-blooms/bitset` (BSD-3-Clause), `srwiley/oksvg` and `srwiley/rasterx` (BSD-3-Clause), `charmbracelet/x/exp/slice` (MIT) and, from the Go project (BSD-3-Clause, licence files read), `golang.org/x/image`, `golang.org/x/net`; adding them raised `golang.org/x/crypto` (v0.17.0 to v0.53.0) and `golang.org/x/text` (v0.20.0 to v0.41.0), which the PostgreSQL driver and the other modules already used. Eight of these serve images and HTML sanitising, which the viewer turns off. For the S3 artifact store (approved by the owner, ut-0qi): `github.com/minio/minio-go/v7` at v7.1.0, imported only by `internal/s3objects`, with the indirect modules `cespare/xxhash/v2`, `go-ini/ini`, `klauspost/compress`, `klauspost/crc32`, `minio/crc64nvme`, `minio/md5-simd`, `philhofer/fwd`, `rs/xid`, `tinylib/msgp` and `zeebo/xxh3`; adding it raised `google/uuid` (v1.3.0 to v1.6.0) and `klauspost/cpuid/v2` (v2.2.3 to v2.2.11). v7.2.0 and later declare golangci-lint as a `tool` in their go.mod, which pulls its tree into the module graph and raises `alecthomas/chroma/v2` past what the viewer builds with, so the pin stays below v7.2.0 until that changes.
- The utena server runs on Postgres or SQLite, chosen by which of `server.database_url` and `server.sqlite` is set (see `docs/design.md`, "Utena server database").
- Remote hosts are part of the design from the start, reached through Rex, even before utena builds anything specific for them. utena never treats the machine it runs on specially.

## Wanted later, added only when a real need shows up

- Sessions that utena sets up itself, with their repo checkouts and branches, and removes when they're done.
- Stopping a session and starting it again, with its agents resumed in their conversations.
- Notifications on your own device when an agent somewhere is blocked or finished.
- A central utena server that holds the sessions across hosts.
- A UI, most likely Rex command-palette actions that call utena.
- Artifacts shared with roles on other hosts: when the first role runs on another host. The artifacts directory on the orchestrator's host is the home copy, and a role on another host gets a working copy that the orchestrator sends and brings back. At first only roles that read no code run there.
- History or backup of work in progress outside git: when work in progress is lost.
