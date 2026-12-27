//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package numen

import (
	"golang.org/x/sys/unix"
	"os"
)

func lockBlockJournal(f *os.File) error { return unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB) }
