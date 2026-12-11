// Package replay is the transport of the replaying build of the ticketing-github provider: a small stateful stand-in for the
// issues API of one invented repository, so a host-level test can drive GetIssue and CommentOnIssue (whose idempotency marker
// depends on the host's key, so a fixed cassette cannot match it) without a network and without a token. It never opens a
// connection. Its repository and issues are invented and carry no customer, employer or vendor data.
package replay

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/numinance/numinance-spec/plugins/official/internal/ghprovider"
)

// Repository is the one repository of the replay.
const Repository = "acme/web"

// ReplayPluginID is the extension id of the replaying build.
const ReplayPluginID = "dev.numinance.ticketing-github-replay"

// world answers the issues API of Repository: issue 7 is open, with no comment yet.
type world struct {
	mu       sync.Mutex
	comments map[string][]map[string]any
	posted   int
}

// Transport returns the replay transport: no credential is asked for and no connection is made.
func Transport() ghprovider.Transport {
	return ghprovider.Transport{RT: &world{comments: map[string][]map[string]any{}}, Replay: true}
}

func respond(status int, v any) *http.Response {
	b, _ := json.Marshal(v)
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(string(b)))}
}

// RoundTrip implements http.RoundTripper.
func (w *world) RoundTrip(r *http.Request) (*http.Response, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	rest, ok := strings.CutPrefix(r.URL.Path, "/repos/"+Repository+"/issues/")
	if !ok {
		return respond(http.StatusNotFound, map[string]string{"message": "Not Found"}), nil
	}
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if parts[0] != "7" {
		return respond(http.StatusNotFound, map[string]string{"message": "Not Found"}), nil
	}
	switch {
	case len(parts) == 1 && r.Method == http.MethodGet:
		return respond(http.StatusOK, map[string]any{
			"number": 7, "title": "Checkout button misaligned", "body": "On mobile the button overlaps the footer.", "state": "open",
			"repository_url": ghprovider.BaseURL + "/repos/" + Repository, "labels": []map[string]any{{"name": "bug"}},
		}), nil
	case len(parts) == 2 && parts[1] == "comments" && r.Method == http.MethodGet:
		return respond(http.StatusOK, w.comments[parts[0]]), nil
	case len(parts) == 2 && parts[1] == "comments" && r.Method == http.MethodPost:
		var in map[string]string
		if err := json.NewDecoder(io.LimitReader(r.Body, ghprovider.MaxRequestBytes)).Decode(&in); err != nil {
			return respond(http.StatusBadRequest, map[string]string{"message": "bad"}), nil
		}
		w.posted++
		c := map[string]any{"id": 1000 + w.posted, "body": in["body"]}
		w.comments[parts[0]] = append(w.comments[parts[0]], c)
		return respond(http.StatusCreated, c), nil
	}
	return respond(http.StatusNotFound, map[string]string{"message": "Not Found"}), nil
}
