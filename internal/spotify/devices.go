package spotify

import (
	"context"
	"net/http"

	"github.com/zmb3/spotify/v2"
)

type (
	// Device is a device of the account that Spotify can play on, such as a
	// computer, a phone or a speaker, as the Spotify app lists them to
	// connect to.
	Device struct {
		// ID is empty for a device the Web API can't name, which it can't
		// move the playback to.
		ID   spotify.ID
		Name string
		// Type is the kind of device, such as Computer, Smartphone or
		// Speaker.
		Type string
		// Active is true for the device Spotify plays on.
		Active bool
		// Restricted is true for a device that takes no commands from the
		// Web API.
		Restricted bool
		// Volume is in percent, when SupportsVolume.
		Volume         int
		SupportsVolume bool
	}

	devicesResponse struct {
		Devices []struct {
			ID             spotify.ID `json:"id"`
			Name           string     `json:"name"`
			Type           string     `json:"type"`
			IsActive       bool       `json:"is_active"`
			IsRestricted   bool       `json:"is_restricted"`
			VolumePercent  *int       `json:"volume_percent"`
			SupportsVolume *bool      `json:"supports_volume"`
		} `json:"devices"`
	}

	transferRequest struct {
		DeviceIDs []spotify.ID `json:"device_ids"`
		Play      bool         `json:"play"`
	}
)

// Devices lists the devices Spotify can play on now, in the order Spotify
// gives them. The Web API only lists the devices online with this account,
// such as a Spotify app that is open: unlike the Spotify app, it doesn't
// find the speakers of the local network that are asleep.
func (c Client) Devices(ctx context.Context) ([]Device, error) {
	var resp devicesResponse
	if err := c.getJSON(ctx, c.baseURL+"me/player/devices", &resp); err != nil {
		return nil, err
	}

	devices := make([]Device, 0, len(resp.Devices))
	for _, d := range resp.Devices {
		device := Device{
			ID:         d.ID,
			Name:       d.Name,
			Type:       d.Type,
			Active:     d.IsActive,
			Restricted: d.IsRestricted,
		}
		if d.VolumePercent != nil && (d.SupportsVolume == nil || *d.SupportsVolume) {
			device.Volume, device.SupportsVolume = *d.VolumePercent, true
		}
		devices = append(devices, device)
	}
	return devices, nil
}

// Transfer moves the playback to device, as picking a device in the Spotify
// app does. With play, Spotify plays there; otherwise, it keeps playing, or
// stays paused, as it was. When Spotify plays on no device, it takes up what
// played last on device.
func (c Client) Transfer(ctx context.Context, device spotify.ID, play bool) error {
	return c.sendJSON(ctx, http.MethodPut, c.baseURL+"me/player", transferRequest{
		DeviceIDs: []spotify.ID{device},
		Play:      play,
	})
}
