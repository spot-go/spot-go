---
title: CPU and memory
weight: 7
prev: /docs/commands/completion
next: /docs/limitations
---

How much CPU and memory spot-go uses, next to the Spotify app and [Spotifast](https://spotifast.rocks), a native Spotify client that can play through Soloist too, measured on December 8, 2026 (see [How it was measured](#how-it-was-measured)). Playing music, with the windows behind other windows, spot-go uses 63% less memory than the Spotify app while spot-go is open, and 95% less once you quit spot-go and the music keeps playing in the background. With the windows maximized in front, spot-go uses 74% less memory than the Spotify app while playing, and 68% less while idle. CPU is in percent of one core, and memory is as Activity Monitor shows it. Each line adds up the processes of the app: Spotify with its helpers, and Spotifast and spot-go with Soloist. Idle is with the app open and nothing playing.

With the window of each app behind other windows:

| | Idle CPU | Idle memory | Playing CPU | Playing memory |
| --- | ---: | ---: | ---: | ---: |
| Spotify | 0.6% | 875 MB | 3.6% | 874 MB |
| Spotifast and Soloist | 3.9% | 284 MB | 6.7% | 323 MB |
| spot-go and Soloist | 2.9% | 235 MB | 5.1% | 322 MB |
| spot-go closed: Soloist and spot-go in the background | — | — | 1.8% | 44 MB |

With the window of each app maximized in front:

| | Idle CPU | Idle memory | Playing CPU | Playing memory |
| --- | ---: | ---: | ---: | ---: |
| Spotify | 0.8% | 940 MB | 41% | 1,103 MB |
| Spotifast and Soloist | 2.7% | 270 MB | 9.0% | 372 MB |
| spot-go and Soloist | 2.8% | 301 MB | 5.8% | 292 MB |

- Behind other windows, while it plays, Spotify uses the least CPU, but 2.7 times the memory of Spotifast or spot-go.
- In front, while it plays, Spotify uses 41% of a core, almost all of it in the processes that draw its window: 19% in its GPU process and 20% in its renderer. spot-go uses 5.8%.
- Once you quit spot-go and keep the music playing (see [Quitting](/docs/player/quitting)), only Soloist and [spot-go in the background](/docs/player/quitting#media-keys-after-quitting) run, and they use 1.8% of a core and 44 MB. Closed, spot-go was only measured while playing.

## How it was measured

On a MacBook Pro with an Apple M3 Pro and 18 GB of memory, on macOS 27.0.1, with Spotify 1.3.12, Spotifast 0.17.3, and spot-go 0.7.1 with Soloist 1.4.0.3. spot-go's numbers leave out the terminal it runs in. The three apps were open at the same time, and played music from the same Spotify account one at a time. CPU and memory were sampled every 2 seconds for 3 minutes. Behind other windows, each number is the average of two runs, the second one in the opposite order; in front, each is one run. The numbers change with the computer, the screen, the music and the versions.
