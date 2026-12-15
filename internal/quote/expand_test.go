package quote

import (
	"strings"
	"testing"
)

// demoDocument is the shipped skeleton with this tool's demonstration figures
// loaded: the engine can be exercised, and every figure is stamped.
func demoDocument() *Document {
	d := NewDocument()
	d.Norms.LoadDemoValues()
	d.Rates.LoadDemoRates()
	return d
}

// ownDocument is what a real contractor's file looks like: the same figures,
// but owned, sourced and confirmed, so a quotation built on it can issue.
func ownDocument() *Document {
	d := demoDocument()
	for key, norm := range d.Norms.Norms {
		norm.Source = "measured on our own last three jobs, January 2026"
		norm.Verified = true
		d.Norms.Norms[key] = norm
	}
	for code, item := range d.Rates.Items {
		item.Note = "our own rate, January 2026"
		d.Rates.Items[code] = item
	}
	return d
}

func jobWith(rooms []Room, selections []Selection) Job {
	job := NewJob("Q-2026-001")
	job.Rooms = rooms
	job.Selections = selections
	job.Tax.Rates = map[LineKind]BasisPoints{KindMaterial: 1_800, KindLabour: 1_800}
	job.Tax.Source = "confirmed with our accountant, January 2026"
	job.Tax.Confirmed = true
	job.AdvanceBP = 3_000
	job.Normalise()
	return job
}

func lineByItem(t *testing.T, e Expansion, room, item string) Line {
	t.Helper()
	for _, line := range e.Lines {
		if line.Room == room && line.ItemCode == item {
			return line
		}
	}
	t.Fatalf("no line for %s in %s; the expansion produced %d lines", item, room, len(e.Lines))
	return Line{}
}

// The worked example, end to end. Every figure here can be checked on paper
// from the room in hall() and the demonstration norms.
func TestExpandWorkedExample(t *testing.T) {
	d := ownDocument()
	job := jobWith([]Room{hall()}, []Selection{{PackageCode: "floor-tiling", Times: 1}})

	e, err := Expand(job, d.Norms, d.Rates)
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	if !e.Complete {
		t.Fatalf("the expansion is incomplete: %+v", e.Problems)
	}
	if len(e.Lines) != 4 {
		t.Fatalf("got %d lines, want 4", len(e.Lines))
	}

	cases := []struct {
		item   string
		qty    Qty
		unit   Unit
		amount Money
	}{
		// 12.000 sqm of floor, plus 8% cut to waste = 12.960 sqm at 650.00.
		{item: "tile", qty: 12_960, unit: UnitSqm, amount: 842_400},
		// 12.000 sqm at 4 kg per sqm = 48.000 kg at 22.00.
		{item: "tile-adhesive", qty: 48_000, unit: UnitKg, amount: 105_600},
		// 12.000 sqm at 0.5 kg per sqm = 6.000 kg at 45.00.
		{item: "tile-grout", qty: 6_000, unit: UnitKg, amount: 27_000},
		// 12.000 sqm laid, no wastage on labour, at 180.00.
		{item: "tiling-labour", qty: 12_000, unit: UnitSqm, amount: 216_000},
	}
	for _, c := range cases {
		line := lineByItem(t, e, "Hall", c.item)
		if line.Qty != c.qty || line.Unit != c.unit {
			t.Errorf("%s = %s %s, want %s %s", c.item, line.Qty.Trimmed(), line.Unit, c.qty.Trimmed(), c.unit)
		}
		if line.Amount != c.amount {
			t.Errorf("%s amount = %s, want %s", c.item, line.Amount.String(), c.amount.String())
		}
		if len(line.Derivation.Steps) == 0 {
			t.Errorf("%s shows no derivation, so the contractor cannot defend the number", c.item)
		}
		if line.Derivation.BaseDetail == "" {
			t.Errorf("%s does not say what it was measured from", c.item)
		}
	}

	// 842400 + 105600 + 27000 + 216000 = 1191000 → 11,910.00
	if e.Totals.Subtotal != 1_191_000 {
		t.Errorf("subtotal = %s, want 11910.00", e.Totals.Subtotal.String())
	}
	// 18% per line: 1516.32 + 190.08 + 48.60 + 388.80 = 2143.80
	if e.Totals.TaxTotal != 214_380 {
		t.Errorf("tax = %s, want 2143.80", e.Totals.TaxTotal.String())
	}
	if e.Totals.Total != 1_405_380 {
		t.Errorf("total = %s, want 14053.80", e.Totals.Total.String())
	}
	// 30% of 14053.80 = 4216.14, leaving 9837.66.
	if e.Totals.Advance != 421_614 || e.Totals.Balance != 983_766 {
		t.Errorf("advance %s / balance %s, want 4216.14 / 9837.66",
			e.Totals.Advance.String(), e.Totals.Balance.String())
	}
	if len(e.Totals.Discrepancies) != 0 {
		t.Errorf("the totals do not reconcile: %v", e.Totals.Discrepancies)
	}
	if len(e.IssueBlockers) != 0 {
		t.Errorf("a quotation on the contractor's own confirmed figures should be able to issue: %v", e.IssueBlockers)
	}
}

