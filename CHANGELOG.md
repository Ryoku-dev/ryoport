# Changelog

## Unreleased

- **A server that hangs no longer holds up the others.** A check of it could wait far past its 15 seconds, and no server got new figures until it ended.
- **A failed check says what went wrong.** A key file that is not there was named as the reason, also when the server had only taken too long.
- **A key you put on a server is used to sign in.** The server's SSH settings did not name it, so a key with a name of its own, such as `ryoport`, was never tried.
- **No key is saved that you did not choose.** Saving a server without one wrote `~/.ssh/id_rsa` to its SSH settings, and your other keys were no longer tried.
- **Ryoport opens with a locale named without its encoding, such as `en_IN`.** It quit at start.
- **Mac SSH servers report their health.** Read native macOS resource figures instead of Linux-only `/proc` files.
- **Proxmox guests stay listed when one request fails.** They all vanished until the next answer.
- **Web app and Proxmox checks close their connections.** Each check left one open until the server closed it.

## v2.3.0

- **A machine's window shows its whole screen.** The bottom of the machine's screen could sit below the window, also in fullscreen and after changing the resolution inside it. The picture now scales to fit, and a machine that can change its size takes the window's.
- Machines you already have get this the next time they start.
- **Open brings a SPICE screen back.** After you closed a machine's SPICE viewer, Open showed an empty connection box instead of the machine.
- **Machines with long names work in full.** With a long name, or a long user name such as with the default Windows 11 machine, there was no screen preview, typing and the console did not work, and Stop cut the machine off after 20 seconds instead of shutting it down.

## v2.2.5

- **No "not responding" window on Hyprland while Ryoport is hidden.** On another workspace a change could stop it from answering until you came back, and Hyprland offered to close it.

## v2.2.4

- **Servers without ZFS show their load again.** Since 2.1.4 such a server said "It answers, but signing in failed, exit status 1" on its page, although Connect worked. Its load, disks and containers are back.

## v2.2.1

- **Lithic looks here as it does in the rest of Ryoku.** Ryoport drew its own darker plates with hard cuts. The desk, the plates, the tiles and the rows now have the same layers, fine lines and soft corners as Ryofiles and Settings, and an edge lights up near the pointer.
- The open page and the menu stay quiet, chosen rows are tinted, and gold marks the main button only.
- No page changes its layout. Material, Adwaita and Fluent look as before.

## v2.1.9

- **See when an agent drives a machine.** Its page says who has control and what it did last, its live screen has a coloured frame, and its tile, the list and Home say so too. You watch, and a press on the screen does nothing.
- **Take control, and give it back.** One button keeps the agent out and opens the machine for you. The agent is told to wait. Give back closes that window and lets it go on.
- **Agents are noticed by themselves.** Claude Code, Codex, OMP, Pi, OpenCode, Gemini and others are known by their process, whether they use Ryoport, `ryovm`, the machine's own control socket or SSH. Commands and SSH sessions that run already are shown, not stopped.
- **Ryoport is a tool for agents now.** Settings has the line that gives them `ryoport mcp`: look at a screen, press, type, point, run a command, take a snapshot, ask you for help and wait for you. `ryovm screen, press, type, pointer, run` and `control` do the same in scripts.
- An agent that needs you, or waits for you, stands on Home with the button for it.
- **Open opens the screen** of a machine that was started without a window. It opened a terminal before.

## v2.1.8

- **One search instead of two.** The bar at the foot of every page is the only search now. Type in it and the list you look at narrows at once, while what matches elsewhere and what can be done stands above the words. What the list shows comes first.
- Tab, or a press on the list, keeps it narrowed. The bar then says to what, with a button for the whole list. Escape gives it back too.
- / and Ctrl K both open it. It also finds images, volumes, networks and what happened.
- Pages have more room: filters and tabs stand beside the title, where the second search was.
- The bar shows on small windows too, so the search is there without a keyboard.
- **Tabs stay where they are.** On a machine, a server or a container they moved to the side when you left Overview, so the next press could land on another one.
- Tiles take their full size again when a filter is cleared under the pointer.

## v2.1.7

- **Tiles can be compared.** The load on the tiles of servers and containers stands on one scale, from nothing to 100%. Before, one at 19% could look as busy as one at 100%.

## v2.1.6

