//go:build !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly

package numen

import (
	"errors"
	"os"
)

func lockBlockJournal(*os.File) error {
	return errors.New("Numen block tracking requires a supported Unix filesystem lock; use Linux/WSL")
}