// Wastage belongs to the item that is cut to waste, and to nothing else. The
// tile carries it; the adhesive under it has its own consumption figure, and
// the labour that lays it is not cut to waste at all.
func TestWastageIsAppliedToTheRightBase(t *testing.T) {
	doc := ownDocument()
	job := jobWith([]Room{hall()}, []Selection{{PackageCode: "floor-tiling", Times: 1}})
	e, err := Expand(job, doc.Norms, doc.Rates)
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}

	cases := []struct {
		item       string
		net        Qty
		wastageQty Qty
		final      Qty
		wastageKey string
	}{
		{item: "tile", net: 12_000, wastageQty: 960, final: 12_960, wastageKey: "tile.wastage"},
		{item: "tile-adhesive", net: 48_000, wastageQty: 0, final: 48_000},
		{item: "tile-grout", net: 6_000, wastageQty: 0, final: 6_000},
		{item: "tiling-labour", net: 12_000, wastageQty: 0, final: 12_000},
	}
	for _, c := range cases {
		line := lineByItem(t, e, "Hall", c.item)
		derivation := line.Derivation
		if derivation.NetQty != c.net {
			t.Errorf("%s net = %s, want %s", c.item, derivation.NetQty.Trimmed(), c.net.Trimmed())
		}
		if derivation.WastageQty != c.wastageQty {
			t.Errorf("%s wastage = %s, want %s", c.item, derivation.WastageQty.Trimmed(), c.wastageQty.Trimmed())
		}
		if derivation.WastageKey != c.wastageKey {
			t.Errorf("%s wastage norm = %q, want %q", c.item, derivation.WastageKey, c.wastageKey)
		}
		if line.Qty != c.final {
			t.Errorf("%s quantity = %s, want %s", c.item, line.Qty.Trimmed(), c.final.Trimmed())
		}
	}

	// Wastage goes on the material, not on the measurement: 8% of the tile
	// area, not 8% of the adhesive that was already derived from it.
	tile := lineByItem(t, e, "Hall", "tile")
	if tile.Derivation.NetQty+tile.Derivation.WastageQty != tile.Qty {
		t.Error("the tile line's net plus wastage does not equal its quantity")
	}
}

