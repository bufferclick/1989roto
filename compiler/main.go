package main

import (
	"fmt"
	"os"
)

func main() {
	switch len(os.Args) {
	case 1:
		if err := pick(); err != nil {
			report(err.Error())
			os.Exit(1)
		}
	case 3:
		n, err := compile(os.Args[1], os.Args[2])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("Compiled %d file(s).\n", n)
	default:
		fmt.Fprintln(os.Stderr, "Usage: roto-mod-compiler SOURCE NEW-FILE.roto (or double-click on Windows)")
		os.Exit(2)
	}
}
