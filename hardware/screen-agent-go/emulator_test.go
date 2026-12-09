package main

import (
	"bufio"
	"image"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestEmulatorStreamsFramesAndReceivesGestures(t *testing.T) {
	gestures := make(chan Gesture, 1)
	emulator, err := openEmulator("127.0.0.1:0", gestures)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = emulator.Close() })
	origin := "http://" + emulator.server.Addr
	client := &http.Client{Timeout: 4 * time.Second}

	if err := emulator.Show(image.NewRGBA(image.Rect(0, 0, 320, 240))); err != nil {
		t.Fatal(err)
	}
	response, err := client.Get(origin + "/screen/frames")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	lines := bufio.NewScanner(response.Body)
	if !lines.Scan() || !strings.HasPrefix(lines.Text(), "data: iVBORw0KGgo") {
		t.Fatalf("expected a PNG frame, scanner error: %v", lines.Err())
	}
	if err := emulator.Backlight(false); err != nil {
		t.Fatal(err)
	}
	if !lines.Scan() || lines.Text() != "" || !lines.Scan() || lines.Text() != "data: " {
		t.Fatalf("expected blank frame after sleep, scanner error: %v", lines.Err())
	}

	for _, step := range []struct {
		origin string
		body   string
		status int
	}{
		{"http://example.test", `{"Press":true}`, http.StatusForbidden},
		{origin, "null", http.StatusBadRequest},
		{origin, `{"X0":-1}`, http.StatusBadRequest},
		{origin, `{"X0":270,"Y0":120,"X1":40,"Y1":121}`, http.StatusNoContent},
	} {
		req, err := http.NewRequest(http.MethodPost, origin+"/screen/gesture", strings.NewReader(step.body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", step.origin)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != step.status {
			t.Errorf("%s: status = %d, want %d", step.body, res.StatusCode, step.status)
		}
	}
	select {
	case got := <-gestures:
		if want := (Gesture{X0: 270, Y0: 120, X1: 40, Y1: 121}); got != want {
			t.Errorf("gesture = %+v, want %+v", got, want)
		}
	default:
		t.Fatal("gesture did not arrive")
	}
}
