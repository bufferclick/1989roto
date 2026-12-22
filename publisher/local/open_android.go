//go:build android

package main

import "os/exec"

// Termux opens the phone's default browser. The URL is generated internally by main.
func openBrowser(url string) { _ = exec.Command("termux-open-url", url).Run() }
