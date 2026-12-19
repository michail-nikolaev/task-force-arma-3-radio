package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Diagnostics: the extension is a DLL with no console, so it logs to
// tbdspeak_bridge.log in %LOCALAPPDATA%\Arma 3, where Arma keeps its own RPT
// logs. It says only what the bridge itself knows: its version and endpoint,
// when it connected to the client and when it lost it, and whether Arma's calls
// are going unanswered. What Arma is sending is the client's business: its TFAR
// tab shows it live and can trace every frame to a file.

var (
	logMu   sync.Mutex
	logFile *os.File
	logOnce sync.Once
	// logPath is a variable so the tests do not write to the player's folder.
	logPath = defaultLogPath
)

// defaultLogPath is "" when the system has no such folder: then nothing is
// logged.
func defaultLogPath() string {
	dir, err := os.UserCacheDir() // %LOCALAPPDATA% on Windows
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "Arma 3", "tbdspeak_bridge.log")
}

func logf(format string, args ...any) {
	logOnce.Do(func() {
		path := logPath()
		if path == "" {
			return
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err == nil {
			logFile = f
		}
	})
	if logFile == nil {
		return
	}
	logMu.Lock()
	defer logMu.Unlock()
	fmt.Fprintf(logFile, "%s  %s\n",
		time.Now().Format("15:04:05.000"), fmt.Sprintf(format, args...))
	logFile.Sync()
}
