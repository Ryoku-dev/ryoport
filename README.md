# Ryoport

[![Release](https://img.shields.io/github/v/release/ryoku-dev/ryoport?include_prereleases)](https://github.com/ryoku-dev/ryoport/releases)
[![License](https://img.shields.io/badge/license-GPL--3.0--or--later-blue)](LICENSE)

Ryoport is Ryoku's fleet dashboard. It puts local quickemu machines, GPU-passthrough machines, SSH servers, serial, Telnet, RDP and VNC consoles, and Docker or Podman containers in one window.

It can create and operate machines, open remote sessions, show health and resource history, manage long-running jobs, and record activity. The native Go and Gio app wears the Ryoku style and colours chosen in Ryoku Settings and does not need Quickshell.

## Install

`unstable-dev` publishes [Ryoport 2 prereleases](https://github.com/ryoku-dev/ryoport/releases). Choose the newest `v2` tag for the downloads below. The [latest stable release](https://github.com/ryoku-dev/ryoport/releases/latest) follows `main`.

### Ryoku

On the Ryoku unstable channel, open **Ryoku Hub → Installed apps → Ryoku apps** and choose **Install** beside **Ryoport**. Use the same route on older desktops that shipped Ryoport with the shell. Run `ryoku update` to keep it current.

### Arch Linux and CachyOS

Download the `ryoport-<version>-1-x86_64.pkg.tar.zst` package and its checksum from the same v2 prerelease. Install the verified package with pacman.

```sh
sha256sum -c ryoport-*-1-x86_64.pkg.tar.zst.sha256
sudo pacman -U ./ryoport-*-1-x86_64.pkg.tar.zst
```

### Other Linux distributions

Download `ryoport-<version>-linux-x86_64.tar.gz` and its checksum from the same v2 prerelease. Verify the archive before extracting it.

```sh
sha256sum -c ryoport-*-linux-x86_64.tar.gz.sha256
mkdir -p ~/.local
tar -C ~/.local -xzf ryoport-*-linux-x86_64.tar.gz
```

Ryoport updates this kind of installation itself. An install made from the 1.0.0 tarball can't, because that tarball has no install marker, so extract a newer tarball over it once.

Ryoku v2 also carries Fedora, Void Linux and Nix packages in its repositories. Those builds update through their system package manager.

## Build from source

Ryoport requires Go 1.26 and the development headers for Wayland, X11, EGL, Vulkan and libxkbcommon.

```sh
make build
sudo make SKIP_BUILD=1 install
```

The package installs `ryoport` and the compatibility command names `ryovm`, `ryossh`, `ryovm-mon` and `ryovm-fetch`.

## License

Ryoport is licensed under GPL-3.0-or-later.
