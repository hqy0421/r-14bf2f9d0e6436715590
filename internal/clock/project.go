package clock

import (
	"math/big"

	"relayclock/internal/domain"
)

type Observation struct {
	Signal domain.Signal  `json:"signal"`
	Time   *domain.Bounds `json:"time,omitempty"`
	Marks  []string       `json:"marks,omitempty"`
	Status string         `json:"status"`
}

type Model struct {
	sources map[string]domain.Source
	marks   map[string][]domain.Mark
}

// New uses a validated trial and keeps the original signal coordinates intact.
func New(t domain.Trial) Model {
	m := Model{
		sources: make(map[string]domain.Source),
		marks:   make(map[string][]domain.Mark),
	}
	for _, src := range t.Sources {
		m.sources[src.ID] = src
	}
	for _, mark := range t.Marks {
		m.marks[mark.Source] = append(m.marks[mark.Source], mark)
	}
	for _, pair := range m.marks {
		if len(pair) == 2 && pair[0].Raw > pair[1].Raw {
			pair[0], pair[1] = pair[1], pair[0]
		}
	}
	return m
}

func (m Model) Project(signal domain.Signal) Observation {
	source := m.sources[signal.Source]
	rawLo, rawHi := signal.Raw-source.RawRadius, signal.Raw+source.RawRadius
	o := Observation{Signal: signal}
	if source.Kind == domain.Timer {
		// The timer is already in reference milliseconds.
		o.Time = &domain.Bounds{Lo: rawLo, Hi: rawHi}
		o.Status = "mapped"
		return o
	}
	pair := m.marks[signal.Source]
	for _, mark := range pair {
		o.Marks = append(o.Marks, mark.ID)
	}
	if len(pair) != 2 {
		o.Status = "uncalibrated"
		return o
	}
	a, b := pair[0], pair[1]
	if rawLo < a.Raw || rawHi > b.Raw {
		o.Status = "outside_calibration"
		return o
	}
	width := b.Raw - a.Raw
	o.Time = &domain.Bounds{
		Lo: interpolate(a.Ref.Lo, b.Ref.Lo, rawLo-a.Raw, width, false),
		Hi: interpolate(a.Ref.Hi, b.Ref.Hi, rawHi-a.Raw, width, true),
	}
	o.Status = "mapped"
	return o
}

// All terms are nonnegative. Using a wide numerator avoids overflow even
// when the native clock and the reference clock are both near their limits.
func interpolate(first, last, offset, width int64, roundUp bool) int64 {
	numerator := new(big.Int).Mul(big.NewInt(last-first), big.NewInt(offset))
	var quotient, remainder big.Int
	quotient.QuoRem(numerator, big.NewInt(width), &remainder)
	result := first + quotient.Int64()
	if roundUp && remainder.Sign() != 0 {
		result++
	}
	return result
}
