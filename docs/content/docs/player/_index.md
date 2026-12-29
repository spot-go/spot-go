---
title: The player
weight: 5
---

With no command, `spot-go` opens the player. It has six tabs, Queue, Search, Playlists, Podcasts, Artists and Albums, and the player at the bottom of the window. spot-go opens on the Queue tab, and `←` and `→` switch tabs.

![The spot-go player on the Playlists tab](/images/player.png)

Each tab has a list on the left, such as your playlists, and a list on the right, such as the songs of the selected playlist. `tab` moves between them, and `enter` plays the selected item. Under the list on the right are the keys of the tab, ending with `? keys`: `?` lists all the keys (see [Keys](/docs/player/keys)).

{{< cards >}}
  {{< card link="keys" title="Keys" icon="key" subtitle="Every key of the player, and the media keys of macOS and Linux." >}}
  {{< card link="queue" title="Queue" icon="view-list" subtitle="What plays now and what plays next, on any device." >}}
  {{< card link="search" title="Search" icon="search" subtitle="The Spotify catalog, with results of every kind." >}}
  {{< card link="playlists" title="Playlists and Liked Songs" icon="collection" subtitle="Your playlists, Liked Songs, and their orders." >}}
  {{< card link="podcasts" title="Podcasts" icon="microphone" subtitle="The shows you follow and where you stopped." >}}
  {{< card link="artists" title="Artists" icon="user-group" subtitle="The artists you follow and their albums." >}}
  {{< card link="albums" title="Albums" icon="music-note" subtitle="The albums you saved and their songs." >}}
  {{< card link="devices" title="Devices" icon="device-mobile" subtitle="Move the playback to your phone, a speaker or the computer." >}}
  {{< card link="quitting" title="Quitting" icon="logout" subtitle="Quit and keep the music playing, with the media keys." >}}
{{< /cards >}}

## The player bar

The player at the bottom of the window shows what Spotify is playing on any device, on every tab:

```
├──────────────────────────────────────────────────────────────────────────────────────────────────────────────┤
│ ▃▇▅ ⏸ So What — Miles Davis ✓                                                                     on Pixel 7 │
│     ━━━━━━━────────────────────────────────────────────────────────── 1:01 / 9:22   ⇄  ↻   🔉 ━━━━━━──── 60% │
└─ space/k play/pause • n/p next/previous • +/- volume • </> seek • ctrl+s shuffle • ctrl+r repeat • l like ───┘
```

- The first row has the song or episode with its artist or podcast, after ⏸ while it plays and ▶ while it is paused, and `✓` after it when it is in Liked Songs, or `+` when it isn't (see [Liked Songs](/docs/player/playlists#liked-songs)). The equalizer next to it dances while Spotify plays and lies flat while it is paused. When Spotify plays on another device, its name shows on the right.
- The second row has a progress bar with the elapsed and total time. The time counts every second and follows Spotify every 5 seconds. On the right are shuffle (`⇄`) and repeat (`↻`, or `↻¹` while it repeats one song), lit while they are on, and the volume of the device, which follows the volume keys and changes made on other devices.
- The bottom line lists the keys that control Spotify. The keys that don't fit a narrow window are left out.

In [Ghostty](https://ghostty.org), [Kitty](https://sw.kovidgoyal.net/kitty/) 0.28 or later, and [iTerm2](https://iterm2.com) 3.6.7 or later, which can draw images in place of text, the player also shows the cover of the album, or of the episode, on the left of the two rows. A `♪` shows in its place while there is none to show, as when nothing plays, for a local file, or when it couldn't be downloaded. The cover needs a window of at least 70 columns and 22 lines, as the player takes two more lines with it, and doesn't show inside tmux. In iTerm2, it also needs 256 colors, so it doesn't show with `NO_COLOR=1`.

![The spot-go player in Ghostty, with the cover of the album that plays](/images/cover.png)

A change made with these keys, such as a new repeat mode, a song added to Liked Songs, or why the volume or the position couldn't change, shows on the right of the first row for 3 seconds. While a tab starts something, the first row says so, and if it fails, why.

In windows shorter than 16 lines, the player shrinks to the bottom line of the frame: the song or episode with its `✓` or `+`, a shorter progress bar, shuffle, repeat and the volume. The keys that control Spotify then show, as many as fit, under the list on the right, after the keys of the tab and `? keys`.
