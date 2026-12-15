package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/quickquote-contractor-quotation-builder/internal/quote"
)

func newTestServer(t *testing.T) (*Server, *Store) {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "quickquote-data.json"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		t.Fatalf("the interface is not embedded: %v", err)
	}
	return NewServer(store, ui), store
}

func call(t *testing.T, server *Server, method, target string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshalling the request: %v", err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	request := httptest.NewRequest(method, target, reader)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, request)
	return recorder
}

func decode[T any](t *testing.T, recorder *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(recorder.Body.Bytes(), &out); err != nil {
		t.Fatalf("the response is not the JSON this tool sends: %v\n%s", err, recorder.Body.String())
	}
	return out
}

// The interface itself is served from the binary, so there is nothing to fetch
// from anywhere else.
func TestTheInterfaceIsServedFromTheBinary(t *testing.T) {
	server, _ := newTestServer(t)
	recorder := call(t, server, http.MethodGet, "/", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET / = %d", recorder.Code)
	}
	page := recorder.Body.String()
	if !strings.Contains(page, "<title>") {
		t.Fatal("the page served has no title")
	}
	for _, forbidden := range []string{"http://", "https://cdn", "//cdn."} {
		if strings.Contains(page, forbidden) {
			t.Errorf("the page references %q, and this tool makes no outbound request", forbidden)
		}
	}
}

func TestStateCarriesTheCatalogueAndTheEmptyFiles(t *testing.T) {
	server, store := newTestServer(t)
	recorder := call(t, server, http.MethodGet, "/api/state", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /api/state = %d: %s", recorder.Code, recorder.Body.String())
	}
	state := decode[stateResponse](t, recorder)
	if len(state.Packages) == 0 {
		t.Error("no work packages were sent to the interface")
	}
	if len(state.Norms) == 0 || len(state.Rates) == 0 {
		t.Error("the norms file and the rate card were not sent to the interface")
	}
	for _, norm := range state.Norms {
		if norm.Set() {
			t.Errorf("norm %s arrived with a value in it", norm.Key)
		}
	}
	for _, item := range state.Rates {
		if item.Priced {
			t.Errorf("rate %s arrived priced", item.Code)
		}
	}
	if state.DataFile != store.Path() {
		t.Error("the interface was not told which file it is editing")
	}
	if state.CheckNote == "" || state.Rounding == "" || state.Basis == "" {
		t.Error("the interface was not sent the rounding, the tax basis or the check-the-rules warning")
	}
	if state.DemoLoaded {
		t.Error("a new document reports demonstration figures")
	}
}

