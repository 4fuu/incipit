// Package manifest is the composition root: the only code that names more
// than one policy, and orders them.
package manifest

import (
	"slices"

	"github.com/caelyreth/incipit/internal/editor/policies/blocks"
	"github.com/caelyreth/incipit/internal/editor/policies/cjk"
	"github.com/caelyreth/incipit/internal/editor/policies/code"
	"github.com/caelyreth/incipit/internal/editor/policies/core"
	"github.com/caelyreth/incipit/internal/editor/policies/deletion"
	"github.com/caelyreth/incipit/internal/editor/policies/feedback"
	"github.com/caelyreth/incipit/internal/editor/policies/figures"
	"github.com/caelyreth/incipit/internal/editor/policies/find"
	"github.com/caelyreth/incipit/internal/editor/policies/formats"
	"github.com/caelyreth/incipit/internal/editor/policies/formulas"
	"github.com/caelyreth/incipit/internal/editor/policies/guides"
	"github.com/caelyreth/incipit/internal/editor/policies/history"
	"github.com/caelyreth/incipit/internal/editor/policies/lists"
	"github.com/caelyreth/incipit/internal/editor/policies/markdown"
	"github.com/caelyreth/incipit/internal/editor/policies/navigation"
	"github.com/caelyreth/incipit/internal/editor/policies/notation"
	outlinepolicy "github.com/caelyreth/incipit/internal/editor/policies/outline"
	"github.com/caelyreth/incipit/internal/editor/policies/pairs"
	"github.com/caelyreth/incipit/internal/editor/policies/scopes"
	"github.com/caelyreth/incipit/internal/editor/policies/spelling"
	"github.com/caelyreth/incipit/internal/editor/policies/statistics"
	"github.com/caelyreth/incipit/internal/editor/policies/tables"
	"github.com/caelyreth/incipit/internal/editor/policies/tags"
	"github.com/caelyreth/incipit/internal/editor/policies/typography"
	"github.com/caelyreth/incipit/internal/editor/policies/words"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
)

// Manifest lists the product's policies.
//
// TODO(policies): once pairs spell a typed '*', markdown must take
// precedence over pairs for that character.
var Manifest = policy.Manifest{
	Enabled: []*policy.Policy{core.Policy, notation.Policy, pairs.Policy, markdown.Policy, formulas.Policy,
		typography.Policy, cjk.Policy, navigation.Policy, scopes.Policy, deletion.Policy, formats.Policy,
		blocks.Policy, code.Policy, lists.Policy, figures.Policy, tables.Policy, tags.Policy, words.Policy, spelling.Policy, history.Policy, feedback.Policy, find.Policy, guides.Policy,
		statistics.Policy, outlinepolicy.Policy},
	Profile: profile.Profile,
	Resolve: []policy.Order{
		// Return in a code block's closing fence leaves the block before
		// the code's indents its new line.
		policy.Over(notation.Policy, code.Policy, vocab.IntentBreak),
		// A double click in a code block's opening fence selects the fence's
		// run, its backticks or info string, not a word of the code.
		policy.Over(notation.Policy, words.Policy, vocab.IntentPlace),
		// Autocorrect finishes a word before typography shapes trailing
		// punctuation.
		policy.RunsBefore(spelling.Policy, typography.Policy, policy.PhaseCharacters),
	},
}

// Plugins are the loaded plugins' policies, set by the plugin host.
// Compile orders them after every built-in, in the order given; they
// resolve against built-ins only by the rules above, never by name here.
var Plugins []*policy.Policy

// Checked has every program compiled check that each rewrite's edits are
// of the kinds it declares it Produces (§11.14): the app sets it in
// development builds, and tests ask for it by Compile's strict.
var Checked bool

// Compile builds the program for settings values, checked where strict
// asks it or Checked is set.
func Compile(values policy.Values, strict bool) (*policy.Program, error) {
	m := Manifest
	m.Enabled = append(slices.Clone(m.Enabled), Plugins...)
	m.Strict = strict || Checked
	return policy.Compile(m, values)
}
