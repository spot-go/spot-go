---
title: Status line (Claude Code)
linkTitle: Status line
weight: 2
---

`spot-go status --line` shows what Spotify is playing, on any device, on one line, for the [status line of Claude Code](https://code.claude.com/docs/en/statusline): the song and its artists, or the episode and its podcast, and how far it played, as a bar, in the player's green, and as time:

```console
$ spot-go status --line
🎧 ▶ Paranoid — Black Sabbath ███░░░░░░░ 1:00 / 2:48 🎧
```

`▶` is a song or an episode that plays, and `⏸` one that is paused. An ad shows `An ad`. It prints nothing when nothing is playing, so the status line has no line for it then. With `COLUMNS` set, as Claude Code sets it, it keeps the line 4 columns narrower, as Claude Code asks, and shortens the name and the artists that don't fit, with `…`. On a status line too narrow for 8 columns of them, it leaves out the last `🎧`, then the bar, then the time. It has the colors `TERM` allows, though Claude Code doesn't run it on a terminal, but none with `NO_COLOR` set. It doesn't combine with `--json` or `--queue`.

To show it in Claude Code, set it as the command of the status line in `~/.claude/settings.json`:

```json
{
  "statusLine": {
    "type": "command",
    "command": "spot-go status --line",
    "refreshInterval": 5
  }
}
```

With `refreshInterval`, Claude Code runs it every 5 seconds, so the bar and the time move while Claude Code waits for you too. Without it, they move only when the status line changes, as when Claude Code answers. A `refreshInterval` of 1 moves them every second, but runs the command every second too. When you have a status line script already, run `spot-go status --line` from it, where you want the line: Claude Code shows each line the script prints as a line of the status line, and runs the whole script every `refreshInterval` seconds, so keep 5 or more for a script that takes longer, such as one that runs `git` or `jq` too.

The status line runs it often, so, unlike `spot-go status`, it answers at once, without asking Spotify each time, which takes some 300 milliseconds. It keeps what Spotify answered in `statusline.json`, in spot-go's cache folder (`~/Library/Caches/spot-go` on macOS, `~/.cache/spot-go` on Linux), and counts how far it played since. Once the answer is 5 seconds old, or the song ended, it still shows it, and asks Spotify again in the background, for the next run, so a pause, another song or a move to another device shows within some 15 seconds with a `refreshInterval` of 5, and within some 5 seconds with one of 1. When it has no answer yet, or one over a minute old, as after a night, it waits for the answer, up to 15 seconds, which it asks in the background too: Claude Code ends a run of the status line when the status line changes meanwhile, and the next run then finds the answer. However many Claude Code sessions run it, one run at a time asks Spotify. When it can't ask in the background, or the run that asked kept no answer, the run that waits asks Spotify itself. When it can't keep the answer, as when it can't write to its cache folder, it still shows what plays, but says why on standard error, and each run asks Spotify again.

When it can't tell what plays, as when spot-go isn't logged in, or Spotify doesn't answer, it prints nothing, says why on standard error, and still exits with status 0, so a status line script that runs it shows its other lines. It keeps why it couldn't ask for 5 seconds too, as it keeps an answer. Before you first log in with spot-go, it keeps nothing.
