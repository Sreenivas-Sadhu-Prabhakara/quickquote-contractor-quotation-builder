package quote

import (
	"fmt"
	"sort"
)

// The quotation's arithmetic, on one stated basis.
//
// The classic defect in a quotation tool is tax worked out on a rounded
// subtotal while the lines, each rounded on their own, add up to something
// else — so the page shows a subtotal, a tax figure and a total that do not
// reconcile, and the client spots it. This tool picks one basis and holds to
// it:
//
//   - a line amount is the rate times the quantity, rounded half-up to the
//     minor unit, once;
//   - the subtotal is the sum of those rounded line amounts, so the lines
//     always add up to the subtotal exactly;
//   - tax is worked out per line on that rounded line amount, and the tax
//     total is the sum of the line taxes, so the tax shown against each line
//     also adds up exactly;
//   - the taxable base in each tax band is the sum of the line amounts in that
//     band, and the bands add up to the subtotal;
//   - the total is subtotal plus tax total;
//   - the advance is a share of the total, rounded half-up, and the balance is
//     the total less the advance — so the two always add back to the total,
//     whatever the rounding did.
//
// Reconcile re-checks all of that on every expansion, and anything it finds is
// surfaced as a fault rather than printed.

// bucketKey groups the lines that share a kind and a rate.
type bucketKey struct {
	kind LineKind
	rate BasisPoints
}

// TaxBucket is one band of tax on the quotation: the lines of one kind at one
// rate, the base they make up, and the tax on it.
type TaxBucket struct {
	Kind  LineKind    `json:"kind"`
	Label string      `json:"label"`
	Rate  BasisPoints `json:"rate"`
	Base  Money       `json:"base"`
	Tax   Money       `json:"tax"`
	Lines int         `json:"lines"`
}

// KindSubtotal is the quotation grouped the way a client reads it.
type KindSubtotal struct {
	Kind   LineKind `json:"kind"`
	Label  string   `json:"label"`
	Amount Money    `json:"amount"`
	Lines  int      `json:"lines"`
}

// Totals is everything below the line items.
type Totals struct {
	Lines       int            `json:"lines"`
	Priced      int            `json:"priced"`
	Unpriceable int            `json:"unpriceable"`
	ByKind      []KindSubtotal `json:"byKind"`
	Subtotal    Money          `json:"subtotal"`
	TaxBuckets  []TaxBucket    `json:"taxBuckets"`
	TaxTotal    Money          `json:"taxTotal"`
	Total       Money          `json:"total"`
	AdvanceBP   BasisPoints    `json:"advanceBP"`
	Advance     Money          `json:"advance"`
	Balance     Money          `json:"balance"`
	Basis       string         `json:"basis"`
	// Incomplete is set when something on the quotation could not be priced.
	// A total printed beside an unpriced trade is worse than no total.
	Incomplete bool `json:"incomplete"`
	// Discrepancies is empty on every correct run. Anything in it is a fault
	// in this tool, and the interface shows it as one.
	Discrepancies []string `json:"discrepancies"`
}

// BasisNote is the one statement of how the arithmetic works, printed with the
// quotation.
const BasisNote = "Tax basis: each line is rounded half-up to the minor unit, tax is computed on that rounded line amount, " +
	"and the subtotal is the sum of the rounded lines. The lines, the tax bands and the total therefore reconcile exactly."

