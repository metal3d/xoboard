<p align="center">
  <img src="internal/ui/icons/xo-badge.png" alt="Xen Orchestra badge" width="150">
</p>

# XOboard

**XOboard** is an experimental desktop viewer for
[Xen Orchestra](https://xen-orchestra.org). It is built with
[Fyne](https://fyne.io) and the official
[Xen Orchestra Go SDK v2](https://github.com/vatesfr/xenorchestra-go-sdk), and
gives you a dense, keyboard-friendly window on your virtual machines, hosts,
storage repositories, networks and tasks.

It is not a replacement for the Xen Orchestra web interface: it is a quick
desktop companion for inspecting and, eventually, managing an existing
infrastructure. The current milestone is read-only while the foundation is
being validated; write mode is planned next.

![Status](https://img.shields.io/badge/status-work%20in%20progress-orange)

Source repository: [github.com/metal3d/xoboard](https://github.com/metal3d/xoboard)

> **Upgrading from 0.1.0 or 0.1.1:** those releases do not include the update
> checker and cannot notify you about newer versions. Install 0.1.2 or later
> manually once; starting with 0.1.2, newer releases are announced at startup.

## Screenshots

All screenshots use a synthetic lab inventory from the test suite; no real
infrastructure is shown.

| | |
|:--:|:--:|
| ![Infrastructure overview](docs/overview.png) | ![Virtual machines](docs/vms.png) |
| **Infrastructure overview** — live inventory, KPIs, attention list, host usage and storage. | **Virtual machines** — searchable list with state, resources, IP, host, pool, tags and creator search. |
| ![Virtual machine inspector](docs/inspector.png) | ![AI assistant](docs/assistant.png) |
| **Inspector** — configuration, live XAPI usage, charts, disks, interfaces, console and raw JSON. | **Assistant** — optional local or OpenAI-compatible assistant with read-only inventory tools. |
| ![New VM preview](docs/createvm.png) | ![About XOboard](docs/about.png) |
| **New VM preview** — the full creation form, searchable pickers and cloud-init settings; Create stays disabled in this milestone. | **About** — build info, thanks to Fyne and the Xen Orchestra Go SDK, and the experimental Fyne branch note. |
| ![Quick jump](docs/palette.png) | ![Narrow layout with sidebar overlay](docs/narrow-sidebar.png) |
| **Quick jump** — `Ctrl K` jumps across every resource in the current inventory. | **Narrow layout** — the sidebar collapses into an overlay on small windows. |
| ![Settings](docs/settings.png) | ![Raw JSON](docs/json.png) |
| **Settings** — saved clusters, connection, interface scaling and Assistant settings. | **Raw JSON** — the full server record in its original field order. |
| ![Interactive console](docs/console.png) | ![Console in external window](docs/console-external.png) |
| **Console** — the VM screen over Xen Orchestra's RFB WebSocket proxy. | **External console** — move the console to its own OS window and reconnect safely. |

## What it does

- **Inventory at a glance** — VMs, hosts, resource pools, storage repositories,
  networks and recent tasks. Every table is specific to its resource type and
  searchable, with a `Problems` filter for objects that need attention.
- **Overview** — running VMs, online hosts, allocated vCPUs and memory, storage
  usage and pools, plus a "needs attention" list for disabled or stopped hosts,
  storage in maintenance, paused VMs and recent failed tasks.
- **Inspector** — state, placement, resources, configuration (including the VM
  creator when XO records `creation.user`), guest addresses, attached disks,
  virtual interfaces, resident VMs, task messages and the full raw JSON. Copy
  actions for the resource name, raw JSON and assistant replies flash a visible
  check mark and success highlight.
- **Live charts and meters** — the inspector plots the last two hours of XAPI
  CPU and memory samples with the fyne-x charts widget. Samples are one minute
  apart and refresh every 20 seconds while the inspector is visible.
- **Interactive VM console** — connects through Xen Orchestra's WebSocket RFB
  proxy (`/api/consoles/<vm-id>`) and forwards keyboard, pointer, drag and wheel
  input to the guest. **Window** detaches the console into a real OS window; on
  Wayland, **Focus window** recreates it when the compositor cannot raise the
  existing window.
- **VM creation preview (read-only for now)** — follows Xen Orchestra's creation flow:
  choose a pool, search a template from that pool, configure vCPUs, RAM and
  topology, cloud-init settings (SSH keys from the account profile, custom
  user/network config, ISO/DVD) or PXE, interfaces, disks, fast clone and
  advanced options. The form currently loads everything with GET requests and
  its Create button is disabled.
- **Live updates** — a server-side event watcher consumes `/rest/v0/events` and
  publishes change hints on [autobus](https://metal3d.org/autobus) channels.
  Views reload a fresh snapshot after a quiet period. When SSE is unavailable,
  XOboard falls back to a 15-second poll.
- **Pool filter** — scope every view to one Xen Orchestra pool, like a namespace
  filter in a Kubernetes client.
- **Quick jump** — `Ctrl K` searches VMs, hosts, pools, storage repositories and
  networks across the current inventory.
- **Localized interface** — follows the desktop locale. All user-visible strings
  go through Fyne's translation bundle with a complete bundled French catalog;
  English remains the source language and fallback. The assistant is instructed
  to reply in the interface language as well.
- **Desktop native** — follows the desktop light/dark preference with a compact
  theme based on the Vates palette. The **About** dialog is available from the
  sidebar footer and the server menu.

## AI assistant (optional)

Configure Ollama or any OpenAI-compatible `/v1/chat/completions` endpoint in
**Settings → Assistant**. The assistant streams Markdown answers and optional
reasoning, keeps the conversation in memory for the session only, and never
writes the conversation to disk.

In this read-only milestone its tools are: `get_current_user`, `list_users`,
`get_overview`, `list_resources` (with optional pool and VM creator filters),
`get_resource`, `get_stats`, `get_vm_devices`, `open_resource` and `navigate`
(which can also set the visible resource-list filter). It knows the connected
account's user UUID, resolves `creation.user` creator names and reports imported
or legacy VMs as having no recorded creator. It cannot currently start, stop,
reboot, migrate, snapshot or delete anything; write mode will add mutation
paths deliberately with explicit confirmation.

The sidebar **Assistant** row is always visible. Selecting it before the
assistant is enabled and configured opens **Settings → Assistant** directly;
saving a valid configuration opens the assistant dock and focuses the prompt.
While a turn is running or a reply is waiting, the row shows status badges. The
API key is stored in local preferences or overridden by `XOBOARD_AI_API_KEY`.

## Experimental status: read-only for now

XOboard is experimental. Read-only is the current milestone, not a permanent
limit: write mode is planned for a future milestone once the read-only
foundation and its safety UX are solid.

- All Xen Orchestra REST access goes through the official Go SDK v2
  (`github.com/vatesfr/xenorchestra-go-sdk v1.24.0`). In the current milestone
  the only non-read exchanges are SDK login for username/password connections,
  SSE subscription POSTs and the console WebSocket. The console is currently
  the only surface that forwards input to a guest.
- Host lifecycle actions — start, stop, reboot, migrate, snapshot and delete —
  are not available yet. They are planned for write mode with explicit
  confirmation instead of being omitted permanently.
- The New VM form is currently a **preview**: it does not post a create request
  yet. Write mode will submit the built configuration and open the new VM view
  while it boots.
- vGPU, ACLs and resource sets are not exposed by the REST API yet. Backup,
  replication and scheduling views are not implemented.
- The password is never stored, and tokens and passwords are never logged.

## Requirements

- Xen Orchestra **5.113+** or **XO 6+** for the REST API, the SSE event stream
  and the `/rest/v0` endpoints. Older versions may work without live events.
- Go 1.27+. The experimental no-cgo Fyne branch uses purego GL and GLFW, so the
  usual Fyne C development headers (`libgl1-mesa-dev`, `xorg-dev`,
  `libxkbcommon-dev`, `libwayland-dev`, `libegl1-mesa-dev`) and the separate
  GL/GLFW replace are no longer needed. Building with `CGO_ENABLED=0` also
  removes the C compiler requirement; a normal build only uses the C toolchain
  for purego's libc shim. At runtime the desktop still provides its OpenGL
  driver and, depending on the session, `libwayland-client` or the X11
  libraries.

## Build and run

```sh
make build                 # builds with -tags wayland
CGO_ENABLED=0 make build   # same, without a C compiler
./xoboard
```

On an X11-only system, build without the Wayland tag:

```sh
make build TAGS=
```

`make release` builds the two release binaries into `dist/` without the Fyne
CLI: `XOboard-<version>-linux-amd64` (built with `CGO_ENABLED=0`) and
`XOboard-<version>-windows-amd64.exe` (GUI executable with icon, manifest and
version resource embedded), plus `SHA256SUMS`. Use `make package-linux` or
`make package-windows` for one target, and override `ARCH=arm64` or `DIST=...`
when needed.

The repository replaces Fyne with the metal3d forks and snapshots used by
Matelot (see `go.mod`). `fyne.io/fyne/v2` points at the experimental no-cgo
branch (purego GL and GLFW), and `fyne.io/x/fyne` at the matching integration
snapshot that keeps the charts and sidebar widgets alongside the Wayland and
theme fixes XOboard relies on.

Version information in the sidebar and **About** dialog comes from Go build
info (`runtime/debug.ReadBuildInfo`); no linker flags are needed. Local builds
show a compact `dev <commit>` in the sidebar (and the full Go pseudo-version in
**About**), while tagged builds show the module version. `FyneApp.toml` is also
embedded in the executable, so Fyne reports the declared application name,
ID, version and build even when the binary runs outside the source tree.

To publish a release, update `Version` and `Build` in `FyneApp.toml`, commit,
then push a matching tag such as `v0.1.0`. The release workflow checks that the
tag matches `FyneApp.toml`, runs the tests, builds `dist/`, generates release
notes with git-cliff (`cliff.toml`) and attaches the binaries and
`SHA256SUMS` to the GitHub release.

When a local or downloaded binary starts and XOboard is not installed for the
current user, it offers to install itself to `~/.local/bin/xoboard` with a
desktop entry and icon under `~/.local/share`. The **Installation…** row in the
sidebar footer shows the current state and can install or uninstall the
per-user copy (Linux).

At startup, XOboard also checks the public GitHub releases Atom feed
(`https://github.com/metal3d/xoboard/releases.atom`) in the background. If a
newer stable release exists, a dialog reports the available version and can
open the release page; **Don't notify me for this version** stores
`update.dismissedVersion`. Network or feed errors are ignored silently, and
prereleases do not trigger the prompt. Update notifications start with 0.1.2;
older releases (0.1.0 and 0.1.1) cannot self-report newer versions.

## Connect

Open **Settings** from the top-bar gear button or use **Connection…** at the
bottom of the sidebar. Enter an optional cluster name, the Xen Orchestra URL, and
either a token or a username and password.

The **Saved clusters** section keeps several Xen Orchestra connections. Pick a
cluster to fill the form, use **Save** to store the values without connecting,
and **Forget** to remove it. A successful connection updates the active cluster
automatically. The server menu also lists saved clusters for quick switching; a
cluster without a remembered token reopens Settings instead.

On Linux, XOboard follows the desktop text scaling factor through the XDG
settings portal and updates `FYNE_SCALE` live when that factor changes.
**Do not scale the interface with the desktop font size** in Settings opts out.
An explicit `FYNE_SCALE` environment variable takes precedence.

A token can be created from a shell with:

```sh
xo-cli create-token xo.example.org admin@example.org
```

The token is sent as the `authenticationToken` cookie, exactly like the XO web
interface. Username/password is exchanged by the official SDK's WebSocket
login (`session.signIn` then `token.create`), and the resulting token is reused
on REST requests. XOboard never sends both.

### Startup options

```sh
./xoboard -server https://xo.example.org -token-file ~/.config/xo/token
./xoboard -server https://xo.example.org -user admin@example.org -password '…'
./xoboard -server https://xo.example.org -token-file ~/.config/xo/token \
          -pool lab -view vms -select web-01 -tab configuration
```

| Flag | Description |
| --- | --- |
| `-server` | Xen Orchestra URL |
| `-token` | authentication token |
| `-token-file` | read the token from a file |
| `-user`, `-password` | credentials (used when no token is given) |
| `-insecure` | skip TLS certificate verification (self-signed XO) |
| `-pool` | pool name or identifier to filter at startup |
| `-view` | `vms`, `hosts`, `pools`, `srs`, `networks` or `tasks` |
| `-select` | object name to open in the inspector |
| `-tab` | `overview`, `configuration`, `disks`, `network`, `console` or `raw json` |
| `-csd` | draw the window title bar in Fyne (default `true`) |
| `-screenshot` | development helper: write a PNG and quit |

Environment variables are also read: `XOBOARD_SERVER`, `XOBOARD_TOKEN`,
`XOBOARD_TOKEN_FILE`, `XOBOARD_USER`, `XOBOARD_PASSWORD`,
`XOBOARD_INSECURE`.

### Preferences

Active server, username, last pool and view, interface widths, saved clusters
and remembered tokens are stored by Fyne in its application preferences
(`~/.config/fyne/tech.vates.xoboard/preferences.json` on Linux), inside
Fyne's private application directory. On first start, preferences from the old
`org.metal3d.xoboard` application ID are moved to
`~/.config/fyne/tech.vates.xoboard/`. Older standalone installations are
migrated automatically from `~/.config/xoboard/clusters.json` and single-cluster
`token` files, which are removed afterwards. The desktop scaling
opt-out is stored under `ui.disableDesktopScale` and read after the Fyne app is
created but before the window is opened. Assistant settings (enabled flag,
provider, base URL, model, system prompt, context window, max response and
optional API key) use the `assistant.*` preference keys.

## Keyboard

| Shortcut | Action |
| --- | --- |
| `Ctrl K` | Quick jump to a VM, host, pool, storage repository or network |
| `Ctrl J` | Toggle the AI assistant in the right dock |
| `Ctrl R` | Refresh the inventory |
| `Esc` | Close the current dialog |

## Project layout

```
main.go
metadata.go        embeds FyneApp.toml metadata for plain `go build` binaries
tools/package      release binary builder (Linux ELF, Windows PE resources)
internal/appmeta   FyneApp.toml parser
internal/update    GitHub releases Atom feed checker and version comparison
internal/i18n      embedded translation catalog loaded into Fyne's lang bundle
internal/xo        official XO Go SDK v2 client, models, inventory, tables, snapshot, SSE watcher, RFB console
internal/ai        assistant provider clients (Ollama, OpenAI-compatible), agent loop, token budget, reasoning filter
internal/ui        shell, dock, overview, inspector, assistant, settings, About, VM preview, quick jump
internal/ui/widgets  top bar, status bar, console panel, filter, completion select, resource list/table, cards, KPI, meter, JSON view
docs               screenshots and design notes
.github/workflows  tests and tag release automation
```

The XO access layer has no Fyne widget dependency (it uses `internal/i18n` for
localized user-facing errors) and is built on the official Xen Orchestra Go SDK
v2. It can be unit-tested with `httptest` and used against a real XO through the
opt-in live tests. See [docs/architecture.md](docs/architecture.md) for design
details and [docs/xo-api.md](docs/xo-api.md) for the REST/SDK notes.

The event flow is:

```
/rest/v0/events (SSE) ──► Watcher ──► autobus channel xo.events.<collection>
                                             │
                    views ◄── SubscribeWhenQuiet (750 ms, max 3 s)
                      │
                      └── reload a full inventory snapshot
```

Views never apply individual event payloads. An event only invalidates state;
the next snapshot is authoritative. This keeps the UI consistent when events
are missed or coalesced. If the SSE endpoint is missing, the watcher publishes a
sync event every 15 seconds and the status bar says `polling · 15s`.

## Testing

```sh
make test
```

GitHub Actions runs `go vet`, the test suite and a build in `.github/workflows/tests.yml` with `CGO_ENABLED=0`. Tag pushes run `.github/workflows/release.yml`, which builds the Linux and Windows binaries, creates the git-cliff release notes and publishes the GitHub release.

The live integration tests are opt-in, built behind the `live` tag and pinned to
one explicitly named VM. They never pick a random running VM and are not
compiled by the normal test command:

```sh
XOBOARD_TEST_SERVER=http://10.1.0.222 \
XOBOARD_TEST_TOKEN_FILE=$PWD/.git/xotoken \
XOBOARD_TEST_VM=XOA \
go test -tags "wayland live" ./internal/xo/ -run TestLiveXO -v

XOBOARD_TEST_SERVER=http://10.1.0.222 \
XOBOARD_TEST_TOKEN_FILE=$PWD/.git/xotoken \
XOBOARD_TEST_VM=XOA \
go test -tags "wayland live" ./internal/ui/ -run TestLiveConsoleRender -v
```

Opening a console is a real session on the XO side; use a test VM, not a
production one.

Set `XOBOARD_RENDER=/tmp/xoboard` before `go test ./internal/ui/ -run
TestShellRender` to write headless PNG captures of the views. Translation tests
verify that every source string has a non-empty French translation with matching
format directives; UI tests force English with `i18n.ForceEnglish` so assertions
and captures stay stable on any desktop locale. The synthetic inventory in
`internal/ui/render_test.go` is what produced the screenshots above.

## Credits and thanks

- **[Fyne](https://fyne.io)** — the open-source cross-platform Go GUI toolkit
  for desktop, mobile and web applications. Many thanks to the Fyne project
  and to the [fyne-x](https://github.com/fyne-io/fyne-x)
  widgets for charts, sidebar and responsive layouts.
- **Experimental Fyne branch** — XOboard uses metal3d's experimental Fyne branch
  for Wayland client-side decorations (CSD) and the no-cgo build (purego GL and
  GLFW). This is noted in the About dialog as well.
- **[Xen Orchestra Go SDK](https://github.com/vatesfr/xenorchestra-go-sdk)** —
  thanks to the Xen Orchestra Go SDK project, which handles REST access,
  authentication and API errors for XOboard.
- **[Xen Orchestra](https://xen-orchestra.org)** — Xen Orchestra and its badge
  are trademarks of Vates SAS. XOboard uses the official Xen Orchestra badge
  from the [Vates brand resources](https://vates.tech/fr/a-propos-de-vates/ressources-marketing-et-charte-graphique/)
  unchanged for the README, application icon, sidebar and About dialog. XOboard
  is an independent project and is not affiliated with Vates.

## Status

Work in progress. The current read-only milestone has the XO foundation, live
charts, interactive console, optional AI assistant, localized interface
(English source with a bundled French catalog) and build-info About dialog in
place. VM creation is still a preview; write mode, real VM creation and
lifecycle actions with explicit confirmation are the next planned milestone.
Additional languages can use the same `internal/i18n` catalog; locale-specific
number/date formatting is left for a later pass.