// A missing rate must stop the line and name the item. A quotation that
// silently valued a trade at nothing would read as complete and go out.
func TestMissingRateIsReportedAndNeverZeroed(t *testing.T) {
	d := ownDocument()
	missing := d.Rates.Items["tile-adhesive"]
	missing.Priced = false
	missing.Rate = 0
	d.Rates.Items["tile-adhesive"] = missing

	job := jobWith([]Room{hall()}, []Selection{{PackageCode: "floor-tiling", Times: 1}})
	e, err := Expand(job, d.Norms, d.Rates)
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}

	line := lineByItem(t, e, "Hall", "tile-adhesive")
	if line.Blocked == "" {
		t.Fatal("the unpriced line was not blocked")
	}
	if !strings.Contains(line.Blocked, "no rate for Tile adhesive (tile-adhesive)") {
		t.Fatalf("the line says %q, which does not name the item that has no rate", line.Blocked)
	}
	if line.Priceable() {
		t.Error("a line with no rate reported itself as priceable")
	}
	if line.Qty != 48_000 {
		t.Errorf("the quantity should still be worked out: got %s, want 48.000", line.Qty.Trimmed())
	}
	if e.Complete {
		t.Error("the expansion called itself complete with an unpriced line in it")
	}
	if !e.Totals.Incomplete {
		t.Error("the totals are not marked incomplete")
	}
	if e.Totals.Unpriceable != 1 || e.Totals.Priced != 3 {
		t.Errorf("counted %d priced and %d unpriceable, want 3 and 1", e.Totals.Priced, e.Totals.Unpriceable)
	}
	// 11,910.00 less the 1,056.00 of adhesive that could not be priced.
	if e.Totals.Subtotal != 1_085_400 {
		t.Errorf("subtotal = %s, want 10854.00 — the unpriced line must not be counted as nought", e.Totals.Subtotal.String())
	}
	found := false
	for _, problem := range e.Problems {
		if problem.Severity == Blocking && strings.Contains(problem.Message, "no rate for") {
			found = true
		}
	}
	if !found {
		t.Error("no blocking problem names the missing rate")
	}
	if len(e.IssueBlockers) == 0 {
		t.Error("a quotation with an unpriced line should not be able to issue")
	}

	// A rate of nought that has been SET is a real rate — the client is
	// supplying the material — and must price, not block.
	supplied := d.Rates.Items["tile-adhesive"]
	supplied.Priced = true
	supplied.Rate = 0
	d.Rates.Items["tile-adhesive"] = supplied
	e, err = Expand(job, d.Norms, d.Rates)
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	if line := lineByItem(t, e, "Hall", "tile-adhesive"); line.Blocked != "" || !line.Priceable() {
		t.Errorf("a deliberate rate of nought was treated as a missing rate: %q", line.Blocked)
	}
}

// A missing norm must stop the line and ask the question, not quantify to
// nothing.
func TestMissingNormIsReportedAndNeverZeroed(t *testing.T) {
	d := ownDocument()
	blank := d.Norms.Norms["adhesive.per.area"]
	blank.Value = 0
	blank.Verified = false
	d.Norms.Norms["adhesive.per.area"] = blank

	job := jobWith([]Room{hall()}, []Selection{{PackageCode: "floor-tiling", Times: 1}})
	e, err := Expand(job, d.Norms, d.Rates)
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	line := lineByItem(t, e, "Hall", "tile-adhesive")
	if !strings.Contains(line.Blocked, "no figure for Tile adhesive per square metre (adhesive.per.area)") {
		t.Fatalf("the line says %q, which does not name the figure that is missing", line.Blocked)
	}
	if line.Qty != 0 || line.Amount != 0 || line.Priceable() {
		t.Error("a line with no norm produced a quantity or an amount")
	}
	if e.Complete {
		t.Error("the expansion called itself complete with a missing norm")
	}
	asked := false
	for _, problem := range e.Problems {
		if strings.Contains(problem.Fix, "kilogrammes of adhesive") {
			asked = true
		}
	}
	if !asked {
		t.Error("the problem does not put the norm's own question to the contractor")
	}
}

