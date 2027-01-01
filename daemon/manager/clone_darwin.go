package manager

import "golang.org/x/sys/unix"

// cloneFile makes a copy that shares its storage with the original until one of them changes.
// It fails when the disk can't do that, or when the files are on different disks.
func cloneFile(from, to string) error { return unix.Clonefile(from, to, 0) }
