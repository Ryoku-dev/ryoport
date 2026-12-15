# Ryoport design

Ryoport is the one place on a Ryoku desktop to reach the machines you work
with: virtual machines on this computer, a guest with the GPU passed through,
servers you SSH into, serial, Telnet, RDP or VNC consoles, and Docker or Podman
containers. It starts them, connects to them, and tells you whether they are
healthy.

This page is the reasoning behind the layout and the look. The architecture is
in `architecture.md`.

## How it gets used

| Moment | How often | Time in the window | What it needs |
|---|---|---|---|
| Connect to a server, VM, console or container | several times a day | under 10 s | find it in two keystrokes, one action |
| Check that things are up | daily | 10 to 30 s | state at a glance, what needs you first |
| Start or stop a VM | a few times a week | seconds | the action on the row, progress you can see |
| Watch a machine install or work | now and then, sometimes on a second screen | minutes | live charts that cost almost nothing |
| Create a machine | monthly | minutes, mostly waiting | a guided flow, progress that survives navigation |
| Add or change a server | rarely | a minute or two | a short form, the advanced part folded away |

Most visits are short and purposeful. The window is a status board and a
launcher first, and a place for long flows a distant third.

1. **Home answers "is everything fine" in one look.** It takes the whole
   window: what needs you, what runs, how this computer is doing, and a way
   into every section. Everything you can reach is one search away (Ctrl K),
   and Enter does the obvious thing: connect to a server, start a stopped
   machine, open a terminal in a running container.
2. **Each kind lives in its own section.** Machines, Servers and Containers
   each have their own list and work pane, so you always know where to look.
3. **One primary action per resource.** The row shows it on hover and Enter
   runs it. Everything else lives in the work pane.
4. **State is a stone and a word together.** Never colour alone.
5. **Long jobs stay where they belong.** A download shows on its row, in the
   machine's work pane and in Activity, and keeps going while you look away.
6. **Nothing moves or polls when nobody is looking.** An idle Ryoport draws no
   frames.
7. **Creating is a flow you enter on purpose**, from New in the rail or the
   section overview.
8. **Forms open in the work pane, not in dialogs.** Adding a server or a
   console, importing an ISO or making an instant machine is a draft in the
   work pane. Dialogs are only for decisions you cannot undo.

## Lithic

Ryoport's look is Lithic, a UI language made for Ryoku: Material 3's working
structure (an adaptive list and detail, a navigation rail, real controls,
tonal containers, motion that answers a cause) in cut stone. Its thesis is
"cut, not molded". The full specification, written for every Ryoku app to
adopt, with the design sheets and runnable web, QML and Go kits, lives in the
Ryoku repository under `docs/lithic/`.

1. **Cut, not molded.** Corners are cut at 45 degrees or square, never
   rounded. The cut follows scale: 16 dp on panes and dialogs (top corners of
   panes), 7 dp on buttons and fields, 6 dp on small buttons, 3 to 4 dp on
   tokens. Only content (logos, charts) curves.
2. **Flat planes.** Every surface is one flat tone. Depth is only the order of
   tones: ground, list pane, work pane, raised, bone. No gradients, glows,
   inner shadows, inset wells or soft drop shadows. Overlays are a solid scrim
   and a slab one tone up with a hairline.
3. **Bone is where you are.** The selected row, the current rail destination
   and the current filter are selection slabs with ink type: bone in Lithic's
   own colours, the palette's secondary container on a Ryoku desktop.
4. **Gold is what you can do.** A flat fill on consequential actions (connect,
   start, stop, create, save, sign in); an outline and coloured type for
   secondary actions. Navigation and view controls are stone and selection.
   Nothing you can only watch is filled. On a Ryoku desktop the gold is the
   palette's primary colour; elsewhere it is the host distro's own colour.
5. **Stones are states,** always beside their word: jade alive (running,
   online), lapis becoming (starting, creating, downloading), amber needs you,
   jasper failed or unreachable, slate idle.
   - **The notch:** a row's top-left corner is cut and filled with its state's
     stone; an idle row's cut stays empty.
   - **The mineral field:** the header of the selected thing (name, proof,
     actions) sits on a slab tinted with its state's stone.
   - **The flake:** the standalone token (services, fact lines), a small
     slanted bar in the stone's colour, outlined when idle, part filled while
     becoming.
6. **The blade marks progress and place.** A bar whose leading edge is cut at
   45 degrees: the current tab's underline, job progress, meters.
