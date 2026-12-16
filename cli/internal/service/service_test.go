package service

import "testing"

func TestStartupOff(t *testing.T) {
	for _, tc := range []struct {
		data []byte
		off  bool
	}{
		{nil, false},
		{[]byte{2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, false}, // on (Explorer's default)
		{[]byte{6, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, false}, // on, turned back on
		{[]byte{3, 0, 0, 0, 0x8a, 0x1b, 0, 0, 0, 0, 0, 0}, true},
		{[]byte{7}, true},
	} {
		if got := startupOff(tc.data); got != tc.off {
			t.Errorf("startupOff(%v) = %v, want %v", tc.data, got, tc.off)
		}
	}
}

func TestCommand(t *testing.T) {
	got := command(`C:\Users\A B\scoop\apps\wallpy\current\wallpyw.exe`)
	want := `"C:\Users\A B\scoop\apps\wallpy\current\wallpyw.exe" run`
	if got != want {
		t.Errorf("command() = %s, want %s", got, want)
	}
}
