# Architecture

XOboard is split into a currently read-only Xen Orchestra client (official Go
SDK v2), a model-provider client and agent loop (`internal/ai`) and a Fyne UI,
sharing `internal/i18n` for user-facing text. The UI never builds a Xen
Orchestra or model-provider request, and `internal/xo` and `internal/ai` never
import Fyne widgets; they only call `internal/i18n` for localized errors and
labels.

```
main.go
  └── internal/ui        Fyne shell, right dock, views, widgets
        ├── internal/ai   provider clients, agent loop, token budget, read-only XO tools
        ├── internal/xo   official XO Go SDK v2 client, models, inventory, tables, snapshot, events
        └── internal/i18n embedded catalog loaded into Fyne's lang bundle
```


## The XO layer

`internal/xo` owns every interaction with Xen Orchestra:

| File | Responsibility |
| --- | --- |
| `client.go` | official SDK v2 client setup, collection loading, single objects, XAPI stats |
| `types.go` | typed models for VMs, hosts, pools, SRs, networks, tasks, VDIs, VIFs |
| `inventory.go` (inside `client.go`) | parallel snapshot of all collections and lookup indexes |
| `tables.go` | deterministic list models (`Table`, `Row`, `Cell`) and pool filtering |
| `snapshot.go` | overview aggregation, attention list, storage ranking, recent tasks |
| `events.go` | SSE watcher and autobus publisher, with polling fallback |
| `console.go`, `console_input.go` | WebSocket RFB proxy, framebuffer decoding, RFB key and pointer input |
| `format.go` | byte, percentage, duration and tone formatting |

`internal/xo/client.go` builds the official Xen Orchestra Go SDK v2 client
(`github.com/vatesfr/xenorchestra-go-sdk v1.24.0`): `pkg/config.NewWithValues`
provides URL, credentials/token, TLS and timeout configuration, and
`v2/client.New` handles login, cookies, transport and `apierror` responses. The
v2 services are still WIP and their payload structs do not yet expose every
field XOboard renders, so REST reads go through the SDK's `client.TypedGet` and
`client.RawGet` helpers into XOboard's typed models instead of a custom HTTP
stack. SSE subscriptions use `client.TypedPost`; the event stream and console
WebSocket reuse the SDK client's base URL, token and transport because the SDK
does not expose them yet.

The `VMTemplates` method loads `/vm-templates` with the template disks, boot
and BIOS metadata for the creation form; it is a read like every other client
call. Template devices are loaded through `/vbds/:id`, `/vdis/:id` and
`/vifs/:id`, and ISO images through `/vdis`. The form never calls a write
endpoint and its Create button is disabled. Template, pool, storage, network,
ISO and host pickers are searchable completion entries whose popup height is
capped while the list scrolls. Searches split on separators and letter/digit
boundaries, so tokens can be entered in any order. A transparent `WheelScroll`
layer wraps the creation form, settings, inspector tabs and overview scrolls so
wheel events reach the outer scroll even over entries, whose internal scrollers
would otherwise consume them. Real creation will submit the built cloud-init
configuration and navigate to the new VM while it boots; vGPU, ACLs and
resource sets are not exposed by the REST API yet.

### Models

XO returns a lot of fields and adds new ones between versions. XOboard decodes
only the fields it renders into typed structs. The inspector also fetches the
raw object as `map[string]any` so the **Raw JSON** tab shows everything the
server returned, including fields the typed model ignores.

`Inventory.Index()` builds the identifier-to-name maps used by tables and the
inspector. `Client.Inventory` calls it automatically.

### Current read-only scope

This experimental milestone is read-only; write mode is planned next. `Client`
currently exposes no host mutation helper. Resource reads are `GET` requests
through the SDK client. The non-read exchanges are the SDK's WebSocket login
(`session.signIn` and `token.create` for username/password connections), the
SSE subscription requests (`POST /events/:id/subscriptions`) which do not
change infrastructure state, and the console WebSocket carrying RFB framebuffer
requests and guest input. None of them starts, stops, reboots, migrates,
snapshots or deletes a VM or host yet. Future write operations must go through
the same SDK client and require explicit operator confirmation.

## The UI layer

`internal/ui` is a state machine around one window:

- `App` owns the client, the inventory, the selected pool and the active view.
- `overview` renders the snapshot KPIs, the attention list, hosts, storage and
  recent tasks.
