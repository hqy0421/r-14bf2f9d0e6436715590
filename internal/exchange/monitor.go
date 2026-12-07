package exchange

import (
	"sort"

	"relayclock/internal/domain"
)

type PickTally struct {
	Observed  int `json:"observed"`
	Missing   int `json:"missing"`
	Ambiguous int `json:"ambiguous"`
}

func (t *PickTally) collect(p Pick) {
	switch p.Status {
	case "observed", "selected":
		t.Observed++
	case "missing":
		t.Missing++
	case "ambiguous":
		t.Ambiguous++
	}
}

type LaneMonitor struct {
	Lane        string    `json:"lane"`
	Planned     int       `json:"planned"`
	Touches     PickTally `json:"touches"`
	Leaves      PickTally `json:"leaves"`
	SignalTotal int       `json:"signal_total"`
	MappedTotal int       `json:"mapped_total"`
	FirstWindow int64     `json:"first_window_start"`
	LastWindow  int64     `json:"last_window_end"`
}

func AssessLanes(trial domain.Trial, replay Replay) []LaneMonitor {
	reports := make([]LaneMonitor, 0, len(trial.Lanes))
	byID := make(map[string]int, len(trial.Lanes))
	for _, lane := range trial.Lanes {
		byID[lane.ID] = len(reports)
		row := LaneMonitor{Lane: lane.ID, Planned: len(lane.Windows)}
		if row.Planned > 0 {
			row.FirstWindow = lane.Windows[0].From
			row.LastWindow = lane.Windows[row.Planned-1].To
		}
		reports = append(reports, row)
	}
	for _, boundary := range replay.Boundaries {
		i, ok := byID[boundary.Lane]
		if !ok {
			continue
		}
		reports[i].Touches.collect(boundary.Touch)
		if boundary.Leave != nil {
			reports[i].Leaves.collect(*boundary.Leave)
		}
	}
	for _, observation := range replay.Observations {
		i, ok := byID[observation.Signal.Lane]
		if !ok {
			continue
		}
		reports[i].SignalTotal++
		if observation.Time != nil {
			reports[i].MappedTotal++
		}
	}

	sort.Slice(reports, func(i, j int) bool { return reports[i].Lane < reports[j].Lane })
	return reports
}
