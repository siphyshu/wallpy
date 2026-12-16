//go:build windows

package service

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Windows: a value under the user's Run key, so it starts at this user's
// logon, needs no admin rights, has no battery or time limits, and shows in
// Settings › Apps › Startup. It runs wallpyw.exe, the same program built
// without a console, so nothing flashes up at logon.
//
// 3.0.0 used a Task Scheduler task instead. A task in the root folder is
// read-only to the user who made it, so it often can't be removed without
// an admin; see legacyTask.

const (
	runKey      = `Software\Microsoft\Windows\CurrentVersion\Run`
	approvedKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
	valueName   = "Wallpy"
	taskName    = "Wallpy" // 3.0.0's logon task
)

func installed() (Status, error) {
	st := Status{Where: `HKCU\` + runKey + `\` + valueName}
	if k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE); err == nil {
		st.Command, _, err = k.GetStringValue(valueName)
		st.Installed = err == nil
		k.Close()
	}
	st.Off = st.Installed && turnedOff()
	if legacyTask() {
		st.Leftover = "schtasks /Delete /TN " + taskName + " /F"
	}
	return st, nil
}

// turnedOff reports whether the user switched Wallpy off in Startup apps.
// Explorer keeps that as a binary value whose first byte is odd when off.
func turnedOff() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, approvedKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	data, _, err := k.GetBinaryValue(valueName)
	return err == nil && startupOff(data)
}

func install(exe string) error {
	removeLegacyTask()
	agent := agentExe(exe)
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return errors.New("Windows wouldn't add it to the apps that start at login (" + err.Error() + ")")
	}
	err = k.SetStringValue(valueName, command(agent))
	k.Close()
	if err != nil {
		return errors.New("Windows wouldn't add it to the apps that start at login (" + err.Error() + ")")
	}
	if _, running := holder(); running {
		return nil
	}
	cmd := exec.Command(agent, "run")
	cmd.Env = os.Environ()
	cmd.SysProcAttr = &windows.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW | windows.DETACHED_PROCESS}
	return cmd.Start()
}

func uninstall() error {
	removeLegacyTask()
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return nil // no Run key, so nothing of ours in it
	}
	defer k.Close()
	if err := k.DeleteValue(valueName); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return errors.New("Windows wouldn't remove it from the apps that start at login (" + err.Error() + ")")
	}
	return nil
}

func current(st Status, exe string) bool {
	return strings.EqualFold(st.Command, command(agentExe(exe)))
}

// AgentExe is wallpyw.exe next to wallpy.exe when it's there (releases
// ship both), else wallpy.exe itself (a development build).
func AgentExe(exe string) string { return agentExe(exe) }

func agentExe(exe string) string {
	w := filepath.Join(filepath.Dir(exe), "wallpyw.exe")
	if _, err := os.Stat(w); err == nil {
		return w
	}
	return exe
}

// superseded is true for an agent started as wallpy.exe when wallpyw.exe
// sits next to it and the Run key is set up: that's 3.0.0's leftover
// task, and the Run key's agent does the job instead.
func superseded() bool {
	self, err := os.Executable()
	if err != nil || !strings.EqualFold(filepath.Base(self), "wallpy.exe") || agentExe(self) == self {
		return false
	}
	st, _ := installed()
	return st.Installed
}

// migrate moves a 3.0.0 setup over to the Run key: just after the upgrade,
// the agent restarts into the new version with only the old task there.
func migrate() {
	if st, _ := installed(); st.Installed || !legacyTask() {
		return
	}
	exe, err := Executable()
	if err != nil {
		return
	}
	if k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE); err == nil {
		k.SetStringValue(valueName, command(agentExe(exe)))
		k.Close()
	}
}

// removeLeftover deletes 3.0.0's task as an admin: Windows asks the user
// (UAC), and only schtasks runs elevated.
func removeLeftover() error {
	if !legacyTask() {
		return nil
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString("schtasks.exe")
	args, _ := windows.UTF16PtrFromString("/Delete /TN " + taskName + " /F")
	if err := windows.ShellExecute(0, verb, file, args, nil, windows.SW_HIDE); err != nil {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return ErrDeclined
		}
		return err
	}
	// schtasks runs on its own once allowed: wait for it.
	for i := 0; i < 20; i++ {
		if !legacyTask() {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return errors.New("the old task is still there")
}

// legacyTask reports whether 3.0.0's logon task is still there.
func legacyTask() bool {
	return hidden("schtasks", "/Query", "/TN", taskName).Run() == nil
}

// removeLegacyTask deletes 3.0.0's task if Windows lets us (it usually
// needs an admin); Status.Leftover reports one that stays.
func removeLegacyTask() {
	if legacyTask() {
		hidden("schtasks", "/Delete", "/F", "/TN", taskName).Run()
	}
}

// hidden is a console command run without a window. The agent is
// wallpyw.exe, which has no console, so Windows would open a new console
// window for each one, flashing at login.
func hidden(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &windows.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	return cmd
}

func stop() {} // the Run key only starts it at login
