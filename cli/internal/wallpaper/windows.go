//go:build windows

package wallpaper

// Windows: SystemParametersInfo, with "Fill" as the fit (Windows' own
// default for photos). Applies to every monitor, on the current virtual
// desktop; see virtualDesktops for the others.

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	spiGetDeskWallpaper = 0x0073
	spiSetDeskWallpaper = 0x0014
	spifUpdateINIFile   = 0x01
	spifSendChange      = 0x02
)

var systemParametersInfo = windows.NewLazySystemDLL("user32.dll").NewProc("SystemParametersInfoW")

func set(path string) error {
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Control Panel\Desktop`, registry.SET_VALUE); err == nil {
		k.SetStringValue("WallpaperStyle", "10") // Fill
		k.SetStringValue("TileWallpaper", "0")
		k.Close()
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	ok, _, callErr := systemParametersInfo.Call(spiSetDeskWallpaper, 0, uintptr(unsafe.Pointer(p)), spifUpdateINIFile|spifSendChange)
	if ok == 0 {
		return fmt.Errorf("Windows refused the wallpaper: %w", callErr)
	}
	virtualDesktops(path)
	return nil
}

// virtualDesktops also records the wallpaper for every virtual desktop
// (Windows 11 gives each its own). An experiment: Explorer may only read
// these when it starts, and there's no documented way to apply them now.
// Best effort, so a failure here never fails the change.
func virtualDesktops(path string) {
	const desktops = `Software\Microsoft\Windows\CurrentVersion\Explorer\VirtualDesktops\Desktops`
	k, err := registry.OpenKey(registry.CURRENT_USER, desktops, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return
	}
	ids, _ := k.ReadSubKeyNames(-1)
	k.Close()
	for _, id := range ids {
		if d, err := registry.OpenKey(registry.CURRENT_USER, desktops+`\`+id, registry.SET_VALUE); err == nil {
			d.SetStringValue("Wallpaper", path)
			d.Close()
		}
	}
}

func get() (string, error) {
	buf := make([]uint16, windows.MAX_PATH)
	ok, _, callErr := systemParametersInfo.Call(spiGetDeskWallpaper, uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0])), 0)
	if ok == 0 {
		return "", callErr
	}
	return windows.UTF16ToString(buf), nil
}

func method() (string, error) {
	if err := systemParametersInfo.Find(); err != nil {
		return "", err
	}
	return "Windows (SystemParametersInfo)", nil
}
