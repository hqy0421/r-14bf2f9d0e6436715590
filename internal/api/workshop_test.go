package api_test

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"relayclock/internal/domain"
	"relayclock/internal/report"
)

func parseResponse[T any](t *testing.T, body []byte) T {
	t.Helper()
	var response T
	if err := json.Unmarshal(body, &response); err != nil {
		t.Fatal(err)
	}
	return response
}

type deskSnapshot struct {
	Brief  report.Brief  `json:"brief"`
	Review report.Review `json:"review"`
}

const desk = "/trials/dock-practice/workshop"

func TestWorkshopUsesNativeReplayAndRevisionBoundExports(t *testing.T) {
	handler := reopen(t, t.TempDir())
	request(t, handler, "POST", "/trials", fixture(t, "dock.json"), 201)
	fetched := parseResponse[deskSnapshot](t, request(t, handler, "GET", desk, nil, 200))
	brief := fetched.Brief
	if brief.Revision != 1 || brief.Capture.Observations != len(fetched.Review.Replay.Observations) ||
		brief.Start.Signal != fetched.Review.Replay.Start.Signal {
		t.Fatalf("brief and replay disagree: %+v", brief)
	}
	if len(brief.Lanes) != 2 || brief.Lanes[0].Touches.Observed == 0 || brief.Lanes[1].Touches.Ambiguous == 0 {
		t.Fatalf("lane review must retain observed and ambiguous picks: %+v", brief.Lanes)
	}
	if len(brief.Sources) != 4 || brief.Sources[0].Source.ID != "cam" ||
		len(brief.Sources[0].Marks) != 2 || brief.Sources[0].Spacing == nil {
		t.Fatalf("calibration report omitted native marks: %+v", brief.Sources)
	}
	for _, sheet := range []string{"calibration.csv", "lanes.csv"} {
		raw := request(t, handler, "GET", desk+"/"+sheet+"?revision=1", nil, 200)
		rows, err := csv.NewReader(strings.NewReader(string(raw))).ReadAll()
		if err != nil || len(rows) < 3 || rows[1][0] != "dock-practice" || rows[1][1] != "1" {
			t.Fatalf("invalid %s export: %v %v", sheet, rows, err)
		}
	}
	data := request(t, handler, "GET", desk+"/readings.csv?source=spare&status=uncalibrated&revision=1", nil, 200)
	rows, err := csv.NewReader(strings.NewReader(string(data))).ReadAll()
	if err != nil || len(rows) != 2 || rows[1][3] != "spare" || rows[1][7] != "uncalibrated" {
		t.Fatalf("filtered readings must match real observations: %v %v", rows, err)
	}
	request(t, handler, "GET", desk+"/readings.csv?status=other", nil, 400)
	request(t, handler, "PUT", "/trials/dock-practice/marks", fixture(t, "camera-shift.json"), 200)
	request(t, handler, "GET", desk+"/calibration.csv?revision=1", nil, 409)
	request(t, handler, "GET", desk+"/calibration.csv?revision=2", nil, 200)
}

func TestWorkshopFindingLifecycleSurvivesReopen(t *testing.T) {
	directory := t.TempDir()
	handler := reopen(t, directory)
	request(t, handler, "POST", "/trials", fixture(t, "dock.json"), 201)
	input := []byte(`{"version":{"trial":1,"inspection":0},"kind":"equipment","subject":"source","subject_id":"cam","text":" Check camera battery. "}`)
	first := parseResponse[domain.Inspection](t, request(t, handler, "POST", desk+"/findings", input, 201))
	if first.Version != 1 || first.Findings[0].Text != "Check camera battery." || first.Findings[0].TrialRevision != 1 {
		t.Fatalf("incorrect initial finding: %+v", first)
	}
	request(t, handler, "POST", desk+"/findings", input, 409)
	request(t, handler, "PUT", "/trials/dock-practice/marks", fixture(t, "camera-shift.json"), 200)

	handler = reopen(t, directory)
	resolve := desk + "/findings/1/resolve"
	stale := []byte(`{"version":{"trial":1,"inspection":1},"text":"Battery changed."}`)
	request(t, handler, "POST", resolve, stale, 409)
	current := []byte(`{"version":{"trial":2,"inspection":1},"text":"Battery changed."}`)
	request(t, handler, "POST", resolve, current, 200)
	handler = reopen(t, directory)
	last := parseResponse[deskSnapshot](t, request(t, handler, "GET", desk, nil, 200))
	if last.Brief.FindingCounts.Resolved != 1 || last.Brief.FindingCounts.OtherRevision != 1 ||
		last.Brief.Inspection.Version != 2 || last.Brief.Inspection.Findings[0].Resolution.TrialRevision != 2 {
		t.Fatalf("inspection history not preserved: %+v", last.Brief)
	}
	request(t, handler, "GET", "/trials/dock-practice", nil, 200)
}

func TestCatalogCursorsAndEmbeddedPage(t *testing.T) {
	handler := reopen(t, t.TempDir())
	in := string(fixture(t, "dock.json"))
	for _, id := range []string{"deck-a", "deck-b", "deck-c"} {
		data := []byte(strings.Replace(in, "dock-practice", id, 1))
		request(t, handler, http.MethodPost, "/trials", data, 201)
	}
	base := "/workshop/catalog"
	page := request(t, handler, "GET", base+"?size=2", nil, 200)
	if got := strings.TrimSpace(string(page)); got != `{"trials":["deck-a","deck-b"],"next":"deck-b"}` {
		t.Fatal(got)
	}
	page = request(t, handler, "GET", base+"?size=2&after=deck-b", nil, 200)
	if got := strings.TrimSpace(string(page)); got != `{"trials":["deck-c"]}` {
		t.Fatal(got)
	}
	request(t, handler, "GET", base+"?size=41", nil, 400)
	for _, path := range []string{"/workshop/", "/workshop/assets/workshop.css", "/workshop/assets/desk.mjs"} {
		if len(request(t, handler, "GET", path, nil, 200)) < 100 {
			t.Fatalf("embedded page incomplete at %s", path)
		}
	}
}
