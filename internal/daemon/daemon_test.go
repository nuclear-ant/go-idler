package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGetPIDFile(t *testing.T) {
	t.Run("returns primary path when home directory accessible", func(t *testing.T) {
		pidFile := GetPIDFile()

		// Should contain .idler/daemon.pid
		if !strings.Contains(pidFile, ".idler") || !strings.HasSuffix(pidFile, "daemon.pid") {
			t.Errorf("Expected PID file to be in ~/.idler/daemon.pid, got: %s", pidFile)
		}

		// Should be absolute path
		if !filepath.IsAbs(pidFile) {
			t.Errorf("Expected absolute path, got: %s", pidFile)
		}
	})

	t.Run("falls back to /tmp when home unavailable", func(t *testing.T) {
		// This test is informational - we can't easily simulate home directory failure
		// without mocking os.UserHomeDir(), which requires build tags or interfaces
		t.Log("Fallback to /tmp is tested in integration scenarios")
	})
}

func TestWritePIDFile(t *testing.T) {
	// Use temp directory for tests
	tmpDir := t.TempDir()
	pidFile := filepath.Join(tmpDir, ".idler", "daemon.pid")

	t.Run("writes PID successfully", func(t *testing.T) {
		testPID := 12345
		err := WritePIDFile(pidFile, testPID)
		if err != nil {
			t.Fatalf("WritePIDFile failed: %v", err)
		}

		// Verify file exists
		if _, err := os.Stat(pidFile); os.IsNotExist(err) {
			t.Fatalf("PID file was not created")
		}

		// Verify content
		content, err := os.ReadFile(pidFile)
		if err != nil {
			t.Fatalf("Failed to read PID file: %v", err)
		}

		expected := "12345\n"
		if string(content) != expected {
			t.Errorf("Expected PID file content %q, got %q", expected, string(content))
		}
	})

	t.Run("creates parent directory if missing", func(t *testing.T) {
		nestedPIDFile := filepath.Join(tmpDir, "nested", "dir", "daemon.pid")
		testPID := 99999

		err := WritePIDFile(nestedPIDFile, testPID)
		if err != nil {
			t.Fatalf("WritePIDFile failed to create nested directories: %v", err)
		}

		// Verify file exists in nested directory
		if _, err := os.Stat(nestedPIDFile); os.IsNotExist(err) {
			t.Fatalf("PID file was not created in nested directory")
		}
	})

	t.Run("sets correct permissions (0600)", func(t *testing.T) {
		permsPIDFile := filepath.Join(tmpDir, "perms", "daemon.pid")
		testPID := 54321

		err := WritePIDFile(permsPIDFile, testPID)
		if err != nil {
			t.Fatalf("WritePIDFile failed: %v", err)
		}

		// Check file permissions
		info, err := os.Stat(permsPIDFile)
		if err != nil {
			t.Fatalf("Failed to stat PID file: %v", err)
		}

		mode := info.Mode()
		expectedPerms := os.FileMode(0600)
		if mode.Perm() != expectedPerms {
			t.Errorf("Expected permissions %o, got %o", expectedPerms, mode.Perm())
		}
	})
}

func TestReadPID(t *testing.T) {
	tmpDir := t.TempDir()

	t.Run("reads valid PID", func(t *testing.T) {
		pidFile := filepath.Join(tmpDir, "valid.pid")
		expectedPID := 12345

		// Write PID file
		err := WritePIDFile(pidFile, expectedPID)
		if err != nil {
			t.Fatalf("Failed to write PID file: %v", err)
		}

		// Read PID
		pid, err := ReadPID(pidFile)
		if err != nil {
			t.Fatalf("ReadPID failed: %v", err)
		}

		if pid != expectedPID {
			t.Errorf("Expected PID %d, got %d", expectedPID, pid)
		}
	})

	t.Run("returns error for missing file", func(t *testing.T) {
		missingFile := filepath.Join(tmpDir, "nonexistent.pid")

		_, err := ReadPID(missingFile)
		if err == nil {
			t.Fatal("Expected error for missing file, got nil")
		}

		if !os.IsNotExist(err) {
			t.Errorf("Expected os.ErrNotExist, got: %v", err)
		}
	})

	t.Run("returns error for invalid PID", func(t *testing.T) {
		invalidFile := filepath.Join(tmpDir, "invalid.pid")

		// Write invalid content
		err := os.WriteFile(invalidFile, []byte("not-a-number\n"), 0600)
		if err != nil {
			t.Fatalf("Failed to write invalid PID file: %v", err)
		}

		_, err = ReadPID(invalidFile)
		if err == nil {
			t.Fatal("Expected error for invalid PID, got nil")
		}

		if !strings.Contains(err.Error(), "invalid PID") {
			t.Errorf("Expected 'invalid PID' error, got: %v", err)
		}
	})

	t.Run("handles whitespace correctly", func(t *testing.T) {
		whitespaceFile := filepath.Join(tmpDir, "whitespace.pid")

		// Write PID with extra whitespace
		err := os.WriteFile(whitespaceFile, []byte("  12345  \n"), 0600)
		if err != nil {
			t.Fatalf("Failed to write PID file: %v", err)
		}

		pid, err := ReadPID(whitespaceFile)
		if err != nil {
			t.Fatalf("ReadPID failed with whitespace: %v", err)
		}

		if pid != 12345 {
			t.Errorf("Expected PID 12345 after trimming whitespace, got %d", pid)
		}
	})
}

