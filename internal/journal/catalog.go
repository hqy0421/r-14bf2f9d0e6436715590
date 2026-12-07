package journal

import (
	"os"
	"sort"
	"strings"

	"relayclock/internal/domain"
)

type Catalog struct {
	IDs  []string `json:"trials"`
	Next string   `json:"next,omitempty"`
}

const CatalogSize = 40

func (s *Store) ListTrials(after string, limit int) (Catalog, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return Catalog{}, err
	}
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !strings.HasSuffix(name, ".json") {
			continue
		}
		id := strings.TrimSuffix(name, ".json")
		if domain.ValidID(id) && id > after {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	if limit <= 0 || limit > CatalogSize {
		limit = CatalogSize
	}
	result := Catalog{IDs: ids}
	if len(ids) > limit {
		result.IDs = ids[:limit]
		result.Next = ids[limit-1]
	}
	return result, nil
}
