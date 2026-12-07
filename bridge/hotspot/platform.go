package hotspot

import (
	"os"
	"path/filepath"
	"runtime"
)

// Configured stays true during a companion restart. The explicit daemon setting
// protects early boot, before the supervisor has created the socket directory.
func Configured() bool {
	if runtime.GOOS != "android" {
		return false
	}
	if os.Getenv("WEBUI_MANAGED_HOTSPOT") == "1" {
		return true
	}
	info, err := os.Lstat(filepath.Dir(SocketPath))
	return err == nil && info.IsDir()
}
