package avatarlink

import (
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"time"
)

// Config is the "avatarLink" section of /etc/nodi/screen.json.
type Config struct {
	Listen     string `json:"listen"`
	SecretPath string `json:"secretPath"`
}

// Server is the running endpoint. Close it when the agent exits.
type Server struct {
	http    *http.Server
	addr    string
	handler *Handler
}

// Open checks the configuration, loads the secret and starts listening. Any
// error means the link stays disabled; the caller logs it and carries on.
func Open(cfg Config, info Info, live func() bool, updates chan<- Update, warn func(format string, args ...any)) (*Server, error) {
	if err := CheckListen(cfg.Listen); err != nil {
		return nil, err
	}
	secret, err := LoadSecret(cfg.SecretPath, warn)
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return nil, fmt.Errorf("listen: %w", err)
	}
	handler := NewHandler(secret, info, live, updates)
	server := Serve(listener, handler)
	server.handler = handler
	return server, nil
}

// SetInfo changes the avatar GET /avatar/info reports. It does nothing on a
// server built with Serve, whose handler the caller owns.
func (s *Server) SetInfo(info Info) {
	if s.handler != nil {
		s.handler.SetInfo(info)
	}
}

// Serve runs handler on an already open listener with the protocol's server
// timeouts, serving at most MaxConnections connections at once.
func Serve(listener net.Listener, handler http.Handler) *Server {
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 2 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      5 * time.Second,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    4 << 10,
	}
	limited := newLimitListener(listener, MaxConnections)
	go func() {
		if err := srv.Serve(limited); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("avatar link stopped: %v", err)
		}
	}()
	return &Server{http: srv, addr: listener.Addr().String()}
}

// Addr is the address the server listens on.
func (s *Server) Addr() string { return s.addr }

// Close stops the server and drops its connections.
func (s *Server) Close() error { return s.http.Close() }
