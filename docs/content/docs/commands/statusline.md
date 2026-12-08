---
title: statusline (Claude Code)
linkTitle: statusline
weight: 4
---

`spot-go statusline` shows what Spotify is playing, on any device, on one line, for the [status line of Claude Code](https://code.claude.com/docs/en/statusline): the song and its artists, or the episode and its podcast, and how far it played, as a bar, in the player's green, and as time:

```console
$ spot-go statusline
🎧 ▶ Paranoid — Black Sabbath ███░░░░░░░ 1:00 / 2:48 🎧
```

`▶` is a song or an episode that plays, and `⏸` one that is paused. An ad shows `An ad`. It prints nothing when nothing is playing, so the status line has no line for it then. With `COLUMNS` set, as Claude Code sets it, it keeps the line 4 columns narrower, as Claude Code asks, and shortens the name and the artists that don't fit, with `…`. It has colors, though Claude Code doesn't run it on a terminal, but with `NO_COLOR` set.

To show it in Claude Code, set it as the command of the status line in `~/.claude/settings.json`:

```json
{
  "statusLine": {
    "type": "command",
    "command": "spot-go statusline",
    "refreshInterval": 1
  }
}
```

With `refreshInterval`, Claude Code runs it every second, so the bar and the time move while Claude Code waits for you too. Without it, they move only when the status line changes, as when Claude Code answers. When you have a status line script already, run `spot-go statusline` from it, where you want the line: Claude Code shows each line the script prints as a line of the status line.

The status line runs it often, so it answers at once, without asking Spotify each time, which takes some 300 milliseconds. It keeps what Spotify answered in `statusline.json`, in spot-go's cache folder (`~/Library/Caches/spot-go` on macOS, `~/.cache/spot-go` on Linux), and counts how far it played since. Once the answer is 5 seconds old, or the song ended, it still shows it, and asks Spotify again in the background, for the next run, so a pause, another song or a move to another device shows within some 5 seconds, as in the player. When it has no answer yet, or one over a minute old, as after a night, it asks Spotify, and waits for the answer.

When spot-go isn't logged in, or can't ask Spotify what plays, it prints nothing, says why on standard error, and exits with status 1, so Claude Code shows no line for it either. It keeps why it couldn't ask for 5 seconds too, but that spot-go isn't logged in, which it finds out at once.
