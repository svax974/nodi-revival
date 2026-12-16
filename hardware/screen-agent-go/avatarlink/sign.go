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
func mac(secret []byte, millis int64, method, path string, body []byte) []byte {
	h := hmac.New(sha256.New, secret)
	h.Write([]byte(strconv.FormatInt(millis, 10) + "\n" + method + "\n" + path + "\n"))
	h.Write(body)
	return h.Sum(nil)
}

// Sign returns the lowercase hexadecimal X-Avatar-Signature value for a
// request sent at Unix second unix. It is what a client computes.
func Sign(secret []byte, millis int64, method, path string, body []byte) string {
	return hex.EncodeToString(mac(secret, millis, method, path, body))
}

// withinSkew reports whether unix (milliseconds) is at most MaxSkew from nowUnix. The
// bounds are computed from the box's own clock, so no peer-supplied value is
// ever subtracted (a hostile int64 cannot overflow the comparison).
func withinSkew(nowUnix, unix int64) bool {
	skew := MaxSkew.Milliseconds()
	return unix >= nowUnix-skew && unix <= nowUnix+skew
}

// verify reports whether the headers authenticate the request: a decimal Unix
// millisecond time within MaxSkew of now and a matching signature. Every check runs and the
// comparison is constant time, so a missing signature costs the same as a wrong one.
// On success it returns the request's replay key: the parsed time and the
// decoded signature, so spellings of the same pair ("+5" and "5", upper and
// lower case hex) cannot be told apart by a replaying peer.
func verify(secret []byte, now time.Time, stamp, signature, method, path string, body []byte) (replayKey, bool) {
	unix, err := strconv.ParseInt(stamp, 10, 64)
	timeOK := err == nil && withinSkew(now.UnixMilli(), unix)
	provided, err := hex.DecodeString(signature)
	if err != nil || len(provided) != sha256.Size {
		provided = make([]byte, sha256.Size)
		timeOK = false
	}
	macOK := hmac.Equal(mac(secret, unix, method, path, body), provided)
	if !macOK || !timeOK {
		return replayKey{}, false
	}
	key := replayKey{unix: unix}
	copy(key.signature[:], provided)
	return key, true
}
