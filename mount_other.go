//go:build !linux

package main

// tmpfs is a Linux-only feature. On other platforms (e.g. macOS for local
// development) the decrypted secret is written to a plain directory and the
// tmpfs default is off.
const defaultTmpfs = false

func mountTmpfs(path string) error   { return nil }
func unmountTmpfs(path string) error { return nil }
