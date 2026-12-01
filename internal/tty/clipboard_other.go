//go:build !darwin || !cgo

package tty

func copyToLocalClipboard(_ []byte) bool { return false }
