package report

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"

	"relayclock/internal/clock"
	"relayclock/internal/domain"
	"relayclock/internal/exchange"
)

type Brief struct {
	Trial         string                   `json:"trial"`
	Revision      uint64                   `json:"revision"`
	Start         exchange.Pick            `json:"start"`
	Sources       []clock.SourceAssessment `json:"sources"`
	Lanes         []exchange.LaneMonitor   `json:"lanes"`
	Capture       Capture                  `json:"capture"`
	Inspection    domain.Inspection        `json:"inspection"`
	Selections    domain.Selections        `json:"selections"`
	FindingCounts FindingCounts            `json:"finding_counts"`
}

type Capture struct {
	Reference    *domain.Bounds `json:"reference,omitempty"`
	Window       *domain.Window `json:"window,omitempty"`
	Observations int            `json:"observations"`
	Mapped       int            `json:"mapped"`
}

type FindingCounts struct {
	Open          int `json:"open"`
	Resolved      int `json:"resolved"`
	OtherRevision int `json:"recorded_on_earlier_revision"`
}

func BuildBrief(t domain.Trial, inspection domain.Inspection, selections domain.Selections) (Brief, Review) {
	replay := exchange.Build(t, selections)
	b := Brief{
		Trial:      t.ID,
		Revision:   t.Revision,
		Start:      replay.Start,
		Sources:    clock.AssessSources(t, replay.Observations),
		Lanes:      exchange.AssessLanes(t, replay),
		Inspection: inspection,
		Selections: selections,
	}
	for _, finding := range inspection.Findings {
		if finding.Resolution == nil {
			b.FindingCounts.Open++
		} else {
			b.FindingCounts.Resolved++
		}
		if finding.TrialRevision != t.Revision {
			b.FindingCounts.OtherRevision++
		}
	}
	b.Capture = summarizeCapture(replay)
	return b, Assemble(replay)
}

func summarizeCapture(replay exchange.Replay) Capture {
	capture := Capture{Observations: len(replay.Observations)}
	for _, observation := range replay.Observations {
		if observation.Time == nil {
			continue
		}
		capture.Mapped++
		var bounds = *observation.Time
		if capture.Reference != nil {
			bounds.Lo = min(bounds.Lo, capture.Reference.Lo)
			bounds.Hi = max(bounds.Hi, capture.Reference.Hi)
		}
		capture.Reference = &bounds
	}
	for _, boundary := range replay.Boundaries {
		var window = boundary.Window
		if capture.Window != nil {
			window.From = min(window.From, capture.Window.From)
			window.To = max(window.To, capture.Window.To)
		}
		capture.Window = &window
	}
	return capture
}

func intText(n int64) string { return strconv.FormatInt(n, 10) }
func countText(n int) string { return strconv.Itoa(n) }
func maybeInt(n *int64) string {
	if n == nil {
		return ""
	}
	return intText(*n)
}

func WriteCalibrationCSV(w io.Writer, brief Brief) error {
	header := []string{
		"trial", "revision", "source", "kind", "mode", "native_uncertainty_radius",
		"first_observed", "last_observed", "first_anchor", "last_anchor",
		"reference_milliseconds_per_native_tick", "observations", "mapped",
		"uncalibrated", "outside_calibration", "widest_mapped_ms",
	}
	out := csv.NewWriter(w)
	if err := out.Write(header); err != nil {
		return err
	}
	revision := strconv.FormatUint(brief.Revision, 10)
	for _, source := range brief.Sources {
		firstAnchor, lastAnchor, rate := "", "", ""
		if source.Spacing != nil {
			firstAnchor = intText(source.Spacing.RawFrom)
			lastAnchor = intText(source.Spacing.RawTo)
			rate = source.Spacing.CenterRate
		} else if len(source.Marks) == 1 {
			firstAnchor = intText(source.Marks[0].Raw)
		}
		if err := out.Write([]string{
			brief.Trial, revision, source.Source.ID, string(source.Source.Kind), source.Mode,
			intText(source.Source.RawRadius), maybeInt(source.FirstSample), maybeInt(source.LastSample),
			firstAnchor, lastAnchor, rate, countText(source.Counts.Total), countText(source.Counts.Mapped),
			countText(source.Counts.Uncalibrated), countText(source.Counts.Outside),
			maybeInt(source.Counts.Widest),
		}); err != nil {
			return err
		}
	}
	out.Flush()
	if err := out.Error(); err != nil {
		return fmt.Errorf("write calibration sheet: %w", err)
	}
	return nil
}

func WriteLaneCSV(w io.Writer, brief Brief) error {
	header := []string{
		"trial", "revision", "lane", "planned", "window_start_ms", "window_end_ms",
		"touch_observed", "touch_missing", "touch_ambiguous", "leave_observed",
		"leave_missing", "leave_ambiguous", "native_signals", "mapped_signals",
	}
	out := csv.NewWriter(w)
	if err := out.Write(header); err != nil {
		return err
	}
	revision := strconv.FormatUint(brief.Revision, 10)
	for _, lane := range brief.Lanes {
		first, last := "", ""
		if lane.Planned > 0 {
			first = intText(lane.FirstWindow)
			last = intText(lane.LastWindow)
		}
		if err := out.Write([]string{
			brief.Trial, revision, lane.Lane, countText(lane.Planned), first, last,
			countText(lane.Touches.Observed), countText(lane.Touches.Missing), countText(lane.Touches.Ambiguous),
			countText(lane.Leaves.Observed), countText(lane.Leaves.Missing), countText(lane.Leaves.Ambiguous),
			countText(lane.SignalTotal), countText(lane.MappedTotal),
		}); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}