- **One list for everything, wherever it runs.** Containers and Machines show what your servers run beside what runs here, with a column for the computer, the same filters, keys and buttons, and one question before several are stopped.
- **What a server runs has a page of its own.** A container leads with its log, its load and why it ended. A libvirt machine leads with its live screen, and opens in a window over SSH.
- **Home starts with what needs you.** Every trouble has its own line and its reason: a container out of memory, a pool that is nearly full, a service that failed. Look goes straight to it. Servers, containers and this computer stand beside it.
- Home looks as good with servers or containers only, and shows their load as large as there is room for.
- **Nothing runs that you did not press.** The buttons over a container stay clear of where you open it, go away with the pointer, and nothing changes places while you point at it.
- Machines that are off are short lines, so those that run have the room.
- A container's page shows its log under its load, and says the day of older lines.
- The list beside a page always holds what is open: a filter that hides it is dropped.
- Activity shows what is still wrong beside what happened, with the time next to the words.
- Ctrl K finds a thing by its name before what can be done to it, and says where it runs and how it is.
- Servers in trouble come first.
- **Nothing moves away from under the pointer.** Rows keep their place while you point at them, and a menu near an edge opens beside the pointer, not under it.
- Activity dates a failure by when it happened, not by when Ryoport saw it.
- A server's tile shows one thing, its processor load, with the words clear of it, and more servers fit.
- The filter you had comes back when you return to the whole list.
- A server's containers say how long they have been up.
- What the keyboard is on is lit as well as ringed.

## v2.1.5

- A full data disk or pool on a server counts as a problem, on Home and in the list of servers as well as on its page.

## v2.1.4

- **A server's log is searched like any other.** Find a word, show only errors or warnings, and copy a line or all of it. Reading one is no longer noted in the history.
- **Disks and pools on a server's page.** Each local disk and ZFS pool shows how full it is, and a pool that lost a disk counts as a problem.
- **A container that failed on a server counts as a problem.** It stands first, in red, with its exit code and since when.
- Closing a log or a command goes back to the page you came from.
- The menu of something on a server says what it is for, and the right button opens it too.
- What is wrong with a server has more room in the list of servers.

## v2.1.3

- **A server's page shows what runs on it.** Its containers, machines, web apps and services stand under its load, each a block with its state. Press one to restart it, stop it or read its log.
- **A log has a page of its own.** It opens at the end, reads again when you ask, and can be followed in a terminal.
- **Problems are in the history.** Activity notes when a container failed or a server stopped answering, not only what you did.
- A server with a full disk or a web app that doesn't answer counts as a problem on every page, and says which.
- Home shows every one of up to eight things that need you, and names what holds this computer's memory.
- Something restarted or stopped on a server says so at once.
- Ctrl K starts at the top again, finds what the servers run by its name, and tells it from a machine of the same name here.
- Run a command starts empty and shows only the servers you chose, with the rest one press away.
- A paused container says so on its tile.

## v2.1.2

- **See what your servers run.** A server's Apps tab lists its Docker or Podman containers and its libvirt machines, with their state. Start, stop and restart them there, and read a container's log.
- **Find anything on any server.** Ctrl K knows the servers' services, those that failed first, and their containers and machines: type "restart nginx" and pick where.
- **Show one group.** Servers can be narrowed to a group and containers to a project, pinned ones included.
- **USB without a restart.** A running machine gets a USB device at once when it has SPICE or started with another one, and gives it back the same way. A device this account may not open says so.
- Proxmox guests shut down instead of being switched off.

## v2.1.1

- The tabs of a machine, server or container stay on their plate however long the title is.
- A machine whose changes wait for a restart says so once, beside the button that restarts it.

## v2.1.0

- Stop always has its place at the head of a machine's or container's page.
- A server's password shows that it is signing in, and that server is looked at first.
- Restarting a failed service from Ryoport shows the result within seconds.
- The list beside a page also brings an open stack into sight.
- The name of a button that went away no longer stays on the page.
- This computer's tile on Home keeps the names of what holds its memory.

## v2.0.9

- **Containers use the room they have.** While every stack still fits, each container stands taller and shows its load as hills, with its memory beside it. One that failed says why and when.
- Home shows more of what needs you before it scrolls.
- A container's page shows more of its log, and the load of something quiet is drawn at a scale you can read.
- Answers of one line from a command run on several servers stand beside their names.
- A machine's shared folder comes before its forwarded ports.
- Servers list their disk in half a window too, and one with a failed service still shows its figures. Home says so when its disk is nearly full as well.
- Load from before the first reading is drawn faint, and memory stands behind the processor as a light hill.
- Ryoport says it opened a terminal, not that it connected. A change that waits for a restart says so beside the figures.
- The list beside a page brings what is open into sight, and a failed container's last words stand under why it failed.
- Ctrl N opens its menu under the New button with the first line chosen, and a tunnel asked for by name starts in its first field.
- When nothing on the desktop can ask for your password, starting Docker opens a terminal that does.
- Long machine names fit on Home, chosen text in a question can be read, and Settings leads to the keyboard shortcuts.

## v2.0.8