// A wastage allowance that nobody has set blocks the line. Nought wastage is a
// legitimate answer, but it has to be given deliberately and confirmed — an
// unset allowance silently under-quotes the material.
func TestUnsetWastageBlocksAndDeliberateNoughtDoesNot(t *testing.T) {
	d := ownDocument()
	unset := d.Norms.Norms["tile.wastage"]
	unset.Value = 0
	unset.Verified = false
	unset.Source = ""
	d.Norms.Norms["tile.wastage"] = unset

	job := jobWith([]Room{hall()}, []Selection{{PackageCode: "floor-tiling", Times: 1}})
	e, err := Expand(job, d.Norms, d.Rates)
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	if line := lineByItem(t, e, "Hall", "tile"); !strings.Contains(line.Blocked, "no wastage allowance") {
		t.Fatalf("an unset wastage allowance did not block the line: %q", line.Blocked)
	}

	none := d.Norms.Norms["tile.wastage"]
	none.Value = 0
	none.Source = "we allow no wastage on this trade; offcuts go to the next room"
	none.Verified = true
	d.Norms.Norms["tile.wastage"] = none
	e, err = Expand(job, d.Norms, d.Rates)
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	line := lineByItem(t, e, "Hall", "tile")
	if line.Blocked != "" {
		t.Fatalf("a confirmed wastage of nought was refused: %q", line.Blocked)
	}
	if line.Qty != 12_000 {
		t.Fatalf("tile = %s, want the measured 12.000 with no allowance", line.Qty.Trimmed())
	}
}

// The same job in feet against norms written per square metre. The conversion
// has to happen, has to be exact, and has to be visible in the derivation —
// this is where a contractor who measures in feet gets silently under-quoted.
func TestUnitConsistencyBetweenFeetAndMetres(t *testing.T) {
	d := ownDocument()
	shop := Room{Name: "Shop", Count: 1, Height: 10_000,
		Parts: []Part{{Length: 10_000, Width: 10_000}}}
	job := jobWith([]Room{shop}, []Selection{{PackageCode: "floor-tiling", Times: 1}})
	job.System = Imperial

	e, err := Expand(job, d.Norms, d.Rates)
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	if !e.Complete {
		t.Fatalf("incomplete: %+v", e.Problems)
	}

	cases := []struct {
		item string
		qty  Qty
		unit Unit
	}{
		// 100.000 sqft is 9.290 sqm; 8% wastage gives 10.033 sqm of tile.
		{item: "tile", qty: 10_033, unit: UnitSqm},
		// 9.290 sqm at 4 kg per sqm = 37.160 kg.
		{item: "tile-adhesive", qty: 37_160, unit: UnitKg},
		// 9.290 sqm at 0.5 kg per sqm = 4.645 kg.
		{item: "tile-grout", qty: 4_645, unit: UnitKg},
		// The labour rate is per square metre too, so it is the converted area.
		{item: "tiling-labour", qty: 9_290, unit: UnitSqm},
	}
	for _, c := range cases {
		line := lineByItem(t, e, "Shop", c.item)
		if line.Qty != c.qty || line.Unit != c.unit {
			t.Errorf("%s = %s %s, want %s %s", c.item, line.Qty.Trimmed(), line.Unit, c.qty.Trimmed(), c.unit)
		}
		if line.Derivation.BaseUnit != UnitSqft {
			t.Errorf("%s does not record that it was measured in square feet: %s", c.item, line.Derivation.BaseUnit)
		}
		shown := line.Derivation.Summary()
		if !strings.Contains(shown, "sqft") || !strings.Contains(shown, "sqm") {
			t.Errorf("%s derivation %q does not show the conversion between the measured unit and the priced unit", c.item, shown)
		}
	}

	// And the same room measured in metres gives the metric answer, so the two
	// systems cannot be confused for one another.
	metricShop := Room{Name: "Shop", Count: 1, Height: 3_048,
		Parts: []Part{{Length: 3_048, Width: 3_048}}}
	metricJob := jobWith([]Room{metricShop}, []Selection{{PackageCode: "floor-tiling", Times: 1}})
	metricExpansion, err := Expand(metricJob, d.Norms, d.Rates)
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	// 3.048 × 3.048 = 9.290 sqm — the same floor, measured the other way.
	if got := lineByItem(t, metricExpansion, "Shop", "tile-adhesive").Qty; got != 37_160 {
		t.Errorf("the metric measurement of the same floor gave %s kg, want 37.160", got.Trimmed())
	}
}

