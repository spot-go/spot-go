---
title: Commands
weight: 6
---

With no command, `spot-go` opens the player. Its commands work from the shell, with the Spotify login of spot-go, so log in with spot-go first. They run while spot-go runs too, and while it plays in the background. `spot-go help` lists them, and `spot-go help <command>` shows what one does.

{{< cards >}}
  {{< card link="status" title="status" icon="information-circle" subtitle="What Spotify is playing, on any device, and what plays next." >}}
  {{< card link="status-line" title="Status line" icon="chat-alt" subtitle="What Spotify is playing, on one line, for the Claude Code status line." >}}
  {{< card link="play-pause-toggle" title="play, pause and toggle" icon="play" subtitle="Resume or pause Spotify, for a keyboard shortcut." >}}
  {{< card link="devices" title="devices" icon="device-mobile" subtitle="List the devices and move the playback to one." >}}
  {{< card link="completion" title="Shell completion" icon="terminal" subtitle="Complete the commands, their flags and your devices." >}}
{{< /cards >}}

## Commands

| Command | What it does |
| --- | --- |
| `spot-go` | Open the player. |
| [`spot-go status`](/docs/commands/status) | Show what Spotify is playing. `--json` prints it as JSON, `--queue` also shows the next 20 songs and episodes in the queue, and [`--line`](/docs/commands/status-line) shows it on one line, for the Claude Code status line. |
| [`spot-go play`](/docs/commands/play-pause-toggle) | Resume what Spotify plays. |
| [`spot-go pause`](/docs/commands/play-pause-toggle) | Pause what Spotify plays. |
| [`spot-go toggle`](/docs/commands/play-pause-toggle) | Pause what Spotify plays, or resume it. |
| [`spot-go devices [device]`](/docs/commands/devices) | List the devices Spotify can play on, or move the playback to one. `--json` prints them as JSON. |
| [`spot-go completion <shell>`](/docs/commands/completion) | Write the completion script of bash, zsh, fish or powershell. |
| `spot-go --version` | Print the version of spot-go. |

## Logging in

When spot-go isn't logged in, or needs you to log in again, a command says so and fails. spot-go then logs in as it opens the player. `spot-go status --line` says so too, but exits with status 0, for a status line (see [Status line](/docs/commands/status-line)).

## Sharing the login

The commands and spot-go share the Spotify login spot-go saves in `settings.json`, in its config folder. The token lasts an hour. Spotify can give a new refresh token as it refreshes it, and then takes back the one before, so a run of spot-go that refreshed it with a refresh token another run used already would fail, and could end the login. So the runs of spot-go refresh it one at a time, with a lock on `settings.lock` next to `settings.json`, and each one first takes the token another run saved since. A refresh takes 30 seconds at most. A command interrupted, as with `ctrl+c`, ends at once, but while it refreshes the token: then it ends once the refresh does, so the new token is saved.