- **A new look, made to be looked at.** Pages lie on plates that give way to what stands beside them. Tiles grow into their page, figures count, and load is drawn as hills with their scale, which you can walk back through with the pointer. It is made for Lithic, Material, Adwaita and Fluent, light and dark, and draws nothing while it rests.
- **Home is one deck with nothing to scroll.** The machine in front shows its live screen. Around it are what needs you, since when, with the button that fixes it, how this computer's memory is shared out, your servers by their load and your containers in their stacks. An empty Home offers the systems people start with.
- **See every machine's screen.** Running machines show a live picture of their screen on Home, in Machines and on their page. Press it to open the machine.
- **Tiles or a list.** Machines, servers and containers show as tiles, or as a table you can sort by any column. Start, stop, restart, open or log in from either. Choose several with Ctrl or Shift and act on all of them. Right-click for everything a thing can do.
- **One bar at the foot of every page.** It finds anything and runs any act on it (Ctrl K), shows how a download is going, and says what just happened, with Undo where there is a way back. It covers nothing on the page.
- **Go back in time.** Snapshots stand as a line on the machine's page. Take one, or go back to one. A running machine shuts down for it and starts again. Clone a machine, or make one that is thrown away.
- **Change a machine from its page.** Cores, memory, network, screen, shared folder, ports and USB; what a running machine can't take now, it takes when it restarts. Open its serial console. Open brings the machine's own window to the front. Stop every running machine at once.
- **Keep a machine to itself.** An isolated machine reaches no network, and a new machine shares no folder with this computer until you ask for one.
- **Pick a system by its mark.** The catalogue shows installers and cloud images together, the most wanted first.
- **Work from the keyboard.** Move with the arrows or J and K, use one letter for each act, answer a question with Enter, save a form with Ctrl S, and go back with Alt and Left. Press ? for the list.
- **More for servers.** Adding one needs only its address. See failed units and restart them, read a service's log, open tunnels in either direction or as a SOCKS proxy, and run one command on all servers, a group, or those you choose. A server that doesn't answer says why, and a web app that stops answering shows on Home.
- **More for containers.** Run one from an image: give its ports, folders and settings and see the command it comes to. Start a compose file. A container that failed shows the last it said. A compose project has its own page, buttons and combined log. Search a log, show only its errors, see a container's environment, and look after images, volumes and networks.
- Activity is one history you can search and narrow to problems.

## v2.0.3

- [ryoku] Give a chosen row's hover and ripple the selection's ink

## v2.0.2

- [ryoku] Group the sidebar's Material rows as runs
- [ryoku] Take the Go library's lighter Material row press
- [ryoku] Group Ryoport's Material lists as one run of rows

## v2.0.1

- **At home in Material, Adwaita and Fluent.** Every page now uses that style's own cards, rows, fields, icons and dialogs instead of Lithic's marks and cut corners. Buttons wrap in a narrow window instead of running off the edge, and long pages reach the bottom of the window.
- A stable Ryoport updates to stable releases only, and an unstable one to unstable releases.

## v2.0.0

- Ryoport 2 checks for new v2 prereleases and updates supported installations.
- **Smaller controls.** Search fields, action buttons and resource headers use less space.
- **Search and create machines.** The install media catalogue opens without KVM, and cloud images are searchable as soon as Ryoport starts. Both flows apply your machine size defaults. New cloud machines sign in with an SSH key.
- **Browse the machine catalogue.** Search installers and cloud images together by system, version or edition. Filter by source, compare results and set up the selected machine beside the list. In a narrow window, Back keeps your search and place. You can also import a local ISO.
- **Wears your Ryoku style.** Ryoport now draws in Lithic, Material, Adwaita or Fluent with Ryoku's colours or your wallpaper's, light or dark, as chosen in Ryoku Settings › Appearance, and follows a change at once. Type is Geologica and Martian Mono like the rest of Ryoku.
- **A real Home.** Ryoport opens on a full-window dashboard: what needs you, what is running, a tile for each section, and how this computer is doing with CPU and memory graphs.
- **Everything has its own place.** Machines, Servers and Containers are separate sections in the rail, each with its own list, search and overview. Ctrl 1 to 6 go to Home, Machines, Servers, Containers, Activity and Settings.
- **Activity fills a big window.** It opens with the last 14 days as a graph, counts by outcome and the most active resources (click one to filter), then a compact history beside what is in progress and what needs you.
- **Manage Docker and Podman containers.** See them grouped by compose project, start, stop, restart, pause, kill or remove them, open a terminal inside, follow their logs, open their published ports in the browser, and watch their CPU and memory.
- When Docker isn't running or you aren't in the docker group yet, Ryoport says so and, on Ryoku, offers to fix it.

## v1.0.1

- Failed machine downloads only remove their own new partial folder. Existing folders, disk images and symbolic links are preserved.

## v1.0.0

- Brings machines, passthrough machines, servers and consoles into one window.
- Has its own look, Lithic: flat cut-stone planes, a stone for each state, and a Now board that shows what needs you, what is running, your pinned machines and how this computer is doing.
- Replaces the old Quickshell interface and shell engine with a native app.
- Follows the current Ryoku palette.
- Adds a command palette for finding resources and actions.
- Keeps jobs, alerts and recent changes together in the activity log.
- Lets you pin any machine, server or console; pinned ones get their own group and tiles on the Now board.
- Opens catalogue systems in a dialog with their releases and editions.
- Shows what a new machine, server or console will make or write while you fill it in, down to the SSH config stanza.
- Scrolls at the speed of your fingers on a trackpad, also on fractionally scaled screens.
- Checks, downloads and applies its own updates when the install method supports it.
