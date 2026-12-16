package app

import (
	"errors"
	"fmt"
	"log"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"charm.land/huh/v2"
	"github.com/spf13/cobra"

	"github.com/siphyshu/wallpy/cli/internal/engine"
	"github.com/siphyshu/wallpy/cli/internal/library"
	"github.com/siphyshu/wallpy/cli/internal/service"
	"github.com/siphyshu/wallpy/cli/internal/spec"
	"github.com/siphyshu/wallpy/cli/internal/state"
	"github.com/siphyshu/wallpy/cli/internal/ui"
)

// newRun is the background agent. launchd, the autostart entry or the
// Run key start it; people don't need to.
func newRun() *cobra.Command {
	return &cobra.Command{
		Use:    "run",
		Short:  "Run the background agent (Wallpy starts this for you)",
		Hidden: true,
		Args:   cobra.NoArgs,
		// Every way out is logged: on Windows the agent has no console, so
		// agent.log is the only place anything it says can be seen.
		RunE: func(cmd *cobra.Command, _ []string) (err error) {
			hideConsole()
			start := time.Now()
			logger := agentLog()
			exe, _ := os.Executable()
			logger.Printf("run: pid %d, parent %d, %s", os.Getpid(), os.Getppid(), exe)
			defer func() {
				if r := recover(); r != nil {
					logger.Printf("run: error: crashed: %v\n%s", r, debug.Stack())
					panic(r)
				}
				if err != nil {
					logger.Printf("run: error: %v", err)
				}
			}()
			service.Migrate()
			if service.Superseded() {
				logger.Printf("run: the agent from the Run key does this job; exiting")
				return nil
			}
			logger.Printf("run: checks took %s", time.Since(start).Round(time.Millisecond))
			lock, err := service.TryLock()
			// An agent that's being replaced (uninstall then resume, or an
			// upgrade on Windows) may still be letting go: wait a little.
			for i := 0; errors.Is(err, service.ErrRunning) && i < 10; i++ {
				time.Sleep(time.Second)
				lock, err = service.TryLock()
			}
			if errors.Is(err, service.ErrRunning) {
				st, _ := service.Get()
				logger.Printf("run: another agent is running (pid %d, waited %s); exiting", st.PID, time.Since(start).Round(time.Millisecond))
				return nil // one agent is enough; exiting cleanly stops launchd restarting us
			}
			if err != nil {
				return err
			}
			defer lock.Release()
			logger.Printf("run: has the lock after %s", time.Since(start).Round(time.Millisecond))
			state.Update(func(s *state.State) { s.Stopped = false })
			return agent(cmd, logger)
		},
	}
}

// agent sets the wallpaper whenever the schedule says so: it sleeps until
// the next change, waking at least once a minute to notice sleep, clock
// changes and other commands' edits.
func agent(cmd *cobra.Command, logger *log.Logger) error {
	logger.Printf("started (pid %d)", os.Getpid())
	lib, err := library.Open()
	if err != nil {
		return err
	}
	exe, _ := os.Executable()
	built := fileStamp(exe)
	lastErr := ""
	for {
		if stamp := fileStamp(exe); built != "" && stamp != "" && stamp != built {
			logger.Printf("wallpy was updated; restarting into the new version")
			return restartSelf(exe)
		}
		now := time.Now()
		wait := time.Minute
		cur, changed, err := engine.Apply(lib, now, false)
		switch {
		case errors.Is(err, engine.ErrNoActive):
			// Nothing chosen yet: keep watching for `wallpy use`.
		case err != nil:
			if err.Error() != lastErr {
				logger.Printf("error: %v", err)
				lastErr = err.Error()
			}
		default:
			lastErr = ""
			if changed {
				logger.Printf("set %s (%s)", cur.Active.Image, cur.Pack.Slug)
			}
			wait = min(max(cur.Active.Until.Sub(spec.Wall(now))+500*time.Millisecond, time.Second), time.Minute)
		}
		select {
		case <-cmd.Context().Done():
			logger.Printf("stopped")
			return nil
		case <-time.After(wait):
		}
	}
}

// agentLog appends to agent.log, starting over when it passes 1 MB.
func agentLog() *log.Logger {
	path := service.LogPath()
	if info, err := os.Stat(path); err == nil && info.Size() > 1<<20 {
		os.Remove(path)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return log.New(os.Stderr, "", log.LstdFlags)
	}
	return log.New(f, "", log.LstdFlags)
}

