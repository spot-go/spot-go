---
title: devices
weight: 3
---

`spot-go devices` lists the devices of your account that Spotify can play on, as the Spotify app does to connect to one, and as `d` does in the player (see [Devices](/docs/player/devices)), numbered: the one Spotify plays on first, marked with `*`, in the player's green on a terminal, and then the others, with their kind and their volume. spot-go's own device, `spot-go@` and the name of the computer, shows `not running` while its Soloist doesn't run on this computer, as when spot-go isn't open:

```console
$ spot-go devices
1 * Pixel 7          Smartphone  volume 55%
2   Living room      Speaker     can't be controlled
3   spot-go@macbook  Computer    not running
```

As in the player, the list only has the devices that are online with your account.

## Moving the playback

`spot-go devices <device>` moves the playback to that device, as connecting to it does in the Spotify app: what plays goes on playing there, and a pause stays paused. Give the number the list shows, or name the device in full, or by a part of its name that no other device has, in any case, or by its ID. For example, both of these move the playback to the computer above:

```bash
spot-go devices 3
spot-go devices macbook
```

The numbers follow the list, so the one Spotify plays on is always 1, and the others move when the playback does: list the devices again before you pick another one by number. A number always picks by number, so name a device such as `Pixel 7` by more than its digits. When more than one device has that part in its name, or none does, the command says so and fails, as it does for a device that takes no commands from apps. It prints nothing, and does nothing when Spotify plays there already. With `-v` (`--verbose`), it then shows what Spotify plays, as `play -v` does, once Spotify reports the move.

Moving the playback to spot-go's own device while its Soloist doesn't run starts Soloist, as `spot-go play` does, and that Soloist keeps running once the command ends, with spot-go in the background on it. So this brings what plays on your phone to the computer:

```bash
spot-go devices spot-go
```

## JSON

`spot-go devices --json` prints the devices as JSON, as Spotify lists them, in the same order but with no numbers, and without spot-go's own device while Spotify doesn't list it. The names follow the Spotify Web API. `volume_percent` is `null` for a device that doesn't let Spotify change its volume:

```json
[
  {"id": "...", "name": "Pixel 7", "type": "Smartphone", "is_active": true, "is_restricted": false, "volume_percent": 55},
  {"id": "...", "name": "Living room", "type": "Speaker", "is_active": false, "is_restricted": true, "volume_percent": null}
]
```

For example, this prints the name of the device Spotify plays on:

```bash
spot-go devices --json | jq -r '.[] | select(.is_active) | .name'
```
