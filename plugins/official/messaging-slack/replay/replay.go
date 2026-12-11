// Package replay serves recorded, redacted Slack Web API exchanges to the messaging-slack provider, so the unit tests, the
// conformance kit and the host-level acceptance need no network and no token (ADR 0015, replay mode).
//
// A cassette is a list of HTTP exchanges: method, path, query, request body (optional), status and JSON answer. A request body of
// an exchange matches a sent body that holds every member it names with the same value (a subset), so an exchange names what
// identifies the request (the channel, the thread, the key hash of the metadata) and not every flag. A conversation is stateful (a
// post changes what the next read answers), so an exchange may also carry a precondition on and a change of a small state: "given"
// says which values the named variables must hold for the exchange to answer, "then" sets them afterwards. A variable that was
// never set holds its value in the cassette's "initial" map, or the empty string. Of the exchanges that match a request, the one
// with the most "given" entries answers; a request with no matching exchange fails closed (ErrNoRecording), so a replay never
// invents an answer and never reaches the network.
package replay

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"

	"github.com/numinance/numinance-spec/plugins/official/internal/ghprovider"
)

// Host is the host every request of a cassette names: the Slack Web API.
const Host = "slack.com"

//go:embed testdata/slack.json
var embedded []byte

const maxRequestBytes = 1 << 20

// Interaction is one recorded HTTP exchange. It holds no header: the provider sets none that authenticates in a replay, and a
// recording never carries one.
type Interaction struct {
	Method string `json:"method"`
	// Path is the request path as sent, escaped.
	Path string `json:"path"`
	// Query is the raw query string as sent.
	Query string `json:"query,omitempty"`
	// Request is a JSON object whose members the sent body must hold; absent means any body matches.
	Request json.RawMessage   `json:"request,omitempty"`
	Given   map[string]string `json:"given,omitempty"`
	Then    map[string]string `json:"then,omitempty"`
	Status  int               `json:"status"`
	// Body is the JSON answer.
	Body json.RawMessage `json:"body,omitempty"`
}

// Cassette is a set of recorded exchanges.
type Cassette struct {
	// Redaction says how the recording was made safe to commit.
	Redaction    string            `json:"redaction"`
	Initial      map[string]string `json:"initial,omitempty"`
	Interactions []Interaction     `json:"interactions"`
}

// Parse reads a cassette, refusing one with an unknown field, a second JSON value, no redaction note or an exchange that is not
// complete.
func Parse(b []byte) (Cassette, error) {
	var c Cassette
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return Cassette{}, fmt.Errorf("cassette: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Cassette{}, errors.New("cassette: there is more than one JSON value in the file")
	}
	if c.Redaction == "" {
		return Cassette{}, errors.New("cassette: it does not say how it was redacted")
	}
	for i, in := range c.Interactions {
		if in.Method == "" || in.Path == "" || in.Status < 100 || in.Status > 599 {
			return Cassette{}, fmt.Errorf("cassette: interaction %d is not complete", i)
		}
		if len(in.Request) > 0 {
			var m map[string]any
			if err := json.Unmarshal(in.Request, &m); err != nil {
				return Cassette{}, fmt.Errorf("cassette: interaction %d: the request is not a JSON object: %w", i, err)
			}
		}
	}
	return c, nil
}

// ErrNoRecording is the error of a request that no recorded exchange answers.
var ErrNoRecording = errors.New("no recorded exchange answers this request")

// Replay is an http.RoundTripper over a cassette.
type Replay struct {
	mu    sync.Mutex
	c     Cassette
	want  []map[string]any
	state map[string]string
}

// New returns the transport over the exchanges of c.
func New(c Cassette) (*Replay, error) {
	r := &Replay{c: c, state: map[string]string{}}
	for i, in := range c.Interactions {
		var m map[string]any
		if len(in.Request) > 0 {
			if err := json.Unmarshal(in.Request, &m); err != nil {
				return nil, fmt.Errorf("cassette: interaction %d: %w", i, err)
			}
		}
		r.want = append(r.want, m)
	}
	return r, nil
}

// Transport returns the cassette transport over the embedded cassette, as the provider's transport in replay mode.
func Transport() (ghprovider.Transport, error) {
	c, err := Parse(embedded)
	if err != nil {
		return ghprovider.Transport{}, err
	}
	rt, err := New(c)
	if err != nil {
		return ghprovider.Transport{}, err
	}
	return ghprovider.Transport{RT: rt, Replay: true}, nil
}

// Embedded returns the embedded cassette, for a test that checks it.
func Embedded() []byte { return bytes.Clone(embedded) }

func (r *Replay) value(name string) string {
	if v, ok := r.state[name]; ok {
		return v
	}
	return r.c.Initial[name]
}

// subset reports whether got holds every member of want with an equal value, recursively for objects.
func subset(want, got any) bool {
	wm, ok := want.(map[string]any)
	if !ok {
		wb, _ := json.Marshal(want)
		gb, _ := json.Marshal(got)
		return bytes.Equal(wb, gb)
	}
	gm, ok := got.(map[string]any)
	if !ok {
		return false
	}
	for k, wv := range wm {
		gv, ok := gm[k]
		if !ok || !subset(wv, gv) {
			return false
		}
	}
	return true
}

// RoundTrip implements http.RoundTripper.
func (r *Replay) RoundTrip(req *http.Request) (*http.Response, error) {
	// A replay serves the Web API over https and carries no credential: a request with a header that authenticates, or for
	// another host, is not one the cassette recorded.
	if req.URL.Scheme != "https" || req.URL.Host != Host || req.URL.User != nil ||
		req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" || req.Header.Get(ghprovider.HandleHeader) != "" {
		return nil, ErrNoRecording
	}
	var sent any
	if req.Body != nil {
		body, err := io.ReadAll(io.LimitReader(req.Body, maxRequestBytes+1))
		_ = req.Body.Close()
		if err != nil || len(body) > maxRequestBytes {
			return nil, ErrNoRecording
		}
		if len(bytes.TrimSpace(body)) > 0 && json.Unmarshal(body, &sent) != nil {
			return nil, ErrNoRecording
		}
	}
	r.mu.Lock()
	best := -1
	for i, in := range r.c.Interactions {
		if in.Method != req.Method || in.Path != req.URL.EscapedPath() || in.Query != req.URL.RawQuery || (r.want[i] != nil && !subset(r.want[i], sent)) {
			continue
		}
		ok := true
		for name, want := range in.Given {
			ok = ok && r.value(name) == want
		}
		if ok && (best < 0 || len(in.Given) > len(r.c.Interactions[best].Given)) {
			best = i
		}
	}
	if best < 0 {
		r.mu.Unlock()
		return nil, ErrNoRecording
	}
	in := r.c.Interactions[best]
	for name, v := range in.Then {
		r.state[name] = v
	}
	r.mu.Unlock()
	h := http.Header{"Content-Type": {"application/json"}}
	if in.Status == http.StatusTooManyRequests {
		h.Set("Retry-After", strconv.Itoa(30))
	}
	return &http.Response{
		StatusCode: in.Status, Status: http.StatusText(in.Status), Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: h, Body: io.NopCloser(bytes.NewReader(in.Body)), ContentLength: int64(len(in.Body)), Request: req,
	}, nil
}
