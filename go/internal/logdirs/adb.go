package logdirs

import (
	"os"
	"path/filepath"
	"runtime"
)

// ADB is the SDK's adb (ANDROID_HOME, else the default Windows SDK), else whatever "adb" on PATH is.
func ADB() string {
	sdk := os.Getenv("ANDROID_HOME")
	if sdk == "" {
		sdk = filepath.Join(os.Getenv("LOCALAPPDATA"), "Android", "Sdk")
	}
	name := "adb"
	if runtime.GOOS == "windows" {
		name = "adb.exe"
	}
	exe := filepath.Join(sdk, "platform-tools", name)
	if IsFile(exe) {
		return exe
	}
	return "adb"
}
