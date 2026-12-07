package domain

import (
	"time"
)

// A TouchSelection pins one touch signal for a lane leg so splits use it
// instead of the automatic pairing. Selections are review data: they never
// change the stored trial, only how the replay reads it.
type TouchSelection struct {
	Lane          string    `json:"lane"`
	Leg           int       `json:"leg"`
	Signal        string    `json:"signal"`
	RecordedAt    time.Time `json:"recorded_at"`
	TrialRevision uint64    `json:"trial_revision"`
}

// Selections is the versioned review document holding every saved touch
// selection of a trial. Version grows on each change so a stale request
// cannot overwrite a newer selection.
type Selections struct {
	Schema     int              `json:"schema"`
	Trial      string           `json:"trial"`
	Version    uint64           `json:"version"`
	Selections []TouchSelection `json:"selections"`
}

const SelectionSchema = 1

// MaxSelections covers the largest possible plan: 32 lanes of 16 windows.
const MaxSelections = 512

func NewSelections(t Trial) Selections {
	return Selections{
		Schema:     SelectionSchema,
		Trial:      t.ID,
		Selections: make([]TouchSelection, 0),
	}
}

func isLaneTouch(t Trial, lane, signal string) bool {
	for _, sig := range t.Signals {
		if sig.ID == signal {
			return sig.Kind == Touch && sig.Lane == lane
		}
	}
	return false
}

func (s Selections) Find(lane string, leg int) (TouchSelection, bool) {
	for _, sel := range s.Selections {
		if sel.Lane == lane && sel.Leg == leg {
			return sel, true
		}
	}
	return TouchSelection{}, false
}

// Select saves or replaces the touch chosen for a lane leg. It checks the
// structural references only; whether the signal currently qualifies inside
// the window is the caller's job.
func (s *Selections) Select(t Trial, lane string, leg int, signal string, now time.Time) error {
	laneAt := indexLane(t.Lanes, lane)
	if laneAt < 0 {
		return invalid("unknown lane %q", lane)
	}
	if leg < 1 || leg > len(t.Lanes[laneAt].Windows) {
		return invalid("lane %s has no leg %d", lane, leg)
	}
	if !isLaneTouch(t, lane, signal) {
		return invalid("signal %q is not a touch on lane %s", signal, lane)
	}
	entry := TouchSelection{
		Lane: lane, Leg: leg, Signal: signal,
		RecordedAt: now.UTC(), TrialRevision: t.Revision,
	}
	for i := range s.Selections {
		if s.Selections[i].Lane == lane && s.Selections[i].Leg == leg {
			s.Selections[i] = entry
			s.Version++
			return nil
		}
	}
	if len(s.Selections) >= MaxSelections {
		return invalid("trial already has %d touch selections", MaxSelections)
	}
	s.Selections = append(s.Selections, entry)
	s.Version++
	return nil
}

// Withdraw drops the saved selection so automatic pairing takes over again.
func (s *Selections) Withdraw(lane string, leg int) error {
	for i := range s.Selections {
		if s.Selections[i].Lane == lane && s.Selections[i].Leg == leg {
			s.Selections = append(s.Selections[:i], s.Selections[i+1:]...)
			s.Version++
			return nil
		}
	}
	return invalid("lane %s leg %d has no saved touch selection", lane, leg)
}

type boundaryKey struct {
	lane string
	leg  int
}

// Validate checks a stored document against the current trial. A selection
// whose signal drifted out of its window is still structurally valid; the
// replay suspends it instead.
func (s Selections) Validate(t Trial) error {
	if s.Schema != SelectionSchema || s.Trial != t.ID {
		return invalid("selections header does not match trial %q", t.ID)
	}
	if s.Selections == nil || len(s.Selections) > MaxSelections {
		return invalid("selections list is invalid")
	}
	seen := make(map[boundaryKey]bool)
	for _, sel := range s.Selections {
		laneAt := indexLane(t.Lanes, sel.Lane)
		if laneAt < 0 || sel.Leg < 1 || sel.Leg > len(t.Lanes[laneAt].Windows) {
			return invalid("stored selection targets an unknown lane or leg")
		}
		if !isLaneTouch(t, sel.Lane, sel.Signal) {
			return invalid("stored selection signal %q is not a touch on lane %s", sel.Signal, sel.Lane)
		}
		if sel.RecordedAt.IsZero() || sel.TrialRevision == 0 || sel.TrialRevision > t.Revision {
			return invalid("stored selection capture is invalid")
		}
		key := boundaryKey{sel.Lane, sel.Leg}
		if seen[key] {
			return invalid("duplicate stored selection for lane %s leg %d", sel.Lane, sel.Leg)
		}
		seen[key] = true
	}
	if s.Version < uint64(len(s.Selections)) {
		return invalid("selections version %d is inconsistent with %d saved selections", s.Version, len(s.Selections))
	}
	return nil
}
