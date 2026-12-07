package domain

import (
	"errors"
	"fmt"
	"regexp"
)

const MaxCoordinate int64 = 1_000_000_000_000

var identifier = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)
var ErrInvalid = errors.New("invalid trial data")

type SourceKind string

const (
	Timer SourceKind = "timer"
	Pad   SourceKind = "pad"
	Video SourceKind = "video"
)

type EventKind string

const (
	Start EventKind = "start"
	Touch EventKind = "touch"
	Leave EventKind = "leave"
)

type Bounds struct {
	Lo int64 `json:"lo_ms"`
	Hi int64 `json:"hi_ms"`
}

type Source struct {
	ID        string     `json:"id"`
	Kind      SourceKind `json:"kind"`
	RawRadius int64      `json:"raw_radius"`
}

type Mark struct {
	ID     string `json:"id"`
	Source string `json:"source"`
	Raw    int64  `json:"raw"`
	Ref    Bounds `json:"reference"`
}

type Signal struct {
	ID     string    `json:"id"`
	Source string    `json:"source"`
	Lane   string    `json:"lane,omitempty"`
	Kind   EventKind `json:"kind"`
	Raw    int64     `json:"raw"`
}

type Window struct {
	From int64 `json:"from_ms"`
	To   int64 `json:"to_ms"`
}

type Lane struct {
	ID      string   `json:"id"`
	Windows []Window `json:"windows"`
}

type Trial struct {
	ID       string   `json:"id"`
	Revision uint64   `json:"revision,omitempty"`
	Sources  []Source `json:"sources"`
	Lanes    []Lane   `json:"lanes"`
	Marks    []Mark   `json:"marks"`
	Signals  []Signal `json:"signals"`
}

func ValidID(id string) bool {
	return identifier.MatchString(id)
}

func invalid(message string, v ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(message, v...))
}

func coordinate(n int64) bool { return n >= 0 && n <= MaxCoordinate }

func (t Trial) Validate() error {
	if !ValidID(t.ID) {
		return invalid("bad trial id")
	}
	if len(t.Sources) < 1 || len(t.Sources) > 32 || len(t.Lanes) < 1 || len(t.Lanes) > 32 ||
		len(t.Signals) > 10_000 || len(t.Marks) > 64 {
		return invalid("source, lane, signal or mark count out of range")
	}
	sources := make(map[string]SourceKind)
	timerCount := 0
	for _, source := range t.Sources {
		if sources[source.ID] != "" || !ValidID(source.ID) || source.RawRadius < 0 || source.RawRadius > 1000 {
			return invalid("bad or duplicate source %q", source.ID)
		}
		switch source.Kind {
		case Timer:
			timerCount++
		case Pad, Video:
		default:
			return invalid("unknown source kind %q", source.Kind)
		}
		sources[source.ID] = source.Kind
	}
	if timerCount != 1 {
		return invalid("a trial needs exactly one reference timer")
	}
	lanes := make(map[string]bool)
	for _, lane := range t.Lanes {
		if lanes[lane.ID] || !ValidID(lane.ID) || len(lane.Windows) == 0 || len(lane.Windows) > 16 {
			return invalid("bad lane %q", lane.ID)
		}
		lanes[lane.ID] = true
		for i, win := range lane.Windows {
			if !coordinate(win.From) || !coordinate(win.To) || win.To <= win.From ||
				(i > 0 && lane.Windows[i-1].To > win.From) {
				return invalid("lane %s: windows must be ordered and disjoint", lane.ID)
			}
		}
	}
	if err := validateMarks(t.Marks, sources); err != nil {
		return err
	}
	seen := make(map[string]bool)
	for _, sig := range t.Signals {
		if !ValidID(sig.ID) || seen[sig.ID] || !coordinate(sig.Raw) {
			return invalid("bad or duplicate signal %q", sig.ID)
		}
		seen[sig.ID] = true
		kind := sources[sig.Source]
		switch {
		case sig.Kind == Start && kind == Timer && sig.Lane == "":
		case sig.Kind == Touch && kind == Pad && lanes[sig.Lane]:
		case sig.Kind == Leave && kind == Video && lanes[sig.Lane]:
		default:
			return invalid("signal %s: source, event kind or lane disagree", sig.ID)
		}
	}
	return nil
}

func validateMarks(marks []Mark, sources map[string]SourceKind) error {
	bySource := make(map[string][]Mark)
	seen := make(map[string]bool)
	for _, mark := range marks {
		kind := sources[mark.Source]
		if !ValidID(mark.ID) || seen[mark.ID] || (kind != Pad && kind != Video) ||
			!coordinate(mark.Raw) || !coordinate(mark.Ref.Lo) || !coordinate(mark.Ref.Hi) || mark.Ref.Lo > mark.Ref.Hi {
			return invalid("bad or duplicate mark %q", mark.ID)
		}
		seen[mark.ID] = true
		bySource[mark.Source] = append(bySource[mark.Source], mark)
		if len(bySource[mark.Source]) > 2 {
			return invalid("source %s has more than two marks", mark.Source)
		}
	}
	for _, pair := range bySource {
		if len(pair) != 2 {
			continue
		}
		a, b := pair[0], pair[1]
		if b.Raw < a.Raw {
			a, b = b, a
		}
		if a.Raw == b.Raw || a.Ref.Hi >= b.Ref.Lo {
			return invalid("source %s has unordered calibration endpoints", a.Source)
		}
	}
	return nil
}