// agentNote makes sure the agent runs, and says so in one line. It's
// false when the agent couldn't be set up (and says why).
func agentNote(p *ui.Printer) bool {
	st, err := service.Get()
	if err == nil && st.Running && service.Current() {
		p.Raw("  " + p.Faint("Changes happen in the background."))
		removeLeftover(p, true)
		return true
	}
	if err := service.Install(); err != nil {
		p.Fail("Couldn't start background changes: "+strings.TrimSuffix(err.Error(), ".")+".", "")
		p.Hints([2]string{"wallpy doctor", "find out what's wrong"})
		return false
	}
	p.Raw("  " + p.Faint("Changes happen in the background from now on, including after you log in."))
	removeLeftover(p, true)
	return true
}

// removeLeftover offers to remove Wallpy 3.0.0's logon task, which only
// an admin can: Windows asks, the user clicks Yes. Without a terminal to
// ask in, or if they say no, it shows the command instead. ask puts a
// question first, so the Windows prompt doesn't come out of nowhere.
func removeLeftover(p *ui.Printer, ask bool) {
	st, err := service.Get()
	if err != nil || st.Leftover == "" {
		return
	}
	manual := func() {
		p.Notice("Wallpy 3.0.0's logon task is still there: only an admin can remove it.")
		p.Raw("  " + p.Muted("In an admin terminal: ") + p.Code(st.Leftover))
	}
	if !ui.Interactive() { // a terminal to ask in; colour isn't needed (NO_COLOR)
		manual()
		return
	}
	if ask {
		yes := true
		if err := p.Ask(huh.NewConfirm().Title("Remove Wallpy 3.0.0's old logon task?").
			Description("It's not needed any more. Windows will ask for permission.").
			Affirmative("Remove").Negative("Not now").Value(&yes)); err != nil || !yes {
			manual()
			return
		}
	} else {
		p.Raw("  " + p.Faint("Windows will ask for permission to remove Wallpy 3.0.0's old logon task."))
	}
	if err := service.RemoveLeftover(); err != nil {
		manual()
		return
	}
	p.Success("Removed Wallpy 3.0.0's old logon task.")
}

func newPause() *cobra.Command {
	return &cobra.Command{
		Use:   "pause",
		Short: "Stop changing the wallpaper for now",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if _, err := state.Update(func(s *state.State) { s.Paused = true }); err != nil {
				return err
			}
			p := ui.Stdout()
			p.Blank()
			p.Success("Paused. Your wallpaper stays as it is.")
			p.Hints([2]string{"wallpy resume", "start changing again"})
			p.Blank()
			return nil
		},
	}
}

// newStop is for updating with Scoop or winget, which can't replace a
// running program; their update notice runs it.
func newStop() *cobra.Command {
	return &cobra.Command{
		Use:   "stop",
		Short: "Stop the background agent until you log in again",
		Long: "Stop the background agent until you log in again or run wallpy resume.\n" +
			"Use it before updating Wallpy with Scoop or winget, which can't replace\n" +
			"a program that's running. To keep the wallpaper as it is instead, use\n" +
			"wallpy pause.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p := ui.Stdout()
			p.Blank()
			if st, err := service.Get(); err == nil && !st.Running {
				p.Success("Nothing to stop: the background agent isn't running.")
				p.Blank()
				return nil
			}
			st, _ := service.Get()
			if err := service.Stop(); err != nil {
				return &problem{msg: "Couldn't stop the background agent: " + sentence(err.Error()), err: err}
			}
			agentLog().Printf("stopped by wallpy stop (pid %d)", st.PID)
			state.Update(func(s *state.State) { s.Stopped = true })
			p.Success("Stopped the background agent. Your wallpaper stays as it is.")
			p.Hints([2]string{"wallpy resume", "start it again"})
			p.Blank()
			return nil
		},
	}
}

func newResume() *cobra.Command {
	return &cobra.Command{
		Use:   "resume",
		Short: "Start changing the wallpaper again",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			st, err := state.Update(func(s *state.State) { s.Paused = false })
			if err != nil {
				return err
			}
			lib, err := library.Open()
			if err != nil {
				return err
			}
			p := printerAt(time.Now(), st.Location())
			p.Blank()
			cur, _, err := engine.Apply(lib, time.Now(), true)
			if errors.Is(err, engine.ErrNoActive) {
				p.Success("Resumed.")
				p.Hints([2]string{"wallpy use <pack>", "pick a pack to show"})
				p.Blank()
				return nil
			}
			if err != nil {
				return &problem{msg: "Couldn't set the wallpaper: " + sentence(err.Error()), fix: run("Run ", "wallpy doctor", " to see what's wrong."), err: err}
			}
			p.Success(fmt.Sprintf("Resumed. Showing %s until %s.", cur.Active.Image, cur.Active.Until.Format("15:04")))
			ok := agentNote(p)
			p.Blank()
			if !ok {
				return errQuiet
			}
			return nil
		},
	}
}

// fileStamp identifies a version of a file by its size and modification
// time ("" if it can't be read).
func fileStamp(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d-%d", info.Size(), info.ModTime().UnixNano())
}