- `widgets.ResourceList` renders a `xo.Table` in a dense, filterable table; its
  `Filter` and `ResourceTable` are reusable widgets.
- `inspector*.go` renders one object in the Details tab of the right dock;
  cards, stats and media loading are split into their own files. VM
  configuration displays the resolved creator when recorded.
- `dock.go` is the right-hand overlay dock: Details and Assistant tabs, the
  draggable resize handle (double-click toggles wide), and the placeholder.
- `assistant*.go` is the optional AI assistant page, settings form, config and
  read-only XO tools.
- `sidebar` and the screen orchestration live in `ui`; the top bar is the
  `widgets.TopBar` component.
- `connect.go` is the Settings dialog (saved clusters, token/credentials,
  interface widths, assistant settings).
- `clusters.go` persists saved cluster profiles and their optional tokens.
- `createvm.go`, `createvm_form.go`, `createvm_devices.go`,
  `createvm_install.go` and `createvm_advanced.go` are the read-only New VM
  preview: pool, template, performance, install settings, interfaces, disks,
  advanced options and summary. Template VBDs/VDIs and VIFs are resolved with
  GET requests.
- `console_window.go` owns the external OS windows and their lifecycle.
- `about.go` renders the About dialog: project name and version from
  `runtime/debug.ReadBuildInfo` (no linker flags), thanks to Fyne and the Xen
  Orchestra Go SDK with links, and a note about metal3d's experimental Fyne
  branch for Wayland CSD and no-cgo. It opens from the sidebar footer and the
  server menu and uses the official Xen Orchestra badge.
- `palette.go` is the `Ctrl K` quick jump.
- `widgets` contains the component layer: top bar, status bar, console panel,
  filter, completion select, wheel scroll wrapper, resource list/table, card,
  KPI, meter, navigation row, chip, `CopyAction` and JSON view. `CopyAction`
  briefly switches to a success-tinted surface with a check mark after copying
  the resource name, raw JSON or an assistant reply.
  Composite components implement the small `widgets.Component` contract
  (`Widget() fyne.CanvasObject`); reusable Fyne widgets embed `Entry` or `Table`
  where that is the natural base (`Filter`, `ResourceTable`).

### Localisation

All user-visible strings use English source keys passed through `tr`/`trf`/
`trSafe` in UI packages or `i18n.T`/`Tf`/`TSafe` in `internal/xo` and
`internal/ai`. `internal/i18n` embeds `translations/fr.json` and registers it
with Fyne's `lang` bundle, so the interface follows the desktop locale: French
locales receive the French catalog and English is the source and fallback.
`TSafe` translates only keys present in the catalog so dynamic API names,
addresses, tags and unknown statuses pass through unchanged; known statuses
(PowerState, task status, SR/network states), table headers, snapshot summaries
and `FriendlyError` messages are catalog entries too.

The assistant keeps model-facing prompts, tool descriptions, JSON schemas and
tool outputs in English for predictable model behavior, while the assistant
page, status summaries, validation and provider errors, settings and
conversation controls are translated. The system prompt receives
`interfaceLanguageName()` from the active locale so model replies follow the
interface language.

Tests set `i18n.ForceEnglish = true` from each tested package's `_test.go`
initializer so assertions and screenshots stay English on any host locale.
`internal/i18n/i18n_test.go` verifies the catalog is valid, translations are
non-empty, format directives and newline counts match their keys, every
statically referenced translation key exists, and detail-pair labels are
covered. go-i18n reserves flat message field names such as `ID` and
`Description`; those labels are identical in French and intentionally use
`trSafe` without catalog entries.

### Rendering model

The main pane is a stack: the current page (overview or list) plus the right
dock overlay. The dock is not a split pane; it is pinned to the right edge with
a custom layout, has a draggable left resize handle and paints an opaque
background. It hosts the Details inspector and the Assistant tab; closing
Details keeps the Assistant open when it is active, and navigation leaves an
open Assistant dock in place. This keeps the Wayland client-side decoration
frame stable when the dock opens, closes or resizes, which is why Matelot uses
the same approach.

The navigation panel comes from `fyne.io/x/fyne/widget/sidebar`. It is docked
when there is room and becomes an overlay below the breakpoint, so the window
can shrink on a laptop screen.

