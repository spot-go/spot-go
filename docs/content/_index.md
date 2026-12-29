---
title: spot-go
layout: hextra-home
---

{{< hextra/hero-badge link="https://github.com/spot-go/spot-go/releases/latest" >}}
  <span>Latest release</span>
  {{< icon name="arrow-circle-right" attributes="height=14" >}}
{{< /hextra/hero-badge >}}

<div class="hx:mt-6 hx:mb-6">
{{< hextra/hero-headline >}}
  Spotify, in your terminal
{{< /hextra/hero-headline >}}
</div>

<div class="hx:mb-12">
{{< hextra/hero-subtitle >}}
  spot-go plays your playlists, podcasts, artists and albums with Spotify's own player,&nbsp;<br class="hx:sm:block hx:hidden" />and controls Spotify on any of your devices, from the player or from the shell.<span class="spot-go-hero-memory"><a class="spot-go-hero-link" href="docs/cpu-and-memory/">Up to 74% less memory</a> than the Spotify app, and 95% less once you quit it and keep the music playing in the background.</span>
{{< /hextra/hero-subtitle >}}
</div>

<div class="hx:mb-6">
{{< hextra/hero-button text="Get started" link="docs/installation" >}}
</div>

<div class="hx:mt-6"></div>

![The spot-go player in Ghostty, playing So What by Miles Davis on a phone, with the cover of the album](/images/cover.png)

<div class="hx:mt-12"></div>

{{< hextra/feature-grid >}}
  {{< hextra/feature-card
    title="Your whole library"
    subtitle="Your playlists with Liked Songs, podcasts, artists and albums, in the orders of the Spotify app, with the queue and search."
    link="docs/player"
    icon="collection"
  >}}
  {{< hextra/feature-card
    title="Spotify's own player"
    subtitle="The audio plays on Soloist, the player Spotify makes, as a device of your account named after your computer."
    link="docs/getting-started"
    icon="music-note"
  >}}
  {{< hextra/feature-card
    title="Any device"
    subtitle="Control what plays on your phone, a speaker or the Spotify app, and move the playback between them with d."
    link="docs/player/devices"
    icon="device-mobile"
  >}}
  {{< hextra/feature-card
    title="Media keys"
    subtitle="Now Playing on macOS and MPRIS on Linux, even after you quit and keep the music playing."
    link="docs/player/keys#media-keys"
    icon="play"
  >}}
  {{< hextra/feature-card
    title="Commands for the shell"
    subtitle="status, play, pause, toggle and devices, with JSON for scripts and status bars, and a line for the Claude Code status line."
    link="docs/commands"
    icon="terminal"
  >}}
  {{< hextra/feature-card
    title="Easy to install"
    subtitle="Homebrew, the AUR, deb, rpm and apk packages, NUR, an install script and go install."
    link="docs/installation"
    icon="download"
  >}}
{{< /hextra/feature-grid >}}
