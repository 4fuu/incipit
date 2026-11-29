package window

import (
	"testing"

	"github.com/caelyreth/incipit/internal/app/library"
)

func TestServiceVaultCreatesReadsWritesAndDeletesSheets(t *testing.T) {
	app := serviceTestApp(t)

	status, err := app.serviceCreateText("Weiyun Sync Status", "# Weiyun Sync Status\n\nAll good")
	if err != nil {
		t.Fatal(err)
	}
	if status.ID == 0 || status.Title != "Weiyun Sync Status" {
		t.Fatalf("created sheet = %+v", status)
	}

	document, err := app.serviceReadDoc(status.ID)
	if err != nil {
		t.Fatal(err)
	}
	if document["version"] != float64(1) || document["root"] == nil || document["rows"] == nil {
		t.Fatalf("document = %#v", document)
	}

	copy, err := app.serviceCreateDoc(document, "Copied Status")
	if err != nil {
		t.Fatal(err)
	}
	if copy.ID == 0 || copy.ID == status.ID {
		t.Fatalf("copied sheet = %+v", copy)
	}
	if copy.Title != "Copied Status" {
		t.Fatalf("copied title = %q", copy.Title)
	}

	if err := app.serviceWriteText(copy.ID, "# Copy\n\nChanged"); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, sheet := range app.serviceSheets() {
		if sheet.ID == copy.ID && sheet.Title == "Copy" {
			found = true
		}
	}
	if !found {
		t.Fatalf("written sheet not listed as Copy: %+v", app.serviceSheets())
	}

	if err := app.serviceDeleteSheet(status.ID); err != nil {
		t.Fatal(err)
	}
	for _, sheet := range app.serviceSheets() {
		if sheet.ID == status.ID {
			t.Fatalf("deleted sheet still listed: %+v", sheet)
		}
	}
}

func TestServiceVaultWritesAnOpaqueDocument(t *testing.T) {
	app := serviceTestApp(t)
	source, err := app.serviceCreateText("Source", "# Source\n\nOne")
	if err != nil {
		t.Fatal(err)
	}
	target, err := app.serviceCreateText("Target", "# Target\n\nTwo")
	if err != nil {
		t.Fatal(err)
	}
	if session, ok := app.sessionFor(library.SheetID(target.ID)); ok {
		if _, err := app.sessionEngine(session); err != nil {
			t.Fatal(err)
		}
	}
	document, err := app.serviceReadDoc(source.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.serviceWriteDoc(target.ID, document); err != nil {
		t.Fatal(err)
	}
	written, err := app.serviceReadDoc(target.ID)
	if err != nil {
		t.Fatal(err)
	}
	if written["root"] == nil || written["rows"] == nil {
		t.Fatalf("written document = %#v", written)
	}
	found := false
	for _, sheet := range app.serviceSheets() {
		if sheet.ID == target.ID && sheet.Title == "Source" {
			found = true
		}
	}
	if !found {
		t.Fatalf("target did not take the source's title: %+v", app.serviceSheets())
	}
}
