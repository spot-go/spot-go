package soloist

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// wsAddr is where Soloist listens for local control: only on this computer,
// on a port the operating system picks. `soloist ctl` finds the port in the
// data folder.
const wsAddr = "127.0.0.1:0"

const ctlWaitDelay = 500 * time.Millisecond

// The statuses of State: what Soloist does.
const (
	// Idle is Soloist with nothing to play.
	Idle      = "idle"
	Playing   = "playing"
	Paused    = "paused"
	Buffering = "buffering"
)

// ErrNotRunning is the error of State when no Soloist of spot-go runs.
var ErrNotRunning = errors.New("spot-go's Soloist doesn't run")

type (
	// Control controls the Soloist spot-go started, through Soloist itself,
	// with `soloist ctl`: the Soloist of the player, or one left playing,
	// from any run of spot-go. The Spotify Web API can't change shuffle and
	// repeat on Soloist: Spotify answers "Restriction violated".
	Control struct{}

	// State is what Soloist plays, as `soloist ctl now` says.
	State struct {
		// Active reports whether Soloist is the device Spotify plays on.
		Active bool
		// Status is Idle, Playing, Paused or Buffering.
		Status string
	}
)

// SetShuffle turns shuffle on or off.
func (Control) SetShuffle(ctx context.Context, on bool) error {
	state := "off"
	if on {
		state = "on"
	}
	return ctl(ctx, "shuffle", state)
}

// SetRepeat sets the repeat mode: off, context or track.
func (Control) SetRepeat(ctx context.Context, mode string) error {
	return ctl(ctx, "repeat", mode)
}

// Play resumes what Soloist plays.
func (Control) Play(ctx context.Context) error {
	return ctl(ctx, "play")
}

// Pause pauses what Soloist plays.
func (Control) Pause(ctx context.Context) error {
	return ctl(ctx, "pause")
}

// State asks Soloist what it plays. It fails with ErrNotRunning when no
// Soloist of spot-go runs, and with what `soloist ctl` says when Soloist
// doesn't answer, as when it isn't logged in.
func (Control) State(ctx context.Context) (State, error) {
	if _, ok := LeftRunning(); !ok {
		return State{}, ErrNotRunning
	}
	out, err := ctlOutput(ctx, "now", "--json")
	if err != nil {
		return State{}, err
	}
	// The playback_state of Soloist's WebSocket API.
	var now struct {
		Status   string `json:"status"`
		IsActive bool   `json:"is_active"`
	}
	if err := json.Unmarshal(out, &now); err != nil {
		return State{}, fmt.Errorf("soloist ctl now: %w", err)
	}
	if now.Status == "" {
		return State{}, errors.New("soloist ctl now: no status")
	}
	return State{Active: now.IsActive, Status: now.Status}, nil
}

// Playing reports whether Soloist plays, or is about to, as it buffers what
// it plays.
func (s State) Playing() bool {
	return s.Status == Playing || s.Status == Buffering
}

func ctl(ctx context.Context, args ...string) error {
	_, err := ctlOutput(ctx, args...)
	return err
}

// ctlOutput runs `soloist ctl` with args, and returns what it wrote to
// standard output, such as JSON. What it writes to standard error, such as
// why it failed, stays out of it.
func ctlOutput(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, binaryFile, append([]string{"ctl", "--data-dir", dataDir}, args...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	// Once the context ends, don't wait long for what it started to close
	// its output.
	cmd.WaitDelay = ctlWaitDelay
	err := cmd.Run()
	if err == nil {
		return stdout.Bytes(), nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	for _, out := range []string{stderr.String(), stdout.String()} {
		if text := lastLine(out); text != "" {
			return nil, errors.New(text)
		}
	}
	return nil, fmt.Errorf("soloist ctl failed: %w", err)
}

// lastLine is the last line of out that isn't blank, which is where `soloist
// ctl` says why it failed. The line macOS can make a program write as it
// starts (see package stderr) doesn't count.
func lastLine(out string) string {
	lines := strings.Split(out, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if line := strings.TrimSpace(lines[i]); line != "" && !strings.Contains(line, "MallocStackLogging: ") {
			return line
		}
	}
	return ""
}
