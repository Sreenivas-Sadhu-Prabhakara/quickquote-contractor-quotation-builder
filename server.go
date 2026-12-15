package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/quickquote-contractor-quotation-builder/internal/quote"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large: a job with two hundred rooms is well inside this.
const maxBodyBytes = 4 << 20 // 4 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no other origin involved and
// no outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A local tool still sets the headers that stop a stray page in another
	// tab from reading somebody's rate card.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/quote", s.handleQuote)
	s.mux.HandleFunc("GET /api/quote.csv", s.handleQuoteCSV)

	s.mux.HandleFunc("PUT /api/job", s.handlePutJob)
	s.mux.HandleFunc("POST /api/job", s.handleNewJob)
	s.mux.HandleFunc("DELETE /api/job", s.handleDeleteJob)
	s.mux.HandleFunc("POST /api/job/current", s.handleSetCurrent)
	s.mux.HandleFunc("POST /api/job/issue", s.handleIssue)

	s.mux.HandleFunc("PUT /api/norm", s.handlePutNorm)
	s.mux.HandleFunc("PUT /api/rate", s.handlePutRate)
	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
	s.mux.HandleFunc("POST /api/figures", s.handleFigures)
}

// ---------- reads ----------

type stateResponse struct {
	DataFile    string              `json:"dataFile"`
	Today       string              `json:"today"`
	Contractor  quote.Party         `json:"contractor"`
	Footer      string              `json:"footer"`
	Currency    string              `json:"currency"`
	Rates       []quote.RateItem    `json:"rates"`
	Norms       []quote.Norm        `json:"norms"`
	Jobs        []jobSummary        `json:"jobs"`
	CurrentRef  string              `json:"currentRef"`
	Job         *quote.Job          `json:"job"`
	Packages    []quote.WorkPackage `json:"packages"`
	TaxProfiles []quote.TaxProfile  `json:"taxProfiles"`
	Units       []string            `json:"units"`
	Kinds       []kindInfo          `json:"kinds"`
	Bases       []baseInfo          `json:"bases"`
	Terms       []string            `json:"defaultTerms"`
	Rounding    string              `json:"rounding"`
	Basis       string              `json:"basis"`
	CheckNote   string              `json:"checkNote"`
	DemoLoaded  bool                `json:"demoLoaded"`
}

type jobSummary struct {
	Ref      string          `json:"ref"`
	Client   string          `json:"client"`
	Status   quote.JobStatus `json:"status"`
	QuotedOn string          `json:"quotedOn"`
	Rooms    int             `json:"rooms"`
	Packages int             `json:"packages"`
}

type kindInfo struct {
	Code  quote.LineKind `json:"code"`
	Label string         `json:"label"`
}

