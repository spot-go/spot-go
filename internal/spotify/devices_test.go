package spotify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

func TestDevices(t *testing.T) {
	c := testClient(func(r *http.Request) *http.Response {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/me/player/devices" {
			return jsonResponse(r, http.StatusNotFound, `{"error":{"status":404,"message":"unexpected request"}}`)
		}
		return jsonResponse(r, http.StatusOK, `{"devices":[
			{"id":"laptop","name":"spot-go@laptop","type":"Computer","is_active":true,"is_restricted":false,"volume_percent":40,"supports_volume":true},
			{"id":"tv","name":"TV","type":"TV","is_active":false,"is_restricted":false,"volume_percent":30,"supports_volume":false},
			{"id":"speaker","name":"Living room","type":"Speaker","is_active":false,"is_restricted":true,"volume_percent":null},
			{"id":null,"name":"Car","type":"Automobile","is_active":false,"is_restricted":false}
		]}`)
	})

	devices, err := c.Devices(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	want := []Device{
		{ID: "laptop", Name: "spot-go@laptop", Type: "Computer", Active: true, Volume: 40, SupportsVolume: true},
		{ID: "tv", Name: "TV", Type: "TV"},
		{ID: "speaker", Name: "Living room", Type: "Speaker", Restricted: true},
		{Name: "Car", Type: "Automobile"},
	}
	if len(devices) != len(want) {
		t.Fatalf("devices = %+v, want %+v", devices, want)
	}
	for i := range want {
		if devices[i] != want[i] {
			t.Errorf("device %d = %+v, want %+v", i, devices[i], want[i])
		}
	}
}

func TestDevicesFailure(t *testing.T) {
	c := testClient(func(r *http.Request) *http.Response {
		return jsonResponse(r, http.StatusUnauthorized, `{"error":{"status":401,"message":"The access token expired"}}`)
	})

	if _, err := c.Devices(context.Background()); err == nil || err.Error() != "The access token expired" {
		t.Fatalf("err = %v, want Spotify's", err)
	}
}

func TestTransfer(t *testing.T) {
	for _, play := range []bool{true, false} {
		var got map[string]any
		c := testClient(func(r *http.Request) *http.Response {
			if r.Method != http.MethodPut || r.URL.Path != "/v1/me/player" || r.Header.Get("Content-Type") != "application/json" {
				return jsonResponse(r, http.StatusBadRequest, `{"error":{"status":400,"message":"unexpected request"}}`)
			}
			body, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(body, &got); err != nil {
				return jsonResponse(r, http.StatusBadRequest, `{"error":{"status":400,"message":"bad body"}}`)
			}
			return jsonResponse(r, http.StatusNoContent, "")
		})

		if err := c.Transfer(context.Background(), "pixel", play); err != nil {
			t.Fatal(err)
		}
		ids, _ := got["device_ids"].([]any)
		if len(ids) != 1 || ids[0] != "pixel" || got["play"] != play {
			t.Fatalf("body = %v, want device_ids [pixel] and play %t", got, play)
		}
	}
}

func TestTransferRetriesWithTheBody(t *testing.T) {
	var bodies []string
	c := testClient(func(r *http.Request) *http.Response {
		body, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(body))
		if len(bodies) == 1 {
			resp := jsonResponse(r, http.StatusTooManyRequests, `{"error":{"status":429,"message":"API rate limit exceeded"}}`)
			resp.Header.Set("Retry-After", "0")
			return resp
		}
		return jsonResponse(r, http.StatusAccepted, "")
	})

	if err := c.Transfer(context.Background(), "pixel", true); err != nil {
		t.Fatal(err)
	}
	if len(bodies) != 2 || bodies[0] == "" || bodies[1] != bodies[0] {
		t.Fatalf("bodies = %q, want the same body twice", bodies)
	}
}

func TestTransferFailure(t *testing.T) {
	c := testClient(func(r *http.Request) *http.Response {
		return jsonResponse(r, http.StatusNotFound, `{"error":{"status":404,"message":"Device not found"}}`)
	})

	err := c.Transfer(context.Background(), "gone", false)
	if err == nil || err.Error() != "Device not found" {
		t.Fatalf("err = %v, want Spotify's", err)
	}
}
