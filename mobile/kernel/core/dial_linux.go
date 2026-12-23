package core

import (
	"net"
	"net/http"
	"syscall"
	"time"
)

const tcpUserTimeout = 18 // TCP_USER_TIMEOUT

// A phone changes networks and sleeps, which leaves connections nobody
// answers: a page then waited out the whole 20 seconds a call may take.
// One whose data goes unanswered for 8 is dropped, for a new one.
func init() {
	t, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return
	}
	d := &net.Dialer{Timeout: 8 * time.Second, KeepAlive: 15 * time.Second}
	d.Control = func(_, _ string, c syscall.RawConn) error {
		return c.Control(func(fd uintptr) {
			syscall.SetsockoptInt(int(fd), syscall.IPPROTO_TCP, tcpUserTimeout, 8000)
		})
	}
	t.DialContext = d.DialContext
	t.IdleConnTimeout = 30 * time.Second
}
