# Xen Orchestra API notes

XOboard targets the public REST API under `/rest/v0` and the XAPI statistics
endpoints through the official Xen Orchestra Go SDK
(`github.com/vatesfr/xenorchestra-go-sdk v1.24.0`, packages `pkg/config`,
`pkg/apierror`, `v2/client` and `client`). This document records the exact
surface used, so a future XO version can be checked quickly.

## Authentication

Two mutually exclusive methods are supported by the client:

- a token in the `authenticationToken` cookie;
- a username and password exchanged through the official SDK's v1 JSON-RPC
  login: the SDK opens `/api/` over WebSocket, calls `session.signIn` and
  creates a REST token with `token.create`. The resulting token is sent as the
  `authenticationToken` cookie on the following REST requests.

The SDK v2 client's own `/auth/login` endpoint is not exposed by current XO 5
servers, so password connections use the official SDK's WebSocket login before
handing the token to the v2 REST client. The explicit token is preferred.
Sending both is a `400` on the XO side, so XOboard validates the configuration
before connecting.

```sh
curl -b authenticationToken=… https://xo.example.org/rest/v0/vms
```

`GET /rest/v0/users/me` validates the credentials and returns the current
account (`id`, `name`, `email`, `permission`).

## Collections

All collections are loaded in parallel with an explicit `fields` list. Without
`fields`, the REST API only returns `href` URLs.

| Collection | Fields used |
| --- | --- |
| `/vms` | identity, power state, `CPUs`, `memory`, `os_version`, addresses, tags, HA, start/install times, virtualization mode, secure boot, pool and host, VIF/VBD/snapshot lists, `creation` (date/template/user UUID) |
| `/hosts` | identity, power state, enabled, memory usage/size, CPU cores/sockets, version/build, address, product brand, pool, resident VMs |
| `/pools` | identity, master, default SR, HA, CPU topology, platform version, auto power on |
| `/srs` | identity, size, physical usage, type, content type, shared, maintenance, pool, container |
| `/networks` | identity, MTU, bridge, PIF/VIF lists, pool, automatic/bonded/locked |
| `/tasks` | identity, status, start/end, progress, `properties`, infos, warnings, method (limit 200) |
| `/vm-templates` | identity, description, CPUs, memory, OS version and pool for the read-only creation preview |

`GET /vms/:id` returns the full object for the inspector. The Raw JSON tab
re-encodes that record with two-space indentation.

`creation.user` is the UUID of the Xen Orchestra user account that created the
VM. VMs imported outside XO (for example XVA imports) have no `creation.user`;
XOboard reports their creator as not recorded. `GET /users` is loaded
best-effort for the users directory so creator UUIDs can be resolved to names;
restricted accounts that cannot list users still get the current account UUID
from `GET /users/me` and see raw UUIDs for other creators.

## Per-object endpoints used by the inspector

| Endpoint | Use |
| --- | --- |
| `GET /vms/:id/vdis?fields=…` | attached virtual disks |
| `GET /vifs/:id` | virtual interface details |
| `GET /vms/:id/stats` | live CPU usage, memory and memory-free series |
| `GET /hosts/:id/stats` | live per-core CPU usage and memory series |

The stats payload is an XAPI series:

```json
{
  "endTimestamp": 1739958540,
  "interval": 60,
  "stats": {
    "cpuUsage": [12.5, 13.1, null],
    "cpus": { "0": [ ... ], "1": [ ... ] },
    "memory": [ ... ],
    "memoryFree": [ ... ]
  }
}
```

XOboard keeps the whole series. `cpuUsage` is used when present; otherwise the
per-core `cpus` values are averaged at each timestamp. The memory series is
`memory - memoryFree`; when the guest does not report `memoryFree` (no guest
tools), the UI shows the allocated memory and marks usage as unavailable rather
than displaying 0%. Timestamps are derived from `endTimestamp` and
`interval` (one minute on a normal XO installation). The inspector polls the
stats endpoint every 20 seconds while it is visible; host stats used by the
overview inventory are cached for 15 seconds and limited to four concurrent
requests.