Responsive cards use the fyne-x `container.NewResponsive` container and its
breakpoint ratios. The overview uses a `reflowScroll` that measures its content
again after a resize, because a responsive container changes its row count
during layout.

### Inventory refresh

```
SSE event ─► autobus channel ─► SubscribeWhenQuiet ─► loadInventory
                                                          │
                             Client.Inventory (parallel GETs)
                                                          │
                             snapshot + table rebuild on the Fyne thread
```

- The quiet period is 750 ms and the maximum delay is 3 s.
- A refresh already in flight drops background requests and replays them once.
- A 60-second safety refresh covers missed events.
- The inspector loads its own object, disks, interfaces and stats on demand.

### Console

The Console tab is lazy: it connects when selected and closes when another tab
is selected or the inspector closes. `internal/xo/console.go` wraps the XO
WebSocket proxy in a `net.Conn`, performs an RFB 3.8 handshake with no
authentication (the WebSocket cookie carries the session), requests raw 32-bit
frames and decodes them into an `image.RGBA`. The UI takes a snapshot copy and
updates a Fyne `canvas.Image`.

`internal/xo/console_input.go` writes RFB `KeyEvent` and `PointerEvent`
messages as single WebSocket frames. A mutex serializes input with incremental
framebuffer requests, and pointer coordinates are clamped to the framebuffer.
`widgets/console_input.go` translates Fyne events: printable runes and AltGr
compositions become X11 keysyms from `TypedRune`, held modifiers and command
combinations (Ctrl, Alt, Super, Shift, AltGr) use `KeyDown`/`KeyUp`, special
keys map to X11 navigation/function keysyms, and Tab is captured by the console.
The stage implements desktop mouse, hover, drag and scroll handlers; positions
are mapped through the same contain fit as the framebuffer image, and the wheel
emits RFB wheel button clicks. Losing focus or detaching releases held keys and
pointer buttons so nothing sticks in the guest.

The console proxy uses the `token` cookie, not the REST `authenticationToken`
cookie, with the same token value. XOboard reads the SDK client's token (an
explicit token, or the one the SDK obtained through its WebSocket login for
username/password) and presents it under the expected cookie name on the
console WebSocket.

The console tab itself is the `widgets.ConsolePanel` component. The **Window**
button detaches it to a separate Fyne/OS window. While
that window exists, the VM's Console tab keeps a placeholder and never opens a
second session. Closing the OS window clears the external state; the tab
reconnects automatically only if it is still selected. On Wayland, `RequestFocus`
is a no-op in Fyne, so **Focus window** recreates the OS window; the compositor
maps the new window on top and the RFB session reconnects.

### Assistant

The optional assistant is disabled by default and configured in Settings →
Assistant. `internal/ai` has no UI dependency (it uses `internal/i18n` only for
user-facing error strings) and implements two providers:
Ollama's native chat API and any OpenAI-compatible `/v1/chat/completions`
endpoint, including streaming deltas, tool calls, token usage, model discovery
and reasoning content. `internal/ai/think.go` strips inline ``<think>`` tags from
streamed answers and exposes reasoning separately; `tokens.go` trims history to
the configured context window while keeping tool calls and results paired.

The sidebar Assistant row is always visible. Selecting it while the assistant
is disabled or has no model opens Settings on the Assistant tab instead of the
dock; saving a valid configuration then opens the dock and focuses the prompt.
Disabling an enabled assistant also closes an open assistant dock. The
conversation is ephemeral and lives as long as the app shell, so switching
tabs, closing the dock or navigating preserves it. Turns run on their own
goroutine and publish lifecycle events on the autobus channel
`assistant.events`; the sidebar Assistant row shows running/approval/unread
badges and the status bar mirrors the state. Every XO tool is read-only:
`get_current_user`, `list_users`, `get_overview`, `list_resources` (with
optional pool and VM creator filters), `get_resource` (raw JSON),
`get_stats` (live XAPI CPU/memory), `get_vm_devices`, `open_resource` and
`navigate` (which can also apply the visible resource-list filter). VM
ownership uses `creation.user`, a user UUID; `get_current_user` and the
best-effort `/users` directory resolve names, and imported/legacy VMs with no
creation block are explicitly reported as having no recorded creator. The VM
list filter also matches resolved creator names, and the inspector shows
"Created by". The tool framework still supports approval gating for future
sensitive or mutating actions, but XOboard exposes none. The sticky context
note includes the server, account UUID/contact fields, active pool filter,
active list filter, main view, inspected resource, inventory counts and
current time.

