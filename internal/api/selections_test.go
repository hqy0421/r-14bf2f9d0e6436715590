package api_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"relayclock/internal/domain"
)

const shiftedPadMarks = `{"revision":1,"marks":[
  {"id":"pad-near","source":"pad","raw":1000,"reference":{"lo_ms":5998,"hi_ms":6002}},
  {"id":"pad-far","source":"pad","raw":71000,"reference":{"lo_ms":75998,"hi_ms":76002}},
  {"id":"cam-near","source":"cam","raw":0,"reference":{"lo_ms":0,"hi_ms":0}},
  {"id":"cam-far","source":"cam","raw":2000,"reference":{"lo_ms":80000,"hi_ms":80000}}
]}`

func choose(signal string, trial, selection int) []byte {
	return []byte(fmt.Sprintf(
		`{"version":{"trial":%d,"selection":%d},"signal":%q}`, trial, selection, signal))
}

func TestTouchSelectionLifecycle(t *testing.T) {
	dir := t.TempDir()
	handler := reopen(t, dir)
	request(t, handler, http.MethodPost, "/trials", fixture(t, "dock.json"), 201)
	seat := "/trials/dock-practice/workshop/selections/L5/1"

	// Only a qualified touch of the current window may be selected.
	request(t, handler, http.MethodPut, seat, choose("l5-touch-b", 2, 0), 409)
	request(t, handler, http.MethodPut, seat, choose("l5-touch2", 1, 0), 400)
	request(t, handler, http.MethodPut, seat, choose("horn", 1, 0), 400)
	request(t, handler, http.MethodPut, seat, choose("unknown", 1, 0), 400)
	request(t, handler, http.MethodPut, "/trials/dock-practice/workshop/selections/L9/1", choose("l5-touch-b", 1, 0), 400)

	saved := parseResponse[domain.Selections](t,
		request(t, handler, http.MethodPut, seat, choose("l5-touch-b", 1, 0), 200))
	if saved.Version != 1 || len(saved.Selections) != 1 ||
		saved.Selections[0].Signal != "l5-touch-b" || saved.Selections[0].TrialRevision != 1 {
		t.Fatalf("selection not saved with the lane leg: %+v", saved)
	}

	review := readReview(t, handler)
	touch := review.Replay.Boundaries[2].Touch
	if touch.Status != "selected" || touch.Signal != "l5-touch-b" || len(touch.Candidates) != 2 ||
		touch.Selection == nil || touch.Selection.Status != "active" {
		t.Fatalf("manual selection must drive the pick and keep candidates: %#v", touch)
	}
	if swim := review.Splits[2].Swim; swim.Status != "bounded" ||
		swim.Time == nil || *swim.Time != (domain.Bounds{Lo: 29236, Hi: 29244}) {
		t.Fatalf("splits must use the selected touch: %#v", swim)
	}

	// A stale request must not overwrite the newer selection.
	request(t, handler, http.MethodPut, seat, choose("l5-touch-a", 1, 0), 409)
	replaced := parseResponse[domain.Selections](t,
		request(t, handler, http.MethodPut, seat, choose("l5-touch-a", 1, 1), 200))
	if replaced.Version != 2 || replaced.Selections[0].Signal != "l5-touch-a" {
		t.Fatalf("replacement with the current version must succeed: %+v", replaced)
	}

	// Re-syncing the pad by +5 s moves the chosen signal out of the window.
	request(t, handler, http.MethodPut, "/trials/dock-practice/marks", []byte(shiftedPadMarks), 200)
	review = readReview(t, handler)
	touch = review.Replay.Boundaries[2].Touch
	if touch.Status != "missing" || touch.Selection == nil || touch.Selection.Status != "suspended" ||
		!strings.Contains(touch.Selection.Reason, "outside the window [29000, 32000) ms") {
		t.Fatalf("replay must suspend the moved selection with a reason: %#v", touch)
	}
	if review.Splits[2].Swim.Time != nil {
		t.Fatalf("a suspended selection must not feed splits: %#v", review.Splits[2].Swim)
	}
	desk := parseResponse[deskSnapshot](t, request(t, handler, "GET", "/trials/dock-practice/workshop", nil, 200))
	if desk.Brief.Selections.Version != 2 {
		t.Fatalf("workshop brief must carry the selections version: %+v", desk.Brief.Selections)
	}

	// Withdrawal restores automatic pairing; stale versions are rejected.
	request(t, handler, http.MethodPost, seat+"/withdraw",
		[]byte(`{"version":{"trial":1,"selection":2}}`), 409)
	gone := parseResponse[domain.Selections](t, request(t, handler, http.MethodPost, seat+"/withdraw",
		[]byte(`{"version":{"trial":2,"selection":2}}`), 200))
	if gone.Version != 3 || len(gone.Selections) != 0 {
		t.Fatalf("withdrawal must clear the selection: %+v", gone)
	}
	review = readReview(t, handler)
	if touch = review.Replay.Boundaries[2].Touch; touch.Selection != nil || touch.Status != "missing" {
		t.Fatalf("automatic pairing must resume after withdrawal: %#v", touch)
	}
	request(t, handler, http.MethodPost, seat+"/withdraw",
		[]byte(`{"version":{"trial":2,"selection":3}}`), 400)

	handler = reopen(t, dir)
	desk = parseResponse[deskSnapshot](t, request(t, handler, "GET", "/trials/dock-practice/workshop", nil, 200))
	if desk.Brief.Selections.Version != 3 || len(desk.Brief.Selections.Selections) != 0 {
		t.Fatalf("selections document must survive a restart: %+v", desk.Brief.Selections)
	}
}
