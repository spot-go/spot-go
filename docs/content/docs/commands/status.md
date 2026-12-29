---
title: status
weight: 1
---

`spot-go status` shows what Spotify is playing, on any device:

```console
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

![spot-go status in Ghostty, with the cover of the album that plays](/images/status-cover.png)

When spot-go isn't logged in, or needs you to log in again, the command says so and fails. spot-go then logs in as it opens the player.

`spot-go status --line` shows it on one line, for the status line of Claude Code, and exits with status 0 even when it can't tell what plays (see [Status line](/docs/commands/status-line)).

## JSON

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

`volume_percent` is `null` for a device that doesn't let Spotify change its volume. For example, this prints the name of what plays:

```bash
spot-go status --json | jq -r '.item.name // empty'
```

## The queue

`spot-go status --queue` also shows what plays next, the next 20 songs and episodes in the queue, numbered, with their artists, or their podcast, and how long they last:

![spot-go status --queue on a terminal](/images/status-queue.png)

On a terminal, it shortens the names and the artists that don't fit its width, with `…`. When nothing plays next, it shows `Nothing plays next`. Spotify only tells what plays next: it doesn't tell which songs you added to the queue and which come from the playlist, album or podcast, and it may list the songs of a short one again to fill the 20.

With `--json`, the queue is in `queue`, a list of items as `item` is, and empty when nothing plays next; without `--queue`, `queue` is left out. When Spotify doesn't say what plays next, `--queue` still shows what plays, and then fails. With `--json`, it only fails, as its JSON has all of it or nothing.
