package avatarlink

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"time"
)

// Header names and the clock window of the signature (docs/AVATAR_LINK.md, section 3).
const (
	HeaderTime      = "X-Avatar-Time"
	HeaderSignature = "X-Avatar-Signature"
	MaxSkew         = 30 * time.Second
)

// mac is HMAC-SHA256(secret, time + "\n" + METHOD + "\n" + path + "\n" + body).
func mac(secret []byte, unix int64, method, path string, body []byte) []byte {
	h := hmac.New(sha256.New, secret)
	h.Write([]byte(strconv.FormatInt(unix, 10) + "\n" + method + "\n" + path + "\n"))
	h.Write(body)
	return h.Sum(nil)
}

// Sign returns the lowercase hexadecimal X-Avatar-Signature value for a
// request sent at Unix second unix. It is what a client computes.
func Sign(secret []byte, unix int64, method, path string, body []byte) string {
	return hex.EncodeToString(mac(secret, unix, method, path, body))
}

// verify reports whether the headers authenticate the request: a decimal Unix
// time within MaxSkew of now and a matching signature. Every check runs and the
// comparison is constant time, so a missing signature costs the same as a wrong one.
func verify(secret []byte, now time.Time, stamp, signature, method, path string, body []byte) bool {
	unix, err := strconv.ParseInt(stamp, 10, 64)
	timeOK := err == nil && time.Duration(abs64(now.Unix()-unix))*time.Second <= MaxSkew
	provided, err := hex.DecodeString(signature)
	if err != nil || len(provided) != sha256.Size {
		provided = make([]byte, sha256.Size)
		timeOK = false
	}
	macOK := hmac.Equal(mac(secret, unix, method, path, body), provided)
	return macOK && timeOK
}

func abs64(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}
