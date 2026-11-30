package path

import (
	"context"
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
)

// lockEvery is how often Lock tries again while another program holds the
// lock.
const lockEvery = 20 * time.Millisecond

// ErrLocked is why Lock failed: another program held the lock all the time
// it waited.
var ErrLocked = errors.New("locked")

// Lock locks the file name, which it creates when there is none, and which
// only its owner can open then, until the function it returns runs. It
// waits up to timeout for another program to unlock it, or until ctx ends.
// A program that ends, even when it crashes, unlocks it. Within a program,
// each Lock opens the file on its own, so a second Lock of the same file
// waits for the first one too.
func Lock(ctx context.Context, name string, timeout time.Duration) (func(), error) {
	f, err := os.OpenFile(name, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(timeout)
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			f.Close()
			return nil, fmt.Errorf("fail to lock %s: %w", name, err)
		}
		if !time.Now().Before(deadline) {
			f.Close()
			return nil, ErrLocked
		}
		select {
		case <-ctx.Done():
			f.Close()
			return nil, ctx.Err()
		case <-time.After(lockEvery):
		}
	}
	return func() {
		// Closing the file unlocks it.
		f.Close()
	}, nil
}
