package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// holder is written into the lock file by the process that holds the lock.
type holder struct {
	PID int `json:"pid"`
	// App is the process that started it, when that was the PageDock app.
	App int `json:"app"`
}

// alreadyOpen says that the PageDock app is running with this library.
type alreadyOpen struct{ app int }

func (*alreadyOpen) Error() string { return "PageDock is already open with this library" }

var errInUse = errors.New("another copy of PageDock is already using this library")

// lock keeps two copies from writing to one library. It waits a little for an old copy to finish,
// and ends one that outlived its app.
func lock(path string, attached bool) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	try := func(wait time.Duration) bool {
		for end := time.Now().Add(wait); ; time.Sleep(100 * time.Millisecond) {
			if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
				return true
			}
			if time.Now().After(end) {
				return false
			}
		}
	}
	if !try(3 * time.Second) {
		var h holder
		data, _ := io.ReadAll(io.NewSectionReader(f, 0, 1<<10))
		_ = json.Unmarshal(data, &h)
		parent, ours := look(h.PID)
		switch {
		case !ours || h.App == 0:
			err = errInUse
		case parent == h.App:
			err = &alreadyOpen{h.App}
		default:
			// Its app is gone, so nobody can use it any more. It saves its work when it is asked to stop.
			if err = syscall.Kill(h.PID, syscall.SIGTERM); err == nil && !try(5*time.Second) {
				err = errInUse
			}
		}
		if err != nil {
			f.Close()
			return nil, err
		}
	}
	h := holder{PID: os.Getpid()}
	if attached {
		h.App = os.Getppid()
	}
	data, _ := json.Marshal(h)
	if err = f.Truncate(0); err == nil {
		_, err = f.WriteAt(data, 0)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return func() { f.Close() }, nil
}

// look returns the parent of a process, and whether the process runs the same program as this one.
func look(pid int) (parent int, ours bool) {
	if pid <= 1 {
		return 0, false
	}
	out, err := exec.Command("ps", "-o", "ppid=,comm=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return 0, false
	}
	ppid, name, _ := strings.Cut(strings.TrimSpace(string(out)), " ")
	parent, err = strconv.Atoi(ppid)
	self, _ := os.Executable()
	return parent, err == nil && filepath.Base(strings.TrimSpace(name)) == filepath.Base(self)
}