// A package priced in a unit the rate card does not price it in must be
// refused, not converted on a guess.
func TestMismatchedRateUnitIsRefused(t *testing.T) {
	d := ownDocument()
	wrong := d.Rates.Items["tile-adhesive"]
	wrong.Unit = UnitBag
	d.Rates.Items["tile-adhesive"] = wrong

	job := jobWith([]Room{hall()}, []Selection{{PackageCode: "floor-tiling", Times: 1}})
	e, err := Expand(job, d.Norms, d.Rates)
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	line := lineByItem(t, e, "Hall", "tile-adhesive")
	if !strings.Contains(line.Blocked, "prices Tile adhesive in bag") {
		t.Fatalf("a mismatched unit was not reported: %q", line.Blocked)
	}
}

func TestRepeatsAndRoomCounts(t *testing.T) {
	d := ownDocument()

	t.Run("coats multiply the painted area", func(t *testing.T) {
		job := jobWith([]Room{hall()}, []Selection{{PackageCode: "wall-paint", Times: 2}})
		e, err := Expand(job, d.Norms, d.Rates)
		if err != nil {
			t.Fatalf("Expand: %v", err)
		}
		// 36.510 sqm net × 2 coats = 73.020 sqm, at 10 sqm per litre = 7.302 l.
		if got := lineByItem(t, e, "Hall", "paint").Qty; got != 7_302 {
			t.Errorf("paint = %s litres, want 7.302", got.Trimmed())
		}
		if got := lineByItem(t, e, "Hall", "paint-labour").Qty; got != 73_020 {
			t.Errorf("painting labour = %s sqm, want 73.020", got.Trimmed())
		}
		if !strings.Contains(lineByItem(t, e, "Hall", "paint").Derivation.Summary(), "2 coats") {
			t.Error("the derivation does not say how many coats it priced")
		}
	})

	t.Run("identical rooms multiply the measurement", func(t *testing.T) {
		room := hall()
		room.Name = "Bedroom"
		room.Count = 4
		job := jobWith([]Room{room}, []Selection{{PackageCode: "floor-tiling", Times: 1}})
		e, err := Expand(job, d.Norms, d.Rates)
		if err != nil {
			t.Fatalf("Expand: %v", err)
		}
		// 12.000 sqm × 4 rooms = 48.000, plus 8% = 51.840 sqm of tile.
		if got := lineByItem(t, e, "Bedroom", "tile").Qty; got != 51_840 {
			t.Errorf("tile = %s sqm, want 51.840", got.Trimmed())
		}
		if !strings.Contains(lineByItem(t, e, "Bedroom", "tile").Derivation.Summary(), "4 identical rooms") {
			t.Error("the derivation does not say the measurement was taken four times")
		}
	})

	t.Run("a package that cannot be repeated refuses a repeat", func(t *testing.T) {
		job := jobWith([]Room{hall()}, []Selection{{PackageCode: "floor-tiling", Times: 2}})
		if _, err := Expand(job, d.Norms, d.Rates); err == nil {
			t.Fatal("floor tiling accepted a repeat of two")
		}
	})
}

// A package pointed at a room whose wall height nobody recorded must block
// that line and say so, while the rest of the quotation still prices.
func TestOnePackageFailingDoesNotHideTheRest(t *testing.T) {
	d := ownDocument()
	terrace := Room{Name: "Terrace", Count: 1, Parts: []Part{{Length: 4_000, Width: 3_000}}}
	job := jobWith([]Room{terrace}, []Selection{
		{PackageCode: "floor-tiling", Times: 1},
		{PackageCode: "wall-plaster", Times: 1},
	})
	e, err := Expand(job, d.Norms, d.Rates)
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	if got := lineByItem(t, e, "Terrace", "tile").Qty; got != 12_960 {
		t.Errorf("the tiling still prices: got %s, want 12.960", got.Trimmed())
	}
	if blocked := lineByItem(t, e, "Terrace", "cement").Blocked; !strings.Contains(blocked, "no height recorded") {
		t.Errorf("the plastering line says %q, which does not explain why it could not be priced", blocked)
	}
	if e.Complete {
		t.Error("the expansion called itself complete")
	}
}

