//go:build windows

package app

import "golang.org/x/sys/windows"

// hideConsole hides the console window of an agent started as wallpy.exe
// (wallpyw.exe has none).
func hideConsole() {
	user32 := windows.NewLazySystemDLL("user32.dll")
	kernel32 := windows.NewLazySystemDLL("kernel32.dll")
	if hwnd, _, _ := kernel32.NewProc("GetConsoleWindow").Call(); hwnd != 0 {
		user32.NewProc("ShowWindow").Call(hwnd, 0) // SW_HIDE
	}
}
