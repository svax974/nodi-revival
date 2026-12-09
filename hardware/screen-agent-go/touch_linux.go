//go:build linux

package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

type inputEvent struct {
	Time  syscall.Timeval
	Type  uint16
	Code  uint16
	Value int32
}
type absInfo struct{ Value, Min, Max, Fuzz, Flat, Resolution int32 }

const (
	evSyn      = 0
	evKey      = 1
	evAbs      = 3
	synReport  = 0
	synDropped = 3
	absX       = 0
	absY       = 1
	btnTouch   = 330
)

func axis(f *os.File, code uintptr) (absInfo, error) {
	var a absInfo
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), uintptr(0x80184540)+code, uintptr(unsafe.Pointer(&a)))
	if e != 0 {
		return a, e
	}
	if a.Max <= a.Min {
		return a, fmt.Errorf("invalid touch axis")
	}
	return a, nil
}
func readTouch(path string, rotation int, out chan<- Gesture, ready chan<- struct{}, done chan<- error) {
	f, err := os.Open(path)
	if err != nil {
		done <- err
		return
	}
	defer f.Close()
	ax, err := axis(f, absX)
	if err != nil {
		done <- err
		return
	}
	ay, err := axis(f, absY)
	if err != nil {
		done <- err
		return
	}
	// Do not enable sleep unless this device can report touch release as well.
	var keys [96]byte
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), uintptr(0x80004521|(len(keys)<<16)), uintptr(unsafe.Pointer(&keys[0])))
	if errno != 0 || keys[btnTouch/8]&(1<<(btnTouch%8)) == 0 {
		done <- fmt.Errorf("device does not support BTN_TOUCH")
		return
	}
	ready <- struct{}{}
	scale := func(v int32, a absInfo, max int) int {
		n := int(int64(v-a.Min) * int64(max) / int64(a.Max-a.Min))
		if n < 0 {
			return 0
		}
		if n > max {
			return max
		}
		return n
	}
	var x, y int32
	var x0, y0 int
	down, reportedDown, dropping := false, false, false
	for {
		var e inputEvent
		if err = binary.Read(f, binary.NativeEndian, &e); err != nil {
			done <- err
			return
		}
		if e.Type == evSyn && e.Code == synDropped {
			// A partial gesture can no longer be trusted as a button press.
			down, reportedDown, dropping = false, false, true
			out <- Gesture{Cancel: true}
			continue
		}
		if dropping {
			dropping = e.Type != evSyn || e.Code != synReport
			continue
		}
		if e.Type == evAbs {
			if e.Code == absX {
				x = e.Value
			}
			if e.Code == absY {
				y = e.Value
			}
		}
		if e.Type == evKey && e.Code == btnTouch {
			down = e.Value != 0
		}
		if e.Type != evSyn || e.Code != synReport {
			continue
		}
		px, py := scale(x, ax, 319), scale(y, ay, 239)
		if rotation == 180 {
			px = 319 - px
			py = 239 - py
		}
		if down && !reportedDown {
			x0, y0 = px, py
			out <- Gesture{Press: true}
		}
		if !down && reportedDown {
			out <- Gesture{X0: x0, Y0: y0, X1: px, Y1: py}
		}
		reportedDown = down
	}
}