type baseInfo struct {
	Code  quote.BaseMeasure `json:"code"`
	Label string            `json:"label"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		DataFile:    s.store.Path(),
		Today:       time.Now().Format("2006-01-02"),
		Packages:    quote.Packages(),
		TaxProfiles: quote.TaxProfiles(),
		Terms:       append([]string{}, quote.DefaultTerms...),
		Rounding:    quote.RoundingNote,
		Basis:       quote.BasisNote,
		CheckNote:   quote.CheckNote,
		Jobs:        []jobSummary{},
	}
	for _, unit := range quote.AllUnits() {
		out.Units = append(out.Units, string(unit))
	}
	for _, kind := range quote.AllLineKinds() {
		out.Kinds = append(out.Kinds, kindInfo{Code: kind, Label: kind.Label()})
	}
	for _, base := range quote.AllBaseMeasures() {
		out.Bases = append(out.Bases, baseInfo{Code: base, Label: base.Label()})
	}

	s.store.Read(func(d *quote.Document) {
		out.Contractor = d.Contractor
		out.Footer = d.Footer
		out.Currency = d.Rates.Currency
		out.Rates = d.Rates.Sorted()
		out.Norms = d.Norms.Sorted()
		out.CurrentRef = d.CurrentRef
		for _, job := range d.Jobs {
			out.Jobs = append(out.Jobs, jobSummary{
				Ref: job.Ref, Client: job.Client.Name, Status: job.Status,
				QuotedOn: job.QuotedOn, Rooms: len(job.Rooms), Packages: len(job.Selections),
			})
		}
		if current, ok := d.CopyJob(d.CurrentRef); ok {
			out.Job = &current
		}
		for _, norm := range d.Norms.Norms {
			if strings.HasPrefix(norm.Source, "DEMONSTRATION") {
				out.DemoLoaded = true
			}
		}
		for _, item := range d.Rates.Items {
			if strings.HasPrefix(item.Note, "DEMONSTRATION") {
				out.DemoLoaded = true
			}
		}
	})
	writeJSON(w, http.StatusOK, out)
}

// expansionFor runs the engine over one quotation, reporting a missing
// reference by name rather than quoting an empty job.
func (s *Server) expansionFor(ref string) (quote.Expansion, quote.Job, quote.Party, string, error) {
	var (
		expansion  quote.Expansion
		job        quote.Job
		contractor quote.Party
		footer     string
		err        error
	)
	s.store.Read(func(d *quote.Document) {
		if ref == "" {
			err = fmt.Errorf("no quotation is open")
			return
		}
		found, ok := d.CopyJob(ref)
		if !ok {
			err = fmt.Errorf("there is no quotation with the reference %q", ref)
			return
		}
		job = found
		contractor = d.Contractor
		footer = d.Footer
		expansion, err = quote.Expand(job, d.Norms, d.Rates)
	})
	return expansion, job, contractor, footer, err
}

type quoteResponse struct {
	Job        quote.Job       `json:"job"`
	Contractor quote.Party     `json:"contractor"`
	Footer     string          `json:"footer"`
	Expansion  quote.Expansion `json:"expansion"`
	PreparedOn string          `json:"preparedOn"`
}

func (s *Server) handleQuote(w http.ResponseWriter, r *http.Request) {
	ref := s.refParam(r)
	expansion, job, contractor, footer, err := s.expansionFor(ref)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, quoteResponse{
		Job: job, Contractor: contractor, Footer: footer, Expansion: expansion,
		PreparedOn: time.Now().Format("2006-01-02 15:04"),
	})
}

func (s *Server) handleQuoteCSV(w http.ResponseWriter, r *http.Request) {
	ref := s.refParam(r)
	expansion, job, _, _, err := s.expansionFor(ref)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="quotation-lines.csv"`)
	// The status line goes out with the first byte, so a write that fails
	// part-way can only stop. Nothing is lost: an export touches no data.
	_ = quote.WriteLinesCSV(w, job, expansion)
}

// ---------- writes ----------

