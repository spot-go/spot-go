---
title: Installation
weight: 2
---

spot-go runs on macOS 13 or newer on Apple Silicon, and on Linux on x86_64, aarch64 or armv7 (see [Requirements](/docs#requirements)). Pick the way that suits your system, then [run it](/docs/getting-started). `spot-go --version` prints the version you installed.

## Homebrew

On macOS:

```bash
brew install --cask spot-go/tap/spot-go
```

spot-go isn't signed with an Apple Developer ID, so macOS would block it as it blocks other programs downloaded from the internet. The cask removes the quarantine flag macOS puts on the download, so spot-go runs.

## Arch Linux

spot-go is on the AUR as [`spot-go-bin`](https://aur.archlinux.org/packages/spot-go-bin). With an AUR helper such as yay:

```bash
yay -S spot-go-bin
```

## Debian, Ubuntu, Fedora, Alpine

Each [release](https://github.com/spot-go/spot-go/releases/latest) has `.deb`, `.rpm` and `.apk` packages. Download the one for your system and install it, for example on x86_64:

{{< tabs >}}
  {{< tab name="Debian, Ubuntu" >}}

```bash
sudo apt install ./spot-go_1.2.3_linux_amd64.deb
```

  {{< /tab >}}
  {{< tab name="Fedora" >}}

```bash
sudo dnf install ./spot-go_1.2.3_linux_amd64.rpm
```

  {{< /tab >}}
  {{< tab name="Alpine" >}}

```bash
sudo apk add --allow-untrusted ./spot-go_1.2.3_linux_amd64.apk
```

  {{< /tab >}}
{{< /tabs >}}

The packages aren't signed, so Alpine needs `--allow-untrusted`.

## Nix

spot-go is in [NUR](https://github.com/nix-community/NUR), the Nix User Repository, at `nur.repos.spot-go.spot-go`. To run it without NUR:

```bash
nix run github:spot-go/nur-packages#spot-go
```

{{< callout type="info" >}}
On NixOS, Soloist, which spot-go downloads from Spotify, is built for other Linux distributions. If it doesn't start, enable [nix-ld](https://github.com/nix-community/nix-ld) (`programs.nix-ld.enable = true;`).
{{< /callout >}}

## Install script

On macOS or Linux, the install script downloads the release for your system, checks its checksum and installs spot-go to `~/.local/bin`:

```bash
curl -fsSL https://raw.githubusercontent.com/spot-go/spot-go/main/install.sh | sh
```

`--version` installs another version and `--dir` another folder. Pass them after `sh -s --`:

```bash
curl -fsSL https://raw.githubusercontent.com/spot-go/spot-go/main/install.sh | sh -s -- --version 1.2.3 --dir ~/bin
```

A folder only root can write to, such as `/usr/local/bin`, needs `sudo sh` in place of `sh`. When the folder isn't in your `PATH`, as `~/.local/bin` on macOS, the script says so and prints the line to add to your shell's profile. Run it again to update spot-go.

## go install

With Go 1.27.3 or newer:

```bash
go install github.com/spot-go/spot-go@latest
```

On macOS, it needs the Xcode Command Line Tools (`xcode-select --install`) to build spot-go's support for the keyboard's media keys. Built with `CGO_ENABLED=0`, spot-go runs without them, but the media keys don't reach it. The release builds above have it already.

## Shell completion

The Homebrew cask, the AUR package, the Debian, Fedora and Alpine packages and the Nix package install the completion of bash, zsh and fish. With the install script or `go install`, set it up yourself (see [Shell completion](/docs/commands/completion)).
