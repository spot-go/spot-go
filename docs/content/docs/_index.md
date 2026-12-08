---
title: Introduction
weight: 1
next: /docs/installation
---

spot-go is a Spotify terminal UI. It plays your playlists, the songs you liked, the podcasts you follow, the artists you follow and the albums you saved, searches the Spotify catalog, and controls Spotify on any of your devices, from the player or from the shell.

![The spot-go player on the Playlists tab](/images/player.png)

## How it works

spot-go plays the audio with [Soloist](https://developer.spotify.com/documentation/soloist), Spotify's own player. Soloist shows up in your account as a device named `spot-go@` and the name of your computer, as the Spotify app on a phone or a speaker does. spot-go reads your library and controls the playback with the [Spotify Web API](https://developer.spotify.com/documentation/web-api), so it shows and controls what plays on any of your devices, not only its own.

spot-go downloads Soloist from Spotify on the first run.

## Requirements

- A Spotify Premium account. Spotify only lets the few accounts on the user list of spot-go's own Spotify app use it, so with another account you log in with [your own Spotify app](spotify-app).
- A program that plays the audio. spot-go uses Soloist, on:
  - macOS 13 or newer on Apple Silicon
  - Linux on x86_64, aarch64 or armv7, with PipeWire or PulseAudio

Soloist has no build for other platforms, such as Intel Macs, so spot-go doesn't run on them.

## License

spot-go's source code is [MIT licensed](https://github.com/spot-go/spot-go/blob/main/LICENSE). spot-go never ships Soloist: it is proprietary software from Spotify, and spot-go downloads it from Spotify's servers on your computer.

The project logo is an adaptation of the [Go Gopher](https://go.dev/blog/gopher), originally designed by Renée French, and is licensed under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). The adaptation was created with AI assistance and adds headphones, a green-and-black treble clef, and a transparent background.

## Next

{{< cards >}}
  {{< card link="installation" title="Installation" icon="download" >}}
  {{< card link="getting-started" title="Getting started" icon="play" >}}
  {{< card link="player" title="The player" icon="collection" >}}
  {{< card link="commands" title="Commands" icon="terminal" >}}
{{< /cards >}}
