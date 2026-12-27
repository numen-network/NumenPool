package stratum

import (
	"net"
	"sync"
)

// Bound concurrent sockets before spawning a client goroutine. Limits apply
// across all Numen listeners, including unauthenticated connections.

type admittedConn struct {
	net.Conn
	once    sync.Once
	release func()
}

func (c *admittedConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(c.release)
	return err
}
func (ss *Server) admitNumen(c net.Conn) (net.Conn, bool) {
	host, _, err := net.SplitHostPort(c.RemoteAddr().String())
	if err != nil {
		return nil, false
	}
	ss.admissionMu.Lock()
	defer ss.admissionMu.Unlock()
	total, perIP, _ := limits(ss.Options)
	if ss.admissionTotal >= total || ss.admissionIPs[host] >= perIP {
		return nil, false
	}
	if ss.admissionIPs == nil {
		ss.admissionIPs = make(map[string]int)
	}
	ss.admissionIPs[host]++
	ss.admissionTotal++
	return &admittedConn{Conn: c, release: func() {
		ss.admissionMu.Lock()
		defer ss.admissionMu.Unlock()
		ss.admissionTotal--
		ss.admissionIPs[host]--
		if ss.admissionIPs[host] == 0 {
			delete(ss.admissionIPs, host)
		}
	}}, true
}
