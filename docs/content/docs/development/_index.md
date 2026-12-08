---
title: Development
weight: 9
---

## Running from the source

With Go 1.27.3 or newer, and on macOS the Xcode Command Line Tools as with [go install](/docs/installation#go-install), run spot-go from a clone of the [repository](https://github.com/spot-go/spot-go):

```bash
go run .
```

`mise.toml` pins the Go version, so with [mise](https://mise.jdx.dev) you can install it with `mise install` and run spot-go with it:

```bash
mise exec -- go run .
```

## Debugging

Set `DEBUG=1` to write a `debug.log` file. `make debug` starts the app under Delve on port 2345.

On macOS, when spot-go runs in a terminal to open the player, what goes to standard error from the time it starts until it quits goes to `stderr.log` instead, next to `soloist.log`. Each time spot-go opens the player, it keeps the file of the run before as `stderr.old.log`. The [commands](/docs/commands), such as `spot-go status`, write their errors to the terminal.

Once memory runs critically low, macOS loads its malloc stack logging library into the programs that run, and from then on each command spot-go starts, such as `ps`, Soloist's `ctl`, or spot-go in the background as you quit, writes `spot-go(PID) MallocStackLogging: can't turn off malloc stack logging because it was not enabled.` to it as it starts. On the terminal, these lines would garble the screen spot-go draws, and the ones of the commands it starts as it quits, once its screen closed, would stay there. As spot-go quits, it shows what else went to the file once its screen closed, and all of it when it fails, such as when it recovers from a panic, but these lines. A crash still shows on the terminal, but for the line a fatal error starts with, such as `fatal error: concurrent map writes`, and what a macOS library writes before it aborts, which are only in the file.

## spot-go's Spotify app

spot-go's own app, the one it logs in with when you leave the Client ID empty, has the Client ID in `internal/spotify/auth.go`. Like any app spot-go logs in with, it has this exact redirect URI registered in the [Spotify Developer Dashboard](https://developer.spotify.com/dashboard):

```
http://127.0.0.1:10888/callback
```

## This site

This site is in the repository's `docs` folder, built with [Hugo](https://gohugo.io) and the [Hextra](https://github.com/imfing/hextra) theme, which Hugo fetches as a Hugo module. With Hugo 0.146 or newer and Go installed, preview it from that folder:

```bash
cd docs
hugo server
```

Hugo shows the site at `http://localhost:1313/spot-go/` and reloads it as you edit the pages, in `docs/content`. The Docs workflow (`.github/workflows/docs.yml`) builds it on pull requests that change it, and publishes it on GitHub Pages when they reach main.
