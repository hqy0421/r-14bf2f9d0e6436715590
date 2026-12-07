package exchange

import (
	"sort"

	"relayclock/internal/clock"
	"relayclock/internal/domain"
)

type Pick struct {
	Status     string          `json:"status"`
	Signal     string          `json:"signal,omitempty"`
	Candidates []string        `json:"candidates,omitempty"`
	Selection  *SelectionState `json:"selection,omitempty"`
}

type Boundary struct {
	Lane   string        `json:"lane"`
	Leg    int           `json:"leg"`
	Window domain.Window `json:"window"`
	Touch  Pick          `json:"touch"`
	Leave  *Pick         `json:"leave,omitempty"`
}

type Replay struct {
	Trial        string              `json:"trial"`
	Revision     uint64              `json:"revision"`
	Observations []clock.Observation `json:"observations"`
	Start        Pick                `json:"start"`
	Boundaries   []Boundary          `json:"boundaries"`
}

func Build(t domain.Trial, selections domain.Selections) Replay {
	r := Replay{
		Trial: t.ID, Revision: t.Revision,
		Observations: make([]clock.Observation, 0, len(t.Signals)),
	}
	mapper := clock.New(t)
	for _, signal := range t.Signals {
		r.Observations = append(r.Observations, mapper.Project(signal))
	}
	sort.Slice(r.Observations, func(i, j int) bool {
		return r.Observations[i].Signal.ID < r.Observations[j].Signal.ID
	})
	var starts []clock.Observation
	byLane := make(map[string][]clock.Observation)
	bySignal := make(map[string]clock.Observation, len(r.Observations))
	for _, o := range r.Observations {
		bySignal[o.Signal.ID] = o
		if o.Signal.Kind == domain.Start && o.Time != nil {
			starts = append(starts, o)
		} else if o.Time != nil {
			byLane[o.Signal.Lane] = append(byLane[o.Signal.Lane], o)
		}
	}
	r.Start = pick(starts, nil)
	for _, lane := range t.Lanes {
		for i, w := range lane.Windows {
			touches, leaves := candidates(byLane[lane.ID], w)
			b := Boundary{Lane: lane.ID, Leg: i + 1, Window: w, Touch: pick(touches, &w)}
			if sel, ok := selections.Find(lane.ID, i+1); ok {
				b.Touch = applySelection(b.Touch, sel, touches, w, bySignal)
			}
			if i < len(lane.Windows)-1 {
				outgoing := pick(leaves, &w)
				b.Leave = &outgoing
			}
			r.Boundaries = append(r.Boundaries, b)
		}
	}
	return r
}

func candidates(observations []clock.Observation, window domain.Window) (touches, leaves []clock.Observation) {
	for _, o := range observations {
		// An observation interval is closed; a planning window is half-open.
		if o.Time.Hi < window.From || o.Time.Lo >= window.To {
			continue
		}
		if o.Signal.Kind == domain.Touch {
			touches = append(touches, o)
		} else if o.Signal.Kind == domain.Leave {
			leaves = append(leaves, o)
		}
	}
	return touches, leaves
}

func pick(observations []clock.Observation, window *domain.Window) Pick {
	if len(observations) == 0 {
		return Pick{Status: "missing"}
	}
	p := Pick{Status: "ambiguous"}
	for _, o := range observations {
		p.Candidates = append(p.Candidates, o.Signal.ID)
	}
	if len(observations) == 1 {
		only := observations[0]
		if window == nil || (only.Time.Lo >= window.From && only.Time.Hi < window.To) {
			p.Status = "observed"
			p.Signal = only.Signal.ID
		}
	}
	return p
}
