package smartlight

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

func lockManagedStateDirectory(path, legacyLock string) (func() error, error) {
	// Lock the request directory inode so no lock file has to be replaced.
	// The kernel releases the lock even if the process cannot run its cleanup.
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open monitor state directory: %w", err)
	}
	if err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = syscall.Close(fd)
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errors.New("SmartLight monitor already holds the state directory lock")
		}
		return nil, fmt.Errorf("lock monitor state directory: %w", err)
	}
	// BetterMEB owns this directory and stops the previous process on upgrade.
	// Keep the empty directory marker so older CLI versions refuse to join.
	if err := os.Mkdir(legacyLock, 0700); err != nil {
		if errors.Is(err, os.ErrExist) {
			err = checkLegacyLock(legacyLock)
		}
		if err != nil {
			_ = syscall.Close(fd)
			return nil, err
		}
	}
	return func() error {
		return errors.Join(syscall.Rmdir(legacyLock), syscall.Close(fd))
	}, nil
}

func checkLegacyLock(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("legacy monitor lock must be an empty directory")
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		return errors.New("legacy monitor lock must be an empty directory")
	}
	return nil
}
