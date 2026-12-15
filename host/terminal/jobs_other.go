//go:build !darwin

package terminal

func nativeJobs(int) (busy, ok bool) { return false, false }
