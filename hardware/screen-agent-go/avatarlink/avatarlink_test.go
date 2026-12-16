package avatarlink

import (
	"bytes"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"nodi/screen-agent-go/avatar"
)

var (
	// The HMAC key is the secret file's trimmed text, not its decoded bytes.
	testSecretText = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
	testSecret     = []byte(testSecretText)
	testNow        = time.Unix(1765900000, 0)
)

// Cross-language vectors: the Dart client must reproduce these signatures.
// The key is the UTF-8 bytes of testSecretText (the 64 hex characters).
func TestSignatureVectors(t *testing.T) {
	for _, v := range []struct {
		unix         int64
		method, path string
		body         string
		want         string
	}{
		{1765900000123, "POST", "/avatar/state", `{"v":1,"state":"speaking","mood":"happy","viseme":"open"}`,
			"f5a0f65174d4d39f4e705dafe8097aae263bb84810152d0d4788615f3baa91b7"},
		{1765900000123, "GET", "/avatar/info", ``,
			"d2286b078989a71c96aa10bbc7a845bd7fa9128a4a32fcd8b8af629729c7e71d"},
	} {
		if got := Sign(testSecret, v.unix, v.method, v.path, []byte(v.body)); got != v.want {
			t.Errorf("%s %s: signature %s, expected %s", v.method, v.path, got, v.want)
		}
	}
}

// fixture is a handler with a recording channel and a controllable clock.
type fixture struct {
	handler *Handler
	updates chan Update
	now     time.Time
	live    bool
}

func newFixture() *fixture {
	f := &fixture{updates: make(chan Update, 64), now: testNow}
	f.handler = NewHandler(testSecret, Info{Avatar: "pole_position", Expressions: []string{"reference", "neutral"}},
		func() bool { return f.live }, f.updates)
	f.handler.now = func() time.Time { return f.now }
	f.handler.limiter = newLimiter(f.now)
	return f
}

func (f *fixture) signed(method, path, body string, unix int64) *http.Request {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set(HeaderTime, strconv.FormatInt(unix, 10))
	r.Header.Set(HeaderSignature, Sign(testSecret, unix, method, path, []byte(body)))
	return r
}

func (f *fixture) do(r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	return w
}

const goodBody = `{"v":1,"state":"speaking","mood":"happy","viseme":"open"}`

func TestAcceptedMessageReachesTheLoop(t *testing.T) {
	f := newFixture()
	w := f.do(f.signed("POST", PathState, goodBody, f.now.UnixMilli()))
	if w.Code != http.StatusNoContent || w.Body.Len() != 0 {
		t.Fatalf("status %d, body %q", w.Code, w.Body)
	}
	u := <-f.updates
	if u.State == nil || *u.State != avatar.StateSpeaking || *u.Mood != "happy" || *u.Viseme != avatar.Open {
		t.Fatalf("update %+v", u)
	}
	f.do(f.signed("POST", PathState, `{"v":1,"mood":"sad"}`, f.now.UnixMilli()))
	if u = <-f.updates; u.State != nil || u.Viseme != nil || *u.Mood != "sad" {
		t.Fatalf("absent fields must stay nil: %+v", u)
	}
}

