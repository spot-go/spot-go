---
title: play, pause and toggle
linkTitle: play, pause, toggle
weight: 3
---

`spot-go play` resumes what Spotify plays, on the device it was paused on, and `spot-go pause` pauses it, on any device. `spot-go toggle` pauses it, or resumes it when it is paused, as `space` does in the player, so it suits a keyboard shortcut.

```bash
spot-go play
spot-go pause
spot-go toggle
```

When that device has nothing to resume, they play there the song you played last, as `space` does (see [Keys](/docs/player/keys#controlling-spotify)).

## When Spotify plays on no device

When Spotify plays on no device, as a while after a pause, `play` and `toggle` resume on spot-go's device, as `space` does: on the Soloist spot-go runs on this computer, or plays in the background, or else on one they start, as spot-go does as it starts, with the Soloist build spot-go downloaded last. That Soloist keeps playing once they end, with [spot-go in the background](/docs/player/quitting#media-keys-after-quitting) on it, as when you quit spot-go and keep the music playing, and the next time spot-go opens the player, it goes on with it.

Starting Soloist takes a few seconds, as they wait for Spotify to list it among your devices, and then for Soloist to play. Meanwhile, the other commands wait for them, so a second `toggle`, as when you press its shortcut twice, pauses what the first one played, and spot-go, opened meanwhile, waits for them too, and goes on with that Soloist.

## How they reach Spotify

On spot-go's device, the commands go through Soloist itself, with `soloist ctl`, so the music pauses or resumes at once, and without the Web API. On other devices, such as a phone or the Spotify app, they go through the Spotify Web API, and so they do when Soloist has nothing to play, or doesn't answer within 3 seconds. The player shows the change the next time it asks Spotify what plays, within 5 seconds, and so do Now Playing and the media controls of spot-go in the background, within 15 seconds while paused.

## Output and errors

They print nothing, and do nothing when Spotify already plays, for `play`, or is paused, for `pause`. `pause` fails when nothing is playing, as when Spotify plays on no device, and `play` and `toggle` fail when Spotify plays on no device and they can't start Soloist, as before you set it up with spot-go, while it waits to be connected to your Spotify account, or once its build expired. They say why on standard error, and exit with status 1:

```console
$ spot-go pause
Error: nothing is playing
```

## Verbose

With `-v` (`--verbose`), after the command, they then show what Spotify plays, as [`spot-go status`](/docs/commands/status) does, once Spotify reports the change:

```console
$ spot-go toggle -v
Playing   Paranoid
Artist    Black Sabbath
Album     Paranoid
Progress  ███████░░░░░░░░░░░░░ (1:00 / 2:48)
Device    spot-go@macbook (Computer, volume 55%)
Shuffle   off
Repeat    on
```

Spotify takes a moment to report it, and a few seconds when Soloist plays again after a long pause, so they wait up to 10 seconds, and then show what Spotify reports, with a warning that it doesn't report the change yet. When the change took effect, but they can't ask Spotify what plays then, as when it went through Soloist and spot-go needs you to log in again, they say so in a warning, and still exit with status 0. Before the command, as in `spot-go -v`, `-v` shows the version of spot-go.
