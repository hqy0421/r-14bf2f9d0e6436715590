package clock

import (
	"math/big"
	"sort"

	"relayclock/internal/domain"
)

type AnchorSpacing struct {
	RawFrom        int64         `json:"raw_from"`
	RawTo          int64         `json:"raw_to"`
	StartReference domain.Bounds `json:"start_reference"`
	EndReference   domain.Bounds `json:"end_reference"`
	CenterRate     string        `json:"center_rate"`
	WidthChange    int64         `json:"reference_width_change"`
}

type SourceAssessment struct {
	Source      domain.Source    `json:"source"`
	Marks       []domain.Mark    `json:"marks"`
	Mode        string           `json:"mode"`
	Spacing     *AnchorSpacing   `json:"spacing,omitempty"`
	FirstSample *int64           `json:"first_sample,omitempty"`
	LastSample  *int64           `json:"last_sample,omitempty"`
	Counts      AssessmentCounts `json:"counts"`
}

type AssessmentCounts struct {
	Total        int    `json:"total"`
	Mapped       int    `json:"mapped"`
	Uncalibrated int    `json:"uncalibrated"`
	Outside      int    `json:"outside"`
	Widest       *int64 `json:"widest_mapped_ms,omitempty"`
}

func AssessSources(trial domain.Trial, observations []Observation) []SourceAssessment {
	model := New(trial)
	bySource := make(map[string][]Observation, len(trial.Sources))
	for _, observation := range observations {
		id := observation.Signal.Source
		bySource[id] = append(bySource[id], observation)
	}

	sources := make([]SourceAssessment, 0, len(trial.Sources))
	for _, source := range trial.Sources {
		marks := append([]domain.Mark{}, model.marks[source.ID]...)
		row := SourceAssessment{Source: source, Marks: marks, Mode: mode(source, len(marks))}
		if row.Mode == "interpolated" {
			row.Spacing = anchorSpacing(marks[0], marks[1])
		}
		row.collect(bySource[source.ID])
		sources = append(sources, row)
	}

	sort.Slice(sources, func(i, j int) bool { return sources[i].Source.ID < sources[j].Source.ID })
	return sources
}

func mode(source domain.Source, anchors int) string {
	if source.Kind == domain.Timer {
		return "reference"
	}
	if anchors == 2 {
		return "interpolated"
	}
	return "awaiting_marks"
}

func anchorSpacing(first, last domain.Mark) *AnchorSpacing {
	centers := last.Ref.Lo + last.Ref.Hi - first.Ref.Lo - first.Ref.Hi
	rate := big.NewRat(centers, 2*(last.Raw-first.Raw))
	return &AnchorSpacing{
		RawFrom:        first.Raw,
		RawTo:          last.Raw,
		StartReference: first.Ref,
		EndReference:   last.Ref,
		CenterRate:     rate.RatString(),
		WidthChange:    (last.Ref.Hi - last.Ref.Lo) - (first.Ref.Hi - first.Ref.Lo),
	}
}

func (a *SourceAssessment) collect(observations []Observation) {
	a.Counts.Total = len(observations)
	for _, observation := range observations {
		raw := observation.Signal.Raw
		if a.FirstSample == nil || raw < *a.FirstSample {
			a.FirstSample = &raw
		}
		if a.LastSample == nil || raw > *a.LastSample {
			a.LastSample = &raw
		}
		switch observation.Status {
		case "mapped":
			a.Counts.Mapped++
			width := observation.Time.Hi - observation.Time.Lo
			if a.Counts.Widest == nil || width > *a.Counts.Widest {
				a.Counts.Widest = &width
			}
		case "uncalibrated":
			a.Counts.Uncalibrated++
		case "outside_calibration":
			a.Counts.Outside++
		}
	}
}
