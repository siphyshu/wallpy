//go:build windows

package app

import "golang.org/x/sys/windows"

// knownPictures is the Pictures folder wherever Windows keeps it, which
// may be inside OneDrive.
func knownPictures() string {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_Pictures, 0)
	if err != nil {
		return ""
	}
	return dir
}
