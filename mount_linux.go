//go:build linux

package main

import "golang.org/x/sys/unix"

// defaultTmpfs enables the in-RAM tmpfs backing by default on Linux, so that
// decrypted secrets never touch persistent storage.
const defaultTmpfs = true

// mountTmpfs mounts a small private tmpfs at path. mode=0700 keeps the
// directory (and therefore the secret) readable only by root on the host.
func mountTmpfs(path string) error {
	return unix.Mount("tmpfs", path, "tmpfs",
		unix.MS_NOSUID|unix.MS_NODEV|unix.MS_NOEXEC,
		"mode=0700,size=1m")
}

func unmountTmpfs(path string) error {
	err := unix.Unmount(path, 0)
	if err == unix.EINVAL {
		// Not a mountpoint (e.g. already unmounted) — treat as success.
		return nil
	}
	return err
}
