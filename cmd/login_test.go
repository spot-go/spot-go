package cmd

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"testing"
	"time"
)

// interrupt sends sig to spot-go, and waits for ctx to end, as a refresh of
// the token would go on meanwhile.
func interrupt(t *testing.T, ctx context.Context, sig syscall.Signal) error {
	t.Helper()

	if err := syscall.Kill(os.Getpid(), sig); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
		return nil
	case <-time.After(5 * time.Second):
		return errors.New("the signal didn't end the context")
	}
}

func TestInterruptibleEndsItsContextAndWaitsForTheWork(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			finished := false
			errDone := errors.New("done")

			got, err := interruptible(context.Background(), func(ctx context.Context) error {
				if err := interrupt(t, ctx, sig); err != nil {
					return err
				}
				time.Sleep(20 * time.Millisecond)
				finished = true
				return errDone
			})

			if got != sig || !errors.Is(err, errDone) || !finished {
				t.Fatalf("interruptible() = %v, %v, finished %v, want %v once the work finished", got, err, finished, sig)
			}
		})
	}
}

func TestInterruptibleWithoutSignal(t *testing.T) {
	got, err := interruptible(context.Background(), func(ctx context.Context) error {
		if ctx.Err() != nil {
			t.Error("the context ended with no signal")
		}
		return nil
	})
	if got != nil || err != nil {
		t.Fatalf("interruptible() = %v, %v, want no signal", got, err)
	}
}

func TestInterruptibleLeavesIgnoredSignalsIgnored(t *testing.T) {
	// As nohup starts spot-go.
	if !signal.Ignored(syscall.SIGHUP) {
		signal.Ignore(syscall.SIGHUP)
		t.Cleanup(func() { signal.Reset(syscall.SIGHUP) })
	}

	got, err := interruptible(context.Background(), func(ctx context.Context) error {
		if err := syscall.Kill(os.Getpid(), syscall.SIGHUP); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return errors.New("an ignored SIGHUP ended the context")
		case <-time.After(100 * time.Millisecond):
			return nil
		}
	})
	if got != nil || err != nil {
		t.Fatalf("interruptible() = %v, %v, want SIGHUP ignored", got, err)
	}
}

// dieEnv runs the test as the spot-go that dies of the signal, in
// TestInterruptedCommandDiesOfTheSignal.
const dieEnv = "SPOT_GO_TEST_DIE"

func TestInterruptedCommandDiesOfTheSignal(t *testing.T) {
	if os.Getenv(dieEnv) == "1" {
		sig, _ := interruptible(context.Background(), func(ctx context.Context) error {
			return interrupt(t, ctx, syscall.SIGINT)
		})
		if sig == nil {
			os.Exit(3)
		}
		die(sig)
		os.Exit(4)
	}

	c := exec.Command(os.Args[0], "-test.run=^TestInterruptedCommandDiesOfTheSignal$")
	c.Env = append(os.Environ(), dieEnv+"=1")
	err := c.Run()

	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("spot-go ended with %v, want SIGINT", err)
	}
	status, ok := exit.Sys().(syscall.WaitStatus)
	if !ok || !status.Signaled() || status.Signal() != syscall.SIGINT {
		t.Fatalf("spot-go ended with %v, want SIGINT, as a shell checks to stop a loop", exit)
	}
}
