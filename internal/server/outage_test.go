package server_test

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
)

// outage wraps a source's HTTP client to remember whether the source was down,
// so that a failed check can tell an outage from a change in the data.
type outage struct {
	next http.RoundTripper
	mu   sync.Mutex
	seen string
}

func watch(c *http.Client) *outage {
	o := &outage{next: c.Transport}
	if o.next == nil {
		o.next = http.DefaultTransport
	}
	c.Transport = o
	return o
}

func (o *outage) RoundTrip(r *http.Request) (*http.Response, error) {
	res, err := o.next.RoundTrip(r)
	seen := ""
	switch {
	case err != nil:
		seen = fmt.Sprintf("%s could not be reached: %v", r.URL.Host, err)
	case down(res):
		seen = fmt.Sprintf("%s answered %s", r.URL.Host, res.Status)
	}
	if seen != "" {
		o.mu.Lock()
		o.seen = seen
		o.mu.Unlock()
	}
	return res, err
}

func (o *outage) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.seen
}

// down reports an answer that means trouble at the source, not a wrong request.
func down(r *http.Response) bool {
	// The Star Citizen Wiki API answers a wrong address in JSON. A plain-text
	// 404 comes from the server in front of it, when the API itself is down.
	wiki := r.StatusCode == http.StatusNotFound && r.Request.URL.Host == "api.star-citizen.wiki" &&
		strings.HasPrefix(r.Header.Get("Content-Type"), "text/plain")
	return wiki || r.StatusCode == http.StatusTooManyRequests || r.StatusCode >= 500
}

// check stops a test whose download failed. An outage only leaves a warning on
// the run, except in the weekly run, so that a source that never comes back is
// still noticed.
func (o *outage) check(t *testing.T, err error, warning string) {
	t.Helper()
	if err == nil && warning == "" {
		return
	}
	if seen := o.String(); seen != "" && os.Getenv("VERSEBRIDGE_FAIL_ON_OUTAGE") != "true" {
		fmt.Printf("\n::warning title=Data source down::%s was not checked. %s\n", t.Name(), strings.ReplaceAll(seen, "\n", " "))
		t.Skip(seen)
	}
	t.Fatal(err, warning)
}

type answer func(*http.Request) (*http.Response, error)

func (a answer) RoundTrip(r *http.Request) (*http.Response, error) { return a(r) }

func TestOutage(t *testing.T) {
	reply := func(code int, kind string) answer {
		return func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: code, Status: http.StatusText(code), Request: r,
				Header: http.Header{"Content-Type": {kind}}, Body: io.NopCloser(strings.NewReader(""))}, nil
		}
	}
	const wiki, other = "https://api.star-citizen.wiki/api/missions", "https://example.test/list"
	for name, c := range map[string]struct {
		url  string
		next answer
		want bool
	}{
		"fine":                 {wiki, reply(200, "application/json"), false},
		"wiki down":            {wiki, reply(404, "text/plain; charset=utf-8"), true},
		"wiki address is gone": {wiki, reply(404, "application/json"), false},
		"other address gone":   {other, reply(404, "text/plain; charset=utf-8"), false},
		"refused":              {other, reply(403, "text/plain"), false},
		"limited":              {other, reply(429, "text/plain"), true},
		"server error":         {other, reply(503, "text/html"), true},
		"unreachable":          {other, func(*http.Request) (*http.Response, error) { return nil, errors.New("no route") }, true},
	} {
		t.Run(name, func(t *testing.T) {
			o := watch(&http.Client{})
			o.next = c.next
			res, err := o.RoundTrip(httptest.NewRequest(http.MethodGet, c.url, nil))
			if err == nil {
				res.Body.Close()
			}
			if got := o.String() != ""; got != c.want {
				t.Errorf("counted as an outage: %v, want %v", got, c.want)
			}
		})
	}
}
