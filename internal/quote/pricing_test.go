package quote

import (
	"strings"
	"testing"
)

// line builds a priced line for the arithmetic tests. The rate is per whole
// unit and the quantity is 1.000, so the amount is the rate.
func pricedLine(seq int, kind LineKind, amount Money, rate BasisPoints) Line {
	return Line{
		Seq: seq, Room: "Hall", Label: "item", Kind: kind,
		Qty: Qty(QtyScale), Unit: UnitSqm, Rate: amount, RateSet: true,
		Amount: amount, TaxRate: rate, Tax: PercentOf(amount, rate),
	}
}

// The defect this basis exists to prevent: ten lines of 0.17 at 18 per cent
// come to 0.30 of tax line by line, but 0.31 if you charge the rounded
// subtotal. The tool charges the lines, so the lines, the tax bands and the
// total all reconcile — and the test proves the two really do differ, so it is
// testing something.
func TestTaxIsChargedOnTheLinesAndTheLinesAddUp(t *testing.T) {
	lines := make([]Line, 0, 10)
	for i := 1; i <= 10; i++ {
		lines = append(lines, pricedLine(i, KindMaterial, 17, 1_800))
	}
	totals := Total(lines, 3_333)

	if totals.Subtotal != 170 {
		t.Fatalf("subtotal = %s, want 1.70", totals.Subtotal.String())
	}
	if totals.TaxTotal != 30 {
		t.Fatalf("tax = %s, want 0.30 — the sum of the line taxes", totals.TaxTotal.String())
	}
	if onSubtotal := PercentOf(totals.Subtotal, 1_800); onSubtotal == totals.TaxTotal {
		t.Fatalf("this case no longer distinguishes the two bases: both give %s", onSubtotal.String())
	}

	var lineSum, taxSum Money
	for _, line := range lines {
		lineSum += line.Amount
		taxSum += line.Tax
	}
	if lineSum != totals.Subtotal {
		t.Errorf("the lines come to %s but the subtotal says %s", lineSum.String(), totals.Subtotal.String())
	}
	if taxSum != totals.TaxTotal {
		t.Errorf("the line taxes come to %s but the tax total says %s", taxSum.String(), totals.TaxTotal.String())
	}

	var bandBase, bandTax Money
	for _, bucket := range totals.TaxBuckets {
		bandBase += bucket.Base
		bandTax += bucket.Tax
	}
	if bandBase != totals.Subtotal {
		t.Errorf("the taxable base across the bands is %s, not the subtotal %s", bandBase.String(), totals.Subtotal.String())
	}
	if bandTax != totals.TaxTotal {
		t.Errorf("the tax across the bands is %s, not the tax total %s", bandTax.String(), totals.TaxTotal.String())
	}
	if totals.Total != 200 {
		t.Errorf("total = %s, want 2.00", totals.Total.String())
	}

	// 33.33% of 2.00 is 0.666, which rounds to 0.67, and the balance takes the
	// difference so the two still add back to the total exactly.
	if totals.Advance != 67 || totals.Balance != 133 {
		t.Errorf("advance %s / balance %s, want 0.67 / 1.33", totals.Advance.String(), totals.Balance.String())
	}
	if totals.Advance+totals.Balance != totals.Total {
		t.Error("the advance and the balance do not add back to the total")
	}
	if len(totals.Discrepancies) != 0 {
		t.Errorf("the totals do not reconcile: %v", totals.Discrepancies)
	}
	if !strings.Contains(totals.Basis, "rounded line amount") {
		t.Error("the totals do not state the basis the tax was charged on")
	}
}

// Different kinds at different rates are separate bands, and the bands still
// add up to the subtotal.
func TestTaxBandsSplitByKindAndRate(t *testing.T) {
	lines := []Line{
		pricedLine(1, KindMaterial, 100_000, 1_800),
		pricedLine(2, KindMaterial, 50_000, 1_800),
		pricedLine(3, KindLabour, 40_000, 1_200),
		pricedLine(4, KindEquipment, 10_000, 0),
	}
	totals := Total(lines, 2_500)

	if len(totals.TaxBuckets) != 3 {
		t.Fatalf("got %d tax bands, want 3", len(totals.TaxBuckets))
	}
	byKind := map[LineKind]TaxBucket{}
	for _, bucket := range totals.TaxBuckets {
		byKind[bucket.Kind] = bucket
	}
	if got := byKind[KindMaterial]; got.Base != 150_000 || got.Tax != 27_000 || got.Lines != 2 {
		t.Errorf("materials band: base %s tax %s over %d lines, want 1500.00 / 270.00 / 2",
			got.Base.String(), got.Tax.String(), got.Lines)
	}
	if got := byKind[KindLabour]; got.Base != 40_000 || got.Tax != 4_800 {
		t.Errorf("labour band: base %s tax %s, want 400.00 / 48.00", got.Base.String(), got.Tax.String())
	}
	if got := byKind[KindEquipment]; got.Base != 10_000 || got.Tax != 0 {
		t.Errorf("equipment band: base %s tax %s, want 100.00 / 0.00", got.Base.String(), got.Tax.String())
	}
	if totals.Subtotal != 200_000 || totals.TaxTotal != 31_800 || totals.Total != 231_800 {
		t.Errorf("subtotal %s tax %s total %s, want 2000.00 / 318.00 / 2318.00",
			totals.Subtotal.String(), totals.TaxTotal.String(), totals.Total.String())
	}
	if len(totals.Discrepancies) != 0 {
		t.Errorf("the totals do not reconcile: %v", totals.Discrepancies)
	}

	var grouped Money
	for _, group := range totals.ByKind {
		grouped += group.Amount
	}
	if grouped != totals.Subtotal {
		t.Errorf("the kind groups come to %s, not the subtotal %s", grouped.String(), totals.Subtotal.String())
	}
}

