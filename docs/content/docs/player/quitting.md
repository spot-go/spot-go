---
title: Quitting
weight: 9
---

When you quit with `ctrl+c` while Spotify plays on spot-go's device, spot-go asks whether the music keeps playing after you quit:

- **Keep playing** (`k`) quits and leaves Soloist playing in the background. The media keys and the Now Playing controls of the system keep working (see [Media keys after quitting](#media-keys-after-quitting)), and the Spotify app on your phone or computer controls it too, where it is still the `spot-go@<hostname>` device.
- **Stop** (`s`) stops Soloist and quits, as spot-go did before it asked.
- **Cancel** (`esc`) goes back to spot-go.

![The question spot-go asks when you quit while it plays](/images/quit.png)

`←` and `→` choose too, and `enter` confirms. `ctrl+c` again, or `ctrl+q`, stops the music and quits, and `ctrl+k` keeps it playing. When Spotify plays nothing, is paused, or plays on another device, spot-go quits right away and stops Soloist. spot-go knows what plays from the last time it checked, every 5 seconds, and the keys you pressed since. Right after it starts, before it first checked, it asks if Spotify listed spot-go's device as the active one. Closing the terminal while the player shows also stops the music.

## Quitting without the question

To quit without the question, use `ctrl+q` or `ctrl+k`. `ctrl+q` quits right away and stops the music, as **Stop** does. `ctrl+k` quits right away and keeps the music playing, as **Keep playing** does. When Spotify plays nothing, is paused, or plays on another device, and before the player shows, `ctrl+k` quits as `ctrl+c` does then. Both work even while you type a search or a filter, where `ctrl+k` then doesn't delete the rest of the line.

## Coming back

The next time spot-go opens the player, it finds the Soloist left playing and goes on with it, without stopping the music, so you can come back to what plays. If you quit before the player shows, or close the terminal then, that Soloist keeps playing as spot-go found it, and the media keys stay on it. The Soloist left playing keeps its build, and so does one that `spot-go play`, `spot-go toggle` or `spot-go devices` started: when the build gets old, spot-go downloads a newer one the next time it opens the player and starts Soloist. If the Soloist left playing stops working, spot-go starts a new one instead. If spot-go itself crashes or is killed, Soloist can keep playing too, and the next time spot-go opens the player, it finds it the same way.

Soloist writes what it does to `soloist.log` next to its binary, in spot-go's config folder (`~/Library/Application Support/spot-go/soloist` on macOS, `~/.config/spot-go/soloist` on Linux), so it can keep playing after spot-go quits. spot-go empties the file each time it starts Soloist.

## Media keys after quitting

Soloist plays the music, but it is spot-go that shows it in Now Playing and takes the media keys. So while Soloist plays with spot-go closed, as after you quit and keep it playing, or after `spot-go play` or `spot-go devices` started it, spot-go starts itself again in the background, with no window, and keeps doing that:

- Now Playing on macOS, and the MPRIS player on Linux, show what Spotify plays, on any device, as while spot-go runs. spot-go checks it every 5 seconds while it plays, and every 15 seconds while it is paused, or less often while it can't reach Spotify.
- The play/pause, next and previous keys, and the Now Playing controls, control Spotify on the device it plays on, as while spot-go runs. When Spotify has no active device, as a while after a pause, play resumes on Soloist, and when the device has nothing to resume, play plays the song you played last, as `space` does.

spot-go in the background ends when the Soloist left playing stops, and when spot-go opens the player again, which takes over the keys. The [commands](/docs/commands), such as `spot-go status`, leave it running. It also ends when Spotify no longer takes spot-go's login, and on Linux when the D-Bus session bus goes away, as when you log out. With no session bus, as over SSH, or on macOS when spot-go was built without cgo, there are no media keys to take, so it ends right away. You never start it: spot-go does, and `ps` shows it as `spot-go background`.

To end it yourself, run:

```bash
pkill -f 'spot-go background'
```

or, on macOS, quit the `spot-go` process in Activity Monitor while spot-go itself isn't open.

It writes the errors it hits, such as a key Spotify refused, to `background.log`, next to `soloist.log`. spot-go empties the file each time it starts in the background. When spot-go runs with `go run .`, spot-go in the background runs from a copy of it, in the `background` folder next to that file: go run removes the program it builds once spot-go quits, and macOS no longer shows in Now Playing, nor sends the media keys to, a program whose file is gone. spot-go makes the copy again each time it starts in the background that way, and removes it the next time it starts in the background from a program go run didn't build, such as one built with `go build`.
