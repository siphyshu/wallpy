//go:build windows

package app

import (
	"os"
	"os/exec"

	"golang.org/x/sys/windows"

	"github.com/siphyshu/wallpy/cli/internal/service"
)

// restartSelf starts the new wallpy agent and lets this one end. Windows
// has no exec; the new agent waits up to 10 s for this one's lock. It
// starts wallpyw.exe when there is one, so an agent started as wallpy.exe
// (by 3.0.0's task) doesn't stay a console program.
func restartSelf(exe string) error {
	cmd := exec.Command(service.AgentExe(exe), os.Args[1:]...)
	cmd.Env = os.Environ()
	cmd.SysProcAttr = &windows.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW | windows.DETACHED_PROCESS}
	return cmd.Start()
}
