package journal

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"relayclock/internal/domain"
)

func (s *Store) ReadWorkshop(id string) (domain.Trial, domain.Inspection, domain.Selections, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	trial, err := s.read(id)
	if err != nil {
		return domain.Trial{}, domain.Inspection{}, domain.Selections{}, err
	}
	inspection, err := s.readInspection(trial)
	if err != nil {
		return domain.Trial{}, domain.Inspection{}, domain.Selections{}, err
	}
	selections, err := s.readSelections(trial)
	return trial, inspection, selections, err
}

type WorkshopVersion struct {
	Trial      uint64 `json:"trial"`
	Inspection uint64 `json:"inspection"`
}

func (s *Store) RecordFinding(id string, expected WorkshopVersion, input domain.FindingInput) (domain.Inspection, error) {
	return s.updateInspection(id, expected, func(trial domain.Trial, current *domain.Inspection) error {
		return current.Add(trial, input, time.Now())
	})
}

func (s *Store) ResolveFinding(id string, expected WorkshopVersion, number uint64, resolution string) (domain.Inspection, error) {
	return s.updateInspection(id, expected, func(trial domain.Trial, current *domain.Inspection) error {
		return current.Resolve(trial, number, resolution, time.Now())
	})
}

func (s *Store) inspectionPath(id string) string {
	return filepath.Join(s.dir, "inspections", id+".json")
}

func (s *Store) readInspection(trial domain.Trial) (domain.Inspection, error) {
	data, err := os.ReadFile(s.inspectionPath(trial.ID))
	if errors.Is(err, os.ErrNotExist) {
		return domain.NewInspection(trial), nil
	}
	if err != nil {
		return domain.Inspection{}, err
	}
	var inspection domain.Inspection
	if err := json.Unmarshal(data, &inspection); err != nil {
		return domain.Inspection{}, fmt.Errorf("decode inspection for %s: %w", trial.ID, err)
	}
	if err := inspection.Validate(trial); err != nil {
		return domain.Inspection{}, fmt.Errorf("stored inspection is corrupt: %v", err)
	}
	return inspection, nil
}

func (s *Store) updateInspection(id string, expected WorkshopVersion, edit func(domain.Trial, *domain.Inspection) error) (domain.Inspection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	trial, err := s.read(id)
	if err != nil {
		return domain.Inspection{}, err
	}
	if expected.Trial != trial.Revision {
		return domain.Inspection{}, fmt.Errorf("%w: expected trial %d, current %d", ErrConflict, expected.Trial, trial.Revision)
	}
	inspection, err := s.readInspection(trial)
	if err != nil {
		return domain.Inspection{}, err
	}
	if expected.Inspection != inspection.Version {
		return domain.Inspection{}, fmt.Errorf("%w: expected inspection %d, current %d", ErrConflict, expected.Inspection, inspection.Version)
	}
	if err := edit(trial, &inspection); err != nil {
		return domain.Inspection{}, err
	}
	if err := s.writeInspection(inspection); err != nil {
		return domain.Inspection{}, err
	}
	return inspection, nil
}

func (s *Store) writeInspection(inspection domain.Inspection) error {
	path := s.inspectionPath(inspection.Trial)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return replaceJSON(path, inspection)
}
