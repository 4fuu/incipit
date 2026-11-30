package profile

import (
	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/vocab"
)

// The highlight groups of the profile's kinds and marks.
var (
	GroupHeading  = vocab.NewGroup("heading", vocab.GroupText)
	GroupHeadings = [7]vocab.Group{0,
		vocab.NewGroup("heading.1", GroupHeading), vocab.NewGroup("heading.2", GroupHeading), vocab.NewGroup("heading.3", GroupHeading),
		vocab.NewGroup("heading.4", GroupHeading), vocab.NewGroup("heading.5", GroupHeading), vocab.NewGroup("heading.6", GroupHeading)}
	GroupEmphasis = vocab.NewGroup("mark.emphasis", 0)
	GroupStrong   = vocab.NewGroup("mark.strong", 0)
	GroupCodeMark = vocab.NewGroup("mark.code", 0)
	GroupStrike   = vocab.NewGroup("mark.strike", 0)
	// GroupTag is a tag written in text.
	GroupTag           = vocab.NewGroup("tag", 0)
	GroupCode          = vocab.NewGroup("code", vocab.GroupText)
	GroupFormulaSource = vocab.NewGroup("formula.source", GroupCode)
	GroupQuote         = vocab.NewGroup("quote", vocab.GroupText)
	GroupListMarker    = vocab.NewGroup("list.marker", vocab.GroupGhost)
	GroupCaption       = vocab.NewGroup("caption", vocab.GroupText)
	GroupTable         = vocab.NewGroup("table", vocab.GroupText)
	GroupCell          = vocab.NewGroup("cell", vocab.GroupText)
	GroupCellHeader    = vocab.NewGroup("cell.header", GroupCell)
)

// The highlight groups of what code is written in its language: each
// colours the code's text, as a mark does.
var (
	GroupCodeKeyword     = vocab.NewGroup("code.keyword", 0)
	GroupCodeType        = vocab.NewGroup("code.type", 0)
	GroupCodeConstant    = vocab.NewGroup("code.constant", 0)
	GroupCodeNumber      = vocab.NewGroup("code.number", 0)
	GroupCodeString      = vocab.NewGroup("code.string", 0)
	GroupCodeEscape      = vocab.NewGroup("code.escape", 0)
	GroupCodeComment     = vocab.NewGroup("code.comment", 0)
	GroupCodeFunc        = vocab.NewGroup("code.func", 0)
	GroupCodeVariable    = vocab.NewGroup("code.variable", 0)
	GroupCodeProperty    = vocab.NewGroup("code.property", 0)
	GroupCodeOperator    = vocab.NewGroup("code.operator", 0)
	GroupCodePunctuation = vocab.NewGroup("code.punctuation", 0)
	GroupCodeSection     = vocab.NewGroup("code.section", 0)
	GroupCodeInserted    = vocab.NewGroup("code.inserted", 0)
	GroupCodeDeleted     = vocab.NewGroup("code.deleted", 0)
	GroupCodeError       = vocab.NewGroup("code.error", 0)
	// GroupCodeHint is an inferred language shown beside an unlabeled code
	// block's opening fence.
	GroupCodeHint = vocab.NewGroup("code.hint", vocab.GroupGhost)
)

// MarkGroup is the group of a mark kind.
func MarkGroup(k doc.MarkKind) vocab.Group {
	switch k {
	case Emphasis:
		return GroupEmphasis
	case Strong:
		return GroupStrong
	case CodeMark:
		return GroupCodeMark
	case Strike:
		return GroupStrike
	}
	return 0
}
