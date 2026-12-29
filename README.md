# spot-go

<p align="center">
  <img src="assets/logo.png" alt="spot-go logo: a Go Gopher wearing headphones with a green treble clef" width="200">
</p>

A Spotify terminal UI that uses up to 74% less memory than the Spotify app, and 95% less once you quit it and keep the music playing in the background. See [CPU and memory](#cpu-and-memory).

## Contents

- [Requirements](#requirements)
- [Install](#install)
  - [Homebrew](#homebrew)
  - [Arch Linux](#arch-linux)
  - [Debian, Ubuntu, Fedora, Alpine](#debian-ubuntu-fedora-alpine)
  - [Nix](#nix)
  - [Install script](#install-script)
  - [go install](#go-install)
- [Running](#running)
- [Commands](#commands)
  - [status](#status)
  - [Status line (Claude Code)](#status-line-claude-code)
  - [play, pause and toggle](#play-pause-and-toggle)
  - [devices (list and move)](#devices-list-and-move)
  - [Shell completion](#shell-completion)
  - [Sharing the login](#sharing-the-login)
- [Keys](#keys)
- [Liked Songs](#liked-songs)
- [Player](#player)
- [Devices](#devices)
- [Quitting](#quitting)
  - [Media keys after quitting](#media-keys-after-quitting)
- [Queue](#queue)
- [Search](#search)
- [Playlist order](#playlist-order)
- [Podcasts](#podcasts)
- [Artists](#artists)
- [Albums](#albums)
- [CPU and memory](#cpu-and-memory)
  - [How it was measured](#how-it-was-measured)
- [Limitations](#limitations)
- [Debugging](#debugging)
- [Spotify app settings](#spotify-app-settings)
- [Releasing](#releasing)
- [License](#license)

## Requirements

- A Spotify Premium account. Spotify only lets the few accounts on the user list of spot-go's own Spotify app use it, so with another account you log in with your own Spotify app (see [Spotify app settings](#spotify-app-settings)).
- A program that plays the audio. spot-go uses [Soloist](https://developer.spotify.com/documentation/soloist), Spotify's own player, on:
  - macOS 13 or newer on Apple Silicon
  - Linux on x86_64, aarch64 or armv7, with PipeWire or PulseAudio

  spot-go downloads Soloist from Spotify on the first run. Soloist has no build for other platforms, such as Intel Macs, so spot-go doesn't run on them.

## Install

### Homebrew

On macOS:

```bash
brew install --cask spot-go/tap/spot-go
```

spot-go isn't signed with an Apple Developer ID, so macOS would block it as it blocks other programs downloaded from the internet. The cask removes the quarantine flag macOS puts on the download, so spot-go runs.

### Arch Linux

spot-go is on the AUR as [`spot-go-bin`](https://aur.archlinux.org/packages/spot-go-bin). With an AUR helper such as yay:

```bash
yay -S spot-go-bin
```

### Debian, Ubuntu, Fedora, Alpine

Each [release](https://github.com/spot-go/spot-go/releases/latest) has `.deb`, `.rpm` and `.apk` packages. Download the one for your system and install it, for example on x86_64:

```bash
sudo apt install ./spot-go_1.2.3_linux_amd64.deb             # Debian, Ubuntu
sudo dnf install ./spot-go_1.2.3_linux_amd64.rpm             # Fedora
sudo apk add --allow-untrusted ./spot-go_1.2.3_linux_amd64.apk # Alpine
```

The packages aren't signed, so Alpine needs `--allow-untrusted`.

### Nix

spot-go is in [NUR](https://github.com/nix-community/NUR), the Nix User Repository, at `nur.repos.spot-go.spot-go`. To run it without NUR:

```bash
nix run github:spot-go/nur-packages#spot-go
```

On NixOS, Soloist, which spot-go downloads from Spotify, is built for other Linux distributions. If it doesn't start, enable [nix-ld](https://github.com/nix-community/nix-ld) (`programs.nix-ld.enable = true;`).

### Install script

On macOS or Linux, the install script downloads the release for your system, checks its checksum and installs spot-go to `~/.local/bin`:

```bash
curl -fsSL https://raw.githubusercontent.com/spot-go/spot-go/main/install.sh | sh
```

`--version` installs another version and `--dir` another folder. Pass them after `sh -s --`:

```bash
curl -fsSL https://raw.githubusercontent.com/spot-go/spot-go/main/install.sh | sh -s -- --version 1.2.3 --dir ~/bin
```

A folder only root can write to, such as `/usr/local/bin`, needs `sudo sh` in place of `sh`. When the folder isn't in your `PATH`, as `~/.local/bin` on macOS, the script says so and prints the line to add to your shell's profile. Run it again to update spot-go.

### go install

With Go 1.27.3 or newer:

```bash
go install github.com/spot-go/spot-go@latest
```

On macOS, it needs the Xcode Command Line Tools (`xcode-select --install`) to build spot-go's support for the keyboard's media keys. Built with `CGO_ENABLED=0`, spot-go runs without them, but the media keys don't reach it. The release builds above have it already.

`spot-go --version` prints the version you installed.

## Running

```bash
spot-go
```

To run it from the source, with Go 1.27.3 or newer, and on macOS the Xcode Command Line Tools as with [go install](#go-install):

```bash
go run .
```

`mise.toml` pins the Go version, so with [mise](https://mise.jdx.dev) you can install it with `mise install` and run spot-go with it:

```bash
mise exec -- go run .
```

On the first run spot-go:

1. Asks for the Client ID of the Spotify app to log in with (see [Spotify app settings](#spotify-app-settings)), and then asks you to log in to the Spotify Web API in the browser. spot-go uses the Web API to read your playlists, the songs you liked, the podcasts you follow, the artists you follow, the albums you saved, what you played recently and where you stopped in each episode, and to control playback.
2. Downloads Soloist. On macOS it only installs a binary signed by Spotify.
3. Asks for a Soloist API key. Create one at the [Soloist dashboard](https://developer.spotify.com/dashboard/soloist) and paste it. spot-go saves it only on your computer, in its config folder.
4. Shows the device name, `spot-go@<hostname>`. Open Spotify on a phone or computer on the same network, open the list of devices and select it. Soloist remembers the login, so you only do this once.

Each Soloist build stops working 90 days after it was built. spot-go downloads a newer one, as it opens the player and starts Soloist, when the current build has less than 14 days left.

Soloist takes the API key only on its command line, with no environment variable or file for it, so spot-go passes it there. On Linux, other users of the same computer can see it with `ps`. On macOS, only you and root can see the command lines of your programs, and they can read the key in spot-go's config folder anyway.

spot-go also starts Soloist with its local WebSocket API on `127.0.0.1`, on a port the system picks, and changes shuffle and repeat on spot-go's device through it, with `soloist ctl`: the Spotify Web API can't change them on Soloist. The [play, pause and toggle](#play-pause-and-toggle) commands use it too, to ask Soloist what it plays and to play or pause it. The API has no authentication and doesn't check where a connection comes from, so programs on the same computer, and web pages open in a browser on it, that find the port can control Soloist and see what it plays. Other computers can't reach it.

## Commands

With no command, `spot-go` opens the player. Its commands work from the shell, with the Spotify login of spot-go, so log in with spot-go first. They run while spot-go runs too, and while it plays in the background. `spot-go help` lists them, and `spot-go help <command>` shows what one does.

### status

`spot-go status` shows what Spotify is playing, on any device:

```
$ spot-go status
Playing   Paranoid
Artist    Black Sabbath
Album     Paranoid
Progress  ███████░░░░░░░░░░░░░ (1:00 / 2:48)
Device    spot-go@macbook (Computer, volume 55%)
Shuffle   off
Repeat    on
```

An episode shows its podcast in place of the artist and album, and an ad shows `An ad`. Progress shows how far it played as a bar, in the player's green on a terminal, then as time; without a duration, as for a local file, it shows only the time. The bar has no colors when the output isn't a terminal, or with `NO_COLOR` set. When Spotify plays on no device, as a while after a pause, it shows `Nothing is playing`. Repeat is `on` while Spotify repeats the playlist, album or podcast, and `one` while it repeats the song or episode.

In [Ghostty](https://ghostty.org), [Kitty](https://sw.kovidgoyal.net/kitty/) and [iTerm2](https://iterm2.com), when the terminal is at least 70 columns wide and taller than the status, it also shows the cover of the album, or of the episode, on the left, and wraps the names that don't fit beside it. spot-go downloads the cover from Spotify each time, and shows the status without it when that takes more than 2 seconds. It knows Ghostty and Kitty by `TERM`, so the cover shows over SSH too, or, on this computer, by `TERM_PROGRAM` in a Ghostty with `TERM` set to `xterm-256color`. It knows iTerm2 by `TERM_PROGRAM`, or, over SSH, by `LC_TERMINAL`, which many servers accept. The cover doesn't show inside tmux or another terminal multiplexer, nor in the terminal of an editor, such as Neovim.

`spot-go status --json` prints it as JSON, for scripts and status bars. The values follow the Spotify Web API: `repeat` is `off`, `context` or `track`, `currently_playing_type` is `track`, `episode`, `ad` or `unknown`, and times are in milliseconds. When Spotify plays on no device, both are empty, and `device`, `context` and `item` are `null`, as they are whenever Spotify doesn't say:

```json
{
  "playing": true,
  "currently_playing_type": "track",
  "progress_ms": 60000,
  "shuffle": false,
  "repeat": "context",
  "device": {"id": "...", "name": "spot-go@macbook", "type": "Computer", "volume_percent": 55},
  "context": {"type": "playlist", "uri": "spotify:playlist:..."},
  "item": {
    "type": "track",
    "uri": "spotify:track:...",
    "name": "Paranoid",
    "artists": ["Black Sabbath"],
    "album": "Paranoid",
    "show": "",
    "duration_ms": 168000,
    "artwork_url": "https://i.scdn.co/image/..."
  }
}
```

`volume_percent` is `null` for a device that doesn't let Spotify change its volume. For example, `spot-go status --json | jq -r '.item.name // empty'` prints the name of what plays.

`spot-go status --queue` also shows what plays next, the next 20 songs and episodes in the queue, numbered, with their artists, or their podcast, and how long they last:

```
$ spot-go status --queue
Playing   Paranoid
...
Repeat    on

Queue
1  Iron Man            Black Sabbath  5:56
2  War Pigs            Black Sabbath  7:57
3  Fairies Wear Boots  Black Sabbath  6:15
...
```

On a terminal, it shortens the names and the artists that don't fit its width, with `…`. When nothing plays next, it shows `Nothing plays next`. Spotify only tells what plays next: it doesn't tell which songs you added to the queue and which come from the playlist, album or podcast, and it may list the songs of a short one again to fill the 20. With `--json`, the queue is in `queue`, a list of items as `item` is, and empty when nothing plays next; without `--queue`, `queue` is left out. When Spotify doesn't say what plays next, `--queue` still shows what plays, and then fails. With `--json`, it only fails, as its JSON has all of it or nothing.

When spot-go isn't logged in, or needs you to log in again, the command says so and fails. spot-go then logs in as it opens the player.

`spot-go status --line` shows it on one line, for the status line of Claude Code, and exits with status 0 even when it can't tell what plays (see [Status line](#status-line-claude-code)).

### Status line (Claude Code)

`spot-go status --line` shows what Spotify is playing, on any device, on one line, for the [status line of Claude Code](https://code.claude.com/docs/en/statusline): the song and its artists, or the episode and its podcast, and how far it played, as a bar, in the player's green, and as time:

```
$ spot-go status --line
🎧 ▶ Paranoid — Black Sabbath ███░░░░░░░ 1:00 / 2:48 🎧
```

`▶` is a song or an episode that plays, and `⏸` one that is paused. An ad shows `An ad`. It prints nothing when nothing is playing, so the status line has no line for it then. With `COLUMNS` set, as Claude Code sets it, it keeps the line 4 columns narrower, as Claude Code asks, and shortens the name and the artists that don't fit, with `…`. On a status line too narrow for 8 columns of them, it leaves out the last `🎧`, then the bar, then the time. It has the colors `TERM` allows, though Claude Code doesn't run it on a terminal, but none with `NO_COLOR` set. It doesn't combine with `--json` or `--queue`.

To show it in Claude Code, set it as the command of the status line in `~/.claude/settings.json`:

```json
{
  "statusLine": {
    "type": "command",
    "command": "spot-go status --line",
    "refreshInterval": 5
  }
}
```

With `refreshInterval`, Claude Code runs it every 5 seconds, so the bar and the time move while Claude Code waits for you too. Without it, they move only when the status line changes, as when Claude Code answers. A `refreshInterval` of 1 moves them every second, but runs the command every second too. When you have a status line script already, run `spot-go status --line` from it, where you want the line: Claude Code shows each line the script prints as a line of the status line, and runs the whole script every `refreshInterval` seconds, so keep 5 or more for a script that takes longer, such as one that runs `git` or `jq` too.

The status line runs it often, so, unlike `spot-go status`, it answers at once, without asking Spotify each time, which takes some 300 milliseconds. It keeps what Spotify answered in `statusline.json`, in spot-go's cache folder (`~/Library/Caches/spot-go` on macOS, `~/.cache/spot-go` on Linux), and counts how far it played since. Once the answer is 5 seconds old, or the song ended, it still shows it, and asks Spotify again in the background, for the next run, so a pause, another song or a move to another device shows within some 15 seconds with a `refreshInterval` of 5, and within some 5 seconds with one of 1. When it has no answer yet, or one over a minute old, as after a night, it waits for the answer, up to 15 seconds, which it asks in the background too: Claude Code ends a run of the status line when the status line changes meanwhile, and the next run then finds the answer. However many Claude Code sessions run it, one run at a time asks Spotify. When it can't ask in the background, or the run that asked kept no answer, the run that waits asks Spotify itself. When it can't keep the answer, as when it can't write to its cache folder, it still shows what plays, but says why on standard error, and each run asks Spotify again.

When it can't tell what plays, as when spot-go isn't logged in, or Spotify doesn't answer, it prints nothing, says why on standard error, and still exits with status 0, so a status line script that runs it shows its other lines. It keeps why it couldn't ask for 5 seconds too, as it keeps an answer. Before you first log in with spot-go, it keeps nothing.

### play, pause and toggle

`spot-go play` resumes what Spotify plays, on the device it was paused on, and `spot-go pause` pauses it, on any device. `spot-go toggle` pauses it, or resumes it when it is paused, as `space` does in the player, so it suits a keyboard shortcut. When that device has nothing to resume, they play there the song you played last, as `space` does (see [Keys](#keys)). When Spotify plays on no device, as a while after a pause, `play` and `toggle` resume on spot-go's device, as `space` does: on the Soloist spot-go runs on this computer, or plays in the background, or else on one they start, as spot-go does as it starts, with the Soloist build spot-go downloaded last. That Soloist keeps playing once they end, with [spot-go in the background](#media-keys-after-quitting) on it, as when you quit spot-go and keep the music playing, and the next time spot-go opens the player, it goes on with it. Starting Soloist takes a few seconds, as they wait for Spotify to list it among your devices, and then for Soloist to play. Meanwhile, the other commands wait for them, so a second `toggle`, as when you press its shortcut twice, pauses what the first one played, and spot-go, opened meanwhile, waits for them too, and goes on with that Soloist.

On spot-go's device, the commands go through Soloist itself, with `soloist ctl`, so the music pauses or resumes at once, and without the Web API. On other devices, such as a phone or the Spotify app, they go through the Spotify Web API, and so they do when Soloist has nothing to play, or doesn't answer within 3 seconds. The player shows the change the next time it asks Spotify what plays, within 5 seconds, and so do Now Playing and the media controls of spot-go in the background, within 15 seconds while paused.

They print nothing, and do nothing when Spotify already plays, for `play`, or is paused, for `pause`. `pause` fails when nothing is playing, as when Spotify plays on no device, and `play` and `toggle` fail when Spotify plays on no device and they can't start Soloist, as before you set it up with spot-go, while it waits to be connected to your Spotify account, or once its build expired. They say why on standard error, and exit with status 1:

```
$ spot-go pause
Error: nothing is playing
```

With `-v` (`--verbose`), after the command, they then show what Spotify plays, as `spot-go status` does, once Spotify reports the change. Spotify takes a moment to report it, and a few seconds when Soloist plays again after a long pause, so they wait up to 10 seconds, and then show what Spotify reports, with a warning that it doesn't report the change yet. When the change took effect, but they can't ask Spotify what plays then, as when it went through Soloist and spot-go needs you to log in again, they say so in a warning, and still exit with status 0. Before the command, as in `spot-go -v`, `-v` shows the version of spot-go.

### devices (list and move)

`spot-go devices` lists the devices of your account that Spotify can play on, as the Spotify app does to connect to one, and as `d` does in the player (see [Devices](#devices)), numbered: the one Spotify plays on first, marked with `*`, in the player's green on a terminal, and then the others, with their kind and their volume. spot-go's own device, `spot-go@` and the name of the computer, shows `not running` while its Soloist doesn't run on this computer, as when spot-go isn't open:

```
$ spot-go devices
1 * Pixel 7          Smartphone  volume 55%
2   Living room      Speaker     can't be controlled
3   spot-go@macbook  Computer    not running
```

`spot-go devices <device>` moves the playback to that device, as connecting to it does in the Spotify app: what plays goes on playing there, and a pause stays paused. Give the number the list shows, or name the device in full, or by a part of its name that no other device has, in any case, or by its ID. For example, `spot-go devices 3` or `spot-go devices macbook` moves the playback to the computer above. The numbers follow the list, so the one Spotify plays on is always 1, and the others move when the playback does: list the devices again before you pick another one by number. A number always picks by number, so name a device such as `Pixel 7` by more than its digits. When more than one device has that part in its name, or none does, the command says so and fails, as it does for a device that takes no commands from apps. It prints nothing, and does nothing when Spotify plays there already. With `-v` (`--verbose`), it then shows what Spotify plays, as `play -v` does, once Spotify reports the move.

Moving the playback to spot-go's own device while its Soloist doesn't run starts Soloist, as `spot-go play` does, and that Soloist keeps running once the command ends, with spot-go in the background on it. So `spot-go devices spot-go` brings what plays on your phone to the computer.

`spot-go devices --json` prints the devices as JSON, as Spotify lists them, in the same order but with no numbers, and without spot-go's own device while Spotify doesn't list it. The names follow the Spotify Web API. `volume_percent` is `null` for a device that doesn't let Spotify change its volume:

```json
[
  {"id": "...", "name": "Pixel 7", "type": "Smartphone", "is_active": true, "is_restricted": false, "volume_percent": 55},
  {"id": "...", "name": "Living room", "type": "Speaker", "is_active": false, "is_restricted": true, "volume_percent": null}
]
```

For example, `spot-go devices --json | jq -r '.[] | select(.is_active) | .name'` prints the name of the device Spotify plays on. As in the player, the list only has the devices that are online with your account.

### Shell completion

The Homebrew cask, the AUR package, the Debian, Fedora and Alpine packages and the Nix package install the completion of bash, zsh and fish, so `spot-go <tab>` completes the commands and their flags, and `spot-go devices <tab>` the names of your devices, as Spotify lists them then. bash needs the `bash-completion` package. With Homebrew, zsh needs Homebrew's completions in its `fpath`, as [Homebrew's Shell Completion](https://docs.brew.sh/Shell-Completion) shows.

With the install script or `go install`, `spot-go completion <shell>` writes the completion script of that shell (bash, zsh, fish or powershell), and `spot-go completion <shell> --help` shows how to load it. For example:

```bash
# bash, with bash-completion 2 (on macOS, Homebrew's bash and bash-completion@2)
mkdir -p ~/.local/share/bash-completion/completions
spot-go completion bash > ~/.local/share/bash-completion/completions/spot-go

# zsh: in ~/.zshrc, after compinit
source <(spot-go completion zsh)

# fish
spot-go completion fish > ~/.config/fish/completions/spot-go.fish
```

### Sharing the login

The commands and spot-go share the Spotify login spot-go saves in `settings.json`, in its config folder. The token lasts an hour. Spotify can give a new refresh token as it refreshes it, and then takes back the one before, so a run of spot-go that refreshed it with a refresh token another run used already would fail, and could end the login. So the runs of spot-go refresh it one at a time, with a lock on `settings.lock` next to `settings.json`, and each one first takes the token another run saved since. A refresh takes 30 seconds at most. A command interrupted, as with `ctrl+c`, ends at once, but while it refreshes the token: then it ends once the refresh does, so the new token is saved.

## Keys

- `?` lists the keys and what they do: the keys of the open tab, the keys that control Spotify and the other keys of spot-go. `←` and `→` switch tabs under the list, to see the keys of each tab, `↑` and `↓`, or `pgup`, `pgdown`, `home` and `end`, scroll it when it doesn't fit the window, and the keys that control Spotify keep working. `?` or `esc` closes it. The keys under the list on the right of each tab end with `? keys`. While you type a search or a filter, `?` is typed like any other key, so `? keys` doesn't show then.
- `←` and `→` switch tabs: Queue, Search, Playlists, Podcasts, Artists and Albums. spot-go opens on the Queue tab.
- `↑` and `↓` move in the focused list, `pgup` and `pgdown` move a page, and `home` and `end` go to its first and last item.
- `tab` moves between the list on the left and the list on the right: the songs of the selected playlist or album, the episodes of the selected podcast, or the albums of the selected artist.
- `enter` plays the selected playlist or album from the start, the newest episode of the selected podcast, the selected artist, or the selected song, episode or album, on the device Spotify plays on, as the Spotify app does, or on spot-go when Spotify plays on no device (see [Devices](#devices)). On the Queue tab, it skips to the selected song or episode (see [Queue](#queue)).
- `/` filters the list on the left. The matches keep the order of the list. On the Search tab, `/` types a search (see [Search](#search)).
- `r` reloads the list on the right.
- `s` changes the order of the list on the left: playlists (see [Playlist order](#playlist-order)), podcasts (see [Podcasts](#podcasts)), artists (see [Artists](#artists)) or albums (see [Albums](#albums)).
- `space` or `k` pauses what Spotify is playing, or resumes it on the device it was paused on, whether that is spot-go or another device. When Spotify has no active device, it resumes on spot-go, and the player and the Queue tab show what Spotify resumes, such as the song that played last, as soon as Spotify reports it. When the device Spotify plays on has nothing to resume, as spot-go's device right after it became the one Spotify plays on with nothing loaded, Spotify refuses to resume there ("Restriction violated"), so spot-go plays there the song you played last, from the playlist, album or Liked Songs it played from, so the rest of it follows. When Spotify doesn't start the playlist from that song within 2 seconds, as for a song that played after the playlist ended, or when the song played alone, spot-go plays the song alone.
- `n` and `p` skip to the next and the previous song or episode, like the next and previous media keys.
- `>` (or `.`) and `<` (or `,`) move 10 seconds forward and back in the song or episode, without going past its start, and stopping a second before its end, so Spotify doesn't skip to the next one. A pause stays paused.
- `+` (or `=`) and `-` raise and lower the Spotify volume by 5% on the device Spotify is playing on, whether that is spot-go or another device. They don't change the volume of the computer. Some devices, such as some TVs and speakers, don't let Spotify change their volume.
- `ctrl+s` turns shuffle on and off, and `ctrl+r` goes through the repeat modes as in the Spotify app: repeat the playlist, album or podcast, repeat the song or episode, and no repeat. On spot-go's device they go through Soloist, and on other devices through the Spotify Web API.
- `l` likes the song the player shows, adding it to Liked Songs, or unlikes it when it is liked, as `+` and `✓` do in the Spotify app. An episode goes to Your Episodes instead (see [Liked Songs](#liked-songs)).
- `d` lists the devices Spotify can play on, such as your phone or a speaker, and `enter` moves the playback to the selected one, as connecting to a device does in the Spotify app (see [Devices](#devices)).
- `ctrl+c` quits. While Spotify plays on spot-go, spot-go first asks whether the music keeps playing (see [Quitting](#quitting)).
- `ctrl+q` quits right away and stops the music, without asking.
- `ctrl+k` quits right away and keeps the music playing, without asking (see [Quitting](#quitting)).

These keys control Spotify on the device it is playing on, from every tab. Skips, seeks, and volume, shuffle and repeat changes pressed while Spotify is still taking a change add up, and run once it ends. A seek pressed before a skip is dropped, and so are skips and seeks still waiting when a tab starts playing something else. `space` and `k` are ignored while Spotify takes a change.

On macOS, the play/pause, next and previous keys of the keyboard, and the Now Playing controls in Control Center, work too, even when the terminal is in the background. spot-go shows macOS what Spotify is playing, so it takes over these keys while Spotify plays. Now Playing shows the cover of the song's album, or for an episode its own image, or else its podcast's. spot-go downloads the cover once Spotify reports what plays, so it shows a moment after the song does, and a song without one, such as a local file, shows none. If another app, such as Music, plays after it, the keys go to that app until Spotify plays again.

On Linux, spot-go shows up as an MPRIS media player on the D-Bus session bus, so the media keys of desktops such as GNOME and KDE, their media controls and `playerctl` work too. Desktops usually send the keys to the player that played last. spot-go gives them the link to the cover too (`mpris:artUrl`), for those that show it.

## Liked Songs

The Playlists tab starts with Liked Songs: the songs you liked, newest first, as in the Spotify app. It stays at the top in every order. Liked Songs is often long, so spot-go loads its songs when you open the Playlists tab, not at the start. `enter` plays Liked Songs from the start, or from the selected song, and the Spotify app shows it plays from Liked Songs.

The Web API doesn't document Liked Songs as something to play, and may refuse to play it, or to start it from a song. Then spot-go plays the songs it loaded instead, from the selected one or the first one, up to 100 songs that can play. Spotify then plays them on their own, not from Liked Songs, and stops after the last one unless repeat is on.

The player shows `✓` after the song that plays when it is in Liked Songs, and `+` when it isn't, as the Spotify app does. For an episode, they say whether it is in Your Episodes. `l` likes or unlikes it, from every tab, and the player shows the change at once, before Spotify takes it. If Spotify refuses it, the player shows the mark from before, and why on the right of the first row. Pressing `l` again while Spotify takes a change sets it back once that change ends. Local files can't be liked.

spot-go asks Spotify whether the song is liked when a new one shows, and again every 30 seconds while it plays, so a song you like on your phone gets its `✓` within that time. After `l` changes Liked Songs, the Playlists tab loads its songs again, keeping the selected song: at once while they show, or else when they show next.

Liking needs a Spotify permission that older versions of spot-go didn't ask for, so after updating spot-go asks you to log in again.

## Player

The player at the bottom of the window shows what Spotify is playing on any device, on every tab:

```
├──────────────────────────────────────────────────────────────────────────────────────────────────────────────┤
│ ▃▇▅ ⏸ So What — Miles Davis ✓                                                                     on Pixel 7 │
│     ━━━━━━━────────────────────────────────────────────────────────── 1:01 / 9:22   ⇄  ↻   🔉 ━━━━━━──── 60% │
└─ space/k play/pause • n/p next/previous • +/- volume • </> seek • ctrl+s shuffle • ctrl+r repeat • l like ───┘
```

- The first row has the song or episode with its artist or podcast, after ⏸ while it plays and ▶ while it is paused, and `✓` after it when it is in Liked Songs, or `+` when it isn't (see [Liked Songs](#liked-songs)). The equalizer next to it dances while Spotify plays and lies flat while it is paused. When Spotify plays on another device, its name shows on the right.
- The second row has a progress bar with the elapsed and total time. The time counts every second and follows Spotify every 5 seconds. On the right are shuffle (`⇄`) and repeat (`↻`, or `↻¹` while it repeats one song), lit while they are on, and the volume of the device, which follows the volume keys and changes made on other devices.
- The bottom line lists the keys that control Spotify. The keys that don't fit a narrow window are left out.

In [Ghostty](https://ghostty.org), [Kitty](https://sw.kovidgoyal.net/kitty/) 0.28 or later, and [iTerm2](https://iterm2.com) 3.6.7 or later, which can draw images in place of text, the player also shows the cover of the album, or of the episode, on the left of the two rows. A `♪` shows in its place while there is none to show, as when nothing plays, for a local file, or when it couldn't be downloaded. The cover needs a window of at least 70 columns and 22 lines, as the player takes two more lines with it, and doesn't show inside tmux. In iTerm2, it also needs 256 colors, so it doesn't show with `NO_COLOR=1`.

A change made with these keys, such as a new repeat mode, a song added to Liked Songs, or why the volume or the position couldn't change, shows on the right of the first row for 3 seconds. While a tab starts something, the first row says so, and if it fails, why.

In windows shorter than 16 lines, the player shrinks to the bottom line of the frame: the song or episode with its `✓` or `+`, a shorter progress bar, shuffle, repeat and the volume. The keys that control Spotify then show, as many as fit, under the list on the right, after the keys of the tab and `? keys`.

## Devices

`d` lists the devices of your account that Spotify can play on, as the Spotify app does to connect to a device: the one Spotify plays on first, under Current device, with the equalizer of the player, and then the others, with their kind, such as Computer, Smartphone or Speaker. spot-go's own device is `spot-go@` and the name of the computer.

```
╭─ Devices ───────────────────────────────────────────╮
│  Current device                                     │
│ ▂▅▃ Pixel 7         Smartphone                      │
│                                                     │
│  Other devices                                      │
│     spot-go@laptop  Computer                        │
│     Living room     Speaker     can't be controlled │
╰─ ↑/↓ move • enter switch • r reload • esc close ────╯
```

The list starts on the first device Spotify doesn't play on. `↑` and `↓`, or `home` and `end`, move in it, and `enter` moves the playback to the selected device: what plays goes on playing there, and a pause stays paused. The list then closes, and the player says `Switched to` the device for 3 seconds, and then shows its name on the right of its first row, or nothing for spot-go's, and its volume on its second row. If Spotify refuses the move, the list says why. `r` loads the devices again, and `d` or `esc` closes the list. The keys that control Spotify keep working under the list, and the keys of the tab under it do nothing until it closes.

What you play from a tab with `enter` goes to the device Spotify plays on, as in the Spotify app: after moving the playback to your phone, a playlist you play in spot-go plays on the phone. When Spotify plays on no device, as a while after a pause, or on a device that takes no commands from apps, it plays on spot-go. While Spotify plays on another device, quitting spot-go doesn't ask whether to keep playing (see [Quitting](#quitting)).

From the shell, `spot-go devices` lists the devices too, and moves the playback to one (see [devices](#devices-list-and-move)).

The Spotify Web API only lists the devices that are online with your account, such as a phone with the Spotify app open, a computer running Spotify, or a speaker that is on. Unlike the Spotify app, it doesn't find the speakers and TVs of the local network that are asleep, so they show once something wakes them, such as opening Spotify on them. Some devices take no commands from apps such as spot-go: they show `can't be controlled`, and the playback can't move to them from spot-go.

## Quitting

When you quit with `ctrl+c` while Spotify plays on spot-go's device, spot-go asks whether the music keeps playing after you quit:

- **Keep playing** (`k`) quits and leaves Soloist playing in the background. The media keys and the Now Playing controls of the system keep working (see [Media keys after quitting](#media-keys-after-quitting)), and the Spotify app on your phone or computer controls it too, where it is still the `spot-go@<hostname>` device.
- **Stop** (`s`) stops Soloist and quits, as spot-go did before it asked.
- **Cancel** (`esc`) goes back to spot-go.

`←` and `→` choose too, and `enter` confirms. `ctrl+c` again, or `ctrl+q`, stops the music and quits, and `ctrl+k` keeps it playing. When Spotify plays nothing, is paused, or plays on another device, spot-go quits right away and stops Soloist. spot-go knows what plays from the last time it checked, every 5 seconds, and the keys you pressed since. Right after it starts, before it first checked, it asks if Spotify listed spot-go's device as the active one. Closing the terminal while the player shows also stops the music.

To quit without the question, use `ctrl+q` or `ctrl+k`. `ctrl+q` quits right away and stops the music, as **Stop** does. `ctrl+k` quits right away and keeps the music playing, as **Keep playing** does. When Spotify plays nothing, is paused, or plays on another device, and before the player shows, `ctrl+k` quits as `ctrl+c` does then. Both work even while you type a search or a filter, where `ctrl+k` then doesn't delete the rest of the line.

The next time spot-go opens the player, it finds the Soloist left playing and goes on with it, without stopping the music, so you can come back to what plays. If you quit before the player shows, or close the terminal then, that Soloist keeps playing as spot-go found it, and the media keys stay on it. The Soloist left playing keeps its build, and so does one that `spot-go play`, `spot-go toggle` or `spot-go devices` started: when the build gets old, spot-go downloads a newer one the next time it opens the player and starts Soloist. If the Soloist left playing stops working, spot-go starts a new one instead. If spot-go itself crashes or is killed, Soloist can keep playing too, and the next time spot-go opens the player, it finds it the same way.

Soloist writes what it does to `soloist.log` next to its binary, in spot-go's config folder (`~/Library/Application Support/spot-go/soloist` on macOS, `~/.config/spot-go/soloist` on Linux), so it can keep playing after spot-go quits. spot-go empties the file each time it starts Soloist.

### Media keys after quitting

Soloist plays the music, but it is spot-go that shows it in Now Playing and takes the media keys. So while Soloist plays with spot-go closed, as after you quit and keep it playing, or after `spot-go play` or `spot-go devices` started it, spot-go starts itself again in the background, with no window, and keeps doing that:

- Now Playing on macOS, and the MPRIS player on Linux, show what Spotify plays, on any device, as while spot-go runs. spot-go checks it every 5 seconds while it plays, and every 15 seconds while it is paused, or less often while it can't reach Spotify.
- The play/pause, next and previous keys, and the Now Playing controls, control Spotify on the device it plays on, as while spot-go runs. When Spotify has no active device, as a while after a pause, play resumes on Soloist, and when the device has nothing to resume, play plays the song you played last, as `space` does.

spot-go in the background ends when the Soloist left playing stops, and when spot-go opens the player again, which takes over the keys. The [commands](#commands), such as `spot-go status`, leave it running. It also ends when Spotify no longer takes spot-go's login, and on Linux when the D-Bus session bus goes away, as when you log out. With no session bus, as over SSH, or on macOS when spot-go was built without cgo, there are no media keys to take, so it ends right away. You never start it: spot-go does, and `ps` shows it as `spot-go background`. To end it yourself, run `pkill -f 'spot-go background'`, or, on macOS, quit the `spot-go` process in Activity Monitor while spot-go itself isn't open.

It writes the errors it hits, such as a key Spotify refused, to `background.log`, next to `soloist.log`. spot-go empties the file each time it starts in the background. When spot-go runs with `go run .`, spot-go in the background runs from a copy of it, in the `background` folder next to that file: go run removes the program it builds once spot-go quits, and macOS no longer shows in Now Playing, nor sends the media keys to, a program whose file is gone. spot-go makes the copy again each time it starts in the background that way, and removes it the next time it starts in the background from a program go run didn't build, such as one built with `go build`.

## Queue

The Queue tab, the first one and where spot-go opens, shows what Spotify plays on any device: the song or episode playing now on the left, and what plays next on the right, in order. The tab loads the queue when spot-go starts and whenever you open it, follows Spotify every 5 seconds while it is open, and loads it again right after a skip. `r` loads it again too.

`enter` plays the selected song or episode by skipping to it, as in the Spotify app: Spotify skips the songs before it, and the songs after it stay in the queue. The Web API can't play an item of the queue directly, so spot-go reads the queue again, to find where the selected item is now, and asks Spotify to skip once for each item before it. If the item left the queue in the meantime, nothing is skipped. The player then shows what Spotify plays: from where, such as where you stopped an episode, and whether it plays or stays paused.

The Web API only returns the first part of the queue, usually 20 songs or episodes, and doesn't say which ones you added to the queue and which ones come from the playlist, album or podcast playing, so spot-go lists them together.

## Search

The Search tab, right of Queue, searches the Spotify catalog. Press `/`, type what you want to listen to and press `enter`. While you type, every key but the ones that quit goes to the search, so `space`, `k`, `n`, `p`, `<`, `>`, `+`, `-`, `←` and `→` don't control Spotify or switch tabs, and `?` doesn't list the keys. `esc` leaves the input without searching, back to the results, or to the hint before your first search, so the keys control Spotify and switch tabs again.

The left side lists the kinds of results: all, songs, artists, albums, playlists, podcasts and episodes. Next to each kind is how many Spotify found, and next to All is how many results it mixes. The right side lists the results of the selected kind, in Spotify's order. `tab` moves between the two sides, and `r` searches again. The Web API returns at most 10 results of each kind per request, so spot-go loads more as you move down the list, up to the first 1000.

All comes first and mixes the kinds, as in the Spotify app, with the kind of each result next to it. The Web API has no mixed search, so spot-go builds it from the first 10 results of each kind:

- The top result comes first: the artist or podcast named exactly as your search, ignoring case and accents, or else the first artist, or else the first podcast.
- Then the albums, songs and playlists, taking the next one of each kind in turn: the first album, the first song, the first playlist, the second album, and so on.
- Then the podcasts and episodes the same way. When the top result is a podcast, they come before the music.

All doesn't load more results. To see more of a kind, select that kind.

`enter` plays the selected song or episode, the selected album or playlist from the start, or the selected artist, and Spotify picks the songs. On a podcast, it plays the newest episode, from where you stopped. An episode also plays from where you stopped.

## Playlist order

`s` switches the playlists between the orders of the Spotify app: Recents, Alphabetical, Creator and Custom order. spot-go remembers your choice.

Custom order is the order the Spotify Web API returns the playlists in. The Web API doesn't give the Recents order of the Spotify app, so spot-go builds its own: the most recently played or added playlists come first. spot-go learns what you played from:

- the last 50 songs played on any device, read when spot-go starts
- what plays on any device while spot-go is open, checked every 5 seconds and when the current song or episode ends
- the playlists you play in spot-go

From the second start on, a playlist counts as added when it shows up in your library, so a playlist you follow on your phone moves to the top. On the first start spot-go doesn't know when your playlists were added, so only what you played counts. Playlists spot-go never saw played or added come last, in Custom order.

spot-go saves the order and this history in `library.json`, in its config folder. Reading the songs you played needs a Spotify permission that older versions of spot-go didn't ask for, so after updating spot-go asks you to log in again.

The Playlists tab lists the playlists you made or follow, collaborative playlists included, yours and other people's. Listing collaborative playlists needs a Spotify permission that older versions of spot-go didn't ask for, so after updating spot-go asks you to log in again. The collaborative playlists that show up then don't count as added in Recents, as on the first start.

## Podcasts

The Podcasts tab lists the shows you follow and the episodes of the selected show, newest first. `✓` marks the episodes you finished, and `31m left` shows how much is left of an episode you started. `enter` plays an episode from where you stopped, even if you stopped on another device. spot-go loads 50 episodes at a time, and more as you move down the list.

`s` switches the podcasts between Recents, Recently added and Alphabetical. Recently added is the order you followed the shows in. Recents also counts the shows you played in spot-go, or on any device while spot-go was open. The Web API doesn't say who publishes a show, so there is no Creator order. spot-go saves the podcast order and history in `library.json` too.

Reading the podcasts you follow and where you stopped in each episode needs two Spotify permissions that older versions of spot-go didn't ask for, so after updating spot-go asks you to log in again.

## Artists

The Artists tab lists the artists you follow and the albums, singles and compilations of the selected artist, in the order Spotify returns them. The Web API returns at most 10 albums per request, so spot-go loads more as you move down the list. `enter` on an artist plays the artist, and Spotify picks the songs. `enter` on an album plays it from the start. The Web API no longer gives the top songs of an artist, so spot-go can't list them.

`s` switches the artists between Recents, Recently added and Alphabetical. The Web API doesn't say when you followed an artist, so spot-go learns it: after the first time the Artists tab loads, an artist counts as added when it shows up in your library. Recents counts the artists you play in spot-go, including the albums you play from the Artists tab, and the artists played from their artist page on any device: in the last 50 songs, read when the tab opens, and while spot-go is open.

Reading the artists you follow needs a Spotify permission that older versions of spot-go didn't ask for, so after updating spot-go asks you to log in again.

## Albums

The Albums tab lists the albums you saved and the songs of the selected album. `enter` plays the album from the start, or from the selected song.

`s` switches the albums between Recents, Recently added, Alphabetical and Creator. Recently added is the order you saved the albums in, and Creator sorts them by artist. Recents also counts the albums you play in spot-go, from the Albums or the Artists tab, and the albums Spotify played on any device: in the last 50 songs, read when the tab opens, and while spot-go is open.

spot-go saves the artist and album orders and history in `library.json` too.

## CPU and memory

How much CPU and memory spot-go uses, next to the Spotify app and [Spotifast](https://spotifast.rocks), a native Spotify client that can play through Soloist too, measured on December 8, 2026 (see [How it was measured](#how-it-was-measured)). Playing music, with the windows behind other windows, spot-go uses 63% less memory than the Spotify app while spot-go is open, and 95% less once you quit spot-go and the music keeps playing in the background. With the windows maximized in front, spot-go uses 74% less memory than the Spotify app while playing, and 68% less while idle. CPU is in percent of one core, and memory is as Activity Monitor shows it. Each line adds up the processes of the app: Spotify with its helpers, and Spotifast and spot-go with Soloist. Idle is with the app open and nothing playing.

With the window of each app behind other windows:

| | Idle CPU | Idle memory | Playing CPU | Playing memory |
| --- | ---: | ---: | ---: | ---: |
| Spotify | 0.6% | 875 MB | 3.6% | 874 MB |
| Spotifast and Soloist | 3.9% | 284 MB | 6.7% | 323 MB |
| spot-go and Soloist | 2.9% | 235 MB | 5.1% | 322 MB |
| spot-go closed: Soloist and spot-go in the background | — | — | 1.8% | 44 MB |

With the window of each app maximized in front:

| | Idle CPU | Idle memory | Playing CPU | Playing memory |
| --- | ---: | ---: | ---: | ---: |
| Spotify | 0.8% | 940 MB | 41% | 1,103 MB |
| Spotifast and Soloist | 2.7% | 270 MB | 9.0% | 372 MB |
| spot-go and Soloist | 2.8% | 301 MB | 5.8% | 292 MB |

- Behind other windows, while it plays, Spotify uses the least CPU, but 2.7 times the memory of Spotifast or spot-go.
- In front, while it plays, Spotify uses 41% of a core, almost all of it in the processes that draw its window: 19% in its GPU process and 20% in its renderer. spot-go uses 5.8%.
- Once you quit spot-go and keep the music playing (see [Quitting](#quitting)), only Soloist and [spot-go in the background](#media-keys-after-quitting) run, and they use 1.8% of a core and 44 MB. Closed, spot-go was only measured while playing.

### How it was measured

On a MacBook Pro with an Apple M3 Pro and 18 GB of memory, on macOS 27.0.1, with Spotify 1.3.12, Spotifast 0.17.3, and spot-go 0.7.1 with Soloist 1.4.0.3. spot-go's numbers leave out the terminal it runs in. The three apps were open at the same time, and played music from the same Spotify account one at a time. CPU and memory were sampled every 2 seconds for 3 minutes. Behind other windows, each number is the average of two runs, the second one in the opposite order; in front, each is one run. The numbers change with the computer, the screen, the music and the versions.

## Limitations

spot-go reads your library and controls Spotify through the Spotify Web API, and plays the music with Soloist, so it can only do what they let apps do. Next to the Spotify app:

- **The playlists Spotify makes don't show.** Since November 2024 the Web API no longer gives apps in development mode, like spot-go, the playlists Spotify makes, such as Discover Weekly, Release Radar, the Daily Mixes and Spotify's editorial playlists, so they don't show in the Playlists tab.
- **The songs of other people's playlists may not show.** Spotify may only list the songs of playlists you own or collaborate on, depending on the mode of the Spotify app spot-go logs in with. Other playlists still play with `enter`.
- **Liked Songs may not play as Liked Songs.** The Web API doesn't document Liked Songs as something to play, and Spotify may refuse to play it, or to start it from a song. spot-go then plays up to 100 of its songs on their own (see [Liked Songs](#liked-songs)).
- **The queue shows about 20 songs.** The Web API only returns the first part of the queue, without saying which songs you added, and can't play one of them directly, so spot-go skips to it (see [Queue](#queue)).
- **Artists have no top songs.** The Web API no longer gives the top songs of an artist (see [Artists](#artists)).
- **Podcasts have no publisher.** The Web API doesn't say who publishes a show, so the Podcasts tab has no Creator order (see [Podcasts](#podcasts)), and with an app created since February 2026, Search shows podcasts without their publisher (see [Spotify app settings](#spotify-app-settings)).
- **Recents is spot-go's own.** The Web API doesn't give the Recents order of the Spotify app, so spot-go builds its own from what you play (see [Playlist order](#playlist-order)).
- **Sleeping speakers and TVs don't show.** The Web API only lists the devices that are online with your account, so speakers and TVs of the local network that are asleep show once something wakes them. Some devices take no commands from apps, and the playback can't move to them (see [Devices](#devices)).
- **Other accounts may need their own Spotify app.** Spotify keeps spot-go's own Spotify app in development mode, where only its owner and up to 5 other accounts can log in, so any other account logs in with its own Spotify app (see [Spotify app settings](#spotify-app-settings)).
- **Premium only, on macOS and Linux.** spot-go needs Spotify Premium, and runs on macOS on Apple Silicon and on Linux: Soloist has no build for Intel Macs (see [Requirements](#requirements)).

spot-go also doesn't show lyrics, which the Web API doesn't give, or audiobooks. It doesn't download music to play offline, create or edit playlists, or add songs to the queue.

## Debugging

Set `DEBUG=1` to write a `debug.log` file. `make debug` starts the app under Delve on port 2345.

On macOS, when spot-go runs in a terminal to open the player, what goes to standard error from the time it starts until it quits goes to `stderr.log` instead, next to `soloist.log`. Each time spot-go opens the player, it keeps the file of the run before as `stderr.old.log`. The [commands](#commands), such as `spot-go status`, write their errors to the terminal. Once memory runs critically low, macOS loads its malloc stack logging library into the programs that run, and from then on each command spot-go starts, such as `ps`, Soloist's `ctl`, or spot-go in the background as you quit, writes `spot-go(PID) MallocStackLogging: can't turn off malloc stack logging because it was not enabled.` to it as it starts. On the terminal, these lines would garble the screen spot-go draws, and the ones of the commands it starts as it quits, once its screen closed, would stay there. As spot-go quits, it shows what else went to the file once its screen closed, and all of it when it fails, such as when it recovers from a panic, but these lines. A crash still shows on the terminal, but for the line a fatal error starts with, such as `fatal error: concurrent map writes`, and what a macOS library writes before it aborts, which are only in the file.

## Spotify app settings

spot-go uses the Spotify Web API through a Spotify app, which Spotify knows by its Client ID. Spotify keeps an app in development mode, where only its owner and the few accounts on its user list can use it, unless the app belongs to an organization with at least 250,000 monthly active users. So spot-go's own app can't take every account. To use spot-go with any account, create your own Spotify app. It's free and takes a few minutes:

1. Open the [Spotify Developer Dashboard](https://developer.spotify.com/dashboard) and log in with your Spotify account. The first time, Spotify asks you to accept its Developer Terms of Service.
2. Click **Create app**.
3. Fill in a name and a description of your choice, such as `spot-go`. Spotify shows them on the page where you log in. The website can stay empty.
4. Under **Redirect URIs**, add `http://127.0.0.1:10888/callback`, exactly, and click **Add**. Spotify doesn't take `localhost` in place of `127.0.0.1`.
5. Where Spotify asks which APIs or SDKs you plan to use, select **Web API**.
6. Accept the terms and click **Save**.
7. Copy the **Client ID** from the app's page. spot-go doesn't need the client secret: it logs in with PKCE, which has none.

When spot-go asks you to log in, it asks for the Client ID: paste it and press `enter`. spot-go saves it with the login, in `settings.json` in its config folder (`~/Library/Application Support/spot-go` on macOS, `~/.config/spot-go` on Linux), and logs in with it from then on. Leave the Client ID empty to log in with spot-go's own app. Other users of the same computer can't open the config folder or `settings.json`, since the login is in them.

The `SPOT_GO_CLIENT_ID` environment variable sets the Client ID too, in place of the one you type or saved:

```bash
SPOT_GO_CLIENT_ID=0123456789abcdef0123456789abcdef spot-go
```

spot-go asks for the Client ID only when it needs a new login: on the first run, after an update that needs more Spotify permissions, and when Spotify no longer takes the login it saved. To switch to another app later, run spot-go once with `SPOT_GO_CLIENT_ID` set to that app's Client ID: spot-go asks you to log in again, and keeps the new app from then on, with or without the variable.

When Spotify refuses your account after the login, as spot-go's own app does with the accounts not on its user list, spot-go says why and lets you log in again with another Client ID. Your own app works for the Spotify account that created it, with an empty user list. To use it with another account, add that account to the app's user list, under **User Management** in its settings, with its name and email. If Spotify's page shows `client_id: Invalid`, the Client ID is wrong, and if it shows an error about `redirect_uri`, the app doesn't have the redirect URI above. Press `esc` in spot-go to type the Client ID again.

Spotify gives apps created since February 2026 less of the Web API than older apps. spot-go only uses what new apps get, but Spotify no longer tells them who publishes a podcast, so Search shows podcasts without their publisher.

spot-go's own app, the one it logs in with when you leave the Client ID empty, has the Client ID in `internal/spotify/auth.go`. Like any app spot-go logs in with, it has this exact redirect URI registered in the [Spotify Developer Dashboard](https://developer.spotify.com/dashboard):

```
http://127.0.0.1:10888/callback
```

Apps in development mode only work for their owner and up to 5 accounts added to their user list, and the owner needs Spotify Premium.

## Releasing

Run the Release workflow (`.github/workflows/release.yml`) with the version to release: in the repository's Actions tab, pick Release, then Run workflow, keep `main` as the branch, type the version, such as `1.2.3`, and press Run workflow. Or, with the [GitHub CLI](https://cli.github.com):

```bash
gh workflow run release.yml -f version=1.2.3
gh run watch
```

It tags the latest commit of main with `v1.2.3` and releases it. It stops, without tagging, when the version isn't like `1.2.3` or `1.2.3-rc.1` (a `v` in front is fine), when it's tagged already, when it doesn't come after the latest release, or when the workflow runs from another branch than main. It stops too when main changed since the run started: start a new run then, as running the same run again would stop again. Releases run one at a time: a second one waits for the first.

Pushing a tag releases too, with the same workflow:

```bash
git tag v1.2.3
git push origin v1.2.3
```

The Release workflow runs [GoReleaser](https://goreleaser.com) with `.goreleaser.yaml` on a macOS runner: the macOS build needs cgo and the macOS SDK, and the Linux builds need no cgo, so they cross-compile there too. It:

- creates the GitHub release, with an archive for each platform, the `.deb`, `.rpm` and `.apk` packages, and `checksums.txt`
- pushes the cask to [spot-go/homebrew-tap](https://github.com/spot-go/homebrew-tap)
- pushes `spot-go-bin` to the AUR
- pushes the Nix package to [spot-go/nur-packages](https://github.com/spot-go/nur-packages), at `pkgs/spot-go/default.nix`

A version with a pre-release suffix, such as `1.2.3-rc.1`, makes a pre-release on GitHub only, without Homebrew, the AUR or nur-packages. Running the Release workflow without a version, from any branch, builds everything without publishing it, and keeps the archives, the packages, the cask, the `PKGBUILD` and the Nix file in the run's artifacts.

The release needs, once:

1. This repository in the [spot-go](https://github.com/spot-go) GitHub organization, at `spot-go/spot-go` as its module path says, and public, so anyone can download the release and `go install` finds it.
2. The [spot-go/homebrew-tap](https://github.com/spot-go/homebrew-tap) repository, public and with a first commit, such as a README.
3. The [spot-go/nur-packages](https://github.com/spot-go/nur-packages) repository, public and made from the [NUR packages template](https://github.com/nix-community/nur-packages-template), with `nurRepo` set to `spot-go` in its `.github/workflows/build.yml`.
4. An [AUR account](https://aur.archlinux.org/register) with an SSH key without a passphrase, such as one made with `ssh-keygen -t ed25519 -N '' -f aur`: the public key goes in the account's settings.
5. These secrets in this repository's Actions settings:
   - `PACKAGES_GITHUB_TOKEN`: a fine-grained personal access token, with the spot-go organization as its resource owner, and read and write access to the contents of homebrew-tap and nur-packages. Such a token expires, so renew it before it does.
   - `AUR_KEY`: the private SSH key of the AUR account. Without it, the release leaves out the AUR.

After the first release pushed `pkgs/spot-go/default.nix` to nur-packages, add `spot-go = pkgs.callPackage ./pkgs/spot-go { };` to its `default.nix`, and [add it to NUR](https://github.com/nix-community/NUR#how-to-add-your-own-repository). Before that, the file the line points to doesn't exist, so nur-packages wouldn't evaluate.

The GitHub release comes out before Homebrew, the AUR and nur-packages. If one of them fails, such as with an expired token, fix it and run the failed job again: it uploads the release's files again and goes on to the packages. If the AUR got the version the first time, it fails the second time with nothing to commit, which is harmless. A run with a version runs again the same way, and releases the tag it made. That's also the way when it failed before the GitHub release for a reason that needs no new commit, such as a network error. When the fix needs a new commit, such as for a build error, the version is used up, as Go's module mirror may have it already: delete the tag, from the repository's tags page or with `git push --delete origin v1.2.3`, so the next release's notes start from the latest release, then release the next version.

## License

spot-go's source code is MIT licensed. spot-go never ships Soloist: it is proprietary software from Spotify, and spot-go downloads it from Spotify's servers on your computer.

The [project logo](assets/logo.png) is an adaptation of the [Go Gopher](https://go.dev/blog/gopher), originally designed by Renée French, and is licensed under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). The adaptation was created with AI assistance and adds headphones, a green-and-black treble clef, and a transparent background.
