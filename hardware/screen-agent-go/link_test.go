package main

import (
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"nodi/screen-agent-go/avatar"
	"nodi/screen-agent-go/avatarlink"
)

const secretText = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

func writeSecret(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func freeAddr(t *testing.T) string {
	t.Helper()
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer probe.Close()
	return probe.Addr().String()
}

func TestAvatarLinkIsOffWithoutConfiguration(t *testing.T) {
	updates, stop, _ := startAvatarLink(defaultConfig(), avatar.Default(), func() bool { return false })
	defer stop()
	if updates != nil {
		t.Fatal("no avatarLink key must mean no socket and a nil channel")
	}
}

func TestAvatarLinkRefusedConfigurationKeepsTheAgentRunning(t *testing.T) {
	good := writeSecret(t, strings.Repeat("ab", 32))
	for name, link := range map[string]avatarlink.Config{
		"wildcard host": {Listen: "0.0.0.0:8790", SecretPath: good},
		"empty host":    {Listen: ":8790", SecretPath: good},
		"short secret":  {Listen: "127.0.0.1:8790", SecretPath: writeSecret(t, "abcd")},
		"no secret":     {Listen: "127.0.0.1:8790", SecretPath: filepath.Join(t.TempDir(), "absent")},
		"empty section": {},
	} {
		config := defaultConfig()
		config.AvatarLink = &link
		updates, stop, _ := startAvatarLink(config, avatar.Default(), func() bool { return false })
		stop()
		if updates != nil {
			t.Errorf("%s: the link must stay disabled", name)
		}
	}
}

func TestAvatarLinkDeliversSignedMessagesAndStops(t *testing.T) {
	addr := freeAddr(t)
	config := defaultConfig()
	config.AvatarLink = &avatarlink.Config{Listen: addr, SecretPath: writeSecret(t, secretText+"\n")}
	live := false
	updates, stop, _ := startAvatarLink(config, avatar.Default(), func() bool { return live })
	if updates == nil {
		t.Fatal("a valid configuration must open the link")
	}
	secret := []byte(secretText) // the HMAC key is the file's trimmed text
	send := func(method, path, body string) int {
		unix := time.Now().UnixMilli()
		req, _ := http.NewRequest(method, "http://"+addr+path, strings.NewReader(body))
		req.Header.Set(avatarlink.HeaderTime, strconv.FormatInt(unix, 10))
		req.Header.Set(avatarlink.HeaderSignature, avatarlink.Sign(secret, unix, method, path, []byte(body)))
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return -1
		}
		res.Body.Close()
		return res.StatusCode
	}
	if code := send("POST", avatarlink.PathState, `{"v":1,"state":"thinking"}`); code != 204 {
		t.Fatalf("status %d", code)
	}
	if u := <-updates; *u.State != avatar.StateThinking {
		t.Fatalf("update %+v", u)
	}
	stop()
	if code := send("GET", avatarlink.PathInfo, ""); code != -1 {
		t.Fatalf("the server must be closed after stop, got %d", code)
	}
}

func TestAvatarLinkInfoFollowsTheShownPack(t *testing.T) {
	addr := freeAddr(t)
	config := defaultConfig()
	config.AvatarLink = &avatarlink.Config{Listen: addr, SecretPath: writeSecret(t, secretText+"\n")}
	_, stop, usePack := startAvatarLink(config, avatar.Default(), func() bool { return false })
	defer stop()
	age := int64(0)
	info := func() string {
		age++ // the box refuses a repeated (time, signature) pair: each request gets its own second
		unix := time.Now().UnixMilli() - age*1000
		req, _ := http.NewRequest("GET", "http://"+addr+avatarlink.PathInfo, nil)
		req.Header.Set(avatarlink.HeaderTime, strconv.FormatInt(unix, 10))
		req.Header.Set(avatarlink.HeaderSignature, avatarlink.Sign([]byte(secretText), unix, "GET", avatarlink.PathInfo, nil))
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		return string(raw)
	}
	if first := info(); !strings.Contains(first, `"avatar":"pole_position"`) {
		t.Fatalf("initial info: %s", first)
	}
	usePack(loadNightDrive(t))
	if got := info(); !strings.Contains(got, `"avatar":"night_drive"`) || !strings.Contains(got, `"reference"`) {
		t.Fatalf("info after a switch: %s", got)
	}
}
