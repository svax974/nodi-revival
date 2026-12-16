package avatarlink

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync/atomic"
	"time"

	"nodi/screen-agent-go/avatar"
)

// Protocol constants (docs/AVATAR_LINK.md, section 2).
const (
	MaxBodyBytes = 512
	PathState    = "/avatar/state"
	PathInfo     = "/avatar/info"
	version      = 1
)

// Update is one valid message. A nil field was absent from the message and
// keeps its last value.
type Update struct {
	State  *avatar.State
	Mood   *avatar.Mood
	Viseme *avatar.Viseme
}

// Info describes the avatar answered by GET /avatar/info.
type Info struct {
	Avatar      string
	Expressions []string
}

// Handler authenticates and validates requests, then hands updates to the
// agent's event loop. It holds no avatar state.
type Handler struct {
	secret  []byte
	info    atomic.Pointer[Info]
	live    func() bool
	updates chan<- Update
	now     func() time.Time
	limiter *limiter
	replay  *replayGuard
}

// NewHandler builds the handler. live reports whether the avatar is currently
// driven by the link; updates receives accepted messages and is never closed
// by the handler. A full channel answers 429 instead of blocking a request.
func NewHandler(secret []byte, info Info, live func() bool, updates chan<- Update) *Handler {
	h := &Handler{secret: secret, live: live, updates: updates, now: time.Now}
	h.SetInfo(info)
	h.limiter = newLimiter(h.now())
	h.replay = newReplayGuard()
	return h
}

// SetInfo replaces the avatar described by GET /avatar/info, for an agent that
// switches pack while running. It is safe to call while requests are served.
func (h *Handler) SetInfo(info Info) {
	if info.Expressions == nil {
		info.Expressions = []string{}
	}
	h.info.Store(&info)
}

// ServeHTTP answers 401 with no body and no detail on any authentication
// failure (including a replayed message), whatever the method and path. Only an authenticated request learns
// anything else. The body size is checked first: it reveals only the public limit.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBodyBytes))
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		empty(w, http.StatusRequestEntityTooLarge)
		return
	case err != nil:
		empty(w, http.StatusBadRequest)
		return
	}
	now := h.now()
	key, ok := verify(h.secret, now, r.Header.Get(HeaderTime), r.Header.Get(HeaderSignature), r.Method, r.URL.Path, body)
	// A replay is refused before the rate limit so a captured message cannot
	// drain the shared bucket: only first-seen authenticated requests count.
	if !ok || !h.replay.admit(key, now) {
		empty(w, http.StatusUnauthorized)
		return
	}
	if !h.limiter.allow(now) {
		// Nothing was processed and no token spent: the client may resend
		// the very same message.
		h.replay.forget(key)
		empty(w, http.StatusTooManyRequests)
		return
	}
	switch {
	case r.Method == http.MethodPost && r.URL.Path == PathState:
		h.state(w, body)
	case r.Method == http.MethodGet && r.URL.Path == PathInfo:
		h.infoResponse(w)
	case r.URL.Path == PathState || r.URL.Path == PathInfo:
		empty(w, http.StatusMethodNotAllowed)
	default:
		empty(w, http.StatusNotFound)
	}
}

func (h *Handler) state(w http.ResponseWriter, body []byte) {
	update, ok := parseUpdate(body)
	if !ok {
		empty(w, http.StatusBadRequest)
		return
	}
	select {
	case h.updates <- update:
		empty(w, http.StatusNoContent)
	default:
		empty(w, http.StatusTooManyRequests)
	}
}

func (h *Handler) infoResponse(w http.ResponseWriter) {
	info := h.info.Load()
	reply, _ := json.Marshal(struct {
		V           int      `json:"v"`
		Avatar      string   `json:"avatar"`
		Expressions []string `json:"expressions"`
		Live        bool     `json:"live"`
	}{version, info.Avatar, info.Expressions, h.live()})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(reply)
}

// empty answers with a status and no body.
func empty(w http.ResponseWriter, status int) {
	w.Header().Set("Content-Length", "0")
	w.WriteHeader(status)
}

// parseUpdate decodes a message strictly: one JSON object, no unknown field,
// no trailing data, v equal to 1, known state, mood and viseme names.
func parseUpdate(body []byte) (Update, bool) {
	var raw struct {
		V      *int    `json:"v"`
		State  *string `json:"state"`
		Mood   *string `json:"mood"`
		Viseme *string `json:"viseme"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if dec.Decode(&raw) != nil || dec.Decode(&struct{}{}) != io.EOF || raw.V == nil || *raw.V != version {
		return Update{}, false
	}
	var update Update
	if raw.State != nil {
		state, ok := avatar.ParseState(*raw.State)
		if !ok {
			return Update{}, false
		}
		update.State = &state
	}
	if raw.Mood != nil {
		mood, ok := avatar.ParseMood(*raw.Mood)
		if !ok {
			return Update{}, false
		}
		update.Mood = &mood
	}
	if raw.Viseme != nil {
		viseme, ok := avatar.ParseViseme(*raw.Viseme)
		if !ok {
			return Update{}, false
		}
		update.Viseme = &viseme
	}
	return update, true
}
