// Package gamedatatest serves a small made-up extract for tests.
package gamedatatest

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/timfallmk/versebridge/internal/gamedata"
)

// Source is a fake copy of the data repository.
type Source struct {
	SHA       atomic.Value
	Down      atomic.Bool
	Limited   atomic.Bool // refuse to name the newest revision
	Downloads atomic.Int32
	url       string
}

// New starts the source.
func New(t *testing.T) *Source {
	s := &Source{}
	s.SHA.Store("aaa")
	_, file, _, _ := runtime.Caller(0)
	dir := filepath.Join(filepath.Dir(file), "..", "testdata")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case s.Down.Load():
			http.Error(w, "down", http.StatusBadGateway)
		case s.Limited.Load() && strings.HasSuffix(r.URL.Path, "/commits/master"):
			http.Error(w, "limit", http.StatusForbidden)
		case strings.HasSuffix(r.URL.Path, "/commits/master"):
			fmt.Fprintf(w, `{"sha":%q,"commit":{"message":"5.0.0-LIVE.123"}}`, s.SHA.Load())
		case strings.Contains(r.URL.Path, "/"+s.SHA.Load().(string)+"/"), strings.Contains(r.URL.Path, "/master/"):
			s.Downloads.Add(1)
			http.ServeFile(w, r, filepath.Join(dir, filepath.Base(r.URL.Path)))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	s.url = srv.URL
	return s
}

// Store returns a Store that reads from the source and caches in dir.
func (s *Source) Store(dir string) *gamedata.Store {
	st := gamedata.NewStore(dir)
	st.APIBase, st.RawBase = s.url, s.url
	return st
}
