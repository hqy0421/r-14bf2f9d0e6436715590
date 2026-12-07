package exchange_test

import (
	"testing"

	"relayclock/internal/domain"
	"relayclock/internal/exchange"
	"relayclock/internal/report"
)

func TestCrossingUncertaintyIsNotAnAssignment(t *testing.T) {
	trial := domain.Trial{
		ID: "edges",
		Sources: []domain.Source{
			{ID: "timer", Kind: domain.Timer},
			{ID: "pad", Kind: domain.Pad, RawRadius: 2},
			{ID: "camera", Kind: domain.Video},
		},
		Lanes: []domain.Lane{{ID: "lane", Windows: []domain.Window{{From: 10, To: 20}, {From: 20, To: 30}}}},
		Marks: []domain.Mark{
			{ID: "p0", Source: "pad", Ref: domain.Bounds{}},
			{ID: "p1", Source: "pad", Raw: 40, Ref: domain.Bounds{Lo: 40, Hi: 40}},
			{ID: "c0", Source: "camera", Ref: domain.Bounds{}},
			{ID: "c1", Source: "camera", Raw: 40, Ref: domain.Bounds{Lo: 40, Hi: 40}},
		},
		Signals: []domain.Signal{
			{ID: "start", Source: "timer", Kind: domain.Start},
			{ID: "wall", Source: "pad", Lane: "lane", Kind: domain.Touch, Raw: 19},
			{ID: "departure", Source: "camera", Lane: "lane", Kind: domain.Leave, Raw: 20},
		},
	}
	if err := trial.Validate(); err != nil {
		t.Fatal(err)
	}
	r := report.Assemble(exchange.Build(trial, domain.NewSelections(trial)))
	for _, b := range r.Replay.Boundaries {
		if b.Touch.Status != "ambiguous" || len(b.Touch.Candidates) != 1 || b.Touch.Signal != "" {
			t.Fatalf("touch must be a candidate only: %#v", b)
		}
	}
	if r.Replay.Boundaries[0].Leave.Status != "missing" || r.Splits[0].Exchange.Time != nil {
		t.Fatal("leave exactly at the upper edge belongs outside the first window")
	}
}
