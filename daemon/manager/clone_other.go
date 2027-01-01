//go:build !darwin

package manager

import "errors"

func cloneFile(from, to string) error { return errors.ErrUnsupported }