func TestSignatureMatrix(t *testing.T) {
	now := testNow.UnixMilli()
	post := func(unix int64) *http.Request { f := newFixture(); return f.signed("POST", PathState, goodBody, unix) }
	for name, tc := range map[string]struct {
		build func() *http.Request
		want  int
	}{
		"valid":             {func() *http.Request { return post(now) }, 204},
		"skew of 30 s":      {func() *http.Request { return post(now - 30000) }, 204},
		"future of 30 s":    {func() *http.Request { return post(now + 30000) }, 204},
		"stale by 31 s":     {func() *http.Request { return post(now - 31000) }, 401},
		"future by 31 s":    {func() *http.Request { return post(now + 31000) }, 401},
		"ancient":           {func() *http.Request { return post(1) }, 401},
		"missing signature": {func() *http.Request { r := post(now); r.Header.Del(HeaderSignature); return r }, 401},
		"missing time":      {func() *http.Request { r := post(now); r.Header.Del(HeaderTime); return r }, 401},
		"no headers":        {func() *http.Request { return httptest.NewRequest("POST", PathState, strings.NewReader(goodBody)) }, 401},
		"empty signature":   {func() *http.Request { r := post(now); r.Header.Set(HeaderSignature, ""); return r }, 401},
		"non-hex signature": {func() *http.Request {
			r := post(now)
			r.Header.Set(HeaderSignature, strings.Repeat("zz", 32))
			return r
		}, 401},
		"short signature": {func() *http.Request { r := post(now); r.Header.Set(HeaderSignature, "abcd"); return r }, 401},
		"wrong signature": {func() *http.Request {
			r := post(now)
			r.Header.Set(HeaderSignature, strings.Repeat("00", 32))
			return r
		}, 401},
		"uppercase hex": {func() *http.Request {
			r := post(now)
			r.Header.Set(HeaderSignature, strings.ToUpper(r.Header.Get(HeaderSignature)))
			return r
		}, 204},
		"non-numeric time": {func() *http.Request { r := post(now); r.Header.Set(HeaderTime, "now"); return r }, 401},
		"time not signed":  {func() *http.Request { r := post(now); r.Header.Set(HeaderTime, strconv.FormatInt(now+1, 10)); return r }, 401},
		"tampered body": {func() *http.Request {
			r := post(now)
			r.Body = io.NopCloser(strings.NewReader(strings.Replace(goodBody, "happy", "angry", 1)))
			return r
		}, 401},
		"wrong method": {func() *http.Request {
			f := newFixture()
			r := f.signed("POST", PathInfo, "", now)
			r.Method = "GET"
			return r
		}, 401},
		"wrong path": {func() *http.Request {
			f := newFixture()
			r := f.signed("POST", PathState, goodBody, now)
			r.URL.Path = PathInfo
			return r
		}, 401},
		"signed for another": {func() *http.Request {
			f := newFixture()
			r := f.signed("POST", "/other", goodBody, now)
			r.URL.Path = PathState
			return r
		}, 401},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture()
			w := f.do(tc.build())
			if w.Code != tc.want {
				t.Fatalf("status %d, expected %d", w.Code, tc.want)
			}
			if tc.want == 401 && (w.Body.Len() != 0 || len(w.Header().Get("Content-Type")) != 0) {
				t.Fatalf("a 401 must carry no detail: %q %v", w.Body, w.Header())
			}
			if tc.want == 401 && len(f.updates) != 0 {
				t.Fatal("an unauthenticated message reached the loop")
			}
		})
	}
}

func TestWrongSecretIsRefused(t *testing.T) {
	f := newFixture()
	r := httptest.NewRequest("POST", PathState, strings.NewReader(goodBody))
	r.Header.Set(HeaderTime, strconv.FormatInt(f.now.UnixMilli(), 10))
	r.Header.Set(HeaderSignature, Sign(bytes.Repeat([]byte{7}, 32), f.now.UnixMilli(), "POST", PathState, []byte(goodBody)))
	if w := f.do(r); w.Code != 401 {
		t.Fatalf("status %d", w.Code)
	}
}

func TestValidationMatrix(t *testing.T) {
	for name, tc := range map[string]struct {
		body string
		want int
	}{
		"minimal":                    {`{"v":1}`, 204},
		"every state":                {`{"v":1,"state":"error"}`, 204},
		"neutral mood":               {`{"v":1,"mood":"neutral"}`, 204},
		"every field":                {goodBody, 204},
		"rest viseme":                {`{"v":1,"viseme":"rest"}`, 204},
		"missing v":                  {`{"state":"idle"}`, 400},
		"v is 2":                     {`{"v":2}`, 400},
		"v is 0":                     {`{"v":0}`, 400},
		"v is a string":              {`{"v":"1"}`, 400},
		"v is a float":               {`{"v":1.5}`, 400},
		"unknown field":              {`{"v":1,"text":"hello"}`, 400},
		"unknown state":              {`{"v":1,"state":"dancing"}`, 400},
		"state wrong case":           {`{"v":1,"state":"Speaking"}`, 400},
		"unknown mood":               {`{"v":1,"mood":"ecstatic"}`, 400},
		"unknown viseme":             {`{"v":1,"viseme":"ooh"}`, 400},
		"state wrong type":           {`{"v":1,"state":3}`, 400},
		"empty body":                 {``, 400},
		"not json":                   {`hello`, 400},
		"array":                      {`[{"v":1}]`, 400},
		"trailing data":              {`{"v":1} {"v":1}`, 400},
		"trailing garbage":           {`{"v":1}x`, 400},
		"truncated":                  {`{"v":1,`, 400},
		"state moods leak as viseme": {`{"v":1,"viseme":"happy"}`, 400},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture()
			if w := f.do(f.signed("POST", PathState, tc.body, f.now.UnixMilli())); w.Code != tc.want {
				t.Fatalf("status %d, expected %d", w.Code, tc.want)
			}
			if got := len(f.updates); (tc.want == 204) != (got == 1) {
				t.Fatalf("%d updates queued for status %d", got, tc.want)
			}
		})
	}
}

