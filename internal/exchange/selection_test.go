package exchange_test

import (
	"strings"
	"testing"
	"time"

	"relayclock/internal/domain"
	"relayclock/internal/exchange"
)

func selectionTrial() domain.Trial {
	return domain.Trial{
		ID: "pick-meet",
		Sources: []domain.Source{
			{ID: "timer", Kind: domain.Timer},
			{ID: "pad", Kind: domain.Pad},
		},
		Lanes: []domain.Lane{{ID: "lane", Windows: []domain.Window{{From: 10, To: 20}, {From: 20, To: 30}}}},
		Marks: []domain.Mark{
			{ID: "p0", Source: "pad", Ref: domain.Bounds{Lo: 0, Hi: 0}},
			{ID: "p1", Source: "pad", Raw: 40, Ref: domain.Bounds{Lo: 40, Hi: 40}},
		},
		Signals: []domain.Signal{
			{ID: "start", Source: "timer", Kind: domain.Start},
			{ID: "wall-a", Source: "pad", Lane: "lane", Kind: domain.Touch, Raw: 15},
			{ID: "wall-b", Source: "pad", Lane: "lane", Kind: domain.Touch, Raw: 16},
		},
	}
}

func TestQualifiedTouch(t *testing.T) {
	trial := selectionTrial()
	if err := trial.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := exchange.QualifiedTouch(trial, "lane", 1, "wall-a"); err != nil {
		t.Fatalf("wall-a is fully inside the first window: %v", err)
	}
	cases := []struct {
		name   string
		lane   string
		leg    int
		signal string
		want   string
	}{
		{"touch of another window", "lane", 2, "wall-a", "outside the window"},
		{"unknown signal", "lane", 1, "wall-c", "unknown signal"},
		{"not a touch", "lane", 1, "start", "not a touch"},
		{"unknown lane", "other", 1, "wall-a", "unknown lane"},
		{"unknown leg", "lane", 3, "wall-a", "no leg 3"},
	}
	for _, tc := range cases {
		err := exchange.QualifiedTouch(trial, tc.lane, tc.leg, tc.signal)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want a reason mentioning %q", tc.name, err, tc.want)
		}
	}
	uncalibrated := trial
	uncalibrated.Marks = trial.Marks[:1]
	if err := exchange.QualifiedTouch(uncalibrated, "lane", 1, "wall-a"); err == nil ||
		!strings.Contains(err.Error(), "no calibrated reference interval") {
		t.Fatalf("an uncalibrated touch cannot be selected: %v", err)
	}
}

func TestSelectionActiveSuspendedAndWithdrawn(t *testing.T) {
	trial := selectionTrial()
	selections := domain.NewSelections(trial)
	if err := selections.Select(trial, "lane", 1, "wall-b", time.Now()); err != nil {
		t.Fatal(err)
	}
	replay := exchange.Build(trial, selections)
	touch := replay.Boundaries[0].Touch
	if touch.Status != "selected" || touch.Signal != "wall-b" ||
		len(touch.Candidates) != 2 || touch.Selection == nil || touch.Selection.Status != "active" {
		t.Fatalf("selection must resolve the pick and keep the candidates: %#v", touch)
	}
	if other := replay.Boundaries[1].Touch; other.Selection != nil || other.Status != "missing" {
		t.Fatalf("the second leg must stay automatic: %#v", other)
	}

	// Re-syncing the pad by +5 ms pushes the chosen signal out of the window.
	shifted := trial
	shifted.Marks = []domain.Mark{
		{ID: "p0", Source: "pad", Ref: domain.Bounds{Lo: 5, Hi: 5}},
		{ID: "p1", Source: "pad", Raw: 40, Ref: domain.Bounds{Lo: 45, Hi: 45}},
	}
	replay = exchange.Build(shifted, selections)
	touch = replay.Boundaries[0].Touch
	if touch.Status != "missing" || touch.Signal != "" {
		t.Fatalf("automatic pairing must stand while the selection is suspended: %#v", touch)
	}
	if touch.Selection == nil || touch.Selection.Status != "suspended" ||
		!strings.Contains(touch.Selection.Reason, "outside the window [10, 20) ms") {
		t.Fatalf("suspension must explain itself: %#v", touch.Selection)
	}

	if err := selections.Withdraw("lane", 1); err != nil {
		t.Fatal(err)
	}
	replay = exchange.Build(trial, selections)
	touch = replay.Boundaries[0].Touch
	if touch.Status != "ambiguous" || touch.Selection != nil || len(touch.Candidates) != 2 {
		t.Fatalf("withdrawal must restore automatic pairing: %#v", touch)
	}
	if err := selections.Withdraw("lane", 1); err == nil {
		t.Fatal("withdrawing twice must fail")
	}
}
