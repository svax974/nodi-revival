//go:build !linux

package main

import "fmt"

func readTouch(path string, rotation int, out chan<- Gesture, ready chan<- struct{}, done chan<- error) {
	done <- fmt.Errorf("touch requires Linux evdev")
}