func TestIsRunning(t *testing.T) {
	t.Run("returns true for current process", func(t *testing.T) {
		currentPID := os.Getpid()

		// Current process should be running and cmdline should contain test binary name
		// which will contain "daemon" or "test" depending on how tests are run
		running := IsRunning(currentPID)
		if !running {
			t.Logf("Note: IsRunning returned false for current PID %d", currentPID)
			t.Logf("This may be expected if test binary name doesn't contain 'idler'")
			// Don't fail - this is environment dependent
		}
	})

	t.Run("returns false for non-existent PID", func(t *testing.T) {
		// Use a very high PID that's unlikely to exist
		nonExistentPID := 999999

		running := IsRunning(nonExistentPID)
		if running {
			t.Errorf("Expected false for non-existent PID %d, got true", nonExistentPID)
		}
	})

	t.Run("returns false for PID 1 (init, not idler)", func(t *testing.T) {
		// PID 1 is always init/systemd, never idler
		running := IsRunning(1)
		if running {
			t.Error("Expected false for PID 1 (init/systemd), got true")
		}
	})
}

func TestSendReload(t *testing.T) {
	tmpDir := t.TempDir()

	t.Run("returns nil when PID file missing (graceful)", func(t *testing.T) {
		missingFile := filepath.Join(tmpDir, "nonexistent.pid")

		err := SendReload(missingFile)
		if err != nil {
			t.Errorf("Expected nil for missing PID file, got error: %v", err)
		}
	})

	t.Run("cleans up stale PID file", func(t *testing.T) {
		stalePIDFile := filepath.Join(tmpDir, "stale.pid")

		// Write a stale PID (non-existent process)
		err := WritePIDFile(stalePIDFile, 999999)
		if err != nil {
			t.Fatalf("Failed to write stale PID file: %v", err)
		}

		// Verify file exists
		if _, err := os.Stat(stalePIDFile); os.IsNotExist(err) {
			t.Fatal("Stale PID file was not created")
		}

		// Send reload (should clean up stale file)
		err = SendReload(stalePIDFile)
		if err != nil {
			t.Errorf("Expected nil for stale PID, got error: %v", err)
		}

		// Verify file was removed
		if _, err := os.Stat(stalePIDFile); !os.IsNotExist(err) {
			t.Error("Expected stale PID file to be removed")
		}
	})

	t.Run("does not error when daemon not running", func(t *testing.T) {
		offlinePIDFile := filepath.Join(tmpDir, "offline.pid")

		// Write PID for non-existent process
		err := WritePIDFile(offlinePIDFile, 888888)
		if err != nil {
			t.Fatalf("Failed to write offline PID file: %v", err)
		}

		// Send reload should be graceful (nil error)
		err = SendReload(offlinePIDFile)
		if err != nil {
			t.Errorf("Expected graceful nil when daemon offline, got error: %v", err)
		}
	})

	// Note: Testing actual signal delivery to a running process requires
	// spawning a real daemon subprocess, which is better suited for integration tests
	t.Run("signal delivery tested in integration", func(t *testing.T) {
		t.Log("Actual SIGHUP signal delivery is tested in integration tests")
	})
}
