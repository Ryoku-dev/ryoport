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

1. **Home answers "is everything fine" in one look.** Each thing is drawn as
   what it is: a machine by its screen, a server by its load, containers in
   their stacks. What needs you stands beside them with the button that fixes
   it. Everything you can reach is one search away (Ctrl K, or the bar at the
   foot), and Enter does the obvious thing: connect to a server, start a
   stopped machine, open a terminal in a running container.
2. **Each kind lives in its own section.** Machines, Servers and Containers
   each have their own page, so you always know where to look.
3. **What you do often is one press away.** Every tile and row carries its own buttons,
   always in the same place, and a page has one main button in gold with the
   others beside it. A menu holds everything, and a letter runs each act on
   the current row. An act that cannot run stays, greyed, and says why.
4. **State is a stone and a word together.** Never colour alone.
5. **Long jobs stay where they belong.** A download shows on its row, in the
   machine's work pane and in Activity, and keeps going while you look away.
6. **Nothing moves or polls when nobody is looking.** An idle Ryoport draws no
   frames.
7. **Creating is a flow you enter on purpose**, from New on Home or in the
   section it belongs to.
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

1. **Cut, not molded.** Every corner is one straight face at 45 degrees that
   turns into its edges by a small shoulder, on plates too. The library's style
   file sets how long it is: 14 on plates and dialogs, 8 on cards, tiles and
   rows, 4 on buttons and fields, 3 on tokens. Only content (logos, charts)
   curves.
2. **Plates on a desk.** The window is the desk, and a page lies on it as one
   or more plates (`ui/kit/plate.go`). A plate gives way to what stands on the
   desk: it rises around the tabs, and is bitten out around the bar at the foot
   and the machines beside the one in front. The bites take the style's own
   corner. The desk, a plate and a card are the library's three planes
   (`theme.Planes`), never a mix made here. A fine line runs round a plate and a
   card, and a plate's lights up near the pointer. A log is a well back down to
   the desk. No soft shadows.
3. **Where you are is neutral, what you picked is tinted.** The current place in
   the rail, the open view and the current filter stand one neutral tone up, the
   place with its icon in the accent. A chosen row or server wears the accent as
   a tint. Only a switch that is on fills with it.
4. **Gold is the one main thing to do.** A page has one gold button. Every
   other button is a tonal plaque, with no outline. On a Ryoku desktop the gold is the
   palette's primary colour; elsewhere it is the host distro's own colour.
5. **Stones are states,** always beside their word: jade alive (running,
   online), lapis becoming (starting, creating, downloading), amber needs you,
   jasper failed or unreachable, slate idle.
   - **The mark's tile:** the logo on a page's header stands on a tile tinted
     with its state's stone.
   - **The flake:** the token beside every state's word, a small slanted bar in
     the stone's colour, outlined when idle.

   Amber means one thing: somebody has to look. A disposable machine or an
   update that waits is quiet ink.
6. **The blade marks progress and place.** A bar whose leading edge is cut at
   45 degrees: the current tab's underline, job progress, meters.
7. **Load is land.** What something takes is drawn as hills under its figures
   (`ui/kit/landscape.go`): the nearest is its processor, the one behind it its
   memory. The pointer walks back through the last ten minutes on it, and the
   figures follow. An idle thing keeps low hills, so quiet and silent are not
   the same picture.
8. **One family.** Names are in the row role in a list and the title role on a
   tile. Only the subject of a page is large: the machine in front on Home, and
   an open thing that has no picture to show.
9. **Becoming is shown, not drawn.** A machine being made shows its name in
   outline, the stage and its progress on a blade, the four steps with the
   current one carrying the tool's latest line, and the tool's last lines.

## Layout

Three widths, in dp. Home, a section and an open thing each lay themselves out
again for the room they have.

| Width | Rail | List beside an open thing | Page |
|---|---|---|---|
| expanded, 1280 and up | the style's own width, icons over labels | 272 | the rest |
| medium, 760 to 1279 | the same | none, with Back | the rest |
| compact, under 760 | none, a bottom bar | none, with Back | all of it |

Ryoku opens Ryoport maximized: a tiled window inside the gaps on Hyprland, a
maximized column on niri. Elsewhere it asks to be maximized once as it first
maps. Minimum 640 x 520. When the compositor does not draw decorations
(GNOME), Ryoport draws its own window controls at the top right and lets the
empty top strip drag the window.

**Rail.** The mark, then Home, Machines, Servers, Containers and Activity, and
Settings at the foot. A section carries a notch in its corner while something
in it needs you. Each section remembers what it had open while you visit the
others; choosing the section you are already on closes it. Alt and Left goes
back to where you were, across sections.

