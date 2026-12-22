// User-operated, loopback-only publisher. Never run it as a public service.
package main

import (
	_ "embed"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"time"
)

//go:embed publisher.html
var page []byte

func main() {
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		fmt.Println("Could not open local publisher:", e)
		return
	}
	defer ln.Close()
	bin, _ := exec.LookPath("gh")
	p := newPublisher(ln.Addr().String(), cli{bin}, page)
	url := p.origin + "/#session=" + p.session
	fmt.Println("1989 by Buffer / GitHub publisher\nKeep this window open while publishing. Close it to stop.\nOpen this address on this device if the browser does not open:\n" + url)
	go openBrowser(url)
	srv := http.Server{Handler: p, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 2 * time.Minute, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		fmt.Println("Publisher stopped:", err)
	}
}
