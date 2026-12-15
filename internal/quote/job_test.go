package quote

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestJobValidationNamesTheProblem(t *testing.T) {
	base := func() Job {
		return jobWith([]Room{hall()}, []Selection{{PackageCode: "floor-tiling", Times: 1}})
	}
	cases := []struct {
		name string
		edit func(*Job)
		want string
	}{
		{name: "no reference", edit: func(j *Job) { j.Ref = "" }, want: "needs a reference"},
		{name: "two rooms with the same name", edit: func(j *Job) {
			j.Rooms = append(j.Rooms, hall())
		}, want: "two rooms called"},
		{name: "a work package that does not exist", edit: func(j *Job) {
			j.Selections = []Selection{{PackageCode: "gold-plating", Times: 1}}
		}, want: "not a work package"},
		{name: "a package pointed at a room that is not on the job", edit: func(j *Job) {
			j.Selections = []Selection{{PackageCode: "floor-tiling", Times: 1, Rooms: []string{"Kitchen"}}}
		}, want: "which is not on this job"},
		{name: "an advance over 100 per cent", edit: func(j *Job) { j.AdvanceBP = 12_000 }, want: "between 0 and 100"},
		{name: "a tax rate over 100 per cent", edit: func(j *Job) {
			j.Tax.Rates = map[LineKind]BasisPoints{KindMaterial: 20_000}
		}, want: "outside 0 to 100"},
		{name: "a tax rate confirmed without saying what was checked", edit: func(j *Job) {
			j.Tax.Source = ""
			j.Tax.Confirmed = true
		}, want: "without saying what you checked"},
		{name: "a validity period from another century", edit: func(j *Job) { j.ValidDays = 40_000 }, want: "between 0 and 3650"},
		{name: "an unknown unit system", edit: func(j *Job) { j.System = "cubits" }, want: "not a unit system"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			job := base()
			c.edit(&job)
			err := job.Validate()
			if err == nil {
				t.Fatal("the job validated without complaint")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error %q does not mention %q", err, c.want)
			}
		})
	}

	if err := base().Validate(); err != nil {
		t.Fatalf("a sound job was refused: %v", err)
	}
}

func TestRoomsForResolvesTheScope(t *testing.T) {
	kitchen := hall()
	kitchen.Name = "Kitchen"
	job := jobWith([]Room{hall(), kitchen}, nil)

	if got := job.RoomsFor(Selection{Times: 1}); len(got) != 2 {
		t.Errorf("an empty room list should mean every room; got %d", len(got))
	}
	got := job.RoomsFor(Selection{Times: 1, Rooms: []string{"kitchen"}})
	if len(got) != 1 || got[0].Name != "Kitchen" {
		t.Errorf("a named room was not resolved case-insensitively: %+v", got)
	}
}

// Changing what a client would read unissues the quotation. Fixing a note does
// not. A quotation that has gone out and then changed behind its own reference
// is how an argument about which version was agreed starts.
func TestChangingAnIssuedQuotationReturnsItToDraft(t *testing.T) {
	d := NewDocument()
	job := jobWith([]Room{hall()}, []Selection{{PackageCode: "floor-tiling", Times: 1}})
	job.Status = StatusIssued
	job.IssuedOn = "2026-02-01 10:00"
	if err := d.PutJob(job); err != nil {
		t.Fatalf("PutJob: %v", err)
	}

	t.Run("a changed dimension", func(t *testing.T) {
		changed, _ := d.CopyJob(job.Ref)
		changed.Rooms[0].Parts[0].Length = 5_000
		if err := d.PutJob(changed); err != nil {
			t.Fatalf("PutJob: %v", err)
		}
		if saved := d.FindJob(job.Ref); saved.Status != StatusDraft || saved.IssuedOn != "" {
			t.Fatalf("status %q issued %q, want draft and nothing", saved.Status, saved.IssuedOn)
		}
	})

	t.Run("a changed note leaves it issued", func(t *testing.T) {
		reissued, _ := d.CopyJob(job.Ref)
		reissued.Status = StatusIssued
		reissued.IssuedOn = "2026-02-02 09:00"
		if err := d.PutJob(reissued); err != nil {
			t.Fatalf("PutJob: %v", err)
		}
		noted, _ := d.CopyJob(job.Ref)
		noted.Scope = "ground floor only"
		if err := d.PutJob(noted); err != nil {
			t.Fatalf("PutJob: %v", err)
		}
		if saved := d.FindJob(job.Ref); saved.Status != StatusIssued {
			t.Fatalf("a note changed the status to %q", saved.Status)
		}
	})

	t.Run("a changed tax rate", func(t *testing.T) {
		taxed, _ := d.CopyJob(job.Ref)
		taxed.Status = StatusIssued
		taxed.Tax.Rates = map[LineKind]BasisPoints{KindMaterial: 500, KindLabour: 500}
		if err := d.PutJob(taxed); err != nil {
			t.Fatalf("PutJob: %v", err)
		}
		if saved := d.FindJob(job.Ref); saved.Status != StatusDraft {
			t.Fatalf("a changed tax rate left the quotation issued")
		}
	})
}

