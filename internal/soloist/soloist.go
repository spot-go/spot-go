package soloist

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/spot-go/spot-go/internal/command"
	"github.com/spot-go/spot-go/internal/config"
)

const (
	APIKeyPage = "https://developer.spotify.com/dashboard/soloist"

	loginTimeout     = 30 * time.Second
	staleStopTimeout = 5 * time.Second
	cacheSizeMB      = 512
)

var (
	Folder     = filepath.Join(config.Path, "soloist")
	binaryFile = filepath.Join(Folder, "soloist")
	apiKeyFile = filepath.Join(Folder, "api-key")
	volumeFile = filepath.Join(Folder, "volume")
	dataDir    = filepath.Join(Folder, "data")
	// logFile has what Soloist writes. It goes to a file and not to spot-go,
	// so Soloist can keep playing after spot-go quits.
	logFile = filepath.Join(Folder, "soloist.log")
	// pidFile has the process ID of the Soloist spot-go started last, so the
	// next run of spot-go can find it when it was left playing.
	pidFile = filepath.Join(Folder, "soloist.pid")

	ErrNoAPIKey      = errors.New("no Soloist API key")
	ErrInvalidAPIKey = errors.New("Spotify rejected the Soloist API key")
	ErrStopped       = errors.New("Soloist was stopped")
	// ErrNotSetUp is why Launch fails when spot-go never set Soloist up:
	// it has no API key, or no Soloist installed.
	ErrNotSetUp = errors.New("Soloist isn't set up")
	// ErrNeedsPairing is why Launch fails when Soloist waits to be
	// connected to the Spotify account, which spot-go shows how to do as it
	// starts.
	ErrNeedsPairing = errors.New("Soloist waits to be connected to your Spotify account")

	startMu sync.Mutex
	mu      sync.Mutex
	current *process
)

type LoginResponse struct {
	Err error
}

func CreateFolder() error {
	if err := os.MkdirAll(Folder, 0700); err != nil {
		return fmt.Errorf("fail to create the Soloist dir: %w", err)
	}
	return nil
}

func DeviceName() string {
	return fmt.Sprintf("spot-go@%s", config.Hostname)
}

func HasAPIKey() bool {
	_, err := APIKey()
	return err == nil
}

func APIKey() (string, error) {
	b, err := os.ReadFile(apiKeyFile)
	if errors.Is(err, os.ErrNotExist) {
		return "", ErrNoAPIKey
	}
	if err != nil {
		return "", fmt.Errorf("fail to read the Soloist API key: %w", err)
	}

	key := strings.TrimSpace(string(b))
	if key == "" {
		return "", ErrNoAPIKey
	}
	return key, nil
}

func SaveAPIKey(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return ErrNoAPIKey
	}

	if err := os.WriteFile(apiKeyFile, []byte(key+"\n"), 0600); err != nil {
		return fmt.Errorf("fail to save the Soloist API key: %w", err)
	}
	if err := os.Chmod(apiKeyFile, 0600); err != nil {
		return fmt.Errorf("fail to protect the Soloist API key: %w", err)
	}
	return nil
}

// Login starts Soloist and waits for it to log in. It first stops any
// Soloist that runs with spot-go's data folder, such as one an earlier run of
// spot-go left playing.
func Login(onPairing func()) LoginResponse {
	return login(context.Background(), onPairing)
}

// login is Login, but it starts no Soloist once ctx ended.
func login(ctx context.Context, onPairing func()) LoginResponse {
	key, err := APIKey()
	if err != nil {
		return LoginResponse{err}
	}
	if _, err := CheckBinary(); err != nil {
		return LoginResponse{err}
	}

	p, err := start(ctx, key)
	if err != nil {
		return LoginResponse{err}
	}

	if err := p.waitLoggedIn(loginTimeout, onPairing); err != nil {
		if release(p) {
			stopProcess(p)
		}
		return LoginResponse{err}
	}
	return LoginResponse{nil}
}

// Resume uses the Soloist an earlier run of spot-go left playing, when there
// is one, so what it plays goes on. Otherwise, or when that Soloist doesn't
// log in, it starts Soloist like Login.
func Resume(onPairing func()) LoginResponse {
	if _, err := APIKey(); err != nil {
		return LoginResponse{err}
	}

	if p := adopt(); p != nil {
		err := p.waitLoggedIn(loginTimeout, onPairing)
		if err == nil || errors.Is(err, ErrStopped) {
			return LoginResponse{err}
		}
		if !release(p) {
			// spot-go stopped or left it meanwhile, so it isn't the one to
			// start another.
			return LoginResponse{ErrStopped}
		}
		stopProcess(p)
	}
	return Login(onPairing)
}

