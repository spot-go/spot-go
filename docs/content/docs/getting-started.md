---
title: Getting started
weight: 3
---

Run spot-go with no command to open the player:

```bash
spot-go
```

## The first run

{{% steps %}}

### Log in to Spotify

spot-go asks for the Client ID of the Spotify app to log in with (see [Your own Spotify app](/docs/spotify-app)), and then asks you to log in to the Spotify Web API in the browser. Leave the Client ID empty to log in with spot-go's own app.

spot-go uses the Web API to read your playlists, the songs you liked, the podcasts you follow, the artists you follow, the albums you saved, what you played recently and where you stopped in each episode, and to control playback.

### Let spot-go download Soloist

spot-go downloads Soloist, Spotify's own player, which plays the audio. On macOS it only installs a binary signed by Spotify.

### Paste a Soloist API key

spot-go asks for a Soloist API key. Create one at the [Soloist dashboard](https://developer.spotify.com/dashboard/soloist) and paste it. spot-go saves it only on your computer, in its config folder.

### Connect the device

spot-go shows the device name, `spot-go@<hostname>`. Open Spotify on a phone or computer on the same network, open the list of devices and select it. Soloist remembers the login, so you only do this once.

{{% /steps %}}

Then the player opens on the Queue tab. Press `?` to list the keys (see [The player](/docs/player)).

## Where spot-go keeps its files

spot-go keeps its settings, the Spotify login and Soloist in its config folder:

- `~/Library/Application Support/spot-go` on macOS
- `~/.config/spot-go` on Linux

The login is in `settings.json`. Other users of the same computer can't open the config folder or `settings.json`. The orders of your playlists, podcasts, artists and albums, and what spot-go learned you played, are in `library.json`. Soloist and its logs are in the `soloist` folder.

## Soloist builds

Each Soloist build stops working 90 days after it was built. spot-go downloads a newer one, as it opens the player and starts Soloist, when the current build has less than 14 days left.

## What other programs can see

{{< callout type="warning" >}}
Soloist takes the API key only on its command line, with no environment variable or file for it, so spot-go passes it there. On Linux, other users of the same computer can see it with `ps`. On macOS, only you and root can see the command lines of your programs, and they can read the key in spot-go's config folder anyway.
{{< /callout >}}

spot-go also starts Soloist with its local WebSocket API on `127.0.0.1`, on a port the system picks, and changes shuffle and repeat on spot-go's device through it, with `soloist ctl`: the Spotify Web API can't change them on Soloist. The [play, pause and toggle](/docs/commands/play-pause-toggle) commands use it too, to ask Soloist what it plays and to play or pause it. The API has no authentication and doesn't check where a connection comes from, so programs on the same computer, and web pages open in a browser on it, that find the port can control Soloist and see what it plays. Other computers can't reach it.

## Logging in again after an update

Some versions of spot-go need Spotify permissions that older ones didn't ask for, such as to read the songs you played, the podcasts and artists you follow and your collaborative playlists, or to like songs. After such an update, spot-go asks you to log in again.
