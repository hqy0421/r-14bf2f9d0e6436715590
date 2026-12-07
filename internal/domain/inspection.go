package domain

import (
	"fmt"
	"strings"
	"time"
	"unicode"
)

type FindingKind string

const (
	Procedure FindingKind = "procedure"
	Equipment FindingKind = "equipment"
	FollowUp  FindingKind = "follow_up"
)

type FindingInput struct {
	Kind      FindingKind `json:"kind"`
	Subject   string      `json:"subject"`
	SubjectID string      `json:"subject_id,omitempty"`
	Text      string      `json:"text"`
}

type Finding struct {
	FindingInput
	Number        uint64      `json:"number"`
	RecordedAt    time.Time   `json:"recorded_at"`
	TrialRevision uint64      `json:"trial_revision"`
	Resolution    *Resolution `json:"resolution,omitempty"`
}

type Resolution struct {
	Text          string    `json:"text"`
	RecordedAt    time.Time `json:"recorded_at"`
	TrialRevision uint64    `json:"trial_revision"`
}

type Inspection struct {
	Schema   int       `json:"schema"`
	Trial    string    `json:"trial"`
	Version  uint64    `json:"version"`
	Findings []Finding `json:"findings"`
}

const InspectionSchema = 1
const MaxFindings = 300
const MaxFindingLength = 640

func CleanFindingText(text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", invalid("inspection text is required")
	}
	size := 0
	for _, r := range text {
		size++
		if size > MaxFindingLength {
			return "", invalid("inspection text has more than %d characters", MaxFindingLength)
		}
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return "", invalid("inspection text contains a control character")
		}
	}
	return text, nil
}

func (f FindingInput) Normalize(t Trial) (FindingInput, error) {
	switch f.Kind {
	case Procedure, Equipment, FollowUp:
	default:
		return f, invalid("unknown finding category %q", f.Kind)
	}

	switch f.Subject {
	case "trial":
		if f.SubjectID != "" {
			return f, invalid("whole-trial findings do not use a subject ID")
		}
	case "lane":
		if indexLane(t.Lanes, f.SubjectID) < 0 {
			return f, invalid("unknown lane %q", f.SubjectID)
		}
	case "source":
		if indexSource(t.Sources, f.SubjectID) < 0 {
			return f, invalid("unknown source %q", f.SubjectID)
		}
	default:
		return f, invalid("unknown inspection target %q", f.Subject)
	}
	var err error
	f.Text, err = CleanFindingText(f.Text)
	return f, err
}

func indexLane(lanes []Lane, id string) int {
	for i, lane := range lanes {
		if lane.ID == id {
			return i
		}
	}
	return -1
}

func indexSource(sources []Source, id string) int {
	for i, source := range sources {
		if source.ID == id {
			return i
		}
	}
	return -1
}

func NewInspection(t Trial) Inspection {
	return Inspection{
		Schema:   InspectionSchema,
		Trial:    t.ID,
		Findings: make([]Finding, 0),
	}
}

func invalidInspection(field string, number uint64) error {
	return invalid("invalid stored inspection %s on finding %d", field, number)
}

func (i Inspection) Validate(t Trial) error {
	if i.Schema != InspectionSchema || i.Trial != t.ID {
		return invalid("inspection header does not match trial %q", t.ID)
	}
	if len(i.Findings) > MaxFindings || i.Findings == nil {
		return invalid("inspection findings list is invalid")
	}
	version := uint64(len(i.Findings))
	for offset, finding := range i.Findings {
		if finding.Number != uint64(offset)+1 {
			return invalidInspection("sequence", finding.Number)
		}
		clean, err := finding.FindingInput.Normalize(t)
		if err != nil || clean != finding.FindingInput {
			return invalidInspection("input", finding.Number)
		}
		if finding.RecordedAt.IsZero() || finding.TrialRevision == 0 || finding.TrialRevision > t.Revision {
			return invalidInspection("capture", finding.Number)
		}
		if x := finding.Resolution; x != nil {
			clean, err := CleanFindingText(x.Text)
			if err != nil || clean != x.Text ||
				x.RecordedAt.Before(finding.RecordedAt) ||
				x.TrialRevision < finding.TrialRevision || x.TrialRevision > t.Revision {
				return invalidInspection("resolution", finding.Number)
			}
			version++
		}
	}
	if i.Version != version {
		return invalid("inspection version %d is inconsistent with %d recorded changes", i.Version, version)
	}
	return nil
}

func (i *Inspection) Add(t Trial, input FindingInput, now time.Time) error {
	if len(i.Findings) >= MaxFindings {
		return invalid("inspection already has %d findings", MaxFindings)
	}
	clean, err := input.Normalize(t)
	if err != nil {
		return err
	}
	i.Findings = append(i.Findings, Finding{
		FindingInput:  clean,
		Number:        uint64(len(i.Findings)) + 1,
		TrialRevision: t.Revision,
		RecordedAt:    now.UTC(),
	})
	i.Version++
	return nil
}

func (i *Inspection) Resolve(t Trial, number uint64, text string, now time.Time) error {
	if number < 1 || number > uint64(len(i.Findings)) {
		return invalid("unknown finding number %d", number)
	}
	finding := &i.Findings[number-1]
	if finding.Resolution != nil {
		return invalid("finding %d has already been resolved", number)
	}
	clean, err := CleanFindingText(text)
	if err != nil {
		return err
	}
	if now.Before(finding.RecordedAt) {
		return fmt.Errorf("%w: observation time preceded the original finding", ErrInvalid)
	}
	finding.Resolution = &Resolution{
		Text:          clean,
		TrialRevision: t.Revision,
		RecordedAt:    now.UTC(),
	}
	i.Version++
	return nil
}