func (s *Server) handlePutJob(w http.ResponseWriter, r *http.Request) {
	var in quote.Job
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(d *quote.Document) error { return d.PutJob(in) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handleNewJob(w http.ResponseWriter, r *http.Request) {
	ref := strings.TrimSpace(r.URL.Query().Get("ref"))
	if ref == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("a new quotation needs a reference of your own"))
		return
	}
	if err := s.store.Write(func(d *quote.Document) error {
		if d.FindJob(ref) != nil {
			return fmt.Errorf("there is already a quotation with the reference %q", ref)
		}
		job := quote.NewJob(ref)
		job.QuotedOn = time.Now().Format("2006-01-02")
		return d.PutJob(job)
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handleDeleteJob(w http.ResponseWriter, r *http.Request) {
	ref := strings.TrimSpace(r.URL.Query().Get("ref"))
	if err := s.store.Write(func(d *quote.Document) error { return d.RemoveJob(ref) }); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handleSetCurrent(w http.ResponseWriter, r *http.Request) {
	ref := strings.TrimSpace(r.URL.Query().Get("ref"))
	if err := s.store.Write(func(d *quote.Document) error {
		if d.FindJob(ref) == nil {
			return fmt.Errorf("there is no quotation with the reference %q", ref)
		}
		d.CurrentRef = ref
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	s.handleState(w, r)
}

type issueResponse struct {
	Ref      string          `json:"ref"`
	Status   quote.JobStatus `json:"status"`
	IssuedOn string          `json:"issuedOn"`
	Blockers []string        `json:"blockers"`
}

// handleIssue marks a quotation issued, and refuses while anything about it is
// unverified. This is the structural part of the unverified state: it is not a
// warning somebody can read past, it stops the quotation going out.
func (s *Server) handleIssue(w http.ResponseWriter, r *http.Request) {
	ref := strings.TrimSpace(r.URL.Query().Get("ref"))
	out := issueResponse{Ref: ref, Blockers: []string{}}
	if err := s.store.Write(func(d *quote.Document) error {
		job := d.FindJob(ref)
		if job == nil {
			return fmt.Errorf("there is no quotation with the reference %q", ref)
		}
		expansion, err := quote.Expand(*job, d.Norms, d.Rates)
		if err != nil {
			return err
		}
		if len(expansion.IssueBlockers) > 0 {
			out.Blockers = expansion.IssueBlockers
			return fmt.Errorf("this quotation is still a draft")
		}
		job.Status = quote.StatusIssued
		// The date the tool recorded the issue, which is not the date the
		// contractor put on the quotation. Both are printed, both are labelled.
		job.IssuedOn = time.Now().Format("2006-01-02 15:04")
		out.Status, out.IssuedOn = job.Status, job.IssuedOn
		return nil
	}); err != nil {
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "blockers": out.Blockers})
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handlePutNorm(w http.ResponseWriter, r *http.Request) {
	var in quote.Norm
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(d *quote.Document) error { return d.Norms.Put(in) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handlePutRate(w http.ResponseWriter, r *http.Request) {
	var in quote.RateItem
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(d *quote.Document) error { return d.Rates.Put(in) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

type settingsRequest struct {
	Contractor *quote.Party `json:"contractor"`
	Footer     *string      `json:"footer"`
	Currency   *string      `json:"currency"`
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(d *quote.Document) error {
		if in.Contractor != nil {
			if len(in.Contractor.Name) > quote.MaxTextLen || len(in.Contractor.Address) > quote.MaxLongTextLen ||
				len(in.Contractor.Contact) > quote.MaxTextLen || len(in.Contractor.Registration) > quote.MaxTextLen {
				return fmt.Errorf("one of your own details is longer than this tool keeps")
			}
			d.Contractor = *in.Contractor
		}
		if in.Footer != nil {
			if len(*in.Footer) > quote.MaxLongTextLen {
				return fmt.Errorf("the footer is too long")
			}
			d.Footer = *in.Footer
		}
		if in.Currency != nil {
			currency := strings.ToUpper(strings.TrimSpace(*in.Currency))
			if currency != "INR" && currency != "PHP" {
				return fmt.Errorf("%q is not a currency this tool holds: use INR or PHP", *in.Currency)
			}
			d.Rates.Currency = currency
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

// handleFigures loads or clears the demonstration figures. They exist so the
// engine can be seen working before the contractor has typed a single norm,
// and every one of them is stamped and keeps the quotation in draft.
func (s *Server) handleFigures(w http.ResponseWriter, r *http.Request) {
	action := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("action")))
	if err := s.store.Write(func(d *quote.Document) error {
		switch action {
		case "demo":
			d.Norms.LoadDemoValues()
			d.Rates.LoadDemoRates()
			return nil
		case "clear":
			d.Norms.ClearValues()
			d.Rates.ClearPrices()
			return nil
		}
		return fmt.Errorf("%q is not an action: use demo or clear", action)
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

// ---------- plumbing ----------

// refParam reads which quotation is being asked about, falling back to the one
// the interface last opened.
func (s *Server) refParam(r *http.Request) string {
	if ref := strings.TrimSpace(r.URL.Query().Get("ref")); ref != "" {
		return ref
	}
	var current string
	s.store.Read(func(d *quote.Document) { current = d.CurrentRef })
	return current
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
