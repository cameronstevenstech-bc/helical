//go:build !linux

package main

// diagnoseWrite is Linux-only for now; elsewhere a failed write reports its reason per item.
func diagnoseWrite(dir string) *writeProblem { return nil }
