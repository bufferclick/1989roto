//go:build !windows

package main

import (
	"errors"
	"fmt"
	"os"
)

func isLink(i os.FileInfo) bool { return i.Mode()&os.ModeSymlink != 0 }
func report(s string)           { fmt.Fprintln(os.Stderr, s) }
func pick() error {
	return errors.New("supply SOURCE and NEW-FILE.roto; the folder picker is available on Windows")
}
