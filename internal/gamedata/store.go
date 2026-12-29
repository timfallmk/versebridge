package gamedata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	// format changes whenever the cached shape does, so an old cache is rebuilt.
	format     = 1
	repo       = "StarCitizenWiki/scunpacked-data"
	checkEvery = 12 * time.Hour
	retryEvery = 5 * time.Minute
)

// Source names where the data comes from, for attribution.
const Source = "github.com/" + repo

// Store downloads the extract on first use, keeps a compact copy on disk and
// refreshes it when the source changes.
type Store struct {
	Dir     string // cache folder
	APIBase string // overridden in tests
	RawBase string
	HTTP    *http.Client

	mu      sync.Mutex
	data    *Data
	checked time.Time
	warning string
}

// NewStore returns a Store that caches in dir.
func NewStore(dir string) *Store {
	return &Store{Dir: dir, APIBase: "https://api.github.com", RawBase: "https://raw.githubusercontent.com",
		HTTP: &http.Client{Timeout: 5 * time.Minute}}
}

// DefaultDir is the per-user cache folder.
func DefaultDir() (string, error) {
	d, err := os.UserCacheDir()
	return filepath.Join(d, "versebridge"), err
}

func (s *Store) file() string { return filepath.Join(s.Dir, "gamedata.json") }

// Get returns the data and a warning when it may be out of date.
func (s *Store) Get(ctx context.Context) (*Data, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data == nil {
		if b, err := os.ReadFile(s.file()); err == nil {
			var d Data
			if json.Unmarshal(b, &d) == nil && d.Format == format && len(d.Ships) > 0 {
				s.data = &d
			}
		}
	}
	if s.data != nil && time.Since(s.checked) < checkEvery {
		return s.data, s.warning, nil
	}
	if err := s.refresh(ctx); err != nil {
		if s.data == nil {
			return nil, "", fmt.Errorf("could not download game data from %s: %w", Source, err)
		}
		// Keep working from the saved copy and try again soon.
		s.checked = time.Now().Add(retryEvery - checkEvery)
		s.warning = "Could not check for newer game data, so this is the saved copy."
		return s.data, s.warning, nil
	}
	s.checked, s.warning = time.Now(), ""
	if s.data.Commit == "" {
		s.checked = time.Now().Add(retryEvery - checkEvery)
		s.warning = "This is the newest game data, but its game version could not be looked up."
	}
	return s.data, s.warning, nil
}

var version = regexp.MustCompile(`\d+\.\d+\.\d+-[A-Z]+\.\d+`)

func (s *Store) refresh(ctx context.Context) error {
	var head struct {
		SHA    string `json:"sha"`
		Commit struct {
			Message string `json:"message"`
		} `json:"commit"`
	}
	err := s.get(ctx, s.APIBase+"/repos/"+repo+"/commits/master", func(r io.Reader) error { return json.NewDecoder(r).Decode(&head) })
	if err == nil && head.SHA == "" {
		err = errors.New("the source did not name a revision")
	}
	ref := head.SHA
	if err != nil {
		if s.data != nil {
			return err
		}
		// GitHub limits lookups per network address, which shared addresses use
		// up. The files themselves have no such limit, so a first run can still
		// work. The empty Commit makes the next check look the version up again.
		ref, head.SHA = "master", ""
	}
	if s.data != nil && s.data.Commit == head.SHA {
		return nil
	}
	d := &Data{Format: format, Commit: head.SHA, Version: version.FindString(head.Commit.Message)}
	if d.Version == "" {
		d.Version = "unknown"
	}
	// With a known revision, every file comes from the same one.
	base := s.RawBase + "/" + repo + "/" + ref + "/"
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i, load := range []func() error{
		func() error { return into(ctx, s, base+"ships.json", parseShips, &d.Ships) },
		func() error { return into(ctx, s, base+"ship-items.json", parseComponents, &d.Components) },
		func() error { return into(ctx, s, base+"blueprints.json", parseBlueprints, &d.Blueprints) },
		func() error { return into(ctx, s, base+"starmap.json", parseLocations, &d.Locations) },
	} {
		wg.Go(func() { errs[i] = load() })
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return err
	}
	s.data = d
	// A failed save only costs a download next time.
	_ = s.save(d)
	return nil
}

func into[T any](ctx context.Context, s *Store, url string, parse func(io.Reader) ([]T, error), out *[]T) error {
	return s.get(ctx, url, func(r io.Reader) error {
		v, err := parse(r)
		if err != nil {
			return fmt.Errorf("%s: %w", url[strings.LastIndex(url, "/")+1:], err)
		}
		if len(v) == 0 {
			return fmt.Errorf("%s: no usable entries", url[strings.LastIndex(url, "/")+1:])
		}
		*out = v
		return nil
	})
}

func (s *Store) get(ctx context.Context, url string, read func(io.Reader) error) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "versebridge")
	res, err := s.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", req.URL.Host, res.Status)
	}
	return read(res.Body)
}

func (s *Store) save(d *Data) error { return SaveJSON(s.file(), d) }

// SaveJSON writes v to path, creating the folder if needed.
func SaveJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// Write beside the target and rename, so a crash never leaves half a file.
	f, err := os.CreateTemp(dir, "*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