## Server-Sent Events

`GET /rest/v0/events` returns `text/event-stream`:

```
event: init
data: {"id":"0d8b28c6-e9bf-4c9d-a382-3c9e0d7cfbff"}

event: ping
data: {"ping":1765187444219}

event: update
data: {"$subscription":"VM","id":"770aa52a-…","name_label":"web-01","power_state":"Running"}
```

After `init`, XOboard subscribes to every watched collection:

```http
POST /rest/v0/events/<connection-id>/subscriptions
Content-Type: application/json

{"collection":"VM","fields":["*"]}
```

Subscription names are XAPI types (`VM`, `host`, `pool`, `SR`, `network`,
`task`). Event types are `add`, `update` and `remove`. `$subscription` maps the
event back to a collection.

The watcher keeps the stream open and reconnects with an exponential backoff
(1 s to 30 s). On every (re)connection it publishes a `sync` change for all
collections so views reload what they may have missed. A `404`/`405` on
`/events` switches to a 15-second polling loop, which publishes the same `sync`
changes.

The API server buffers events for slow clients (20 MiB by default) and closes
the stream when a client cannot keep up. XOboard only reads each event, maps it
to a collection and publishes a small `Change` value, so it never accumulates
object payloads.

## Version notes

- SSE and the `/rest/v0/events` subscription API appeared in Xen Orchestra
  5.113 / XO 6.
- The REST API is versioned as `/v0`; no breaking changes are expected inside
  this version.
- Non-admin accounts see only the objects allowed by RBAC. The inventory simply
  reflects that filtering.
- The built-in Swagger UI at `https://your-xo/rest/v0/docs` is the reference for
  fields not listed here.

## Console

The VM console is not part of the REST API. Xen Orchestra exposes a
WebSocket-to-TCP proxy:

```
ws(s)://xo.example.org/api/consoles/<vm-id>
```

XOboard implements an interactive RFB 3.8 client over that proxy:

1. Dial the WebSocket with `Cookie: token=<authentication-token>` and an
   `Origin` header matching the XO server.
2. Perform the RFB handshake with security type `None`.
3. Request a 32-bit true-colour pixel format (8 bits per component) and the
   raw encoding.
4. Request full then incremental framebuffer updates and decode the rectangles
   into an `image.RGBA`.
5. Forward keyboard and pointer input as RFB `KeyEvent` and `PointerEvent`
   messages. Keys use X11 keysyms (printable runes, modifiers and special
   keys), wheel clicks use RFB button bits 3-6, and pointer coordinates are
   clamped to the framebuffer bounds.

The REST token cookie is named `authenticationToken`; the console proxy uses
`token`. Both carry the same token value, but a request must use the matching
name. XOboard reads the token held by the SDK client (supplied directly, or
obtained by the SDK's WebSocket login for username/password connections) and
sends it as `token` on the console WebSocket.

The console forwards keyboard and mouse input like the XO web console. XOboard
still sends no XO lifecycle action: host-level operations remain read-only.

The implementation uses:

- `github.com/gorilla/websocket` for the upgrade, wrapped as a `net.Conn`;
- `github.com/mitchellh/go-vnc` for the RFB handshake and raw decoding.

The console is closed when the tab or the inspector is closed, and the
connection honours the `-insecure` TLS setting.

## AI assistant tools

The optional assistant is not part of the Xen Orchestra API. Its tools call the
same read-only SDK client through `internal/xo`: `get_overview` and
`list_resources` read the inventory snapshot, `get_resource` uses the SDK raw GET
helper, `get_stats` reads the XAPI stats endpoints and `get_vm_devices` resolves
disks and VIFs. `open_resource` and `navigate` only drive the XOboard UI. No
assistant tool calls a mutating endpoint.