// An unpriceable line is counted as unpriceable and contributes nothing — but
// the totals say so, rather than quietly reading as a complete quotation.
func TestUnpriceableLinesAreExcludedAndCounted(t *testing.T) {
	lines := []Line{
		pricedLine(1, KindMaterial, 100_000, 1_800),
		{Seq: 2, Label: "adhesive", Kind: KindMaterial, Qty: 48_000, Unit: UnitKg,
			Blocked: "no rate for Tile adhesive (tile-adhesive)"},
	}
	totals := Total(lines, 0)
	if totals.Subtotal != 100_000 {
		t.Errorf("subtotal = %s, want 1000.00", totals.Subtotal.String())
	}
	if totals.Priced != 1 || totals.Unpriceable != 1 || totals.Lines != 2 {
		t.Errorf("counted %d priced, %d unpriceable of %d lines", totals.Priced, totals.Unpriceable, totals.Lines)
	}
	if len(totals.Discrepancies) != 0 {
		t.Errorf("the totals do not reconcile: %v", totals.Discrepancies)
	}
}

// Reconcile has to be able to fail, or it proves nothing. Tampering with each
// figure in turn must be caught and named.
func TestReconcileCatchesEveryTamperedFigure(t *testing.T) {
	lines := []Line{
		pricedLine(1, KindMaterial, 100_000, 1_800),
		pricedLine(2, KindLabour, 40_000, 1_800),
	}
	good := Total(lines, 3_000)
	if len(good.Discrepancies) != 0 {
		t.Fatalf("the untampered totals do not reconcile: %v", good.Discrepancies)
	}

	cases := []struct {
		name   string
		tamper func(*Totals)
		want   string
	}{
		{name: "a subtotal that is not the sum of the lines",
			tamper: func(t *Totals) { t.Subtotal += 100 }, want: "the lines come to"},
		{name: "a tax total that is not the sum of the line taxes",
			tamper: func(t *Totals) { t.TaxTotal += 1 }, want: "the line taxes come to"},
		{name: "a total that is not subtotal plus tax",
			tamper: func(t *Totals) { t.Total += 5 }, want: "is not"},
		{name: "an advance that does not leave the right balance",
			tamper: func(t *Totals) { t.Advance += 10 }, want: "do not add back to the total"},
		{name: "a taxable band that does not match the subtotal",
			tamper: func(t *Totals) { t.TaxBuckets[0].Base += 7 }, want: "the taxable bands come to"},
		{name: "a kind group that does not match the subtotal",
			tamper: func(t *Totals) { t.ByKind[0].Amount += 9 }, want: "the groups come to"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tampered := Total(lines, 3_000)
			c.tamper(&tampered)
			found := tampered.Reconcile(lines)
			if len(found) == 0 {
				t.Fatal("the tampered totals reconciled")
			}
			if !strings.Contains(strings.Join(found, " | "), c.want) {
				t.Fatalf("the discrepancies %v do not mention %q", found, c.want)
			}
		})
	}

	// And a line whose own amount is not its rate times its quantity.
	broken := []Line{pricedLine(1, KindMaterial, 100_000, 1_800)}
	broken[0].Amount = 999
	found := Total(broken, 0).Reconcile(broken)
	if len(found) == 0 || !strings.Contains(strings.Join(found, " | "), "should be") {
		t.Fatalf("a line whose amount is not its rate times its quantity went unreported: %v", found)
	}
}

func TestAnEmptyQuotationTotalsToNothingAndSaysSo(t *testing.T) {
	totals := Total(nil, 3_000)
	if totals.Subtotal != 0 || totals.Total != 0 || totals.Advance != 0 || totals.Balance != 0 {
		t.Error("an empty quotation produced a figure")
	}
	if totals.Lines != 0 || totals.Priced != 0 {
		t.Error("an empty quotation counted lines")
	}
	if len(totals.Discrepancies) != 0 {
		t.Errorf("an empty quotation does not reconcile: %v", totals.Discrepancies)
	}
}
