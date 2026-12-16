// Package service keeps `wallpy run` going in the background: a launchd
// agent on macOS, an XDG autostart entry on Linux, a Run key entry on
// Windows.
// Whichever starts it, the agent holds agent.lock while it runs, so
// "is it running?" has one answer everywhere.
package service

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/siphyshu/wallpy/cli/internal/library"
)

// Label names the agent in launchd.
const Label = "me.siphyshu.wallpy"

// Status is what `wallpy doctor` and the home screen report.
type Status struct {
	Installed bool   // starts at login
	Running   bool   // an agent holds the lock now
	PID       int    // when running
	Where     string // where the definition lives
	Command   string // Windows: what the Run key entry runs
	Off       bool   // Windows: turned off in Startup apps
	Leftover  string // Windows: 3.0.0's task is still there; the admin command that removes it
}

// Get reports the agent's status.
func Get() (Status, error) {
	st, err := installed()
	if err != nil {
		return st, err
	}
	pid, running := holder()
	st.Running, st.PID = running, pid
	return st, nil
}

// Current reports whether the installed agent runs this wallpy. After an
// upgrade or a move it may point at a binary that's gone or older.
func Current() bool {
	st, err := installed()
	if err != nil || !st.Installed {
		return false
	}
	exe, err := Executable()
	if err != nil {
		return false
	}
	return current(st, exe)
}

// Migrate brings an older version's setup up to date (Windows: 3.0.0's
// task to the Run key). The agent calls it as it starts.
func Migrate() { migrate() }

// Superseded is true for an agent another one replaces (Windows: one
// started by 3.0.0's leftover task). It should exit without doing anything.
func Superseded() bool { return superseded() }

// RemoveLeftover removes what Status.Leftover reports, asking Windows for
// an admin's OK (the user clicks Yes). ErrDeclined if they don't.
func RemoveLeftover() error { return removeLeftover() }

// ErrDeclined means the user said no to the admin prompt.
var ErrDeclined = errors.New("not allowed")

// startupOff reads Explorer's StartupApproved flag: the first byte is odd
// when the user turned the app off in Startup apps.
func startupOff(data []byte) bool {
	return len(data) > 0 && data[0]&1 == 1
}

// Install makes the agent start at login, and starts it now.
func Install() error {
	exe, err := Executable()
	if err != nil {
		return err
	}
	return install(exe)
}

// Uninstall stops the agent and stops it starting at login.
func Uninstall() error {
	if err := uninstall(); err != nil {
		return err
	}
	return kill()
}

// Stop ends the running agent but leaves it set to start at login (and
// `wallpy resume` starts it again): so Scoop or winget can replace the
// program, which they can't while it runs.
func Stop() error {
	stop()
	return kill()
}

// kill ends the agent holding the lock, if any.
func kill() error {
	if pid, running := holder(); running {
		if p, err := os.FindProcess(pid); err == nil {
			p.Kill()
		}
	}
	// Return once the agent has really gone, so a following start isn't
	// turned away by the old agent's lock.
	for i := 0; i < 50; i++ {
		if _, running := holder(); !running {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("the agent didn't stop within 5 seconds")
}

// Executable is the path the agent should run: the command on PATH when
// it's this same binary (stays valid when Homebrew upgrades into a new
// Cellar folder), else this binary itself.
func Executable() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	if onPath, err := exec.LookPath("wallpy"); err == nil {
		a, errA := os.Stat(onPath)
		b, errB := os.Stat(self)
		if errA == nil && errB == nil && os.SameFile(a, b) {
			abs, _ := filepath.Abs(onPath)
			return abs, nil
		}
	}
	if strings.Contains(self, string(filepath.Separator)+"go-build") {
		return "", errors.New("this is a `go run` build, which disappears when it exits; build wallpy and run that instead")
	}
	return self, nil
}

// LogPath is where the agent writes what it does.
func LogPath() string {
	home, _ := library.Home()
	return filepath.Join(home, "agent.log")
}

func lockPath() string {
	home, _ := library.Home()
	return filepath.Join(home, "agent.lock")
}

// holder is the PID of the running agent, if one holds the lock.
func holder() (int, bool) {
	l, err := TryLock()
	if err == nil {
		l.Release()
		return 0, false
	}
	data, _ := os.ReadFile(lockPath())
	pid, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	return pid, true
}

// ErrRunning means another agent already holds the lock.
var ErrRunning = errors.New("another wallpy agent is running")

// envFor passes development overrides on to the agent.
func envFor() map[string]string {
	env := map[string]string{}
	for _, k := range []string{"WALLPY_HOME", "WALLPY_SITE"} {
		if v := os.Getenv(k); v != "" {
			env[k] = v
		}
	}
	return env
}

func run(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %v: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

// definitionRuns reports whether the agent definition at path runs exe.
func definitionRuns(path, exe string) bool {
	def, err := os.ReadFile(path)
	return err == nil && strings.Contains(string(def), exe)
}

// command is a Run key value: the quoted program and "run".
func command(exe string) string { return `"` + exe + `" run` }
