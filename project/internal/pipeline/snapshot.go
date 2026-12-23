package pipeline

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"lookout/internal/analytics"
)

type snapKey struct {
	track int64
	typ   analytics.EventType
}

type snapshotter struct {
	dir   string
	every time.Duration
	last  map[snapKey]time.Time
}

func newSnapshotter(dir string, every time.Duration) *snapshotter {
	return &snapshotter{dir: dir, every: every, last: map[snapKey]time.Time{}}
}

func (s *snapshotter) wants(e analytics.Event) bool {
	if s.dir == "" || e.Type == analytics.ZoneExit {
		return false
	}
	for k, t := range s.last {
		if e.Time.Sub(t) >= s.every {
			delete(s.last, k)
		}
	}
	_, recent := s.last[snapKey{e.TrackID, e.Type}]
	return !recent
}

func (s *snapshotter) save(e analytics.Event, jpeg []byte) (string, error) {
	if len(jpeg) == 0 {
		return "", fmt.Errorf("порожній кадр")
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(s.dir, fmt.Sprintf("%d.jpg", e.ID))
	if err := os.WriteFile(path, jpeg, 0o600); err != nil {
		return "", err
	}
	s.last[snapKey{e.TrackID, e.Type}] = e.Time
	return path, nil
}
