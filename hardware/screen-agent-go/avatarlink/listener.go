package avatarlink

import (
	"net"
	"sync"
)

// MaxConnections is the number of simultaneous connections the link serves.
// The legitimate peer is one app; the cap keeps idle or slow sockets from
// exhausting the box's file descriptors.
const MaxConnections = 16

// limitListener accepts at most max connections at a time. Accept waits for a
// free slot before taking the next connection, which therefore stays in the
// kernel's backlog and is not served until one closes (the server's timeouts
// guarantee slots come back).
type limitListener struct {
	net.Listener
	slots     chan struct{}
	done      chan struct{}
	closeOnce sync.Once
}

func newLimitListener(l net.Listener, max int) *limitListener {
	return &limitListener{Listener: l, slots: make(chan struct{}, max), done: make(chan struct{})}
}

func (l *limitListener) Accept() (net.Conn, error) {
	select {
	case l.slots <- struct{}{}:
	case <-l.done:
		return nil, net.ErrClosed
	}
	conn, err := l.Listener.Accept()
	if err != nil {
		<-l.slots
		return nil, err
	}
	return &limitConn{Conn: conn, release: func() { <-l.slots }}, nil
}

func (l *limitListener) Close() error {
	l.closeOnce.Do(func() { close(l.done) })
	return l.Listener.Close()
}

// limitConn gives its slot back exactly once, when closed.
type limitConn struct {
	net.Conn
	once    sync.Once
	release func()
}

func (c *limitConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(c.release)
	return err
}
