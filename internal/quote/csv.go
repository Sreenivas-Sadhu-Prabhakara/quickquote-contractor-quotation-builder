package quote

import (
	"encoding/csv"
	"fmt"
	"io"
	"strings"
)

// WriteLinesCSV writes the expanded quotation as one spreadsheet, with the
// derivation beside every line so the file is as defensible as the printed
// page. A line that could not be priced is in the file too, with the reason in
// its own column: a quotation export that quietly dropped the trades it could
// not price would be the most misleading file this tool could produce.
func WriteLinesCSV(w io.Writer, job Job, e Expansion) error {
	out := csv.NewWriter(w)
	header := []string{
		"line", "room", "work package", "item code", "description", "kind",
		"quantity", "unit", "rate per unit", "amount", "tax rate %", "tax",
		"base measure", "measured", "norm", "norm value", "wastage %", "derivation",
		"flags", "not priced because",
	}
	if err := out.Write(header); err != nil {
		return err
	}
	for _, line := range e.Lines {
		record := []string{
			fmt.Sprint(line.Seq),
			line.Room,
			line.PackageName,
			line.ItemCode,
			line.Label,
			string(line.Kind),
			line.Qty.String(),
			string(line.Unit),
			"", "",
			line.TaxRate.Trimmed(),
			"",
			line.Derivation.BaseLabel,
			line.Derivation.BaseDetail,
			line.Derivation.NormKey,
			"",
			"",
			line.Derivation.Summary(),
			strings.Join(line.Flags, "; "),
			line.Blocked,
		}
		if line.RateSet {
			record[8] = line.Rate.String()
			record[9] = line.Amount.String()
			record[11] = line.Tax.String()
		} else {
			record[8] = "NO RATE SET"
			record[9] = "NOT PRICED"
			record[11] = "NOT PRICED"
		}
		if line.Derivation.NormKey != "" {
			record[15] = line.Derivation.NormValue.Trimmed()
		}
		if line.Derivation.WastageKey != "" {
			record[16] = percentText(line.Derivation.WastageValue)
		}
		if err := out.Write(safeRecord(record)); err != nil {
			return err
		}
	}

	blank := make([]string, len(header))
	if err := out.Write(blank); err != nil {
		return err
	}

	totals := [][]string{
		{"quotation", job.Ref},
		{"status", string(job.Status)},
		{"currency", e.Currency},
		{"measured in", job.System.Label()},
		{"lines", fmt.Sprint(e.Totals.Lines)},
		{"priced lines", fmt.Sprint(e.Totals.Priced)},
		{"lines that could not be priced", fmt.Sprint(e.Totals.Unpriceable)},
		{"subtotal", e.Totals.Subtotal.String()},
		{"tax total", e.Totals.TaxTotal.String()},
		{"total", e.Totals.Total.String()},
		{"advance %", e.Totals.AdvanceBP.Trimmed()},
		{"advance", e.Totals.Advance.String()},
		{"balance", e.Totals.Balance.String()},
		{"tax basis", e.Totals.Basis},
		{"rounding", e.Rounding},
	}
	if !e.Complete {
		totals = append([][]string{
			{"INCOMPLETE", "This quotation has lines that could not be priced. The totals below cover only the lines that could be."},
		}, totals...)
	}
	for _, blocker := range e.IssueBlockers {
		totals = append(totals, []string{"draft because", blocker})
	}
	for _, discrepancy := range e.Totals.Discrepancies {
		totals = append(totals, []string{"ARITHMETIC FAULT", discrepancy})
	}
	// The trailing summary is padded to the header width: a CSV whose rows are
	// not all the same length is rejected by a strict reader, and this file has
	// to open everywhere.
	for _, row := range totals {
		padded := make([]string, len(header))
		copy(padded, row)
		if err := out.Write(safeRecord(padded)); err != nil {
			return err
		}
	}

	out.Flush()
	return out.Error()
}

// safeRecord stops a spreadsheet treating a cell the contractor typed as a
// formula. A room called "=SUM(A1)" is a daft name, but it is the user's data
// and it is not this tool's business to execute it.
func safeRecord(record []string) []string {
	out := make([]string, len(record))
	for index, cell := range record {
		if cell != "" && strings.ContainsRune("=+-@\t\r", rune(cell[0])) {
			cell = "'" + cell
		}
		out[index] = cell
	}
	return out
}
