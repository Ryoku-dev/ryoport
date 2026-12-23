# Ryoport architecture

One Go binary, `ryoport`, holds the window and everything behind it. The UI is
Gio; the backend is plain Go packages the UI calls in-process. The old Ryoport
was a Quickshell app that shelled out to a Bash engine and three helper
binaries and parsed their JSON on every refresh. That loop is gone, but the
command names and their JSON stay, so scripts and Ryoku's command catalogue
keep working.

## Packages

| Package | Owns |
|---|---|
| `cmd/ryoport` | `main`: dispatch on `argv[0]` and the first argument, single instance, start the window |
| `internal/model` | shared types: resource IDs, kinds, states, jobs, events, alerts, metric series |
| `internal/qconf` | quickemu `.conf` files: read and write `key="value"` and `key=("a" "b")` lines without ever sourcing them |
| `internal/xdg` | every path Ryoport reads or writes |
| `internal/config` | app settings, and a one-time import of the old `ryoku/ryovm.json` defaults |
| `internal/vm` | quickemu machines: list, get, launch, stop, viewer, delete, config, snapshots, rename, resize, seal, templates, spawn, ssh, USB, port forwards, caps |
| `internal/qmp` | the QEMU monitor and guest agent: stats, power, balloon, CPU pinning, pictures of the screen |
| `internal/control` | who drives a running machine, an agent or the person: the file beside it, who a process works for, and what a monitor line does in words |
| `internal/guard` | the process before a running machine's monitor socket, which notes what agents do and refuses them while the person has control |
| `internal/mcp` | the tools agents get from `ryoport mcp` |
| `internal/build` | making machines: quickget catalogue, create, import an ISO, instant cloud machines, the VirtIO driver CD, OS logos |
| `internal/fetch` | ranged parallel downloads with progress |
| `internal/passthrough` | Looking Glass machines through `ryoku-hub gpu vm` and `virsh` |
| `internal/remote` | SSH servers: ssh config with the managed include and sidecar, ping, probe, web app checks, Proxmox, connect, keys, tunnels |
| `internal/console` | serial, Telnet, RDP and VNC profiles |
| `internal/docker` | containers through the Docker Engine API on a unix socket (Docker or Podman): discovery, list, inspect, stats, logs, events, start, stop, restart, pause, kill, remove |
| `internal/keyring` | Secret Service through `secret-tool` |
| `internal/launch` | terminals, viewers, file managers, URLs, detached processes |
| `internal/update` | the release check and self-update |
| `internal/events` | the activity log, kept as JSON lines |
| `internal/store` | the app state the UI reads: one snapshot, pollers, actions, jobs, alerts |
| `internal/cli` | the `ryoport`, `ryovm`, `ryossh`, `ryovm-mon` and `ryovm-fetch` verbs and their JSON |
| `ui/icons` | every symbol the window draws, named once, all from the Lithic library |
| `ui/kit` | the pieces the Lithic library does not carry: OS logos, a steerable list, the fleet's row list, a column grid, plates, cards, pressable rows, the land that shows load, pictures of screens |
| `ui/app` | window, rail, bar and what it says, questions, routing, overlays, keyboard, adaptive layout |
| `ui/pages/...` | Home, the sections as tiles and tables, the stage an open thing stands on, the acts every page shares, machine, server, console, passthrough, container, create, activity, settings |

The theme, the type, the motion and the components come from the Lithic Go
library, `github.com/ryoku-dev/ryoku/docs/lithic/library/go`, pinned in
`go.mod`. On a Ryoku desktop the window reads the desktop's style, colours and
reduced motion with `palette.ReadDesktop` and follows them with
`palette.WatchDesktop`; anywhere else it draws Lithic in the dark or light
signature chosen in Settings.

Backends never import `ui`. The UI never runs a backend function on its event
loop goroutine: it asks the store, the store does the work on a worker and
publishes a new snapshot, then wakes the window with `Invalidate`.

## Data flow

```
pollers / jobs  --update-->  store  --Snapshot()-->  frame
                                ^                      |
                                +------ actions -------+
```

The store keeps one immutable snapshot and swaps it whole after every change,
so a frame reads a consistent picture without locks. The UI tells the store
what is on screen (focused, visible, selected resource, page); the pollers use
that to pick their cadence, as in the table in `design.md`.

## Agents

A running machine has a guard, `ryoport guard NAME`, a process of its own that
stays until the machine stops. It swaps its socket with QEMU's under the name
everyone knows, `NAME-monitor.socket`, so a script that types into it goes
through the guard and needs no change. QEMU's own socket is `NAME-guard.sock`
meanwhile. The guard takes many callers where QEMU takes one, and learns from
the kernel which process calls. `internal/control` follows that process up to
an agent it knows, or to Ryoport's own window, which is the person.

`NAME.control.json` says who has control, for one run of the machine:

- an agent's first act gives it control. It has it until it did nothing for 10
  minutes; a shell it has open counts as doing something;
- the person has it from Take control to Give back, also over a restart from
  Ryoport. Until then acts by agents come back as an error that says how to
  wait. Looking is always allowed;
- what was done is kept in a few words. What was typed, and the arguments of
  commands, never are.

`ryovm` and `ryoport mcp` ask the same file before they do what does not go
through the monitor: SSH, stop, snapshots. SSH connections an agent opens by
itself are found in `/proc` and shown. This is an agreement and not a sandbox:
an agent runs as the same user, so one that sets out to go round it can. QEMU's
QMP socket, `NAME-qmp.sock`, is there to move the pointer; machines started by
Ryoport 2.1 or older have none until they restart.

`ryoport mcp` speaks the stateless protocol of 2026-07-28 and the versions with
a handshake before it, one JSON message a line.

## Compatibility

