//go:build !unix

package store

// freeBytes is not implemented on this platform; the check is skipped.
func freeBytes(string) (uint64, bool) { return 0, false }
