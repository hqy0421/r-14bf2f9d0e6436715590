package api

import (
	"bytes"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"relayclock/internal/domain"
	"relayclock/internal/exchange"
	"relayclock/internal/journal"
	"relayclock/internal/report"
)

func (s server) mountWorkshop(mux *http.ServeMux) {
	mux.HandleFunc("GET /workshop/{$}", workshopPage)
	mux.HandleFunc("GET /workshop/assets/{asset}", workshopAsset)
	mux.HandleFunc("GET /workshop/catalog", s.catalog)
	mux.HandleFunc("GET /trials/{id}/workshop", s.workshop)
	mux.HandleFunc("GET /trials/{id}/workshop/{sheet}", s.workshopCSV)
	mux.HandleFunc("POST /trials/{id}/workshop/findings", s.addFinding)
	mux.HandleFunc("POST /trials/{id}/workshop/findings/{number}/resolve", s.resolveFinding)
	mux.HandleFunc("PUT /trials/{id}/workshop/selections/{lane}/{leg}", s.selectTouch)
	mux.HandleFunc("POST /trials/{id}/workshop/selections/{lane}/{leg}/withdraw", s.withdrawTouch)
}

func (s server) catalog(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	after := q.Get("after")
	if after != "" && !domain.ValidID(after) {
		fail(w, fmt.Errorf("%w: invalid trial cursor", domain.ErrInvalid))
		return
	}
	limit := journal.CatalogSize
	if size := q.Get("size"); size != "" {
		value, err := strconv.Atoi(size)
		if err != nil || value < 1 || value > journal.CatalogSize {
			fail(w, fmt.Errorf("%w: catalog size must be 1 through %d", domain.ErrInvalid, journal.CatalogSize))
			return
		}
		limit = value
	}
	result, err := s.store.ListTrials(after, limit)
	if err != nil {
		fail(w, err)
		return
	}
	respond(w, http.StatusOK, result)
}

type deskSnapshot struct {
	Brief  report.Brief  `json:"brief"`
	Review report.Review `json:"review"`
}

func (s server) buildDesk(id string) (deskSnapshot, error) {
	t, inspections, selections, err := s.store.ReadWorkshop(id)
	if err != nil {
		return deskSnapshot{}, err
	}
	brief, review := report.BuildBrief(t, inspections, selections)
	return deskSnapshot{Brief: brief, Review: review}, nil
}

func (s server) workshop(w http.ResponseWriter, r *http.Request) {
	data, err := s.buildDesk(r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	respond(w, http.StatusOK, data)
}

func (s server) workshopCSV(w http.ResponseWriter, r *http.Request) {
	sheet := r.PathValue("sheet")
	if sheet != "calibration.csv" && sheet != "lanes.csv" && sheet != "readings.csv" {
		http.NotFound(w, r)
		return
	}
	data, err := s.buildDesk(r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	if revision := r.URL.Query().Get("revision"); revision != "" &&
		revision != strconv.FormatUint(data.Brief.Revision, 10) {
		fail(w, fmt.Errorf("%w: reload the workshop before exporting", journal.ErrConflict))
		return
	}
	var buf bytes.Buffer
	switch sheet {
	case "calibration.csv":
		err = report.WriteCalibrationCSV(&buf, data.Brief)
	case "lanes.csv":
		err = report.WriteLaneCSV(&buf, data.Brief)
	case "readings.csv":
		query := r.URL.Query()
		filter := report.ReadingFilter{
			Lane: query.Get("lane"), Source: query.Get("source"),
			Status: query.Get("status"), Search: query.Get("search"),
		}
		if !filter.Validate() {
			fail(w, fmt.Errorf("%w: invalid observation filter", domain.ErrInvalid))
			return
		}
		err = report.WriteReadingsCSV(&buf, data.Review.Replay, filter)
	}
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(
		`attachment; filename="%s-r%d-%s"`, data.Brief.Trial, data.Brief.Revision, sheet,
	))
	_, _ = w.Write(buf.Bytes())
}

type newFinding struct {
	Version journal.WorkshopVersion `json:"version"`
	domain.FindingInput
}

type newResolution struct {
	Version journal.WorkshopVersion `json:"version"`
	Text    string                  `json:"text"`
}

func (s server) addFinding(w http.ResponseWriter, r *http.Request) {
	var input newFinding
	if err := decode(w, r, &input); err != nil {
		fail(w, err)
		return
	}
	current, err := s.store.RecordFinding(r.PathValue("id"), input.Version, input.FindingInput)
	if err != nil {
		fail(w, err)
		return
	}
	respond(w, http.StatusCreated, current)
}

func (s server) resolveFinding(w http.ResponseWriter, r *http.Request) {
	number, err := strconv.ParseUint(r.PathValue("number"), 10, 64)
	if err != nil || number == 0 || number > domain.MaxFindings {
		fail(w, fmt.Errorf("%w: invalid finding number", domain.ErrInvalid))
		return
	}
	var input newResolution
	if err := decode(w, r, &input); err != nil {
		fail(w, err)
		return
	}
	current, err := s.store.ResolveFinding(r.PathValue("id"), input.Version, number, input.Text)
	if err != nil {
		fail(w, err)
		return
	}
	respond(w, http.StatusOK, current)
}

type touchChoice struct {
	Version journal.SelectionVersion `json:"version"`
	Signal  string                   `json:"signal"`
}

type choiceVersion struct {
	Version journal.SelectionVersion `json:"version"`
}

// boundaryRef reads the lane and leg path values of a selection route.
func boundaryRef(r *http.Request) (string, int, error) {
	lane := r.PathValue("lane")
	if !domain.ValidID(lane) {
		return "", 0, fmt.Errorf("%w: invalid lane id", domain.ErrInvalid)
	}
	leg, err := strconv.Atoi(r.PathValue("leg"))
	if err != nil || leg < 1 {
		return "", 0, fmt.Errorf("%w: invalid leg number", domain.ErrInvalid)
	}
	return lane, leg, nil
}

func (s server) selectTouch(w http.ResponseWriter, r *http.Request) {
	lane, leg, err := boundaryRef(r)
	if err != nil {
		fail(w, err)
		return
	}
	var input touchChoice
	if err := decode(w, r, &input); err != nil {
		fail(w, err)
		return
	}
	current, err := s.store.UpdateSelections(r.PathValue("id"), input.Version, func(t domain.Trial, sel *domain.Selections) error {
		if err := exchange.QualifiedTouch(t, lane, leg, input.Signal); err != nil {
			return err
		}
		return sel.Select(t, lane, leg, input.Signal, time.Now())
	})
	if err != nil {
		fail(w, err)
		return
	}
	respond(w, http.StatusOK, current)
}

func (s server) withdrawTouch(w http.ResponseWriter, r *http.Request) {
	lane, leg, err := boundaryRef(r)
	if err != nil {
		fail(w, err)
		return
	}
	var input choiceVersion
	if err := decode(w, r, &input); err != nil {
		fail(w, err)
		return
	}
	current, err := s.store.UpdateSelections(r.PathValue("id"), input.Version, func(_ domain.Trial, sel *domain.Selections) error {
		return sel.Withdraw(lane, leg)
	})
	if err != nil {
		fail(w, err)
		return
	}
	respond(w, http.StatusOK, current)
}
