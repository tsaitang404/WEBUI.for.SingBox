package hotspot

import (
	"os"
	"path/filepath"
	"runtime"
)

// Configured stays true during a companion restart. The explicit daemon setting
// protects early boot, before the supervisor has created the socket directory.
func Configured() bool {
	// Explicit managed mode also enables isolated integration testing without an
	// Android kernel; implicit socket discovery remains Android-only.
	if os.Getenv("WEBUI_MANAGED_HOTSPOT") == "1" {
		return true
	}
	if runtime.GOOS != "android" {
		return false
	}
	info, err := os.Lstat(filepath.Dir(SocketPath))
	return err == nil && info.IsDir()
}