// Launch starts Soloist for a command of spot-go, such as play, as spot-go
// does as it starts, and returns its device ID once it logged in. Unlike
// Login, it doesn't wait for Soloist to be connected to the Spotify account,
// as only spot-go shows how: it then stops Soloist, and fails with
// ErrNeedsPairing. It fails with ErrNotSetUp when spot-go never set Soloist
// up, and stops Soloist when ctx ends before it logged in. Like Login, it
// first stops any Soloist that runs with spot-go's data folder, so the
// command launches it only when none runs.
func Launch(ctx context.Context) (string, error) {
	if !HasAPIKey() {
		return "", ErrNotSetUp
	}
	if _, err := CheckBinary(); errors.Is(err, ErrNotInstalled) {
		return "", ErrNotSetUp
	} else if err != nil {
		return "", err
	}

	// login calls onPairing as it waits, so pairing needs no lock.
	pairing := false
	// Once ctx ended, login starts no Soloist, and Stop, which waits for
	// one being started, stops the one it started before.
	stop := context.AfterFunc(ctx, Stop)
	resp := login(ctx, func() {
		pairing = true
		Stop()
	})
	if !stop() {
		// Stop ran, or runs: Launch returns once it stopped Soloist.
		Stop()
		return "", ctx.Err()
	}
	switch {
	case pairing:
		return "", ErrNeedsPairing
	case resp.Err != nil:
		return "", resp.Err
	}

	id := DeviceID()
	if id == "" {
		Stop()
		return "", errors.New("Soloist didn't tell its device ID")
	}
	return id, nil
}

// LeftPlaying reports whether a Soloist an earlier run of spot-go left
// playing still runs.
func LeftPlaying() bool {
	_, ok := LeftRunning()
	return ok
}

// adopt follows the Soloist an earlier run of spot-go left playing, if it
// still runs.
func adopt() *process {
	startMu.Lock()
	defer startMu.Unlock()

	mu.Lock()
	running := current != nil
	mu.Unlock()
	if running {
		return nil
	}

	pid, ok := LeftRunning()
	if !ok {
		return nil
	}
	p, err := attachProcess(pid, logFile)
	if err != nil {
		return nil
	}

	mu.Lock()
	current = p
	mu.Unlock()
	return p
}

// LeftRunning is the process ID of the Soloist spot-go started last, when it
// still runs with spot-go's data folder: after Detach, or when no run of
// spot-go took over the one an earlier run left playing.
func LeftRunning() (int, bool) {
	pid, ok := pidInFile()
	if !ok || !command.Running(pid) {
		return 0, false
	}

	// The process ID may have gone to another program since.
	line, ok := command.Line(pid)
	if !ok || !regexp.MustCompile(stalePattern(dataDir)).MatchString(line) {
		return 0, false
	}
	return pid, true
}

// StillLeft reports whether pid, which LeftRunning found, still runs, and no
// run of spot-go started another Soloist since.
func StillLeft(pid int) bool {
	saved, ok := pidInFile()
	return ok && saved == pid && command.Running(pid)
}

