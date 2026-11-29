package jsplugin

import (
	"slices"
	"testing"

	"github.com/caelyreth/incipit/internal/app/manifest"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
)

func tagsPrograms(t *testing.T) (*testPage, *testPage) {
	t.Helper()
	goProg, err := manifest.Compile(nil, false)
	if err != nil {
		t.Fatal(err)
	}
	jsProg := compilePlugin(t, readPlugin(t, "tags.js"), policy.Values{"tags.enabled": false}, false)
	return openProgram(t, goProg), openProgram(t, jsProg)
}

// TestJSTagsMatchGoTags types the same text through both tag analyzers and
// compares the facts they recognise.
func TestJSTagsMatchGoTags(t *testing.T) {
	goPage, jsPage := tagsPrograms(t)
	for _, p := range []*testPage{goPage, jsPage} {
		p.typeText("Notes on tides #ocean and #moon phases.")
	}
	gf, jf := tagFacts(t, goPage.e), tagFacts(t, jsPage.e)
	if !slices.Equal(gf, jf) {
		t.Fatalf("tags differ\ngo: %v\njs: %v", gf, jf)
	}
	if len(jf) != 2 {
		t.Fatalf("tags %v, want two", jf)
	}
}

// TestJSPickCommandReplacesTheTag drives the plugin's command through the
// engine: it resolves to PickTag, the rule writes the name over the tag,
// sets the same selection the Go policy's Then does, and typing goes on
// from there.
func TestJSPickCommandReplacesTheTag(t *testing.T) {
	goPage, jsPage := tagsPrograms(t)
	for _, p := range []*testPage{goPage, jsPage} {
		p.typeText("Notes on tides #oce")
	}
	in := struct {
		goIn vocab.Intent
		jsIn vocab.Intent
	}{
		goIn: profile.PickTag{Name: "ocean"},
		jsIn: vocab.Command{ID: "js.tags.pick"},
	}
	goPage.must(in.goIn)
	jsPage.must(in.jsIn)

	goPage.want("page(paragraph(Notes on tides #ocean ))")
	jsPage.want("page(paragraph(Notes on tides #ocean ))")
	gv, _ := goPage.e.View(1)
	jv, _ := jsPage.e.View(1)
	if gv.Selection != jv.Selection {
		t.Fatalf("selections differ\ngo: %+v\njs: %+v", gv.Selection, jv.Selection)
	}

	for _, p := range []*testPage{goPage, jsPage} {
		p.typeText("Xand #moon phases.")
	}
	const want = "page(paragraph(Notes on tides #ocean Xand #moon phases.))"
	goPage.want(want)
	jsPage.want(want)
	if gf, jf := tagFacts(t, goPage.e), tagFacts(t, jsPage.e); !slices.Equal(gf, jf) {
		t.Fatalf("tags differ\ngo: %v\njs: %v", gf, jf)
	}
}
