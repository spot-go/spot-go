---
title: Devices
weight: 8
---

`d` lists the devices of your account that Spotify can play on, as the Spotify app does to connect to a device: the one Spotify plays on first, under Current device, with the equalizer of the player, and then the others, with their kind, such as Computer, Smartphone or Speaker. spot-go's own device is `spot-go@` and the name of the computer.

![The list of devices over the Playlists tab](/images/devices.png)

## Moving the playback

The list starts on the first device Spotify doesn't play on. `↑` and `↓`, or `home` and `end`, move in it, and `enter` moves the playback to the selected device: what plays goes on playing there, and a pause stays paused. The list then closes, and the player says `Switched to` the device for 3 seconds, and then shows its name on the right of its first row, or nothing for spot-go's, and its volume on its second row. If Spotify refuses the move, the list says why. `r` loads the devices again, and `d` or `esc` closes the list. The keys that control Spotify keep working under the list, and the keys of the tab under it do nothing until it closes.

## Where the tabs play

What you play from a tab with `enter` goes to the device Spotify plays on, as in the Spotify app: after moving the playback to your phone, a playlist you play in spot-go plays on the phone. When Spotify plays on no device, as a while after a pause, or on a device that takes no commands from apps, it plays on spot-go. While Spotify plays on another device, quitting spot-go doesn't ask whether to keep playing (see [Quitting](/docs/player/quitting)).

From the shell, `spot-go devices` lists the devices too, and moves the playback to one (see [devices](/docs/commands/devices)).

## Devices that don't show

The Spotify Web API only lists the devices that are online with your account, such as a phone with the Spotify app open, a computer running Spotify, or a speaker that is on. Unlike the Spotify app, it doesn't find the speakers and TVs of the local network that are asleep, so they show once something wakes them, such as opening Spotify on them. Some devices take no commands from apps such as spot-go: they show `can't be controlled`, and the playback can't move to them from spot-go.