// pidInFile is the process ID of the Soloist spot-go started last.
func pidInFile() (int, bool) {
	b, err := os.ReadFile(pidFile)
	if err != nil {
		return 0, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	return pid, err == nil
}

// DeviceID is the device ID of the Soloist spot-go uses, or else of the one
// spot-go started last, as it wrote in its log as it started, such as one
// another run of spot-go uses, or else the one Soloist saved in its data
// folder.
func DeviceID() string {
	mu.Lock()
	p := current
	mu.Unlock()

	if p != nil {
		if id := p.deviceID(); id != "" {
			return id
		}
	}
	if id := loggedDeviceID(); id != "" {
		return id
	}

	b, err := os.ReadFile(filepath.Join(dataDir, ".device_id"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// loggedDeviceID is the device ID the Soloist spot-go started last wrote to
// its log, which spot-go empties as it starts Soloist.
func loggedDeviceID() string {
	f, err := os.Open(logFile)
	if err != nil {
		return ""
	}
	defer f.Close()

	id := ""
	lines := bufio.NewScanner(f)
	lines.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for lines.Scan() {
		if line := lines.Text(); classify(line) == ready {
			if logged, ok := deviceID(line); ok {
				id = logged
			}
		}
	}
	return id
}

func Err() error {
	mu.Lock()
	p := current
	mu.Unlock()

	if p == nil {
		return ErrStopped
	}
	return p.err()
}

// Stop stops Soloist, and with it what it plays.
func Stop() {
	startMu.Lock()
	defer startMu.Unlock()

	stopCurrent()
}

// Detach leaves Soloist running when spot-go quits, so what it plays keeps
// playing. The next run of spot-go finds it with Resume. Detach returns the
// process ID of the Soloist it left running, or 0 when none runs.
func Detach() int {
	startMu.Lock()
	defer startMu.Unlock()

	mu.Lock()
	p := current
	current = nil
	mu.Unlock()

	if p == nil {
		return 0
	}
	p.detach()
	if pid := p.pid(); command.Running(pid) {
		return pid
	}
	return 0
}

// Adopted reports whether the Soloist in use is one an earlier run of
// spot-go left playing.
func Adopted() bool {
	mu.Lock()
	defer mu.Unlock()

	return current != nil && current.adopted
}

// killStale stops every Soloist that runs with spot-go's data folder: one an
// earlier run of spot-go left playing, or one left behind when spot-go
// crashed.
func killStale() {
	pattern := stalePattern(dataDir)
	// The Soloist spot-go started last is found without pkill and pgrep,
	// which some Linux systems don't have.
	left, hasLeft := LeftRunning()
	stopped := func() bool {
		if hasLeft && command.Running(left) {
			return false
		}
		return exec.Command("pgrep", "-f", pattern).Run() != nil
	}

	if hasLeft {
		_ = syscall.Kill(-left, syscall.SIGTERM)
	}
	_ = exec.Command("pkill", "-f", pattern).Run()

	deadline := time.Now().Add(staleStopTimeout)
	for time.Now().Before(deadline) {
		if stopped() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	if hasLeft {
		_ = syscall.Kill(-left, syscall.SIGKILL)
	}
	_ = exec.Command("pkill", "-KILL", "-f", pattern).Run()
}

func stalePattern(dir string) string {
	return "soloist .*--data-dir " + regexp.QuoteMeta(dir) + "( |$)"
}

func daemonArgs(key string) []string {
	args := []string{
		"--device-name", DeviceName(),
		"--api-key", key,
		"--data-dir", dataDir,
		"--cache-dir", cacheDir(),
		"--cache-size", strconv.Itoa(cacheSizeMB),
		"--ws", wsAddr,
	}
	if percent, ok := savedVolume(); ok {
		args = append(args, "--initial-volume", strconv.Itoa(percent))
	}
	return args
}

func cacheDir() string {
	if dir, err := os.UserCacheDir(); err == nil {
		return filepath.Join(dir, "spot-go", "soloist")
	}
	return filepath.Join(Folder, "cache")
}

// start starts Soloist with key, unless ctx ended: Stop, which waits for
// start, then stops it.
func start(ctx context.Context, key string) (*process, error) {
	startMu.Lock()
	defer startMu.Unlock()

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	stopCurrent()
	killStale()
	_ = os.Remove(pidFile)
	p, err := startProcess(binaryFile, daemonArgs(key), logFile)
	if err != nil {
		return nil, err
	}
	// Without the file, the next run of spot-go can't find this Soloist if
	// it is left playing, and stops it instead.
	_ = os.WriteFile(pidFile, []byte(strconv.Itoa(p.pid())+"\n"), 0600)

	mu.Lock()
	current = p
	mu.Unlock()
	return p, nil
}

func stopCurrent() {
	mu.Lock()
	p := current
	current = nil
	mu.Unlock()

	if p != nil {
		stopProcess(p)
	}
}

// stopProcess stops p, and forgets it was started.
func stopProcess(p *process) {
	p.stop()
	if b, err := os.ReadFile(pidFile); err == nil && strings.TrimSpace(string(b)) == strconv.Itoa(p.pid()) {
		_ = os.Remove(pidFile)
	}
}

func release(p *process) bool {
	mu.Lock()
	defer mu.Unlock()

	if current != p {
		return false
	}
	current = nil
	return true
}
