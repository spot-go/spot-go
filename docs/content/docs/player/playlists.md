---
title: Playlists and Liked Songs
linkTitle: Playlists
weight: 4
---

The Playlists tab lists your playlists on the left and the songs of the selected playlist on the right. `enter` plays the selected playlist from the start, or the selected song. `s` changes the order of the playlists (see [Playlist order](#playlist-order)).

![The Playlists tab, with Liked Songs selected and the song playing marked as liked](/images/liked.png)

The list has the playlists you made or follow, collaborative playlists included, yours and other people's. Listing collaborative playlists needs a Spotify permission that older versions of spot-go didn't ask for, so after updating spot-go asks you to log in again. The collaborative playlists that show up then don't count as added in Recents, as on the first start (see [Playlist order](#playlist-order)).

Spotify may only list the songs of playlists you own or collaborate on, depending on the mode of the Spotify app. Other playlists still play with `enter`.

{{< callout type="info" >}}
Since November 2024 the Web API no longer gives apps in development mode, like spot-go, the playlists Spotify makes, such as Discover Weekly, Release Radar, the Daily Mixes and Spotify's editorial playlists, so they don't show in the Playlists tab.
{{< /callout >}}

## Liked Songs

The Playlists tab starts with Liked Songs: the songs you liked, newest first, as in the Spotify app. It stays at the top in every order. Liked Songs is often long, so spot-go loads its songs when you open the Playlists tab, not at the start. `enter` plays Liked Songs from the start, or from the selected song, and the Spotify app shows it plays from Liked Songs.

The Web API doesn't document Liked Songs as something to play, and may refuse to play it, or to start it from a song. Then spot-go plays the songs it loaded instead, from the selected one or the first one, up to 100 songs that can play. Spotify then plays them on their own, not from Liked Songs, and stops after the last one unless repeat is on.

### Liking a song

The player shows `✓` after the song that plays when it is in Liked Songs, and `+` when it isn't, as the Spotify app does. For an episode, they say whether it is in Your Episodes. `l` likes or unlikes it, from every tab, and the player shows the change at once, before Spotify takes it. If Spotify refuses it, the player shows the mark from before, and why on the right of the first row. Pressing `l` again while Spotify takes a change sets it back once that change ends. Local files can't be liked.

spot-go asks Spotify whether the song is liked when a new one shows, and again every 30 seconds while it plays, so a song you like on your phone gets its `✓` within that time. After `l` changes Liked Songs, the Playlists tab loads its songs again, keeping the selected song: at once while they show, or else when they show next.

## Playlist order

`s` switches the playlists between the orders of the Spotify app: Recents, Alphabetical, Creator and Custom order. spot-go remembers your choice.

Custom order is the order the Spotify Web API returns the playlists in. The Web API doesn't give the Recents order of the Spotify app, so spot-go builds its own: the most recently played or added playlists come first. spot-go learns what you played from:

- the last 50 songs played on any device, read when spot-go starts
- what plays on any device while spot-go is open, checked every 5 seconds and when the current song or episode ends
- the playlists you play in spot-go

From the second start on, a playlist counts as added when it shows up in your library, so a playlist you follow on your phone moves to the top. On the first start spot-go doesn't know when your playlists were added, so only what you played counts. Playlists spot-go never saw played or added come last, in Custom order.

spot-go saves the order and this history in `library.json`, in its config folder.
