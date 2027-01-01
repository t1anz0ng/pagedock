package host

import (
	"strconv"
	"strings"
	"syscall"
)

// NamesWork reports whether every browser on this computer can open <name>.localhost. Chrome and
// Firefox always can. Safari and the app's own previews ask the system, which knows these names
// since macOS 26. Before that the answer depends on the network, so it isn't tried here.
func NamesWork() bool {
	v, err := syscall.Sysctl("kern.osrelease")
	if err != nil {
		return false
	}
	major, _, _ := strings.Cut(v, ".")
	n, _ := strconv.Atoi(major)
	return n >= 25 // Darwin 25 is macOS 26
}
