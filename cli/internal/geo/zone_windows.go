//go:build windows

package geo

import "golang.org/x/sys/windows/registry"

// windowsZoneName is Windows' name for this computer's time zone, such as
// "India Standard Time".
func windowsZoneName() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\TimeZoneInformation`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	name, _, _ := k.GetStringValue("TimeZoneKeyName")
	return name
}