**The bar.** At the foot of every page, and the only search there is, besides
that in a log and in the catalogue, which look through their own words. It grows
when it is pressed, on / or on Ctrl K, with its field where the bar was and what
it finds over that. It finds anything and runs any act on it: things, what can
be done to them, the engine's images, volumes and networks, and what happened.
The list on screen narrows while one types and stays in sight, and what it shows
is found first. Words no row holds, such as an act, leave the list whole. Tab,
or a press on the list, keeps it narrowed: the bar then says to what, and gives
the whole list back. Escape does too, and another page starts whole
(`env.Nav.Query`, `env.Sift`). While a job runs it shows how far that is, and
for a few seconds it says what just happened, with Undo where there is a way
back; nothing pops up over the page. Every page ends above it, and on a page
made of plates it glides under the main column (`env.Sheet.Column`, `env.Under`,
`env.BarRoom`), so it covers nothing.

**A question.** Enter answers it when the act is safe or the name has been
typed. For an act that can't be taken back, Cancel has the focus.

**Home.** A deck that fits one window with nothing to scroll: the machine in
front by its live screen, with its acts over it and up to two others at its
corner; what needs you; how this computer's memory is shared out; the servers,
the ones in trouble first; and the containers in the stacks of their projects.
Under 980 by 620 dp the same parts follow each other. Before there is anything
to show, Home offers the systems people start with by their marks, a server, an
ISO, and says how the container engine is.

**Sections.** Machines holds virtual machines and passthrough guests; Servers
holds SSH servers and consoles; Containers holds containers, with tabs for the
engine's images, volumes and networks. Tiles show each thing as Home does, and
List is a table of the same rows in the same order; each section remembers
which one you chose. Filters where the plate rises beside the title narrow both;
in Containers its tabs stand there and the filters under them. A tile's acts and its checkbox show
while the pointer is on it. Rows are 40 dp, in columns that can be sorted, and
keep their place whatever their state does, except that a machine moves between
Running and Stopped. Servers group by the reader's own groups, containers by
compose project, and a project's title leads to its own page. A narrower table
drops columns in a fixed order, the least needed first. Ctrl and Shift choose
several, and what can be done to all of them stands over the bar.

**A page.** The logo on its tile, the name, one sentence of proof, and the
buttons: as many as fit in one row, the rest in the menu. Then at most five
tabs. From 860 by 540 dp the first tab is a stage (`ui/pages/common/stage.go`):
what the thing is in front, what it takes or last said under that, and the rest
at its side. It grows out of the tile it was opened from. In less room the same
parts scroll as one column.

**Machines.** Overview (the live screen, which opens the machine when it is
pressed, what it takes, its snapshots as a line back in time, the ways in, facts),
Hardware, Snapshots and Sharing (ports, a folder, USB). Everything can be
changed while the machine runs, and is written at once or kept for the next
start.

**Servers.** Overview (load, the busiest processes, failed units and watched
services with their log and Restart), Access, Tunnels and Apps. A server that
is silent says what SSH said. One command can go to several servers, with each
answer on the page.

**Containers.** Run container is a form for an image, its ports, folders and
settings, with the command it comes to beside it; the arrow also starts a
compose file. Both run in a terminal, where the download shows. One that failed
shows the last it said first. Overview, Logs (search, errors only, copy), Environment
(values stay hidden until asked for) and Storage. A project's page has its
services and their logs in one stream.

**Activity.** What is being done now, each with Cancel, over one history by
day that can be searched and narrowed to problems. A line opens what it is
about.

**Settings.** Appearance (on a Ryoku desktop only density, with a line
pointing to Ryoku Settings › Appearance), new machine defaults, the VM engine, GPU
passthrough, SSH keys, updates and about. With 1000 dp of room they stand in
two columns; in less there is an index beside them or over them.

**New.** New (Ctrl N) opens a menu: a machine from the catalogue, an instant
cloud machine, a machine from an ISO, a machine from a template, a passthrough
machine (when the host supports it), a server, a console. The catalogue takes
the whole window beside the rail and shows every system by its mark. One search
covers installers and cloud images. Filter by source without losing the query.
A system says which version and edition matches, or how large its cloud image
is. The systems people ask for most are large and come first, the rest follow
in alphabetical order.

The chosen system shows its setup beside the others. Choose a release and
edition for an installer or enter the machine name, tools and packages for a
cloud image. Both show the machine size before creation. From search the arrows
move over the systems and Enter moves focus into setup. In a narrow window,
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
back to the section's table.