// Total adds up the priceable lines.
func Total(lines []Line, advance BasisPoints) Totals {
	t := Totals{
		AdvanceBP:     advance,
		Basis:         BasisNote,
		ByKind:        []KindSubtotal{},
		TaxBuckets:    []TaxBucket{},
		Discrepancies: []string{},
		Lines:         len(lines),
	}

	kinds := map[LineKind]*KindSubtotal{}
	buckets := map[bucketKey]*TaxBucket{}

	for _, line := range lines {
		if !line.Priceable() {
			t.Unpriceable++
			continue
		}
		t.Priced++
		t.Subtotal += line.Amount
		t.TaxTotal += line.Tax

		group, ok := kinds[line.Kind]
		if !ok {
			group = &KindSubtotal{Kind: line.Kind, Label: line.Kind.Label()}
			kinds[line.Kind] = group
		}
		group.Amount += line.Amount
		group.Lines++

		key := bucketKey{line.Kind, line.TaxRate}
		bucket, ok := buckets[key]
		if !ok {
			bucket = &TaxBucket{Kind: line.Kind, Label: line.Kind.Label(), Rate: line.TaxRate}
			buckets[key] = bucket
		}
		bucket.Base += line.Amount
		bucket.Tax += line.Tax
		bucket.Lines++
	}

	for _, kind := range AllLineKinds() {
		if group, ok := kinds[kind]; ok {
			t.ByKind = append(t.ByKind, *group)
		}
	}
	for _, bucket := range buckets {
		t.TaxBuckets = append(t.TaxBuckets, *bucket)
	}
	sort.Slice(t.TaxBuckets, func(i, j int) bool {
		if t.TaxBuckets[i].Kind != t.TaxBuckets[j].Kind {
			return t.TaxBuckets[i].Kind < t.TaxBuckets[j].Kind
		}
		return t.TaxBuckets[i].Rate < t.TaxBuckets[j].Rate
	})

	t.Total = t.Subtotal + t.TaxTotal
	t.Advance = PercentOf(t.Total, advance)
	t.Balance = t.Total - t.Advance
	t.Discrepancies = t.Reconcile(lines)
	return t
}

// Reconcile re-derives every figure from the lines and reports anything that
// does not agree. It is run on every expansion: a quotation that does not add
// up must say so rather than be printed.
func (t Totals) Reconcile(lines []Line) []string {
	out := []string{}

	var lineSum, taxSum Money
	priced := 0
	for _, line := range lines {
		if !line.Priceable() {
			continue
		}
		priced++
		lineSum += line.Amount
		taxSum += line.Tax
		if want := Extend(line.Rate, line.Qty); want != line.Amount {
			out = append(out, fmt.Sprintf("line %d (%s): %s × %s should be %s, not %s",
				line.Seq, line.Label, line.Rate.String(), line.Qty.Trimmed(), want.String(), line.Amount.String()))
		}
		if want := PercentOf(line.Amount, line.TaxRate); want != line.Tax {
			out = append(out, fmt.Sprintf("line %d (%s): tax on %s at %s%% should be %s, not %s",
				line.Seq, line.Label, line.Amount.String(), line.TaxRate.Trimmed(), want.String(), line.Tax.String()))
		}
	}
	if priced != t.Priced {
		out = append(out, fmt.Sprintf("%d priced lines counted, %d reported", priced, t.Priced))
	}
	if lineSum != t.Subtotal {
		out = append(out, fmt.Sprintf("the lines come to %s but the subtotal says %s", lineSum.String(), t.Subtotal.String()))
	}
	if taxSum != t.TaxTotal {
		out = append(out, fmt.Sprintf("the line taxes come to %s but the tax total says %s", taxSum.String(), t.TaxTotal.String()))
	}

	var kindSum Money
	for _, group := range t.ByKind {
		kindSum += group.Amount
	}
	if kindSum != t.Subtotal {
		out = append(out, fmt.Sprintf("the groups come to %s but the subtotal says %s", kindSum.String(), t.Subtotal.String()))
	}

	var bucketBase, bucketTax Money
	for _, bucket := range t.TaxBuckets {
		bucketBase += bucket.Base
		bucketTax += bucket.Tax
	}
	if bucketBase != t.Subtotal {
		out = append(out, fmt.Sprintf("the taxable bands come to %s but the subtotal says %s", bucketBase.String(), t.Subtotal.String()))
	}
	if bucketTax != t.TaxTotal {
		out = append(out, fmt.Sprintf("the tax bands come to %s but the tax total says %s", bucketTax.String(), t.TaxTotal.String()))
	}
	if t.Subtotal+t.TaxTotal != t.Total {
		out = append(out, fmt.Sprintf("%s plus %s is not %s", t.Subtotal.String(), t.TaxTotal.String(), t.Total.String()))
	}
	if t.Advance+t.Balance != t.Total {
		out = append(out, fmt.Sprintf("the advance %s and the balance %s do not add back to the total %s",
			t.Advance.String(), t.Balance.String(), t.Total.String()))
	}
	if want := PercentOf(t.Total, t.AdvanceBP); want != t.Advance {
		out = append(out, fmt.Sprintf("%s%% of %s should be %s, not %s",
			t.AdvanceBP.Trimmed(), t.Total.String(), want.String(), t.Advance.String()))
	}
	return out
}
