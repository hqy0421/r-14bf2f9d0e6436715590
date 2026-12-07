package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"

	"relayclock/internal/domain"
	"relayclock/internal/exchange"
	"relayclock/internal/journal"
	"relayclock/internal/report"
)

type server struct {
	store *journal.Store
}

func Handler(store *journal.Store) http.Handler {
	s := server{store: store}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.help)
	mux.HandleFunc("POST /trials", s.create)
	mux.HandleFunc("GET /trials/{id}", s.raw)
	mux.HandleFunc("POST /trials/{id}/signals", s.appendSignals)
	mux.HandleFunc("PUT /trials/{id}/marks", s.setMarks)
	mux.HandleFunc("GET /trials/{id}/replay", s.replay)
	mux.HandleFunc("GET /trials/{id}/splits.csv", s.splitsCSV)
	s.mountWorkshop(mux)
	return mux
}

func (s server) help(w http.ResponseWriter, r *http.Request) {
	respond(w, http.StatusOK, map[string]any{
		"service": "RelayClock",
		"operations": []string{
			"POST /trials", "GET /trials/{id}", "POST /trials/{id}/signals", "PUT /trials/{id}/marks",
			"GET /trials/{id}/replay", "GET /trials/{id}/splits.csv",
		},
	})
}

func (s server) create(w http.ResponseWriter, r *http.Request) {
	var t domain.Trial
	if err := decode(w, r, &t); err != nil {
		fail(w, err)
		return
	}
	trial, err := s.store.Create(t)
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Location", "/trials/"+trial.ID)
	respond(w, http.StatusCreated, trial)
}

func (s server) raw(w http.ResponseWriter, r *http.Request) {
	trial, err := s.store.Read(r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	respond(w, http.StatusOK, trial)
}

func (s server) appendSignals(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Revision uint64          `json:"revision"`
		Signals  []domain.Signal `json:"signals"`
	}
	if err := decode(w, r, &body); err != nil {
		fail(w, err)
		return
	}
	t, err := s.store.AppendSignals(r.PathValue("id"), body.Revision, body.Signals)
	if err != nil {
		fail(w, err)
		return
	}
	respond(w, http.StatusOK, t)
}

func (s server) setMarks(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Revision uint64        `json:"revision"`
		Marks    []domain.Mark `json:"marks"`
	}
	if err := decode(w, r, &body); err != nil {
		fail(w, err)
		return
	}
	if body.Marks == nil {
		fail(w, fmt.Errorf("%w: supply a marks array; [] clears calibration", domain.ErrInvalid))
		return
	}
	t, err := s.store.SetMarks(r.PathValue("id"), body.Revision, body.Marks)
	if err != nil {
		fail(w, err)
		return
	}
	respond(w, http.StatusOK, t)
}

func (s server) replay(w http.ResponseWriter, r *http.Request) {
	review, err := s.loadReview(r)
	if err != nil {
		fail(w, err)
		return
	}
	respond(w, http.StatusOK, review)
}

func (s server) splitsCSV(w http.ResponseWriter, r *http.Request) {
	review, err := s.loadReview(r)
	if err != nil {
		fail(w, err)
		return
	}
	var data bytes.Buffer
	if err := report.WriteCSV(&data, review); err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename="+review.Replay.Trial+"-splits.csv")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data.Bytes())
}

func (s server) loadReview(r *http.Request) (report.Review, error) {
	t, selections, err := s.store.ReadReview(r.PathValue("id"))
	if err != nil {
		return report.Review{}, err
	}
	return report.Assemble(exchange.Build(t, selections)), nil
}

func decode(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(dst); err != nil {
		return fmt.Errorf("%w: %w", domain.ErrInvalid, err)
	}
	var extra json.RawMessage
	if err := d.Decode(&extra); err != io.EOF {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			return err
		}
		return fmt.Errorf("%w: expected one JSON document", domain.ErrInvalid)
	}
	return nil
}

func fail(w http.ResponseWriter, err error) {
	status, message := http.StatusInternalServerError, "could not access trial"
	var limit *http.MaxBytesError
	switch {
	case errors.As(err, &limit):
		status, message = http.StatusRequestEntityTooLarge, limit.Error()
	case errors.Is(err, domain.ErrInvalid):
		status, message = http.StatusBadRequest, err.Error()
	case errors.Is(err, journal.ErrNotFound):
		status, message = http.StatusNotFound, err.Error()
	case errors.Is(err, journal.ErrExists), errors.Is(err, journal.ErrConflict):
		status, message = http.StatusConflict, err.Error()
	default:
		log.Print(err)
	}
	respond(w, status, map[string]string{"error": message})
}

func respond(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Print(err)
	}
}
