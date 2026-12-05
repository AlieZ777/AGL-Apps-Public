//go:build !linux

package smartlight

import "errors"

func lockManagedStateDirectory(_, _ string) (func() error, error) {
	return nil, errors.New("--recover-state requires Linux")
}
