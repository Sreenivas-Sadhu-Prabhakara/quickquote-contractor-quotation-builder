package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/quickquote-contractor-quotation-builder/internal/quote"
)

func TestOpenStoreStartsEmptyAndLeavesNoFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "quickquote-data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("opening the tool created a file before anything was saved")
	}
	var norms, rates int
	store.Read(func(d *quote.Document) {
		norms = len(d.Norms.Norms)
		rates = len(d.Rates.Items)
	})
	if norms == 0 || rates == 0 {
		t.Fatalf("a new document has %d norms and %d rate rows; both should be laid out and empty", norms, rates)
	}
}

func TestStoreRoundTripsAndIsOwnerOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "quickquote-data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}

	job := quote.NewJob("Q-2026-007")
	job.Client.Name = "Mrs Rao"
	job.Rooms = []quote.Room{{
		Name: "Hall", Count: 1, Height: 3_000,
		Parts: []quote.Part{{Length: 4_000, Width: 3_000}},
	}}
	job.Selections = []quote.Selection{{PackageCode: "floor-tiling", Times: 1}}
	if err := store.Write(func(d *quote.Document) error {
		d.Contractor.Name = "Sai Constructions"
		return d.PutJob(job)
	}); err != nil {
		t.Fatalf("Write: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("the data file was not written: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("the data file is %v; a contractor's rate card must be owner-only", mode)
	}

	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatalf("reopening: %v", err)
	}
	reopened.Read(func(d *quote.Document) {
		if d.Contractor.Name != "Sai Constructions" {
			t.Errorf("the contractor's name did not survive the round trip: %q", d.Contractor.Name)
		}
		saved := d.FindJob("Q-2026-007")
		if saved == nil {
			t.Fatal("the quotation did not survive the round trip")
		}
		if saved.Client.Name != "Mrs Rao" || len(saved.Rooms) != 1 || saved.Rooms[0].Parts[0].Length != 4_000 {
			t.Errorf("the quotation came back changed: %+v", saved)
		}
	})

	// The write is atomic: a temporary file in the same directory, renamed into
	// place. Nothing is left behind.
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".tmp-") {
			t.Errorf("a temporary file was left behind: %s", entry.Name())
		}
	}
}

func TestStoreReportsABrokenFileRatherThanStartingEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "quickquote-data.json")
	if err := os.WriteFile(path, []byte("{ this is not json"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a corrupt data file opened as an empty document, which would look like losing everything")
	}
}

func TestStoreDoesNotSaveARejectedEdit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "quickquote-data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	broken := quote.NewJob("")
	if err := store.Write(func(d *quote.Document) error { return d.PutJob(broken) }); err == nil {
		t.Fatal("a quotation with no reference was saved")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("a rejected edit still wrote the data file")
	}
}