func TestBodyTooLarge(t *testing.T) {
	f := newFixture()
	body := `{"v":1,"state":"idle"}` + strings.Repeat(" ", MaxBodyBytes)
	if w := f.do(f.signed("POST", PathState, body, f.now.UnixMilli())); w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status %d", w.Code)
	}
	exact := `{"v":1}` + strings.Repeat(" ", MaxBodyBytes-len(`{"v":1}`))
	if w := f.do(f.signed("POST", PathState, exact, f.now.UnixMilli())); w.Code != http.StatusNoContent {
		t.Fatalf("a body of exactly %d bytes: status %d", MaxBodyBytes, w.Code)
	}
}

func TestRateLimit(t *testing.T) {
	f := newFixture()
	n := 0
	send := func() int { // each message differs (padding), so none is a replay
		n++
		return f.do(f.signed("POST", PathState, `{"v":1}`+strings.Repeat(" ", n), f.now.UnixMilli())).Code
	}
	for i := 0; i < RatePerSecond; i++ {
		if code := send(); code != 204 {
			t.Fatalf("message %d refused with %d", i+1, code)
		}
	}
	if code := send(); code != http.StatusTooManyRequests {
		t.Fatalf("message over the rate: %d", code)
	}
	f.now = f.now.Add(100 * time.Millisecond) // three tokens back
	for i := 0; i < 3; i++ {
		if code := send(); code != 204 {
			t.Fatalf("after refill, message %d: %d", i+1, code)
		}
	}
	if code := send(); code != http.StatusTooManyRequests {
		t.Fatalf("refill must be gradual: %d", code)
	}
	f.now = f.now.Add(10 * time.Second)
	if send() != 204 {
		t.Fatal("the bucket must refill")
	}
}

func TestUnauthenticatedFloodDoesNotConsumeTheQuota(t *testing.T) {
	f := newFixture()
	for i := 0; i < 5*RatePerSecond; i++ {
		f.do(httptest.NewRequest("POST", PathState, strings.NewReader(goodBody)))
		bad := f.signed("POST", PathState, goodBody, f.now.UnixMilli())
		bad.Header.Set(HeaderSignature, strings.Repeat("00", 32))
		f.do(bad)
	}
	if w := f.do(f.signed("POST", PathState, goodBody, f.now.UnixMilli())); w.Code != 204 {
		t.Fatalf("status %d", w.Code)
	}
}

func TestReplayIsRefusedAndDoesNotDrainTheRateLimit(t *testing.T) {
	f := newFixture()
	captured := func() *http.Request { return f.signed("POST", PathState, goodBody, f.now.UnixMilli()) }
	if w := f.do(captured()); w.Code != 204 {
		t.Fatalf("first send: %d", w.Code)
	}
	for i := 0; i < 5*RatePerSecond; i++ {
		if w := f.do(captured()); w.Code != 401 || w.Body.Len() != 0 {
			t.Fatalf("replay %d: status %d, body %q", i+1, w.Code, w.Body)
		}
	}
	if len(f.updates) != 1 {
		t.Fatalf("%d updates queued, replays must not reach the loop", len(f.updates))
	}
	// The flood of replays left the bucket intact: RatePerSecond-1 fresh
	// messages (the first one already spent a token) still pass.
	for i := 1; i < RatePerSecond; i++ {
		if w := f.do(f.signed("POST", PathState, `{"v":1}`+strings.Repeat(" ", i), f.now.UnixMilli())); w.Code != 204 {
			t.Fatalf("fresh message %d: %d", i, w.Code)
		}
	}
}

func TestSameBodyWithANewTimeIsNotAReplay(t *testing.T) {
	f := newFixture()
	if w := f.do(f.signed("POST", PathState, goodBody, f.now.UnixMilli())); w.Code != 204 {
		t.Fatalf("first send: %d", w.Code)
	}
	if w := f.do(f.signed("POST", PathState, goodBody, f.now.UnixMilli())); w.Code != 401 {
		t.Fatalf("same second: %d", w.Code)
	}
	f.now = f.now.Add(time.Second)
	if w := f.do(f.signed("POST", PathState, goodBody, f.now.UnixMilli())); w.Code != 204 {
		t.Fatalf("a new time must be accepted: %d", w.Code)
	}
}

func TestReplayKeyIgnoresSpelling(t *testing.T) {
	f := newFixture()
	if w := f.do(f.signed("POST", PathState, goodBody, f.now.UnixMilli())); w.Code != 204 {
		t.Fatalf("first send: %d", w.Code)
	}
	upper := f.signed("POST", PathState, goodBody, f.now.UnixMilli())
	upper.Header.Set(HeaderSignature, strings.ToUpper(upper.Header.Get(HeaderSignature)))
	if w := f.do(upper); w.Code != 401 {
		t.Fatalf("uppercase signature replay: %d", w.Code)
	}
	plus := f.signed("POST", PathState, goodBody, f.now.UnixMilli())
	plus.Header.Set(HeaderTime, "+"+plus.Header.Get(HeaderTime))
	if w := f.do(plus); w.Code != 401 {
		t.Fatalf("explicit plus sign replay: %d", w.Code)
	}
}

