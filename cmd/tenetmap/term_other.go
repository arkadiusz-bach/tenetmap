//go:build !(linux || darwin || freebsd || netbsd || openbsd)

package main

func stdoutColumns() int { return 0 }