## Tokens

On a Ryoku desktop Ryoport wears what Ryoku Settings › Appearance chooses: the
design (Lithic, Material, Adwaita or Fluent), Ryoku's colours or the
wallpaper's, light or dark, contrast, tint and reduced motion. It follows a
change while it runs. The roles, the planes and the corners come from the
Lithic Go library, which maps them the same way for every Ryoku app; its
palette documentation holds the mapping.

The stone in this page is Lithic's. In Material, Adwaita and Fluent the same
pages are drawn with that design's own parts: its corners, rail, tabs, fields,
switches, dialogs and list rows, its icon drawing and its motion. A state is a
dot beside its word, and the hatch and the flake are not drawn. In
Material a run of list rows is one segmented group, as Android's Settings draws
it, so a card that holds only a list is not drawn. Buttons that do not fit on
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

## Who has control

A machine that an agent drives can be watched, not touched. Its page keeps the
screen live and frames it in the colour of who drives: busy for an agent,
attention for one that asks for help, alive for the reader. The strip under it
says who that is, the last thing it did, and holds the one button that changes
it: Take control or Give back. The frame lights up with each step, then rests.
A press on the screen moves nothing in the machine; it makes that button nod.
The last steps stand first at the side. Tiles, rows and Home have the driver's
mark in place of the state's flake, with "Claude Code has control".

The header leaves out what the strip has. On the other tabs, and in lists, the
main act is the same: Watch, Take control, Give back.

## Motion and battery

Knapping: one curve, cubic-bezier(.2, 0, 0, 1), no bounce, nothing moving at
rest.

| Motion | Duration | What it says |
|---|---|---|
| press: the corners chip deeper (7 to 11 dp) and the plaque sinks 1 dp; rows and menu items dip one tone | 90 ms | you pressed it |
| hover: the tone fades up | 160 ms in, 100 ms out | this is what a press will do |
| select: the selection slab glides between rows and the filter slab between chips | 240 ms | you are here now |
| navigate: the tab blade slides; the work pane's new content fades in rising 8 dp | 240 ms, 200 ms | where you went |
| open: a menu fades in closing the last 6 dp to its button, a dialog rises 12 dp over its scrim; both leave faster the way they came | 160 ms and 300 ms in, 100 ms and 160 ms out | it came from what you pressed |
| unfold: a folded section grows to its height and its fields fade in | 200 ms | there is more here |
| focus: the focus ring fades in | 120 ms | the keyboard is here |
| become: the outlined name fills and the blade's edge eases to each new value | with the job | it is being made |
| scroll: a wheel notch glides 120 dp; a trackpad follows the fingers exactly | 140 ms | the page went where you sent it |
| remove: the bar says so and keeps Undo | 9 s | you can still take it back |

Reduced motion (Ryoku's setting or the app's) turns every movement into an
instant change.

Polling follows what is on screen.

| Source | Focused | Visible, not focused | Hidden |
|---|---|---|---|
| machine list | on file change, 10 s safety | same | 60 s |
| stats of a running machine on screen | 2 s | 5 s | off |
| who drives each running machine | 1 s | 1 s | 5 s |
| the screen of the open machine, while someone drives it | 0.2 s | 0.5 s | off |
| row metrics in the list, while Home or the Machines section shows them | 5 s | 10 s | off |
| server reachability | 15 s | 30 s | off |
| server probes | 10 s for the open one; 30 s for the others while Home or Servers shows | 60 s | off |
| web app checks | 60 s | off | off |
| passthrough status | 10 s | 30 s | off |
| this computer, while Home shows it | 3 s | 15 s | off |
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
| / or Ctrl K | find anything, run any act on it, and narrow the list on screen |
| Tab | in the bar: keep the list narrowed, and go on in it |
| Up, Down, J, K, Page Up, Page Down, Home, End | move through the list, or scroll the open page |
| Enter | open the row |
| Ctrl Enter | its main act: open, connect or start |
| X, Ctrl A | choose this row, every row |
| M | everything the row can do |
| S, R, P, T, O, G, L, F, E, C, Del | the row's own acts; ? lists them |
| Ctrl N | the New menu |
| Ctrl 1 to 6 | Home, Machines, Servers, Containers, Activity, Settings |
| Alt Left | back to where you were |
| Ctrl R | check everything again |
| Ctrl S | save or send the open form |
| ? | the list of keys |
| Esc | close the top overlay, then the draft, then leave the catalogue, Activity or Settings, then what is chosen or open |
| Ctrl Q | quit |