func TestRateLimitedRequestMayBeResent(t *testing.T) {
	f := newFixture()
	for i := 0; i < RatePerSecond; i++ {
		f.do(f.signed("POST", PathState, `{"v":1}`+strings.Repeat(" ", i), f.now.UnixMilli()))
	}
	limited := func() *http.Request { return f.signed("POST", PathState, goodBody, f.now.UnixMilli()) }
	if w := f.do(limited()); w.Code != http.StatusTooManyRequests {
		t.Fatalf("over the rate: %d", w.Code)
	}
	f.now = f.now.Add(100 * time.Millisecond)
	if w := f.do(limited()); w.Code != 204 {
		t.Fatalf("resending a refused message once tokens are back: %d", w.Code)
	}
}

func TestFullChannelAnswers429(t *testing.T) {
	f := newFixture()
	f.handler.updates = make(chan Update)
	if w := f.do(f.signed("POST", PathState, goodBody, f.now.UnixMilli())); w.Code != http.StatusTooManyRequests {
		t.Fatalf("status %d", w.Code)
	}
}

func TestInfo(t *testing.T) {
	f := newFixture()
	w := f.do(f.signed("GET", PathInfo, "", f.now.UnixMilli()))
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("status %d, %v", w.Code, w.Header())
	}
	if got := w.Body.String(); got != `{"v":1,"avatar":"pole_position","expressions":["reference","neutral"],"live":false}` {
		t.Fatalf("body %s", got)
	}
	f.live = true
	f.now = f.now.Add(time.Second) // a new time: the same request would be a replay
	if got := f.do(f.signed("GET", PathInfo, "", f.now.UnixMilli())).Body.String(); !strings.HasSuffix(got, `"live":true}`) {
		t.Fatalf("body %s", got)
	}
	empty := NewHandler(testSecret, Info{Avatar: "x"}, func() bool { return false }, f.updates)
	empty.now = f.handler.now
	f.now = f.now.Add(time.Second)
	w = httptest.NewRecorder()
	empty.ServeHTTP(w, f.signed("GET", PathInfo, "", f.now.UnixMilli()))
	if !strings.Contains(w.Body.String(), `"expressions":[]`) {
		t.Fatalf("a nil expression list must serialise as []: %s", w.Body)
	}
}

func TestAuthenticatedRoutingErrors(t *testing.T) {
	f := newFixture()
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{"GET", PathState, 405}, {"POST", PathInfo, 405}, {"DELETE", PathState, 405},
		{"GET", "/", 404}, {"POST", "/avatar", 404},
	} {
		if w := f.do(f.signed(tc.method, tc.path, "", f.now.UnixMilli())); w.Code != tc.want || w.Body.Len() != 0 {
			t.Errorf("%s %s: status %d", tc.method, tc.path, w.Code)
		}
	}
}

func TestEndToEndOverLoopback(t *testing.T) {
	updates := make(chan Update, 4)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := Serve(listener, NewHandler(testSecret, Info{Avatar: "pole_position"}, func() bool { return true }, updates))
	t.Cleanup(func() { server.Close() })
	if server.Addr() != listener.Addr().String() {
		t.Fatalf("Addr %s", server.Addr())
	}
	send := func(method, path, body string) *http.Response {
		unix := time.Now().UnixMilli()
		req, _ := http.NewRequest(method, "http://"+server.Addr()+path, strings.NewReader(body))
		req.Header.Set(HeaderTime, strconv.FormatInt(unix, 10))
		req.Header.Set(HeaderSignature, Sign(testSecret, unix, method, path, []byte(body)))
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { res.Body.Close() })
		return res
	}
	if res := send("POST", PathState, goodBody); res.StatusCode != 204 {
		t.Fatalf("state: %d", res.StatusCode)
	}
	if u := <-updates; *u.State != avatar.StateSpeaking {
		t.Fatalf("update %+v", u)
	}
	res := send("GET", PathInfo, "")
	reply, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || !strings.Contains(string(reply), `"live":true`) {
		t.Fatalf("info: %d %s", res.StatusCode, reply)
	}
	unsigned, err := http.Post("http://"+server.Addr()+PathState, "application/json", strings.NewReader(goodBody))
	if err != nil {
		t.Fatal(err)
	}
	defer unsigned.Body.Close()
	if left, _ := io.ReadAll(unsigned.Body); unsigned.StatusCode != 401 || len(left) != 0 {
		t.Fatalf("unsigned: %d %q", unsigned.StatusCode, left)
	}
}