func TestDocumentJobHousekeeping(t *testing.T) {
	d := NewDocument()
	for _, ref := range []string{"Q-1", "Q-2"} {
		job := jobWith([]Room{hall()}, []Selection{{PackageCode: "floor-tiling", Times: 1}})
		job.Ref = ref
		if err := d.PutJob(job); err != nil {
			t.Fatalf("PutJob(%s): %v", ref, err)
		}
	}
	if d.CurrentRef != "Q-2" {
		t.Errorf("the current quotation is %q, want the one just saved", d.CurrentRef)
	}
	if d.FindJob("Q-3") != nil {
		t.Error("a quotation that does not exist was found")
	}
	if err := d.RemoveJob("Q-3"); err == nil {
		t.Error("removing a quotation that does not exist succeeded")
	}
	if err := d.RemoveJob("Q-2"); err != nil {
		t.Fatalf("RemoveJob: %v", err)
	}
	if d.CurrentRef != "Q-1" {
		t.Errorf("after removing the open quotation the current one is %q", d.CurrentRef)
	}
	if len(d.JobRefs()) != 1 {
		t.Errorf("got %d references, want 1", len(d.JobRefs()))
	}
}

// Loading an older file must bring in the figures a newer catalogue needs
// without touching anything the contractor has typed.
func TestNormaliseAddsNewFiguresWithoutTouchingTheirs(t *testing.T) {
	d := &Document{
		Rates: RateCard{Currency: "PHP", Items: map[string]RateItem{
			"tile": {Code: "tile", Label: "My tile", Kind: KindMaterial, Unit: UnitSqm, Rate: 99_900, Priced: true},
		}},
		Norms: NormSet{Norms: map[string]Norm{
			"tile.wastage": {Key: "tile.wastage", Label: "My wastage", Kind: NormWastage,
				Value: 120_000, Source: "measured on site", Verified: true},
		}},
	}
	d.Normalise()

	if item, _ := d.Rates.Get("tile"); item.Rate != 99_900 || !item.Priced || item.Label != "My tile" {
		t.Errorf("the contractor's own rate was changed: %+v", item)
	}
	if norm, _ := d.Norms.Get("tile.wastage"); norm.Value != 120_000 || !norm.Verified || norm.Label != "My wastage" {
		t.Errorf("the contractor's own norm was changed: %+v", norm)
	}
	if norm, ok := d.Norms.Get("paint.coverage"); !ok || norm.Set() {
		t.Error("the figures a newer catalogue needs were not added empty")
	}
	if item, ok := d.Rates.Get("paint"); !ok || item.Priced {
		t.Error("the rate-card rows a newer catalogue needs were not added unpriced")
	}
	if d.Rates.Currency != "PHP" {
		t.Error("the currency was changed")
	}
}