// The whole flow: start a quotation, measure a room, pick a package, see the
// gaps, load the demonstration figures, be refused an issue, then be allowed
// one once the figures are the contractor's own.
func TestQuotationFlowAndTheIssueGate(t *testing.T) {
	server, _ := newTestServer(t)

	if recorder := call(t, server, http.MethodPost, "/api/job?ref=Q-1", nil); recorder.Code != http.StatusOK {
		t.Fatalf("creating a quotation = %d: %s", recorder.Code, recorder.Body.String())
	}
	if recorder := call(t, server, http.MethodPost, "/api/job?ref=Q-1", nil); recorder.Code != http.StatusBadRequest {
		t.Fatalf("creating the same reference twice = %d, want 400", recorder.Code)
	}
	if recorder := call(t, server, http.MethodPost, "/api/job", nil); recorder.Code != http.StatusBadRequest {
		t.Fatalf("creating a quotation with no reference = %d, want 400", recorder.Code)
	}

	state := decode[stateResponse](t, call(t, server, http.MethodGet, "/api/state", nil))
	job := *state.Job
	job.Rooms = []quote.Room{{
		Name: "Hall", Count: 1, Height: 3_000,
		Parts: []quote.Part{{Length: 4_000, Width: 3_000}},
		Openings: []quote.Opening{
			{Label: "door", Count: 1, Width: 900, Height: 2_100, Deduct: true},
		},
	}}
	job.Selections = []quote.Selection{{PackageCode: "floor-tiling", Times: 1}}
	job.Tax.Rates = map[quote.LineKind]quote.BasisPoints{quote.KindMaterial: 1_800, quote.KindLabour: 1_800}
	if recorder := call(t, server, http.MethodPut, "/api/job", job); recorder.Code != http.StatusOK {
		t.Fatalf("saving the quotation = %d: %s", recorder.Code, recorder.Body.String())
	}

	// Nothing is filled in, so nothing prices and everything says why.
	response := decode[quoteResponse](t, call(t, server, http.MethodGet, "/api/quote?ref=Q-1", nil))
	if response.Expansion.Complete {
		t.Fatal("an unfilled tool produced a complete quotation")
	}
	if response.Expansion.Totals.Subtotal != 0 {
		t.Fatalf("an unfilled tool priced %s", response.Expansion.Totals.Subtotal.String())
	}
	if len(response.Expansion.Problems) == 0 {
		t.Fatal("nothing explains why the quotation did not price")
	}

	// The demonstration figures price it, and keep it in draft.
	if recorder := call(t, server, http.MethodPost, "/api/figures?action=demo", nil); recorder.Code != http.StatusOK {
		t.Fatalf("loading the demonstration figures = %d: %s", recorder.Code, recorder.Body.String())
	}
	response = decode[quoteResponse](t, call(t, server, http.MethodGet, "/api/quote?ref=Q-1", nil))
	if !response.Expansion.Complete {
		t.Fatalf("the demonstration figures did not price: %+v", response.Expansion.Problems)
	}
	if !response.Expansion.DemoFigures {
		t.Fatal("the quotation does not report that it is built on demonstration figures")
	}
	if len(response.Expansion.Totals.Discrepancies) != 0 {
		t.Fatalf("the totals do not reconcile: %v", response.Expansion.Totals.Discrepancies)
	}

	recorder := call(t, server, http.MethodPost, "/api/job/issue?ref=Q-1", nil)
	if recorder.Code != http.StatusConflict {
		t.Fatalf("issuing a draft = %d, want 409", recorder.Code)
	}
	refusal := decode[struct {
		Error    string   `json:"error"`
		Blockers []string `json:"blockers"`
	}](t, recorder)
	if len(refusal.Blockers) == 0 {
		t.Fatal("the refusal does not say what is blocking the issue")
	}
	if !strings.Contains(strings.Join(refusal.Blockers, " | "), "demonstration") {
		t.Fatalf("the refusal %v does not mention the demonstration figures", refusal.Blockers)
	}

	// Now make every figure the contractor's own and confirm the tax.
	state = decode[stateResponse](t, call(t, server, http.MethodGet, "/api/state", nil))
	for _, norm := range state.Norms {
		norm.Source = "our own data sheets and measurements, January 2026"
		norm.Verified = true
		if recorder := call(t, server, http.MethodPut, "/api/norm", norm); recorder.Code != http.StatusOK {
			t.Fatalf("confirming norm %s = %d: %s", norm.Key, recorder.Code, recorder.Body.String())
		}
	}
	for _, item := range state.Rates {
		item.Note = "our own rate"
		if recorder := call(t, server, http.MethodPut, "/api/rate", item); recorder.Code != http.StatusOK {
			t.Fatalf("saving rate %s = %d: %s", item.Code, recorder.Code, recorder.Body.String())
		}
	}
	state = decode[stateResponse](t, call(t, server, http.MethodGet, "/api/state", nil))
	confirmed := *state.Job
	confirmed.Tax.Source = "confirmed with our accountant, January 2026"
	confirmed.Tax.Confirmed = true
	confirmed.AdvanceBP = 3_000
	if recorder := call(t, server, http.MethodPut, "/api/job", confirmed); recorder.Code != http.StatusOK {
		t.Fatalf("confirming the tax = %d: %s", recorder.Code, recorder.Body.String())
	}

	recorder = call(t, server, http.MethodPost, "/api/job/issue?ref=Q-1", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("issuing a confirmed quotation = %d: %s", recorder.Code, recorder.Body.String())
	}
	issued := decode[issueResponse](t, recorder)
	if issued.Status != quote.StatusIssued || issued.IssuedOn == "" {
		t.Fatalf("the quotation was not recorded as issued: %+v", issued)
	}

	// And the export carries the lines with their derivations.
	recorder = call(t, server, http.MethodGet, "/api/quote.csv?ref=Q-1", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /api/quote.csv = %d", recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/csv") {
		t.Errorf("the export came back as %q", got)
	}
	csvText := recorder.Body.String()
	if !strings.Contains(csvText, "derivation") || !strings.Contains(csvText, "wastage") {
		t.Error("the export does not carry the derivation")
	}
}

