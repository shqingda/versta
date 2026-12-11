//go:build !darwin

package main

type sleepGuard struct{}

func (*sleepGuard) Set(bool) {}
