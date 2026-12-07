package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"relayclock/internal/api"
	"relayclock/internal/domain"
	"relayclock/internal/journal"
	"relayclock/internal/report"
)

const trialURL = "/trials/dock-practice"

func fixture(t *testing.T, file string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "examples", file))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func request(t *testing.T, handler http.Handler, method, path string, body []byte, status int) []byte {
	t.Helper()
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest(method, path, bytes.NewReader(body)))
	if res.Code != status {
		t.Fatalf("%s %s: got %d want %d: %s", method, path, res.Code, status, res.Body)
	}
	return res.Body.Bytes()
}

func readReview(t *testing.T, handler http.Handler) report.Review {
	t.Helper()
	var review report.Review
	raw := request(t, handler, http.MethodGet, trialURL+"/replay", nil, 200)
	if err := json.Unmarshal(raw, &review); err != nil {
		t.Fatal(err)
	}
	return review
}

func reopen(t *testing.T, dir string) http.Handler {
	t.Helper()
	store, err := journal.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return api.Handler(store)
}

func TestDockPractice(t *testing.T) {
	dir := t.TempDir()
	handler := reopen(t, dir)
	request(t, handler, http.MethodPost, "/trials", fixture(t, "dock.json"), 201)
	first := readReview(t, handler)
	if first.Replay.Revision != 1 || len(first.Splits) != 4 {
		t.Fatalf("unexpected import: %#v", first)
	}
	if bounds := first.Splits[0].Exchange.Time; bounds == nil || *bounds != (domain.Bounds{Lo: 38, Hi: 122}) {
		t.Fatalf("initial exchange got %v", bounds)
	}
	laneFive := first.Replay.Boundaries[2]
	if laneFive.Touch.Status != "ambiguous" || len(laneFive.Touch.Candidates) != 2 ||
		laneFive.Leave.Status != "missing" || first.Splits[3].Swim.Time != nil {
		t.Fatalf("unexpected lane five evidence: %#v", laneFive)
	}
	for _, o := range first.Replay.Observations {
		if o.Signal.ID == "l5-spare" && (o.Time != nil || o.Status != "uncalibrated") {
			t.Fatalf("uncalibrated camera projected: %#v", o)
		}
	}
	request(t, handler, http.MethodPut, trialURL+"/marks", fixture(t, "camera-shift.json"), 200)
	request(t, handler, http.MethodPut, trialURL+"/marks", fixture(t, "camera-shift.json"), 409)
	request(t, handler, http.MethodPost, trialURL+"/signals", fixture(t, "late-frame.json"), 200)
	handler = reopen(t, dir)
	result := readReview(t, handler)
	if bounds := result.Splits[3].Swim.Time; bounds == nil || *bounds != (domain.Bounds{Lo: 30598, Hi: 30682}) {
		t.Fatalf("late frame did not complete second swim: %#v", result.Splits[3])
	}
	csv := request(t, handler, http.MethodGet, trialURL+"/splits.csv", nil, 200)
	if want := fixture(t, "dock-r3.csv"); !bytes.Equal(csv, bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))) {
		t.Fatalf("CSV differs:\n%s", csv)
	}
}

func TestInvalidBatchKeepsSnapshot(t *testing.T) {
	handler := reopen(t, t.TempDir())
	before := request(t, handler, http.MethodPost, "/trials", fixture(t, "dock.json"), 201)
	payload := []byte(`{"revision":1,"signals":[
	  {"id":"valid","source":"cam","lane":"L4","kind":"leave","raw":759},
	  {"id":"horn","source":"deck","kind":"start","raw":1010}
	]}`)
	request(t, handler, http.MethodPost, trialURL+"/signals", payload, 400)
	request(t, handler, http.MethodPut, trialURL+"/marks", []byte(`{"revision":1,"marks":null}`), 400)
	after := request(t, handler, http.MethodGet, trialURL, nil, 200)
	if !bytes.Equal(before, after) {
		t.Fatal("invalid input changed raw snapshot")
	}
	request(t, handler, http.MethodPut, trialURL+"/marks", []byte(`{"revision":1,"marks":[]}`), 200)
	result := readReview(t, handler)
	if result.Replay.Start.Signal != "horn" || result.Replay.Boundaries[0].Touch.Status != "missing" {
		t.Fatal("clearing calibration should leave the reference start and suppress uncalibrated touches")
	}
}