func TestMissingQuotationIsReportedNotInvented(t *testing.T) {
	server, _ := newTestServer(t)
	for _, target := range []string{"/api/quote?ref=nope", "/api/quote.csv?ref=nope"} {
		if recorder := call(t, server, http.MethodGet, target, nil); recorder.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", target, recorder.Code)
		}
	}
	if recorder := call(t, server, http.MethodDelete, "/api/job?ref=nope", nil); recorder.Code != http.StatusNotFound {
		t.Errorf("deleting a quotation that does not exist = %d, want 404", recorder.Code)
	}
	if recorder := call(t, server, http.MethodPost, "/api/job/current?ref=nope", nil); recorder.Code != http.StatusNotFound {
		t.Errorf("opening a quotation that does not exist = %d, want 404", recorder.Code)
	}
	if recorder := call(t, server, http.MethodPost, "/api/job/issue?ref=nope", nil); recorder.Code != http.StatusConflict {
		t.Errorf("issuing a quotation that does not exist = %d, want 409", recorder.Code)
	}
}

func TestBadRequestsAreRefusedWithAReason(t *testing.T) {
	server, _ := newTestServer(t)
	cases := []struct {
		name   string
		method string
		target string
		body   any
	}{
		{name: "an unknown figures action", method: http.MethodPost, target: "/api/figures?action=guess"},
		{name: "a currency this tool does not hold", method: http.MethodPut, target: "/api/settings",
			body: map[string]any{"currency": "USD"}},
		{name: "a norm with an impossible value", method: http.MethodPut, target: "/api/norm",
			body: map[string]any{"key": "tile.wastage", "value": 9_000_000_000}},
		{name: "a rate with no unit", method: http.MethodPut, target: "/api/rate",
			body: map[string]any{"code": "mystery", "kind": "material", "rate": 100, "priced": true}},
		{name: "a job with an unknown package", method: http.MethodPut, target: "/api/job",
			body: map[string]any{"ref": "Q-9", "system": "metric", "selections": []map[string]any{{"packageCode": "gilding", "times": 1}}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			recorder := call(t, server, c.method, c.target, c.body)
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("%s %s = %d, want 400", c.method, c.target, recorder.Code)
			}
			failure := decode[struct {
				Error string `json:"error"`
			}](t, recorder)
			if failure.Error == "" {
				t.Fatal("the refusal gives no reason")
			}
		})
	}
}

func TestClearingTheFiguresEmptiesThemEverywhere(t *testing.T) {
	server, _ := newTestServer(t)
	call(t, server, http.MethodPost, "/api/figures?action=demo", nil)
	state := decode[stateResponse](t, call(t, server, http.MethodGet, "/api/state", nil))
	if !state.DemoLoaded {
		t.Fatal("the demonstration figures did not load")
	}
	call(t, server, http.MethodPost, "/api/figures?action=clear", nil)
	state = decode[stateResponse](t, call(t, server, http.MethodGet, "/api/state", nil))
	if state.DemoLoaded {
		t.Fatal("the demonstration figures survived the clear")
	}
	for _, norm := range state.Norms {
		if norm.Set() {
			t.Errorf("norm %s still has a value", norm.Key)
		}
	}
	for _, item := range state.Rates {
		if item.Priced {
			t.Errorf("rate %s is still priced", item.Code)
		}
	}
}

func TestSettingsKeepTheContractorsOwnDetails(t *testing.T) {
	server, _ := newTestServer(t)
	recorder := call(t, server, http.MethodPut, "/api/settings", map[string]any{
		"contractor": map[string]any{"name": "Sai Constructions", "contact": "9xxxxxxxxx", "registration": "29ABCDE1234F1Z5"},
		"currency":   "PHP",
		"footer":     "Thank you for the opportunity to quote.",
	})
	if recorder.Code != http.StatusOK {
		t.Fatalf("PUT /api/settings = %d: %s", recorder.Code, recorder.Body.String())
	}
	state := decode[stateResponse](t, recorder)
	if state.Contractor.Name != "Sai Constructions" || state.Currency != "PHP" || state.Footer == "" {
		t.Fatalf("the settings did not save: %+v", state.Contractor)
	}
}