// The demonstration figures must be unmistakable on every line that used one,
// and must keep the quotation in draft.
func TestDemonstrationFiguresAreFlaggedAndBlockIssue(t *testing.T) {
	d := demoDocument()
	job := jobWith([]Room{hall()}, []Selection{{PackageCode: "floor-tiling", Times: 1}})
	e, err := Expand(job, d.Norms, d.Rates)
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	if !e.Complete {
		t.Fatalf("the demonstration figures should still price: %+v", e.Problems)
	}
	if !e.DemoFigures {
		t.Fatal("the expansion does not report that it used demonstration figures")
	}
	if len(e.UnverifiedNorms) == 0 {
		t.Fatal("the demonstration norms are not reported as unverified")
	}
	tile := lineByItem(t, e, "Hall", "tile")
	if len(tile.Flags) == 0 {
		t.Fatal("a line built on a demonstration figure carries no flag")
	}
	joined := strings.Join(tile.Flags, " | ")
	if !strings.Contains(joined, "demonstration") {
		t.Fatalf("the flags %q do not say the figures are made up", joined)
	}
	blockers := strings.Join(e.IssueBlockers, " | ")
	if !strings.Contains(blockers, "demonstration") {
		t.Fatalf("the issue blockers %q do not mention the demonstration figures", blockers)
	}
	if !strings.Contains(blockers, "tile.wastage") {
		t.Fatalf("the issue blockers %q do not name the unconfirmed norms", blockers)
	}
}

// An unconfirmed tax treatment keeps the quotation in draft on its own, even
// when every norm and rate is the contractor's own.
func TestUnconfirmedTaxBlocksIssue(t *testing.T) {
	d := ownDocument()
	job := jobWith([]Room{hall()}, []Selection{{PackageCode: "floor-tiling", Times: 1}})
	job.Tax.Confirmed = false
	e, err := Expand(job, d.Norms, d.Rates)
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	blockers := strings.Join(e.IssueBlockers, " | ")
	if !strings.Contains(blockers, "tax treatment has not been confirmed") {
		t.Fatalf("the blockers %q do not mention the tax treatment", blockers)
	}
	if !strings.Contains(blockers, "Check current rules") {
		t.Fatalf("the blockers %q do not carry the check-the-rules warning", blockers)
	}
}

func TestExpandRefusesAJobWithNothingOnIt(t *testing.T) {
	d := ownDocument()
	job := jobWith([]Room{hall()}, nil)
	e, err := Expand(job, d.Norms, d.Rates)
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	if e.Complete {
		t.Fatal("a job with no work package called itself complete")
	}
	if len(e.Lines) != 0 {
		t.Fatalf("got %d lines from a job with no packages", len(e.Lines))
	}
	found := false
	for _, problem := range e.Problems {
		if strings.Contains(problem.Message, "No work package") {
			found = true
		}
	}
	if !found {
		t.Error("nothing says the job has no work packages")
	}
}

