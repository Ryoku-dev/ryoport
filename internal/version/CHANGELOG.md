# Changelog

## v2.1.0

- **A new layout.** A sidebar shows every section with how much of it is up, what you pinned and how this computer is doing. Panes, cards and buttons now stand apart instead of lying on one flat plane, and a page has one main button.
- **Home is your whole fleet.** What needs you comes first, each with the button that fixes it. Under it is one table of what is pinned, running and stopped, with its figures and buttons.
- **Tables you can compare and act on.** Sort machines, servers and containers by any column. Start, stop, restart, open or log in from the row. Choose several rows with Ctrl or Shift and act on all of them. Right-click a row for everything it can do.
- **Work from the keyboard.** Move with the arrows or J and K, and use one letter for each act. Press ? for the list. Ctrl K also runs any act on anything.
- **Change a machine from its page.** Cores, memory, network, screen, shared folder, ports and USB, also while it runs. Take a snapshot of a running machine, go back to one, and clone a machine.
- **More for servers.** See failed units and restart them, read a service's log, open tunnels in either direction or as a SOCKS proxy, and run one command on several servers. A server that doesn't answer says why.
- **More for containers.** A compose project has its own page, buttons and combined log. Search a log, show only its errors, see a container's environment, and look after images, volumes and networks.
- Activity is one history you can search.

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
