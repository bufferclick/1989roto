//go:build !windows && !android

package main

import (
	"os/exec"
	"runtime"
)

func openBrowser(url string) {
	cmd := "xdg-open"
	if runtime.GOOS == "darwin" {
		cmd = "open"
	}
	_ = exec.Command(cmd, url).Run()
}
