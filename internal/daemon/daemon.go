package daemon

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// GetPIDFile returns the PID file path for the current user's daemon instance.
// Primary location: ~/.idler/daemon.pid
// Fallback location: /tmp/idler-$USER.pid (if home directory unavailable)
func GetPIDFile() string {
	homeDir, err := os.UserHomeDir()
	if err == nil {
		idlerDir := filepath.Join(homeDir, ".idler")
		if err := os.MkdirAll(idlerDir, 0700); err == nil {
			return filepath.Join(idlerDir, "daemon.pid")
		}
	}

	// Fallback to /tmp if home directory unavailable
	username := os.Getenv("USER")
	if username == "" {
		username = "unknown"
	}
	return filepath.Join("/tmp", fmt.Sprintf("idler-%s.pid", username))
}

// WritePIDFile writes the process ID to the PID file with 0600 permissions.
// The parent directory is created if it doesn't exist.
func WritePIDFile(pidFile string, pid int) error {
	// Ensure parent directory exists
	dir := filepath.Dir(pidFile)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("failed to create PID file directory: %w", err)
	}

	// Write PID with user-only permissions
	content := []byte(fmt.Sprintf("%d\n", pid))
	if err := os.WriteFile(pidFile, content, 0600); err != nil {
		return fmt.Errorf("failed to write PID file: %w", err)
	}

	return nil
}

// ReadPID reads the process ID from the PID file.
// Returns error if file doesn't exist, is unreadable, or contains invalid data.
func ReadPID(pidFile string) (int, error) {
	data, err := os.ReadFile(pidFile)
	if err != nil {
		return 0, err
	}

	pidStr := strings.TrimSpace(string(data))
	pid, err := strconv.Atoi(pidStr)
	if err != nil {
		return 0, fmt.Errorf("invalid PID in file %s: %s", pidFile, pidStr)
	}

	return pid, nil
}

// IsRunning validates that a process with the given PID is running AND is the idler daemon.
// It checks /proc/<pid>/cmdline to ensure the process is actually idler, preventing
// stale PID reuse attacks where the OS reuses a PID for a different process.
//
// Returns true if:
//   - Process exists
//   - /proc/<pid>/cmdline is readable
//   - Command line contains "idler"
//
// Returns false if any check fails (fail-safe behavior).
func IsRunning(pid int) bool {
	// Read /proc/<pid>/cmdline to validate it's our process
	cmdlinePath := fmt.Sprintf("/proc/%d/cmdline", pid)
	data, err := os.ReadFile(cmdlinePath)
	if err != nil {
		return false // Process doesn't exist or not accessible
	}

	// Check if cmdline contains "idler"
	cmdline := string(data)
	return strings.Contains(cmdline, "idler")
}

// SendReload sends SIGHUP to the daemon process after validating it's running.
// This is a graceful operation - returns nil if daemon not running (not an error).
//
// Behavior:
//   - If PID file missing: returns nil (daemon not running, graceful)
//   - If process not running or not idler: cleans up stale PID file, returns nil
//   - If process running and is idler: sends SIGHUP signal
//
// Returns error only if signal delivery fails unexpectedly.
func SendReload(pidFile string) error {
	// Read PID from file
	pid, err := ReadPID(pidFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // Daemon not running, silent success
		}
		return fmt.Errorf("failed to read PID file: %w", err)
	}

	// Validate process is running and is idler
	if !IsRunning(pid) {
		// Clean up stale PID file
		log.Printf("[Daemon] Cleaned up stale PID file: %s (PID %d no longer running)", pidFile, pid)
		os.Remove(pidFile)
		return nil // Daemon not running, silent success
	}

	// Find process and send SIGHUP
	process, err := os.FindProcess(pid)
	if err != nil {
		return fmt.Errorf("failed to find process %d: %w", pid, err)
	}

	if err := process.Signal(syscall.SIGHUP); err != nil {
		return fmt.Errorf("failed to send SIGHUP to process %d: %w", pid, err)
	}

	return nil
}