7. **Engraved data.** Charts are a fine line over a 45 degree hatch; numbers in
   Martian Mono; no area fills in colour.
8. **One family, set monumentally.** The selected thing's name in Geologica
   uses the sentence role, or the section role in a narrow pane.
9. **Becoming is shown, not drawn.** A machine being made shows its name in
   outline, the stage and its progress on a blade, the four steps with the
   current one carrying the tool's latest line, and the tool's last lines.

## Layout

Three widths, in dp. Home, Activity, Settings and the catalogue take the
whole window beside the rail; Machines, Servers and Containers are a list and
a work pane.

| Width | Rail | List | Work pane |
|---|---|---|---|
| expanded, 1280 and up | 88, icons with labels | 384 | the rest |
| medium, 760 to 1279 | 72, icons only | 320 | the rest |
| compact, under 760 | none, a bottom bar | full width | replaces the list, with back |

Ryoku opens Ryoport maximized: a tiled window inside the gaps on Hyprland, a
maximized column on niri. Elsewhere it asks to be maximized once as it first
maps. Minimum 640 x 520. When the compositor does not draw decorations
(GNOME), Ryoport draws its own window controls at the top right of the work
pane and lets the empty top strip of each pane drag the window.

**Rail.** Home, then the gold New plaque (Ctrl N), Machines, Servers,
Containers and Activity, with Settings at the foot. The Ryoport mark at the
top also goes Home. Containers shows only when Docker or Podman is installed.
The current destination is a selection tile that moves to its new place. An
update shows as a notch on the Settings tile and nowhere else. The bottom bar
labels the mark Home, so it has no second Home tile. Each section remembers
what it had open while you visit the others; choosing the section you are
already on returns it to its overview.

**Sections.** Machines holds virtual machines and passthrough guests; Servers
holds SSH servers and consoles, with an All, SSH, Consoles switch when it has
both; Containers holds containers. The list pane is the section's title over
one line saying how it is ("2 running, 1 needs you."), a search field scoped to
the section (/ focuses it), then rows grouped in the order Needs you, Pinned,
Running, Becoming, Stopped. Containers group by compose project instead, after
Needs you and Pinned, running ones first, then "Not in a project": a stack is
started and stopped together, and splitting it across Running and Stopped would
hide that half of it is down.
Pinned holds everything pinned whatever its state, except what needs you,
which stays in Needs you. Every kind can be pinned from its menu.
A row is a flat tablet, 56 dp (48 compact density): the notch, the engraved
logo, the name, one line of facts with the machine's marks after them
(Disposable in amber first, then Instant and Sealed), and on the right the
claim and its proof ("Online" over "23 ms"; a server with a failed systemd unit
stays under Running with "1 failed unit" in amber). Hovering a row, or moving
to it with the keyboard while the list has focus, swaps the claim for its one
action. A becoming row carries its progress as a blade along its bottom edge.
The selection is a slab that moves from row to row.

**Work pane.** The mineral field header: the engraved logo, the name, one
sentence of proof, and the act row (a gold split button for the primary
action, gold-outline plaques for the next ones, an overflow plaque for the
rest). Destructive actions live in the overflow and confirm in a dialog. Under
the header, tabs on a blade, at most five per kind, and the content on flat
stone.

**Home.** The fleet sentence large ("Four running. web-1 needs you.") with one
line of proof under it, or "All good, nothing needs you", and a wide search
field that opens the palette. Then one tile per section, each a single button:
its count ("4 running of 6"), a CPU spark (servers show a row of state marks),
and its top problem in amber or "Nothing here needs you". Then Pinned (hidden
when nothing is pinned), Needs you with each fix, Running now across every
kind with its spark and action, This computer (CPU and memory as engraved
charts of the last minutes, the free space on the disk that holds the VMs as a
meter that turns amber when nearly full, the VM engine, passthrough and
container engine lines) and Recent activity. Three columns from 1280 dp, two
from 860 dp, one below. Host figures are read only while Home or the Machines
overview is on screen; the history grows only while Home is.

**Nothing selected in a section.** The work pane shows the section overview.
Machines: its sentence, New machine, Instant machine and Import an ISO, what
needs you, the VM disk meter with the engine and passthrough lines, and each
running machine with its CPU chart. Servers: its sentence, Add server and Add
console, what needs you, how many answer, the five slowest and the ones not
answering. Containers: the engine (name, version, API, socket), the running,
stopped and failed counts, summed CPU and memory, each compose project as a
card, and recent container events. When the engine does not answer it says
why (not running, not in the docker group) and offers the fix where Ryoku can
make it.

