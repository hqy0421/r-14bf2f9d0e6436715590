package journal

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"relayclock/internal/domain"
)

// SelectionVersion pins both the trial revision and the selections document
// a request was prepared from, so a stale request cannot overwrite a newer
// selection.
type SelectionVersion struct {
	Trial     uint64 `json:"trial"`
	Selection uint64 `json:"selection"`
}

// ReadReview returns the trial and its saved touch selections in one locked
// read so a replay never mixes snapshots.
func (s *Store) ReadReview(id string) (domain.Trial, domain.Selections, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	trial, err := s.read(id)
	if err != nil {
		return domain.Trial{}, domain.Selections{}, err
	}
	selections, err := s.readSelections(trial)
	return trial, selections, err
}

// UpdateSelections applies edit to the selections document of a trial after
// checking both versions, then validates and persists the result.
func (s *Store) UpdateSelections(id string, expected SelectionVersion, edit func(domain.Trial, *domain.Selections) error) (domain.Selections, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	trial, err := s.read(id)
	if err != nil {
		return domain.Selections{}, err
	}
	if expected.Trial != trial.Revision {
		return domain.Selections{}, fmt.Errorf("%w: expected trial %d, current %d", ErrConflict, expected.Trial, trial.Revision)
	}
	selections, err := s.readSelections(trial)
	if err != nil {
		return domain.Selections{}, err
	}
	if expected.Selection != selections.Version {
		return domain.Selections{}, fmt.Errorf("%w: expected selections %d, current %d", ErrConflict, expected.Selection, selections.Version)
	}
	if err := edit(trial, &selections); err != nil {
		return domain.Selections{}, err
	}
	if err := selections.Validate(trial); err != nil {
		return domain.Selections{}, fmt.Errorf("selection update is inconsistent: %v", err)
	}
	if err := s.writeSelections(selections); err != nil {
		return domain.Selections{}, err
	}
	return selections, nil
}

func (s *Store) selectionsPath(id string) string {
	return filepath.Join(s.dir, "selections", id+".json")
}

func (s *Store) readSelections(trial domain.Trial) (domain.Selections, error) {
	data, err := os.ReadFile(s.selectionsPath(trial.ID))
	if errors.Is(err, os.ErrNotExist) {
		return domain.NewSelections(trial), nil
	}
	if err != nil {
		return domain.Selections{}, err
	}
	var selections domain.Selections
	if err := json.Unmarshal(data, &selections); err != nil {
		return domain.Selections{}, fmt.Errorf("decode selections for %s: %w", trial.ID, err)
	}
	if err := selections.Validate(trial); err != nil {
		return domain.Selections{}, fmt.Errorf("stored selections are corrupt: %v", err)
	}
	return selections, nil
}

func (s *Store) writeSelections(selections domain.Selections) error {
	path := s.selectionsPath(selections.Trial)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return replaceJSON(path, selections)
}
