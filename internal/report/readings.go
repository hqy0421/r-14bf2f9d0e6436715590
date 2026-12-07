package report

import (
	"encoding/csv"
	"io"
	"strconv"
	"strings"

	"relayclock/internal/clock"
	"relayclock/internal/domain"
	"relayclock/internal/exchange"
)

type ReadingFilter struct {
	Lane   string
	Source string
	Status string
	Search string
}

func (f ReadingFilter) Validate() bool {
	switch f.Status {
	case "", "mapped", "uncalibrated", "outside_calibration":
	default:
		return false
	}
	laneOK := f.Lane == "" || f.Lane == "-start" || domain.ValidID(f.Lane)
	sourceOK := f.Source == "" || domain.ValidID(f.Source)
	return laneOK && sourceOK && len(f.Search) <= 64
}

func (f ReadingFilter) includes(o clock.Observation, query string) bool {
	if f.Source != "" && o.Signal.Source != f.Source {
		return false
	}
	if f.Status != "" && o.Status != f.Status {
		return false
	}
	if f.Lane == "-start" {
		if o.Signal.Kind != domain.Start {
			return false
		}
	} else if f.Lane != "" && o.Signal.Lane != f.Lane {
		return false
	}
	return query == "" || strings.Contains(strings.ToLower(o.Signal.ID), query)
}

func WriteReadingsCSV(w io.Writer, replay exchange.Replay, filter ReadingFilter) error {
	out := csv.NewWriter(w)
	if err := out.Write([]string{
		"trial", "revision", "signal_id", "source", "lane", "event", "original_reading",
		"mapping", "lower_reference_ms", "upper_reference_ms", "mark_ids",
	}); err != nil {
		return err
	}
	query := strings.ToLower(strings.TrimSpace(filter.Search))
	for _, o := range replay.Observations {
		if !filter.includes(o, query) {
			continue
		}
		lower, upper := "", ""
		if o.Time != nil {
			lower, upper = intText(o.Time.Lo), intText(o.Time.Hi)
		}
		signal := o.Signal
		if err := out.Write([]string{
			replay.Trial, strconv.FormatUint(replay.Revision, 10), signal.ID, signal.Source, signal.Lane,
			string(signal.Kind), intText(signal.Raw), o.Status, lower, upper, strings.Join(o.Marks, " "),
		}); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}
