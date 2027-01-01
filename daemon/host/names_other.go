//go:build !darwin

package host

// NamesWork reports whether every browser on this computer can open <name>.localhost.
func NamesWork() bool { return true }
