package main

import (
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/png"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

func fetch(client *http.Client, apiURL, fixture string) (Payload, error) {
	var payload Payload
	if fixture != "" {
		data, err := os.ReadFile(fixture)
		if err != nil {
			return payload, err
		}
		return payload, json.Unmarshal(data, &payload)
	}
	response, err := client.Get(apiURL)
	if err != nil {
		return payload, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return payload, fmt.Errorf("HTTP %d", response.StatusCode)
	}
	return payload, json.NewDecoder(response.Body).Decode(&payload)
}

// stableKey ignores generatedAt so an unchanged screen does not redraw the
// panel (and rewrite the SPI bus) on every poll.
func stableKey(payload Payload) [32]byte {
	payload.GeneratedAt = ""
	data, _ := json.Marshal(payload)
	return sha256.Sum256(data)
}

func savePNG(path string, img *image.RGBA) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return png.Encode(file, img)
}

func main() {
	configPath := flag.String("config", "config.example.json", "path to screen.json")
	fixture := flag.String("fixture", "", "read a JSON payload instead of the API")
	output := flag.String("output", "", "write a PNG instead of using the panel")
	once := flag.Bool("once", false, "render one frame and exit")
	flag.Parse()

	config, err := LoadConfig(*configPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	var display *Display
	if *output == "" {
		display, err = OpenDisplay(config)
		if err != nil {
			log.Fatalf("display: %v", err)
		}
		defer display.Close()
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	client := &http.Client{Timeout: 3 * time.Second}
	var imageBuffer *image.RGBA
	var lastKey [32]byte
	haveLast := false
	poll := time.Duration(config.PollSeconds) * time.Second

	for {
		payload, err := fetch(client, config.APIURL, *fixture)
		if err != nil {
			log.Printf("screen refresh failed: %v", err)
			if *once {
				os.Exit(1)
			}
			select {
			case <-stop:
				return
			case <-time.After(poll):
			}
			continue
		}

		key := stableKey(payload)
		if *output == "" && !*once && haveLast && key == lastKey {
			select {
			case <-stop:
				return
			case <-time.After(poll):
			}
			continue
		}

		imageBuffer = Render(payload, imageBuffer)
		if *output != "" {
			if err := savePNG(*output, imageBuffer); err != nil {
				log.Fatalf("png: %v", err)
			}
			return
		}
		if err := display.Show(imageBuffer); err != nil {
			log.Printf("display: %v", err)
			if *once {
				os.Exit(1)
			}
		}
		lastKey = key
		haveLast = true
		if *once {
			return
		}
		select {
		case <-stop:
			return
		case <-time.After(poll):
		}
	}
}
