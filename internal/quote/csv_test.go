package quote

import (
	"encoding/csv"
	"strings"
	"testing"
)

func TestWriteLinesCSVCarriesTheDerivationAndTheGaps(t *testing.T) {
	d := ownDocument()
	missing := d.Rates.Items["tile-grout"]
	missing.Priced = false
	d.Rates.Items["tile-grout"] = missing

	job := jobWith([]Room{hall()}, []Selection{{PackageCode: "floor-tiling", Times: 1}})
	e, err := Expand(job, d.Norms, d.Rates)
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}

	var out strings.Builder
	if err := WriteLinesCSV(&out, job, e); err != nil {
		t.Fatalf("WriteLinesCSV: %v", err)
	}
	records, err := csv.NewReader(strings.NewReader(out.String())).ReadAll()
	if err != nil {
		t.Fatalf("the export is not valid CSV: %v", err)
	}
	if len(records) < 6 {
		t.Fatalf("the export has only %d rows", len(records))
	}

	header := records[0]
	for _, want := range []string{"quantity", "unit", "derivation", "not priced because"} {
		found := false
		for _, column := range header {
			if column == want {
				found = true
			}
		}
		if !found {
			t.Errorf("the export has no %q column", want)
		}
	}

	text := out.String()
	// The line that could not be priced is in the file, marked, rather than
	// dropped — an export that quietly omitted it would be the most
	// misleading file this tool could produce.
	if !strings.Contains(text, "NO RATE SET") || !strings.Contains(text, "NOT PRICED") {
		t.Error("the unpriced line is not marked in the export")
	}
	if !strings.Contains(text, "tile-grout") {
		t.Error("the unpriced line was dropped from the export")
	}
	if !strings.Contains(text, "INCOMPLETE") {
		t.Error("the export does not say the quotation is incomplete")
	}
	if !strings.Contains(text, "8% wastage") {
		t.Error("the export does not carry the wastage that produced the tile quantity")
	}
	if !strings.Contains(text, "draft because") {
		t.Error("the export does not say why the quotation is still a draft")
	}
}

// A room the contractor called "=SUM(A1)" is a daft name, but it is their data
// and a spreadsheet must not execute it.
func TestCSVCellsCannotBecomeFormulas(t *testing.T) {
	d := ownDocument()
	room := hall()
	room.Name = "=cmd|' /c calc'!A1"
	job := jobWith([]Room{room}, []Selection{{PackageCode: "floor-tiling", Times: 1}})
	e, err := Expand(job, d.Norms, d.Rates)
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	var out strings.Builder
	if err := WriteLinesCSV(&out, job, e); err != nil {
		t.Fatalf("WriteLinesCSV: %v", err)
	}
	records, err := csv.NewReader(strings.NewReader(out.String())).ReadAll()
	if err != nil {
		t.Fatalf("the export is not valid CSV: %v", err)
	}
	for _, record := range records {
		for _, cell := range record {
			if cell != "" && strings.ContainsRune("=+@", rune(cell[0])) {
				t.Fatalf("cell %q would be read as a formula", cell)
			}
		}
	}
}
