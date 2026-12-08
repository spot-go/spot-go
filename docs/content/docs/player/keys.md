---
title: Keys
weight: 1
---

`?` lists the keys and what they do: the keys of the open tab, the keys that control Spotify and the other keys of spot-go. `←` and `→` switch tabs under the list, to see the keys of each tab, `↑` and `↓`, or `pgup`, `pgdown`, `home` and `end`, scroll it when it doesn't fit the window, and the keys that control Spotify keep working. `?` or `esc` closes it. The keys under the list on the right of each tab end with `? keys`. While you type a search or a filter, `?` is typed like any other key, so `? keys` doesn't show then.

## Moving around

| Key | What it does |
| --- | --- |
| `←` `→` | Switch tabs: Queue, Search, Playlists, Podcasts, Artists and Albums. spot-go opens on the Queue tab. |
| `↑` `↓` | Move in the focused list. `pgup` and `pgdown` move a page, and `home` and `end` go to its first and last item. |
| `tab` | Move between the list on the left and the list on the right: the songs of the selected playlist or album, the episodes of the selected podcast, or the albums of the selected artist. |
| `enter` | Play the selected item (see below). On the Queue tab, skip to the selected song or episode (see [Queue](/docs/player/queue)). |
| `/` | Filter the list on the left. The matches keep the order of the list. On the Search tab, `/` types a search (see [Search](/docs/player/search)). |
| `r` | Reload the list on the right. |
| `s` | Change the order of the list on the left: [playlists](/docs/player/playlists#playlist-order), [podcasts](/docs/player/podcasts), [artists](/docs/player/artists) or [albums](/docs/player/albums). |
| `d` | List the devices Spotify can play on, such as your phone or a speaker, and move the playback to one with `enter` (see [Devices](/docs/player/devices)). |
| `?` | List the keys. |

`enter` plays the selected playlist or album from the start, the newest episode of the selected podcast, the selected artist, or the selected song, episode or album, on the device Spotify plays on, as the Spotify app does, or on spot-go when Spotify plays on no device (see [Devices](/docs/player/devices)).

## Controlling Spotify

| Key | What it does |
| --- | --- |
| `space` or `k` | Pause, or resume on the device it was paused on. |
| `n` `p` | Skip to the next and the previous song or episode, like the next and previous media keys. |
| `>` (or `.`) `<` (or `,`) | Move 10 seconds forward and back in the song or episode. |
| `+` (or `=`) `-` | Raise and lower the Spotify volume by 5% on the device Spotify is playing on. |
| `ctrl+s` | Turn shuffle on and off. |
| `ctrl+r` | Go through the repeat modes. |
| `l` | Like the song the player shows, or unlike it. |

These keys control Spotify on the device it is playing on, from every tab.

`space` or `k` pauses what Spotify is playing, or resumes it on the device it was paused on, whether that is spot-go or another device. When Spotify has no active device, it resumes on spot-go, and the player and the Queue tab show what Spotify resumes, such as the song that played last, as soon as Spotify reports it. When the device Spotify plays on has nothing to resume, as spot-go's device right after it became the one Spotify plays on with nothing loaded, Spotify refuses to resume there ("Restriction violated"), so spot-go plays there the song you played last, from the playlist, album or Liked Songs it played from, so the rest of it follows. When Spotify doesn't start the playlist from that song within 2 seconds, as for a song that played after the playlist ended, or when the song played alone, spot-go plays the song alone.

The seek keys don't go past the start of the song or episode, and stop a second before its end, so Spotify doesn't skip to the next one. A pause stays paused.

The volume keys change the volume of the device Spotify is playing on, whether that is spot-go or another device. They don't change the volume of the computer. Some devices, such as some TVs and speakers, don't let Spotify change their volume.

`ctrl+r` goes through the repeat modes as in the Spotify app: repeat the playlist, album or podcast, repeat the song or episode, and no repeat. On spot-go's device, shuffle and repeat go through Soloist, and on other devices through the Spotify Web API.

`l` adds the song to Liked Songs, or removes it when it is liked, as `+` and `✓` do in the Spotify app. An episode goes to Your Episodes instead (see [Liked Songs](/docs/player/playlists#liked-songs)).

Skips, seeks, and volume, shuffle and repeat changes pressed while Spotify is still taking a change add up, and run once it ends. A seek pressed before a skip is dropped, and so are skips and seeks still waiting when a tab starts playing something else. `space` and `k` are ignored while Spotify takes a change.

## Quitting

| Key | What it does |
| --- | --- |
| `ctrl+c` | Quit. While Spotify plays on spot-go, spot-go first asks whether the music keeps playing. |
| `ctrl+q` | Quit right away and stop the music, without asking. |
| `ctrl+k` | Quit right away and keep the music playing, without asking. |

See [Quitting](/docs/player/quitting).

## Media keys

On macOS, the play/pause, next and previous keys of the keyboard, and the Now Playing controls in Control Center, work too, even when the terminal is in the background. spot-go shows macOS what Spotify is playing, so it takes over these keys while Spotify plays. Now Playing shows the cover of the song's album, or for an episode its own image, or else its podcast's. spot-go downloads the cover once Spotify reports what plays, so it shows a moment after the song does, and a song without one, such as a local file, shows none. If another app, such as Music, plays after it, the keys go to that app until Spotify plays again.

On Linux, spot-go shows up as an MPRIS media player on the D-Bus session bus, so the media keys of desktops such as GNOME and KDE, their media controls and `playerctl` work too. Desktops usually send the keys to the player that played last. spot-go gives them the link to the cover too (`mpris:artUrl`), for those that show it.

The media keys keep working after you quit and keep the music playing (see [Media keys after quitting](/docs/player/quitting#media-keys-after-quitting)).
