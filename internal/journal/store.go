package journal

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"

	"relayclock/internal/domain"
)

var (
	ErrExists   = errors.New("trial already exists")
	ErrConflict = errors.New("trial revision changed")
	ErrNotFound = errors.New("trial not found")
)

// One Store owns a directory. Writes replace the whole validated trial in a
// same-directory rename so readers never see a half-written trial.
type Store struct {
	dir string
	mu  sync.Mutex
}

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return &Store{dir: dir}, nil
}

func (s *Store) Create(t domain.Trial) (domain.Trial, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if t.Revision != 0 {
		return domain.Trial{}, fmt.Errorf("%w: revision is assigned by the server", domain.ErrInvalid)
	}
	if err := t.Validate(); err != nil {
		return domain.Trial{}, err
	}
	_, err := os.Stat(s.path(t.ID))
	if err == nil {
		return domain.Trial{}, ErrExists
	}
	if !errors.Is(err, os.ErrNotExist) {
		return domain.Trial{}, err
	}
	t.Revision = 1
	return t, s.write(t)
}

func (s *Store) Read(id string) (domain.Trial, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.read(id)
}

func (s *Store) AppendSignals(id string, rev uint64, signals []domain.Signal) (domain.Trial, error) {
	if len(signals) == 0 {
		return domain.Trial{}, fmt.Errorf("%w: empty signal batch", domain.ErrInvalid)
	}
	return s.update(id, rev, func(t *domain.Trial) {
		t.Signals = append(t.Signals, signals...)
	})
}

func (s *Store) SetMarks(id string, rev uint64, marks []domain.Mark) (domain.Trial, error) {
	return s.update(id, rev, func(t *domain.Trial) {
		t.Marks = marks
	})
}

func (s *Store) update(id string, rev uint64, edit func(*domain.Trial)) (domain.Trial, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	t, err := s.read(id)
	if err != nil {
		return domain.Trial{}, err
	}
	if t.Revision != rev {
		return domain.Trial{}, ErrConflict
	}
	if t.Revision == math.MaxUint64 {
		return domain.Trial{}, errors.New("trial revision exhausted")
	}
	edit(&t)
	if err := t.Validate(); err != nil {
		return domain.Trial{}, err
	}
	t.Revision++
	return t, s.write(t)
}

func (s *Store) path(id string) string {
	return filepath.Join(s.dir, id+".json")
}

func (s *Store) read(id string) (domain.Trial, error) {
	if !domain.ValidID(id) {
		return domain.Trial{}, fmt.Errorf("%w: bad trial id", domain.ErrInvalid)
	}
	raw, err := os.ReadFile(s.path(id))
	if errors.Is(err, os.ErrNotExist) {
		return domain.Trial{}, ErrNotFound
	}
	if err != nil {
		return domain.Trial{}, err
	}
	var t domain.Trial
	if err := json.Unmarshal(raw, &t); err != nil {
		return domain.Trial{}, fmt.Errorf("decode stored trial: %w", err)
	}
	if t.ID != id || t.Revision == 0 {
		return domain.Trial{}, errors.New("stored trial identity is inconsistent")
	}
	if err := t.Validate(); err != nil {
		return domain.Trial{}, fmt.Errorf("invalid stored trial: %v", err)
	}
	return t, nil
}

func (s *Store) write(t domain.Trial) error {
	return replaceJSON(s.path(t.ID), t)
}

func replaceJSON(dest string, payload any) error {
	f, err := os.CreateTemp(filepath.Dir(dest), ".record-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := json.NewEncoder(f).Encode(payload); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), dest)
}
