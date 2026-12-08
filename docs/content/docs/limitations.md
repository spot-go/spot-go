---
title: Limitations
weight: 8
prev: /docs/cpu-and-memory
next: /docs/development
---

spot-go reads your library and controls Spotify through the Spotify Web API, and plays the music with Soloist, so it can only do what they let apps do. Next to the Spotify app:

- **The playlists Spotify makes don't show.** Since November 2024 the Web API no longer gives apps in development mode, like spot-go, the playlists Spotify makes, such as Discover Weekly, Release Radar, the Daily Mixes and Spotify's editorial playlists, so they don't show in the Playlists tab.
- **The songs of other people's playlists may not show.** Spotify may only list the songs of playlists you own or collaborate on, depending on the mode of the Spotify app spot-go logs in with. Other playlists still play with `enter`.
- **Liked Songs may not play as Liked Songs.** The Web API doesn't document Liked Songs as something to play, and Spotify may refuse to play it, or to start it from a song. spot-go then plays up to 100 of its songs on their own (see [Liked Songs](/docs/player/playlists#liked-songs)).
- **The queue shows about 20 songs.** The Web API only returns the first part of the queue, without saying which songs you added, and can't play one of them directly, so spot-go skips to it (see [Queue](/docs/player/queue#what-the-queue-shows)).
- **Artists have no top songs.** The Web API no longer gives the top songs of an artist (see [Artists](/docs/player/artists)).
- **Podcasts have no publisher.** The Web API doesn't say who publishes a show, so the Podcasts tab has no Creator order (see [Podcast order](/docs/player/podcasts#podcast-order)), and with an app created since February 2026, Search shows podcasts without their publisher (see [Apps created since February 2026](/docs/spotify-app#apps-created-since-february-2026)).
- **Recents is spot-go's own.** The Web API doesn't give the Recents order of the Spotify app, so spot-go builds its own from what you play (see [Playlist order](/docs/player/playlists#playlist-order)).
- **Sleeping speakers and TVs don't show.** The Web API only lists the devices that are online with your account, so speakers and TVs of the local network that are asleep show once something wakes them. Some devices take no commands from apps, and the playback can't move to them (see [Devices that don't show](/docs/player/devices#devices-that-dont-show)).
- **Other accounts may need their own Spotify app.** Spotify keeps spot-go's own Spotify app in development mode, where only its owner and up to 5 other accounts can log in, so any other account logs in with [its own Spotify app](/docs/spotify-app).
- **Premium only, on macOS and Linux.** spot-go needs Spotify Premium, and runs on macOS on Apple Silicon and on Linux: Soloist has no build for Intel Macs (see [Requirements](/docs#requirements)).

spot-go also doesn't show lyrics, which the Web API doesn't give, or audiobooks. It doesn't download music to play offline, create or edit playlists, or add songs to the queue.
