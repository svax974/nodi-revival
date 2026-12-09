package main

import (
	"bytes"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"log"
	"net"
	"net/http"
	"sync"
	"time"
)

//go:embed emulator
var emulatorFiles embed.FS

type emulatorDisplay struct {
	server  *http.Server
	mu      sync.Mutex
	frame   string
	lit     bool
	changed chan struct{}
}

func openEmulator(address string, gestures chan<- Gesture) (*emulatorDisplay, error) {
	host, _, err := net.SplitHostPort(address)
	if err != nil || host != "127.0.0.1" {
		return nil, fmt.Errorf("emulator requires a 127.0.0.1:PORT address")
	}
	listener, err := net.Listen("tcp4", address)
	if err != nil {
		return nil, err
	}
	emulator := &emulatorDisplay{lit: true, changed: make(chan struct{})}
	files, _ := fs.Sub(emulatorFiles, "emulator")
	mux := http.NewServeMux()
	mux.Handle("GET /screen", http.StripPrefix("/screen", http.FileServer(http.FS(files))))
	mux.Handle("GET /screen/", http.StripPrefix("/screen", http.FileServer(http.FS(files))))
	mux.HandleFunc("GET /screen/frames", emulator.serveFrames)
	mux.HandleFunc("POST /screen/gesture", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "http://"+r.Host {
			http.Error(w, "invalid origin", http.StatusForbidden)
			return
		}
		var gesture *Gesture
		r.Body = http.MaxBytesReader(w, r.Body, 512)
		if err := json.NewDecoder(r.Body).Decode(&gesture); err != nil || gesture == nil ||
			!image.Pt(gesture.X0, gesture.Y0).In(image.Rect(0, 0, 320, 240)) ||
			!image.Pt(gesture.X1, gesture.Y1).In(image.Rect(0, 0, 320, 240)) {
			http.Error(w, "invalid gesture", http.StatusBadRequest)
			return
		}
		select {
		case gestures <- *gesture:
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, "input busy", http.StatusServiceUnavailable)
		}
	})
	emulator.server = &http.Server{
		Addr:              listener.Addr().String(),
		ReadHeaderTimeout: 5 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			host, _, err := net.SplitHostPort(r.Host)
			if err != nil || host != "127.0.0.1" {
				http.Error(w, "loopback host required", http.StatusForbidden)
				return
			}
			mux.ServeHTTP(w, r)
		}),
	}
	go func() {
		if err := emulator.server.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Printf("screen emulator: %v", err)
		}
	}()
	return emulator, nil
}

func (e *emulatorDisplay) Show(img *image.RGBA) error {
	var pngData bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&pngData, img); err != nil {
		return err
	}
	e.mu.Lock()
	e.frame = base64.StdEncoding.EncodeToString(pngData.Bytes())
	e.notify()
	e.mu.Unlock()
	return nil
}

func (e *emulatorDisplay) Backlight(on bool) error {
	e.mu.Lock()
	if e.lit != on {
		e.lit = on
		e.notify()
	}
	e.mu.Unlock()
	return nil
}

func (e *emulatorDisplay) notify() {
	close(e.changed)
	e.changed = make(chan struct{})
}

func (e *emulatorDisplay) serveFrames(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	keepalive := time.NewTicker(20 * time.Second)
	defer keepalive.Stop()
	for {
		e.mu.Lock()
		changed := e.changed
		frame := e.frame
		if !e.lit {
			frame = ""
		}
		e.mu.Unlock()
		if _, err := fmt.Fprintf(w, "data: %s\n\n", frame); err != nil {
			return
		}
		if err := http.NewResponseController(w).Flush(); err != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-changed:
		case <-keepalive.C:
		}
	}
}

func (e *emulatorDisplay) Close() error {
	return e.server.Close()
}
