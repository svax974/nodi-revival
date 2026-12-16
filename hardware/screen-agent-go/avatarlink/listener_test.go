package avatarlink

import (
	"net"
	"testing"
	"time"
)

func TestLimitListenerCapsConcurrentConnections(t *testing.T) {
	inner, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	const cap = 3
	l := newLimitListener(inner, cap)
	t.Cleanup(func() { l.Close() })

	accepted := make(chan net.Conn, 2*cap)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			accepted <- c
		}
	}()
	dial := func() net.Conn {
		c, err := net.Dial("tcp", inner.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		return c
	}
	for i := 0; i < cap+2; i++ {
		dial()
	}
	var held []net.Conn
	for i := 0; i < cap; i++ {
		select {
		case c := <-accepted:
			held = append(held, c)
		case <-time.After(2 * time.Second):
			t.Fatalf("connection %d not accepted below the cap", i+1)
		}
	}
	select {
	case <-accepted:
		t.Fatal("a connection above the cap was served")
	case <-time.After(150 * time.Millisecond):
	}
	held[0].Close()
	held[0].Close() // closing twice must free one slot only
	select {
	case c := <-accepted:
		held = append(held, c)
	case <-time.After(2 * time.Second):
		t.Fatal("a closed connection must free its slot")
	}
	select {
	case <-accepted:
		t.Fatal("a double Close freed two slots")
	case <-time.After(150 * time.Millisecond):
	}
}

func TestLimitListenerCloseUnblocksAccept(t *testing.T) {
	inner, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l := newLimitListener(inner, 1)
	c, err := net.Dial("tcp", inner.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	first, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	done := make(chan error, 1)
	go func() { _, err := l.Accept(); done <- err }() // blocks: the only slot is taken
	time.Sleep(50 * time.Millisecond)
	l.Close()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("Accept returned a connection after Close")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close must unblock a waiting Accept")
	}
}