**A container.** The header carries the name, the proof ("Running for 3 h,
healthy.", "Exited with code 1, 2 min ago.") and the project and image. Running,
the gold split plaque opens a terminal inside it, with Restart, Pause and Stop
in its menu; stopped it is Start, paused Resume. Logs follows the log in a
terminal, Open in browser opens a published port (a menu when there are
several), and the overflow holds Kill, Remove and Remove with volumes, both
confirmed. Tabs: Overview (CPU and memory charts, traffic, facts, ports,
networks), Logs (the last 200 lines, refreshed every 2 s while the tab shows
and the container runs) and Storage (mounts, and how many environment
variables it has, never their values).

**Activity.** Jobs with cancel, things that need you with their fix, and the
history by day, filterable by resource. Under the title one line of proof
("38 events in the last 7 days, 4 failed, 2 need you."). At full width the
page spans up to 1680 dp with the resource picker level with the title, then
three summary cards: events per day over the last 14 days as an engraved
chart, the count of each outcome with a meter of the failed share, and the
five most active resources, each a row that filters to it (again, or Show all,
clears it; this card always ranks every resource). Below, History is one card
of dense rows that open their resource (time, flake, text, the resource as a
chip that filters, the detail after the text) beside a narrower column of In
progress, Needs you and Last hour, each left out when empty; below 1100 dp of
content that column moves above History. Jobs are drawn on one time scale, so
a long install looks long.

**Settings.** Appearance (on a Ryoku desktop only density, with a line
pointing to Ryoku Settings › Appearance), new machine defaults, the VM engine, GPU
passthrough, SSH keys, updates and about. At full width a section index sits
beside one 760 dp column; at medium width the index becomes a section picker.

**New.** New (Ctrl N) opens a menu: a machine from the catalogue, an instant
cloud machine, a machine from an ISO, a machine from a template, a passthrough
machine (when the host supports it), a server, a console. The catalogue takes
the whole window beside the rail. One search covers both install media and
cloud images. Filter by source without losing the query. Results show the
matching version and edition or the size of a ready cloud image. Quick picks
come first, followed by the remaining systems in alphabetical order.

The selected row shows its setup alongside the results. Choose a release and
edition for an installer or enter the machine name, tools and packages for a
cloud image. Both show the machine size before creation. From search, Up and
Down select a result and Enter moves focus into setup. In a narrow window,
setup uses the whole pane and Back returns to the same result. Import ISO
opens the local file draft directly.

Everything else is a draft in the work pane of its
section, under the same header as a resource (its
mark, the title at the big size, one sentence, Make it or Save in gold): the
form in a column of at most 600 dp and, from 820 dp of width, an aside beside
it that shows what
saving will make or write as you type. A server shows the exact stanza for
its SSH config, a console the command it runs, a machine its image, size,
key and folder. Narrower, the aside follows the form. The advanced part stays
folded shut, and no field complains before it was edited and left.

**Menus and dialogs.** A menu sits 8 dp from its button. A press outside a
menu or a dialog only closes it; it never also presses what was underneath.

**Escape** closes the topmost thing: an open menu or dialog, the palette, then a
draft. Drafts opened from the catalogue return to its results. The catalogue goes
back to Machines, Activity and Settings go back Home, and an open resource goes
back to the section overview.

## Tokens

On a Ryoku desktop Ryoport wears what Ryoku Settings › Appearance chooses: the
design (Lithic, Material, Adwaita or Fluent), Ryoku's colours or the
wallpaper's, light or dark, contrast, tint and reduced motion. It follows a
change while it runs. The roles, the planes and the corners come from the
Lithic Go library, which maps them the same way for every Ryoku app; its
palette documentation holds the mapping.

The stone in this page is Lithic's. In Material, Adwaita and Fluent the same
pages are drawn with that design's own parts: its corners, rail, tabs, fields,
switches, dialogs and list rows, its icon drawing and its motion. Figures and
facts sit on cards, the header is plain type on the pane, a state is a dot
beside its word, and the notch, hatch, ruler and flake are not drawn. In
Material a run of list rows is one segmented group, as Android's Settings draws
it, so a card that holds only a list is not drawn. Each of the sidebar's groups
is one such run, from its header to the next. Buttons that do not fit on
one line wrap to the next in every style.

Anywhere else Ryoport draws Lithic in its own dark or light signature, chosen
in Settings, with the host distro's colour from `/etc/os-release` as gold.

| Stone | Dark | Light | Means |
|---|---|---|---|
| jade | `#7ab8a0` | `#2f7a64` | alive |
| lapis | `#8aa2d6` | `#3d5f99` | becoming |
| amber | `#e0954a` | `#94520f` | needs you |
| jasper | `#e0553a` | `#b8321e` | failed |
| gold | `#c9a861` | `#c9a45a`, type `#85651f` | what you can do |

Jade, lapis and amber never follow the palette: they carry meaning.

Mineral fields mix the stone into the work pane tone (17 percent for jade, 15
for the others); slate fields are stone 3.

Type is Geologica for everything a person reads and Martian Mono for literal
data, both embedded by the Lithic library. Sizes in sp: name 52, sentence 34,
section 21, row 15, body 14, label 13, caption 12, group 12, mono 12 and 11.
Sentence case, no all-caps.

Spacing runs 4, 8, 13, 21, 34, 55.

## Motion and battery

Knapping: one curve, cubic-bezier(.2, 0, 0, 1), no bounce, nothing moving at
rest.

| Motion | Duration | What it says |
|---|---|---|
| press: the corners chip deeper (7 to 11 dp) and the plaque sinks 1 dp; rows and menu items dip one tone | 90 ms | you pressed it |
| hover: the tone fades up, a row's claim gives way to its action | 160 ms in, 100 ms out | this is what Enter will do |
| select: the selection slab glides between rows and the filter slab between chips; the mineral field changes stone | 240 ms, 320 ms | you are here now |
| notch: a new state is cut into the corner | 200 ms | the state changed |
| navigate: the rail tile and the tab blade slide; the work pane's new content fades in rising 8 dp | 240 ms, 200 ms | where you went |
| open: a menu fades in closing the last 6 dp to its button, a dialog rises 12 dp over its scrim; both leave faster the way they came | 160 ms and 300 ms in, 100 ms and 160 ms out | it came from what you pressed |
| unfold: a folded section grows to its height and its fields fade in | 200 ms | there is more here |
| focus: the focus ring fades in | 120 ms | the keyboard is here |
| become: the outlined name fills and the blade's edge eases to each new value | with the job | it is being made |
| scroll: a wheel notch glides 120 dp; a trackpad follows the fingers exactly | 140 ms | the page went where you sent it |
| remove: the Undo placard drains | 5 s | you can still take it back |

Reduced motion (Ryoku's setting or the app's) turns every movement into an
instant change.

Polling follows what is on screen.

| Source | Focused | Visible, not focused | Hidden |
|---|---|---|---|
| machine list | on file change, 10 s safety | same | 60 s |
| stats of a running machine on screen | 2 s | 5 s | off |
| row metrics in the list, while Home or the Machines section shows them | 5 s | 10 s | off |
| server reachability | 15 s | 30 s | off |
| server probes | 10 s for the open one; 30 s for the others while Home or Servers shows | 60 s | off |
| web app checks | 60 s | off | off |
| passthrough status | 10 s | 30 s | off |
| this computer, while Home or the Machines overview is on screen | 3 s | 15 s | off |
| container list | on engine events while visible, 15 s safety | on events, 30 s safety | 60 s |
| stats of the open running container | 2 s | 2 s | off |
| stats of the other running containers, while Home or Containers shows them | 5 s | 10 s | off |

An engine that does not answer is looked at less and less, up to every 10
minutes, and again at once when the window comes back.

On battery every interval doubles. Jobs report their own progress whatever is
on screen.

## Copy

Sentence case, plain verbs, the same word through the whole flow: a button
that says Start produces "Starting" and then "Running". A state always comes
with its proof ("Online, 23 ms", "Needs you, sign-in failed 2 min ago").
Errors say what happened and what to do. Empty states offer the next step
("No machines yet. Make one from the catalogue or import an ISO").

## Keyboard

| Keys | Does |
|---|---|
| Ctrl K | command palette: every destination, resource and action |
| / | search the section's list (on Home, Activity and Settings it opens the palette) |
| Up, Down | move through the list |
| Enter | the row's primary action |
| Ctrl Enter | open the selected row's work pane |
| Ctrl N | the New menu |
| Ctrl 1 to 6 | Home, Machines, Servers, Containers, Activity, Settings |
| Ctrl R | refresh now |
| Esc | close the top overlay, then the draft, then leave the catalogue, Activity or Settings, then clear the selection |
| Ctrl Q | quit |
