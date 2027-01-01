package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// The test program plays the other copy of PageDock.
func TestMain(m *testing.M) {
	if path := os.Getenv("HOLD"); path != "" {
		if _, err := lock(path, os.Getenv("ATTACHED") != ""); err != nil {
			os.Exit(1)
		}
		os.Stdout.WriteString("held\n")
		time.Sleep(time.Minute)
		return
	}
	os.Exit(m.Run())
}

func hold(t *testing.T, attached string) (*exec.Cmd, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "lock")
	c := exec.Command(os.Args[0])
	c.Env = append(os.Environ(), "HOLD="+path, "ATTACHED="+attached)
	out, _ := c.StdoutPipe()
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Process.Kill(); _ = c.Wait() })
	if _, err := bufio.NewReader(out).ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	return c, path
}

func TestOpenCopyIsLeftAlone(t *testing.T) {
	t.Parallel() // it mostly waits
	c, path := hold(t, "1")
	_, err := lock(path, true)
	var open *alreadyOpen
	if !errors.As(err, &open) || open.app != os.Getpid() {
		t.Fatal(err)
	}
	if c.Process.Signal(syscall.Signal(0)) != nil {
		t.Fatal("ended a copy that is in use")
	}
}

func TestCopyStartedByHandIsLeftAlone(t *testing.T) {
	t.Parallel() // it mostly waits
	c, path := hold(t, "")
	if _, err := lock(path, true); !errors.Is(err, errInUse) {
		t.Fatal(err)
	}
	if c.Process.Signal(syscall.Signal(0)) != nil {
		t.Fatal("ended a copy that is in use")
	}
}

func TestLeftoverIsEnded(t *testing.T) {
	t.Parallel() // it mostly waits
	c, path := hold(t, "1")
	// Make it look as if the app that started it is gone.
	data, _ := json.Marshal(holder{PID: c.Process.Pid, App: 999999})
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	unlock, err := lock(path, true)
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	if err := c.Wait(); err == nil {
		t.Fatal("still running")
	}
}

func TestOtherProgramsAreNeverEnded(t *testing.T) {
	t.Parallel() // it mostly waits
	_, path := hold(t, "1")
	other := exec.Command("sleep", "60")
	if err := other.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = other.Process.Kill(); _ = other.Wait() }()
	data, _ := json.Marshal(holder{PID: other.Process.Pid, App: 999999})
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := lock(path, true); !errors.Is(err, errInUse) {
		t.Fatal(err)
	}
	if other.Process.Signal(syscall.Signal(0)) != nil {
		t.Fatal("ended another program")
	}
}
