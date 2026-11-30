package outline

import (
	"slices"
	"testing"

	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/policies/core"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/internal/editor/profile"
)

func heading(level int, text string) *doc.Node {
	attrs := profile.Schema().Canonical(profile.Heading, doc.MakeAttrs(doc.Field{Num: profile.FieldLevel, Value: doc.Int(int64(level))}))
	return doc.NewNode(profile.Heading, attrs, doc.InlineSlot(doc.TextItem(text, nil)))
}

func paragraph(text string) *doc.Node {
	return profile.NewParagraph(doc.TextItem(text, nil))
}

func testPage() (*doc.Node, []Heading) {
	h1 := heading(1, "Intro")
	hEmpty := heading(2, "   ")
	h2 := heading(2, "Details")
	h3 := heading(3, "  Quoted   section\nline  ")
	quoted := doc.NewNode(profile.Quote, doc.Attrs{}, doc.BlockSlot(h3))
	root := doc.NewNode(profile.Page, doc.Attrs{},
		doc.BlockSlot(h1, paragraph("Body"), hEmpty, h2, quoted),
	)
	want := []Heading{
		{Node: h1.ID(), Level: 1, Title: "Intro"},
		{Node: h2.ID(), Level: 2, Title: "Details"},
		{Node: h3.ID(), Level: 3, Title: "Quoted section line"},
	}
	return root, want
}

func TestHeadingsOfCollectsDocumentOrderAndSkipsEmpty(t *testing.T) {
	root, want := testPage()
	if got := HeadingsOf(root); !slices.Equal(got, want) {
		t.Fatalf("headings = %+v, want %+v", got, want)
	}
}

func TestThePolicySummaryMatchesADirectWalk(t *testing.T) {
	prog, err := policy.Compile(policy.Manifest{Profile: profile.Profile, Enabled: []*policy.Policy{core.Policy, Policy}, Strict: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = prog
	store := policy.NewStore()
	root, want := testPage()
	if Summary == nil {
		t.Fatal("the policy did not declare its page summary")
	}
	if got := policy.SummaryOf(store, Summary, root); !slices.Equal(got, want) {
		t.Fatalf("summary = %+v, want %+v", got, want)
	}
	if got := Page(store, root); !slices.Equal(got, want) {
		t.Fatalf("page = %+v, want %+v", got, want)
	}
}