// The catalogue, the norms file and the rate card must agree: every figure a
// package asks for exists as a question, and every item it consumes has a row
// on the card.
func TestCatalogueNormsAndRateCardAgree(t *testing.T) {
	norms := NewNormSet()
	for _, key := range CatalogueNormKeys() {
		norm, ok := norms.Get(key)
		if !ok {
			t.Errorf("the packages use norm %q, which the norms file does not ask about", key)
			continue
		}
		if norm.Question == "" {
			t.Errorf("norm %q asks the contractor nothing", key)
		}
		if norm.Set() {
			t.Errorf("norm %q ships with a value in it; the shipped file must be empty", key)
		}
		if norm.Verified {
			t.Errorf("norm %q ships marked verified", key)
		}
	}
	if len(norms.Norms) != len(CatalogueNormKeys()) {
		t.Errorf("the norms file holds %d figures but the packages use %d", len(norms.Norms), len(CatalogueNormKeys()))
	}

	card := NewRateCard("INR")
	for _, pkg := range Packages() {
		for _, component := range pkg.Components {
			item, ok := card.Get(component.ItemCode)
			if !ok {
				t.Errorf("%s consumes %q, which is not on the rate card", pkg.Name, component.ItemCode)
				continue
			}
			if item.Unit != component.Unit {
				t.Errorf("%s measures %s in %s but the card prices it in %s",
					pkg.Name, component.ItemCode, component.Unit, item.Unit)
			}
			if item.Priced {
				t.Errorf("the shipped rate card has a price on %q; it must ship empty", component.ItemCode)
			}
		}
		if pkg.Base.Dimension() == "" {
			t.Errorf("%s is quantified against %q, which has no dimension", pkg.Name, pkg.Base)
		}
	}
}

// Nothing in the shipped tool prices until the contractor has filled it in:
// an empty norms file and an empty rate card block every line by name.
func TestTheShippedToolPricesNothingUntilItIsFilledIn(t *testing.T) {
	d := NewDocument()
	job := jobWith([]Room{hall()}, []Selection{{PackageCode: "floor-tiling", Times: 1}})
	e, err := Expand(job, d.Norms, d.Rates)
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	if e.Complete {
		t.Fatal("an empty norms file and an empty rate card produced a complete quotation")
	}
	if e.Totals.Subtotal != 0 || e.Totals.Priced != 0 {
		t.Fatalf("an unfilled tool priced something: subtotal %s over %d lines",
			e.Totals.Subtotal.String(), e.Totals.Priced)
	}
	for _, line := range e.Lines {
		if line.Blocked == "" {
			t.Errorf("line %d (%s) priced with nothing filled in", line.Seq, line.Label)
		}
	}
}

// A contractor adds a room and then types its length. The half-typed room has
// to be storable — a tool that refused to hold it would be unusable — but it
// must never be measured as though the blank dimension were nought.
func TestAHalfTypedRoomStoresButDoesNotPrice(t *testing.T) {
	blank := Room{Name: "Kitchen", Count: 1, Height: 3_000,
		Parts: []Part{{Label: "main", Length: 0, Width: 0}}}
	if err := blank.Validate(Metric); err != nil {
		t.Fatalf("a half-typed room could not be stored: %v", err)
	}
	if _, err := blank.Measure(Metric); err == nil {
		t.Fatal("a room with no length was measured")
	}

	d := ownDocument()
	job := jobWith([]Room{hall(), blank}, []Selection{{PackageCode: "floor-tiling", Times: 1}})
	if err := job.Validate(); err != nil {
		t.Fatalf("a job holding a half-typed room was refused: %v", err)
	}
	e, err := Expand(job, d.Norms, d.Rates)
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	if e.Complete {
		t.Fatal("the quotation called itself complete with a blank dimension on it")
	}
	reported := false
	for _, problem := range e.Problems {
		if problem.Severity == Blocking && strings.Contains(problem.Message, "length or width of zero") &&
			strings.Contains(problem.Where, "Kitchen") {
			reported = true
		}
	}
	if !reported {
		t.Fatalf("the blank dimension was not reported against the room: %+v", e.Problems)
	}
	// The room that was measured still prices.
	if got := lineByItem(t, e, "Hall", "tile").Qty; got != 12_960 {
		t.Errorf("the measured room stopped pricing: %s", got.Trimmed())
	}
	for _, line := range e.Lines {
		if line.Room == "Kitchen" {
			t.Errorf("the unmeasurable room produced a line: %+v", line)
		}
	}
}