// A norm cannot be marked verified without a source and a value: the
// confirmation is the whole gate, so it cannot be set on nothing.
func TestNormVerificationNeedsASourceAndAValue(t *testing.T) {
	set := NewNormSet()
	norm, _ := set.Get("tile.wastage")

	norm.Value = 80_000
	norm.Verified = true
	norm.Source = ""
	if err := set.Put(norm); err == nil {
		t.Error("a norm was verified with no source")
	}

	norm.Value = 0
	norm.Source = "our own measurement"
	if err := set.Put(norm); err == nil {
		t.Error("a norm was verified with no value")
	}

	norm.Value = 80_000
	if err := set.Put(norm); err != nil {
		t.Fatalf("a sourced, valued norm was refused: %v", err)
	}
	if saved, _ := set.Get("tile.wastage"); !saved.Verified || saved.Value != 80_000 {
		t.Error("the confirmed norm did not save")
	}

	// A wastage fraction over 100 per cent is a figure typed as a percentage
	// by mistake, and is refused at the form.
	norm.Value = 8 * Factor(FactorScale)
	if err := set.Put(norm); err == nil {
		t.Error("a wastage fraction of 800 per cent was accepted")
	}
}

// Clearing the demonstration figures must leave nothing behind, so none of
// them can survive into a real quotation.
func TestClearingTheDemonstrationFiguresLeavesNothing(t *testing.T) {
	d := demoDocument()
	d.Norms.ClearValues()
	d.Rates.ClearPrices()

	for _, norm := range d.Norms.Sorted() {
		if norm.Set() || norm.Source != "" || norm.Verified {
			t.Errorf("norm %s survived the clear: %+v", norm.Key, norm)
		}
		if norm.Question == "" {
			t.Errorf("norm %s lost its question", norm.Key)
		}
	}
	for _, item := range d.Rates.Sorted() {
		if item.Priced || item.Rate != 0 || item.Note != "" {
			t.Errorf("rate %s survived the clear: %+v", item.Code, item)
		}
		if item.Unit == "" {
			t.Errorf("rate %s lost its unit", item.Code)
		}
	}
}

func TestTaxProfilesShipNoRate(t *testing.T) {
	for _, profile := range TaxProfiles() {
		if profile.Charges() {
			t.Errorf("tax profile %q ships with a rate in it", profile.Code)
		}
		if profile.Confirmed {
			t.Errorf("tax profile %q ships confirmed", profile.Code)
		}
		if profile.Instrument == "" {
			t.Errorf("tax profile %q names no instrument", profile.Code)
		}
		if profile.Note == "" {
			t.Errorf("tax profile %q carries no warning", profile.Code)
		}
	}
}

// An empty list must stay an empty list through a copy. Appending nothing to a
// nil slice gives nil back, which encodes as null, and an interface that was
// handed null for "openings" cannot add one.
func TestCloneKeepsEmptyListsAsLists(t *testing.T) {
	job := NewJob("Q-1")
	job.Rooms = []Room{{Name: "Hall", Count: 1, Height: 3_000,
		Parts: []Part{{Length: 4_000, Width: 3_000}}, Openings: []Opening{}}}
	job.Selections = []Selection{{PackageCode: "floor-tiling", Times: 1, Rooms: []string{}}}
	job.Timeline = []Milestone{}

	raw, err := json.Marshal(job.Clone())
	if err != nil {
		t.Fatalf("marshalling the copy: %v", err)
	}
	var shape struct {
		Rooms []struct {
			Parts    []Part    `json:"parts"`
			Openings []Opening `json:"openings"`
		} `json:"rooms"`
		Selections []struct {
			Rooms []string `json:"rooms"`
		} `json:"selections"`
		Timeline []Milestone `json:"timeline"`
		Terms    []string    `json:"terms"`
	}
	if err := json.Unmarshal(raw, &shape); err != nil {
		t.Fatalf("unmarshalling the copy: %v", err)
	}
	text := string(raw)
	if strings.Contains(text, "null") {
		t.Fatalf("a copied quotation carries a null list: %s", text)
	}
	if shape.Rooms[0].Openings == nil || shape.Selections[0].Rooms == nil || shape.Timeline == nil {
		t.Fatal("an empty list came back as nothing at all")
	}

	// And the copy really is a copy: editing it must not reach the original.
	copied := job.Clone()
	copied.Rooms[0].Parts[0].Length = 9_000
	copied.Tax.Rates[KindMaterial] = 1_800
	if job.Rooms[0].Parts[0].Length != 4_000 {
		t.Error("editing the copy changed the original's dimensions")
	}
	if job.Tax.RateFor(KindMaterial) != 0 {
		t.Error("editing the copy changed the original's tax rates")
	}
}
