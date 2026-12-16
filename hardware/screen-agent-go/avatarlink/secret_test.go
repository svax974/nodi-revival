package avatarlink

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckListen(t *testing.T) {
	for addr, ok := range map[string]bool{
		// private networks
		"127.0.0.1:8790": true, "192.168.1.20:8790": true, "[::1]:8790": true, "[fe80::1%en0]:8790": true,
		"10.0.0.5:8790": true, "172.16.0.1:8790": true, "172.31.255.254:8790": true,
		"100.64.0.1:8790": true, "100.100.100.100:8790": true, "100.127.255.254:8790": true,
		"[fd12:3456::1]:8790": true, "[fc00::1]:8790": true, "[fe80::1]:8790": true,
		"[::ffff:192.168.1.20]:8790": true, "[::ffff:127.0.0.1]:8790": true, "[::ffff:100.64.0.1]:8790": true,
		// public addresses
		"8.8.8.8:8790": false, "1.1.1.1:8790": false, "172.32.0.1:8790": false, "172.15.0.1:8790": false,
		"100.63.255.254:8790": false, "100.128.0.1:8790": false, "11.0.0.1:8790": false,
		"[2001:4860:4860::8888]:8790": false, "[2606:4700::1111]:8790": false,
		"[::ffff:8.8.8.8]:8790": false, "[::ffff:100.128.0.1]:8790": false, "[2001:db8::1%en0]:8790": false,
		// wildcards, names, malformed
		"0.0.0.0:8790": false, "[::]:8790": false, ":8790": false, "[::ffff:0.0.0.0]:8790": false,
		"[::%en0]:8790": false, "224.0.0.1:8790": false, "255.255.255.255:8790": false,
		"localhost:8790": false, "example.org:8790": false, "192.168.1.20": false, "192.168.1.20:0": false,
		"192.168.1.20:99999": false, "192.168.1.20:http": false, "": false,
	} {
		if err := CheckListen(addr); (err == nil) != ok {
			t.Errorf("%q: accepted=%v (%v), expected %v", addr, err == nil, err, ok)
		}
	}
}

func TestLoadSecret(t *testing.T) {
	dir := t.TempDir()
	write := func(content string, mode os.FileMode) string {
		path := filepath.Join(dir, "secret")
		_ = os.Remove(path)
		if err := os.WriteFile(path, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
		return path
	}
	var warnings []string
	warn := func(format string, args ...any) { warnings = append(warnings, format) }
	good := strings.Repeat("ab", 32)

	secret, err := LoadSecret(write(good+"\n", 0o600), warn)
	if err != nil || string(secret) != good || len(warnings) != 0 {
		t.Fatalf("good secret: %x %v %v", secret, err, warnings)
	}
	if secret, err = LoadSecret(write(strings.Repeat("cd", 48), 0o600), warn); err != nil || len(secret) != 96 {
		t.Fatalf("a longer secret must be accepted: %v", err)
	}
	if _, err = LoadSecret(write(good, 0o644), warn); err != nil || len(warnings) != 1 {
		t.Fatalf("a world-readable secret warns but works: %v %v", err, warnings)
	}
	for name, content := range map[string]string{
		"short": strings.Repeat("ab", 31), "empty": "", "not hex": strings.Repeat("zz", 32),
		"odd length": good + "a", "huge": strings.Repeat("ab", 4<<10),
	} {
		_, err := LoadSecret(write(content, 0o600), warn)
		if err == nil {
			t.Errorf("%s: accepted", name)
		} else if strings.Contains(err.Error(), "abab") || strings.Contains(err.Error(), "zz") {
			t.Errorf("%s: the error leaks the secret: %v", name, err)
		}
	}
	if _, err := LoadSecret(filepath.Join(dir, "absent"), warn); err == nil {
		t.Error("missing file accepted")
	}
	if _, err := LoadSecret("", warn); err == nil {
		t.Error("empty path accepted")
	}
}

func TestOpenRefusesBadConfigurationWithoutOpeningASocket(t *testing.T) {
	dir := t.TempDir()
	secretPath := filepath.Join(dir, "secret")
	if err := os.WriteFile(secretPath, []byte(strings.Repeat("ab", 32)), 0o600); err != nil {
		t.Fatal(err)
	}
	short := filepath.Join(dir, "short")
	if err := os.WriteFile(short, []byte("abcd"), 0o600); err != nil {
		t.Fatal(err)
	}
	updates := make(chan Update, 1)
	live := func() bool { return false }
	warn := func(string, ...any) {}
	for name, cfg := range map[string]Config{
		"wildcard host":  {Listen: "0.0.0.0:0", SecretPath: secretPath},
		"empty host":     {Listen: ":8790", SecretPath: secretPath},
		"short secret":   {Listen: "127.0.0.1:8790", SecretPath: short},
		"missing secret": {Listen: "127.0.0.1:8790", SecretPath: filepath.Join(dir, "absent")},
		"no secret path": {Listen: "127.0.0.1:8790"},
		"empty":          {},
	} {
		if server, err := Open(cfg, Info{}, live, updates, warn); err == nil {
			server.Close()
			t.Errorf("%s: link opened", name)
		}
	}
}

func TestOpenListensOnTheConfiguredAddress(t *testing.T) {
	dir := t.TempDir()
	secretPath := filepath.Join(dir, "secret")
	if err := os.WriteFile(secretPath, []byte(testSecretText), 0o600); err != nil {
		t.Fatal(err)
	}
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := probe.Addr().String()
	probe.Close()
	server, err := Open(Config{Listen: addr, SecretPath: secretPath}, Info{Avatar: "pole_position"},
		func() bool { return false }, make(chan Update, 1), func(string, ...any) {})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close() })
	if server.Addr() != addr {
		t.Fatalf("listening on %s, expected %s", server.Addr(), addr)
	}
	if _, err := Open(Config{Listen: addr, SecretPath: secretPath}, Info{}, nil, nil, func(string, ...any) {}); err == nil {
		t.Fatal("a second listener on the same address must fail")
	}
}
