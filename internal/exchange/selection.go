package exchange

import (
	"fmt"

	"relayclock/internal/clock"
	"relayclock/internal/domain"
)

// SelectionState reports how a saved manual touch selection interacts with
// the current replay: active selections drive the pick, suspended ones are
// set aside with the reason while automatic pairing takes over.
type SelectionState struct {
	Signal string `json:"signal"`
	Status string `json:"status"` // "active" or "suspended"
	Reason string `json:"reason,omitempty"`
}

// qualifiedTouch applies the same rule the automatic pairing uses for a
// unique pick: the projected interval must fall fully inside the window.
func qualifiedTouch(o clock.Observation, w domain.Window) (bool, string) {
	if o.Time == nil {
		return false, fmt.Sprintf("signal %s has no calibrated reference interval under the current marks", o.Signal.ID)
	}
	if o.Time.Lo < w.From || o.Time.Hi >= w.To {
		return false, fmt.Sprintf(
			"signal %s projects to [%d, %d] ms, outside the window [%d, %d) ms",
			o.Signal.ID, o.Time.Lo, o.Time.Hi, w.From, w.To,
		)
	}
	return true, ""
}

// QualifiedTouch reports whether a signal may be selected for a lane leg
// right now: it must be a touch on that lane whose projected interval falls
// fully inside the leg's current window.
func QualifiedTouch(t domain.Trial, laneID string, leg int, signalID string) error {
	laneAt := -1
	for i, lane := range t.Lanes {
		if lane.ID == laneID {
			laneAt = i
		}
	}
	if laneAt < 0 {
		return fmt.Errorf("%w: unknown lane %q", domain.ErrInvalid, laneID)
	}
	lane := t.Lanes[laneAt]
	if leg < 1 || leg > len(lane.Windows) {
		return fmt.Errorf("%w: lane %s has no leg %d", domain.ErrInvalid, laneID, leg)
	}
	var signal *domain.Signal
	for i := range t.Signals {
		if t.Signals[i].ID == signalID {
			signal = &t.Signals[i]
		}
	}
	if signal == nil {
		return fmt.Errorf("%w: unknown signal %q", domain.ErrInvalid, signalID)
	}
	if signal.Kind != domain.Touch || signal.Lane != laneID {
		return fmt.Errorf("%w: signal %s is not a touch on lane %s", domain.ErrInvalid, signalID, laneID)
	}
	observation := clock.New(t).Project(*signal)
	if ok, reason := qualifiedTouch(observation, lane.Windows[leg-1]); !ok {
		return fmt.Errorf("%w: %s", domain.ErrInvalid, reason)
	}
	return nil
}

// applySelection folds a saved selection into the automatic pick. A
// selection whose signal no longer qualifies is suspended with the reason
// and the automatic pick stands; the candidates stay listed either way.
func applySelection(auto Pick, sel domain.TouchSelection, touches []clock.Observation, w domain.Window, bySignal map[string]clock.Observation) Pick {
	state := &SelectionState{Signal: sel.Signal, Status: "active"}
	observation, ok := bySignal[sel.Signal]
	if !ok || observation.Signal.Kind != domain.Touch || observation.Signal.Lane != sel.Lane {
		state.Status = "suspended"
		state.Reason = fmt.Sprintf("signal %s is no longer recorded as a touch on lane %s", sel.Signal, sel.Lane)
		auto.Selection = state
		return auto
	}
	if ok, reason := qualifiedTouch(observation, w); !ok {
		state.Status = "suspended"
		state.Reason = reason
		auto.Selection = state
		return auto
	}
	chosen := Pick{Status: "selected", Signal: sel.Signal, Selection: state}
	for _, o := range touches {
		chosen.Candidates = append(chosen.Candidates, o.Signal.ID)
	}
	return chosen
}
