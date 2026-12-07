package clock

import (
	"testing"

	"relayclock/internal/domain"
)

func TestProjectionRoundsOutward(t *testing.T) {
	t.Run("fraction and interval", func(t *testing.T) {
		model := New(domain.Trial{
			Sources: []domain.Source{{ID: "v", Kind: domain.Video}},
			Marks: []domain.Mark{
				{ID: "end", Source: "v", Raw: 3, Ref: domain.Bounds{Lo: 10, Hi: 12}},
				{ID: "begin", Source: "v", Ref: domain.Bounds{Lo: 1, Hi: 2}},
			},
		})
		o := model.Project(domain.Signal{Source: "v", Raw: 2})
		if o.Time == nil || *o.Time != (domain.Bounds{Lo: 7, Hi: 9}) || len(o.Marks) != 2 || o.Marks[0] != "begin" {
			t.Fatalf("unexpected projection: %#v", o)
		}
	})
	t.Run("wide multiplication", func(t *testing.T) {
		max := domain.MaxCoordinate
		model := New(domain.Trial{
			Sources: []domain.Source{{ID: "v", Kind: domain.Video, RawRadius: 1}},
			Marks: []domain.Mark{
				{ID: "begin", Source: "v", Ref: domain.Bounds{}},
				{ID: "end", Source: "v", Raw: max, Ref: domain.Bounds{Lo: max, Hi: max}},
			},
		})
		o := model.Project(domain.Signal{Source: "v", Raw: max / 2})
		if o.Time == nil || *o.Time != (domain.Bounds{Lo: max/2 - 1, Hi: max/2 + 1}) {
			t.Fatalf("unexpected projection: %#v", o)
		}
		if o := model.Project(domain.Signal{Source: "v", Raw: max}); o.Time != nil || o.Status != "outside_calibration" {
			t.Fatalf("raw uncertainty must be supported by both marks: %#v", o)
		}
	})
}
