package avatarlink

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

const (
	// MinSecretBytes is the shortest accepted secret (docs/AVATAR_LINK.md, section 2).
	MinSecretBytes = 32
	maxSecretFile  = 4 << 10
)

// LoadSecret reads the shared secret: hexadecimal text (openssl rand -hex 32)
// of at least 2*MinSecretBytes characters. The HMAC key is that text, trimmed
// of surrounding whitespace, as UTF-8 bytes (not its decoded value), exactly as
// the app signs. Errors never include any part of the file content.
func LoadSecret(path string, warn func(format string, args ...any)) ([]byte, error) {
	if path == "" {
		return nil, errors.New("secretPath is empty")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("secret file unreadable: %w", err)
	}
	defer file.Close()
	if info, err := file.Stat(); err == nil && info.Mode().Perm()&0o077 != 0 {
		warn("avatar link: %s is readable by other users, restrict it to mode 0600", path)
	}
	raw, err := io.ReadAll(io.LimitReader(file, maxSecretFile+1))
	if err != nil {
		return nil, fmt.Errorf("secret file unreadable: %w", err)
	}
	text := strings.TrimSpace(string(raw))
	if len(raw) > maxSecretFile {
		return nil, errors.New("secret file is too large")
	}
	decoded, err := hex.DecodeString(text)
	switch {
	case err != nil:
		return nil, errors.New("secret is not hexadecimal text")
	case len(decoded) < MinSecretBytes:
		return nil, fmt.Errorf("secret is shorter than %d bytes (%d hexadecimal characters)", MinSecretBytes, 2*MinSecretBytes)
	}
	return []byte(text), nil
}

// cgnat is 100.64.0.0/10, the shared address space VPNs such as Tailscale use.
var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// CheckListen validates the listening address: an explicit IP literal and a
// port, on a private network. Accepted after Unmap: loopback, RFC 1918 or
// unique-local (IsPrivate), link-local unicast and 100.64.0.0/10. A wildcard
// (0.0.0.0, ::, empty host), a host name and any public address are refused
// (docs/AVATAR_LINK.md, section 1).
func CheckListen(listen string) error {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return fmt.Errorf("listen %q is not host:port", listen)
	}
	if host == "" {
		return errors.New("listen needs an explicit host, the empty (wildcard) host is refused")
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return fmt.Errorf("listen host %q must be an IP address", host)
	}
	addr = addr.Unmap()
	if addr.IsUnspecified() {
		return fmt.Errorf("listen host %q is a wildcard address, refused", host)
	}
	if !isPrivateNetwork(addr) {
		return fmt.Errorf("listen host %q is not on a private network (loopback, private, link-local or 100.64.0.0/10), refused", host)
	}
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		return fmt.Errorf("listen port %q must be 1 to 65535", port)
	}
	return nil
}

// isPrivateNetwork reports whether an unmapped address is never routed on the
// public Internet. A zone ("fe80::1%en0") does not change the class.
func isPrivateNetwork(addr netip.Addr) bool {
	addr = addr.WithZone("")
	return addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || cgnat.Contains(addr)
}