Existing data keeps working untouched:

| What | Where |
|---|---|
| quickemu machines | `${RYOVM_HOME:-$XDG_DATA_HOME/ryoku/vms}/<name>.conf` and `<name>/` |
| shared images and templates | `<vm root>/.images/` |
| burn key | `$XDG_DATA_HOME/ryoku/keys/ryovm` |
| catalogue and logo cache | `$XDG_CACHE_HOME/ryoku/ryovm-catalog.json`, `ryovm-icons/` |
| SSH servers | `~/.ssh/config`, `~/.ssh/config.d/ryoport`, `$XDG_CONFIG_HOME/ryoku/ryoport/remotes.json` |
| consoles | `$XDG_CONFIG_HOME/ryoku/ryoport/consoles.json` |
| tunnels, askpass | `$XDG_STATE_HOME/ryoku/ryoport/` |
| saved passwords | Secret Service attributes `ryoport-alias` and `ryoport-console` |
| passthrough machines | owned by the Hub: `${RYOKU_VM_ROOT:-$XDG_DATA_HOME/ryoku/vm}`, libvirt domains `ryoku-<name>` |

New files live next to them: settings in
`$XDG_CONFIG_HOME/ryoku/ryoport/settings.json`, the activity log in
`$XDG_STATE_HOME/ryoku/ryoport/events.jsonl`.

Commands keep their names and output. The package installs `/usr/bin/ryoport`
and the links `ryovm`, `ryossh`, `ryovm-mon` and `ryovm-fetch` to it;
`internal/cli` picks the tool from `argv[0]`. `ryoport` with no arguments opens
the window, `ryoport <verb>` runs a verb, and `ryoport <name>` still starts
that passthrough machine and opens Looking Glass.

## Ryoku without Ryoku

Ryoport runs on any Linux desktop. What Ryoku adds is detected, never assumed:

| Ryoku piece | When present | When missing |
|---|---|---|
| `~/.config/ryoku/shell.json`, `~/.cache/ryoku/colors.json` | wears the desktop's style and colours, live | Lithic in the dark or light signature |
| `ryoku-hub gpu vm` | passthrough machines | the kind is hidden |
| `ryoku-pkg-add`, `ryoku-pkg-aur-add` | one-click engine install in a terminal (quickemu from the AUR on Arch) | the distro command to run |
| `ryoku-host svc`, `ryoku-host users` | one-click Start Docker, and joining the docker group | the plain sentence of what is wrong |
| `ryoku-summon` | used by Ryoku's keybind to focus the window | not needed |

## Window identity

App ID `dev.ryoku.ryoport`, title `Ryoport`, desktop file
`dev.ryoku.ryoport.desktop`, icon `dev.ryoku.ryoport`. Terminals Ryoport opens
keep the classes `dev.ryoku.ryoport_ssh` and `dev.ryoku.ryoport_console`.
A second launch hands its arguments to the running instance over
`$XDG_RUNTIME_DIR/ryoport.sock` and exits.

## Releases

After CI passes on a push to `main` or `unstable-dev`, the release workflow
reserves a `v2.<minor>.<patch>` tag. `scripts/next-version.sh` starts at `2.0.0` and
rolls `2.0.9` over to `2.1.0`. The workflow publishes the tagged commit:
a prerelease from `unstable-dev`, which Ryoku's unstable channel installs, and
the stable release from `main`. To rebuild an existing one, run Release on its
branch with its tag. `hyperion` mirrors `unstable-dev` for older Ryoku installs.

Releases only push the tag, never a commit. The builds stamp the version, and
whether it is a prerelease (any branch but `main`), with `-ldflags -X` through
the Makefile's `RYOPORT_VERSION` and `RYOPORT_PRERELEASE`. The source archive
carries them as constants, written by `scripts/stamp-source.sh`, for the Fedora
and Void builds. An unstamped build, which includes the Nix flake, reports the
top entry of `CHANGELOG.md`, which is written by hand and embedded in
`internal/version`. Because that entry lags the tags, such a build names the
latest release but never offers it as an update. Release notes take the tag's
changelog section, or list the commits since the previous release of the same
kind (stable or prerelease) when there is none. Every release includes the
following assets.

| Asset | For |
|---|---|
| `ryoport-<v>-1-x86_64.pkg.tar.zst` and `.sha256` | Arch and CachyOS, pacman identity `ryoport <v>-1` |
| `ryoport-<v>-linux-x86_64.tar.gz` and `.sha256` | any distro, a user install under `~/.local` |
| `ryoport-<v>.tar.gz` and `.sha256` | source with `vendor/`, built by the Fedora, Void and Nix lanes |

The tarball holds `bin/ryoport`, the four links,
`share/applications/dev.ryoku.ryoport.desktop`,
`share/icons/hicolor/scalable/apps/dev.ryoku.ryoport.svg`,
`share/metainfo/dev.ryoku.ryoport.metainfo.xml`, `share/licenses/ryoport/` and
`share/ryoport/installed`, the marker that names its version and files. Extracted
into `~/.local`, the marker is what tells Ryoport it may update that install.

## Updates

| Installed as | Who updates it |
|---|---|
| pacman package | the app: download, check the sha256 and the package identity, `pkexec pacman -U` the staged file; on Ryoku v2, `ryoku update` does the same |
| user tarball | the app: download, check the sha256, run the staged build, swap `~/.local` in place and rewrite the marker |
| RPM, XBPS, Nix | the system package manager; the app says so and links the release |
| a source build | nobody; the app says it can't update itself |

Ryoport 2 checks GitHub's release list at most once a day and when you ask.
It looks for the newest v2 package and matching checksum for your installation,
including prereleases. It skips drafts, incomplete uploads and other major
versions. The app relaunches itself after the transaction returns.