### Charts and stats freshness

`Client.stats` keeps the XAPI series, not only the latest value. The inspector
turns the samples into `charts.Sample` values and draws CPU and used-memory
curves. XAPI samples are one minute apart; the inspector polls the endpoint
every 20 seconds while it is visible. A halted VM or stopped host has no live
counters, so its card falls back to the object's memory record.

### Threading

All widget mutations run inside `fyne.Do`. Network work, SSE parsing, RFB frame
decoding, assistant turns and the event subscription callbacks run on their own
goroutines. Sequence counters (`connectSeq`, `loadSeq`, inspector `seq` and the
assistant run id) discard late responses after a reconnection, a pool change or
a different object selection.

## Preferences

Fyne preferences store:

- the active `server`, `username` and `insecure` flag;
- `pool`, `ui.sidebarWidth`, `ui.inspectorWidth`;
- the saved clusters and their optional remembered tokens under the `clusters`
  key, encoded as JSON in Fyne's application config directory
  (`~/.config/fyne/tech.vates.xoboard/` on Linux, directory mode `0700`).
  Settings under the former `org.metal3d.xoboard` Fyne ID are moved
  automatically on first start; existing non-empty settings under the new ID
  are never overwritten;
- `ui.disableDesktopScale`;
- `update.dismissedVersion` for the release version the operator asked not to
  be notified about again;
- assistant settings under `assistant.*` (enabled, provider, base URL, model,
  optional API key, system prompt, context window, max tokens). The
  conversation itself is never persisted. `XOBOARD_AI_API_KEY` overrides the
  stored API key at runtime.

Older installations are migrated automatically on first start from the
standalone `~/.config/xoboard/clusters.json` and single-cluster `token` files;
those files are removed afterwards and the legacy directory is removed when
empty. The password is never persisted, and the XO token and password are never
logged.

On Linux, `desktop_scale_linux.go` reads `text-scaling-factor` from the XDG
settings portal (`org.gnome.desktop.interface`) after the Fyne app is created
and before the window is opened, then exports it as `FYNE_SCALE`. A portal
`SettingChanged` subscription updates the scale live; applying the current
theme triggers Fyne's driver to reload it. The opt-out is stored in Fyne's
application preferences (`ui.disableDesktopScale`) and defaults to `false`. An
explicit `FYNE_SCALE` environment variable wins.

## Testing

- Unit tests cover formatting, tables, snapshots, HTTP authentication, JSON
  decoding, RFB input framing and the SSE protocol with `httptest`. Console
  input mapping is tested with a fake input sink for keyboard, pointer, drag,
  wheel, focus-loss and detach behaviour. `internal/ai` tests cover providers,
  streaming, tool calls, token budgeting and reasoning extraction; UI tests
  cover assistant rendering, dock persistence and the read-only XO tools.
- `internal/i18n` tests validate the French catalog (non-empty values, format
  placeholders, newlines, source-key coverage and detail labels). Package test
  initializers set `i18n.ForceEnglish` so UI tests and captures run in English
  regardless of the host locale.
- `TestShellRender` builds the complete shell from a synthetic inventory and
  captures the overview, list, inspector, assistant and settings through
  Fyne's test canvas.
- The live tests are built with the `live` tag and additionally require
  `XOBOARD_TEST_SERVER`, `XOBOARD_TEST_TOKEN_FILE` and `XOBOARD_TEST_VM`. They
  validate a real token, inventory, SSE watcher and a single named VM console.
  They never iterate over running VMs or open a console on an arbitrary VM.

## Current limitations and planned work

- **Charts in the overview.** The inspector already plots the series; an
  aggregate pool/host chart on the overview is a future extension.
- **Write mode.** This experimental milestone has no write actions yet.
  Start/stop/reboot/migrate/snapshot/delete and real VM creation are planned
  for a future write-mode milestone with explicit operator confirmation. The
  console is currently the only input-forwarding surface, and the assistant
  tools are read-only for now.
- **Additional locales and locale-aware formatting.** English source strings
  and a complete French catalog are bundled and follow the desktop locale;
  further languages can plug into the same `internal/i18n` catalog. Number,
  date and compact duration formatting still use their current neutral forms
  instead of locale-specific separators or ordering.
