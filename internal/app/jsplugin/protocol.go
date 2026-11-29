package jsplugin

// The wire protocol: JSON shapes crossing the sandbox boundary. A
// plugin's build(host) fills Decls through host functions; handlers
// receive Ctx or Unit and return Result or facts. Names of kinds, marks,
// groups and intents are the profile's and vocab's own strings; the
// bridge maps them, and an unknown name is a build error.

// Decls is what one build(host) call declares.
type Decls struct {
	Options   []OptionDecl   `json:"options"`
	Facts     []FactDecl     `json:"facts"`
	Analyzers []AnalyzerDecl `json:"analyzers"`
	Rules     []RuleDecl     `json:"rules"`
	Rewrites  []RewriteDecl  `json:"rewrites"`
	Observers []ObserverDecl `json:"observers"`
	Commands  []CommandDecl  `json:"commands"`
	Showcase  *ShowcaseDecl  `json:"showcase,omitempty"`
}

// OptionDecl declares a settings option, as policy.Bool/Enum/Int/List.
type OptionDecl struct {
	ID          string       `json:"id"`
	Kind        string       `json:"kind"` // bool, enum, int, list
	Default     any          `json:"default"`
	Choices     []ChoiceDecl `json:"choices,omitempty"`
	Min         int          `json:"min,omitempty"`
	Max         int          `json:"max,omitempty"`
	Label       string       `json:"label,omitempty"`
	Description string       `json:"description,omitempty"`
	Group       string       `json:"group,omitempty"`
}

// ChoiceDecl is one value of an enum or list domain.
type ChoiceDecl struct {
	Value any    `json:"value"`
	Label string `json:"label,omitempty"`
}

// FactDecl declares a fact kind the plugin's analyzers produce.
type FactDecl struct {
	Name  string `json:"name"`
	Group string `json:"group,omitempty"` // vocab.Group name for styling
}

// AnalyzerDecl binds a handler to a granularity, as p.Analyze.
type AnalyzerDecl struct {
	Scope    string   `json:"scope"` // lines, blocks, whole
	Handler  string   `json:"handler"`
	Produces []string `json:"produces"`
	Where    *Where   `json:"where,omitempty"`
}

// Where narrows the units an analyzer reads, as policy.Where.
type Where struct {
	Literal  *bool `json:"literal,omitempty"`
	HasMarks *bool `json:"hasMarks,omitempty"`
}

// RuleDecl binds a handler to intents at a place, as policy.On.
type RuleDecl struct {
	Name    string `json:"name"`
	Intent  string `json:"intent"` // vocab.IntentKind name, e.g. "type", "command"
	Place   Place  `json:"place"`
	Handler string `json:"handler"`
}

// Place is where a rule stands: anywhere, inside a fact kind, at a vocab
// role, or on a node kind.
type Place struct {
	Kind string `json:"kind"` // anywhere, fact, role, node
	Name string `json:"name,omitempty"`
}

// RewriteDecl binds a handler to a rewrite phase, as p.Rewrite. Produces
// lists the op kinds it may emit; Checked builds enforce it.
type RewriteDecl struct {
	Phase    string   `json:"phase"`
	Handler  string   `json:"handler"`
	Produces []string `json:"produces"`
}

// ObserverDecl binds a handler run after a transaction, as p.Observe.
type ObserverDecl struct {
	Handler string `json:"handler"`
}

// CommandDecl declares a palette command, as p.Command.
type CommandDecl struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Intent  Intent `json:"intent"`
	Key     string `json:"key,omitempty"`
}

// Intent is an intent kind with its payload.
type Intent struct {
	Kind    string `json:"kind"`
	Payload any    `json:"payload,omitempty"`
}

// ShowcaseDecl is the settings card demonstration, as p.Showcase.
type ShowcaseDecl struct {
	HoldMS int        `json:"holdMs"`
	Beats  []BeatDecl `json:"beats"`
}

// BeatDecl is one showcase step.
type BeatDecl struct {
	Kind   string  `json:"kind"` // type, press, wait
	Text   string  `json:"text,omitempty"`
	Intent *Intent `json:"intent,omitempty"`
	WaitMS int     `json:"waitMs,omitempty"`
}

// Unit is what an analyzer or handler reads of one slot.
type Unit struct {
	Ref      SlotRef `json:"ref"`
	From     int     `json:"from"`
	To       int     `json:"to"`
	Text     string  `json:"text"`
	Kind     string  `json:"kind"`
	Literal  bool    `json:"literal"`
	HasMarks bool    `json:"hasMarks"`
}

// FactSpan is one fact an analyzer emits: outer bounds, optional inner
// bounds (delimiters excluded), and the kind's data.
type FactSpan struct {
	Kind      string `json:"kind"`
	From      int    `json:"from"`
	To        int    `json:"to"`
	InnerFrom *int   `json:"innerFrom,omitempty"`
	InnerTo   *int   `json:"innerTo,omitempty"`
	Data      any    `json:"data,omitempty"`
}

// Ctx is what a rule, rewrite or observer handler reads.
type Ctx struct {
	Intent    Intent     `json:"intent"`
	NowMS     int64      `json:"nowMs"`
	Seq       uint64     `json:"seq"`
	Selection Selection  `json:"selection"`
	Head      Caret      `json:"head"`
	Unit      *Unit      `json:"unit,omitempty"`
	Facts     []FactSpan `json:"facts,omitempty"`
	Place     any        `json:"place,omitempty"`
	Mode      any        `json:"mode,omitempty"`
}

// Result is what a handler returns: edits to run, a selection to set, or
// pass to decline. Mode stores plugin-owned view state for later calls.
type Result struct {
	Pass      bool       `json:"pass,omitempty"`
	Edits     []Op       `json:"edits,omitempty"`
	Selection *Selection `json:"selection,omitempty"`
	Mode      any        `json:"mode,omitempty"`
}

// SlotRef names one slot of one node.
type SlotRef struct {
	Node uint64 `json:"node"`
	Slot int    `json:"slot"`
}

// Caret is a position and its stop.
type Caret struct {
	Node   uint64 `json:"node"`
	Slot   int    `json:"slot"`
	Offset int    `json:"offset"`
	Stop   int    `json:"stop,omitempty"`
}

// Selection is a text range or a node selection.
type Selection struct {
	Kind        string `json:"kind"` // text, node
	Anchor      Caret  `json:"anchor"`
	Head        Caret  `json:"head"`
	Node        uint64 `json:"node,omitempty"`
}

// Mark is a mark kind name with attributes.
type Mark struct {
	Kind  string         `json:"kind"`
	Attrs map[string]any `json:"attrs,omitempty"`
}

// Item is a text run with marks, or a new inline object of one text slot
// (as a formula), or an existing inline node moved by id.
type Item struct {
	Text   string    `json:"text,omitempty"`
	Marks  []Mark    `json:"marks,omitempty"`
	Node   *NodeSpec `json:"node,omitempty"`
	NodeID uint64    `json:"nodeId,omitempty"`
}

// NodeSpec is a new node: its kind name, attributes, and the text of its
// slots in slot order.
type NodeSpec struct {
	Kind  string         `json:"kind"`
	Attrs map[string]any `json:"attrs,omitempty"`
	Slots []string       `json:"slots,omitempty"`
}

// Op is one doc primitive. Op names which fields apply:
//
//	editText: At, From, To, Items
//	markText: At, From, To, Add, RemoveMarks
//	transfer: FromSlot, ToSlot, Start, End, Offset, Whole
//	setNode:  ID, Kind, Attrs
//	insert:   Parent, Slot, Index, Nodes
//	remove:   IDs
//	move:     ID, Parent, Slot, Index
type Op struct {
	Op          string         `json:"op"`
	At          *SlotRef       `json:"at,omitempty"`
	From        int            `json:"from,omitempty"`
	To          int            `json:"to,omitempty"`
	Items       []Item         `json:"items,omitempty"`
	Add         []Mark         `json:"add,omitempty"`
	RemoveMarks []string       `json:"removeMarks,omitempty"`
	FromSlot    *SlotRef       `json:"fromSlot,omitempty"`
	ToSlot      *SlotRef       `json:"toSlot,omitempty"`
	Start       int            `json:"start,omitempty"`
	End         int            `json:"end,omitempty"`
	Offset      int            `json:"offset,omitempty"`
	Whole       bool           `json:"whole,omitempty"`
	ID          uint64         `json:"id,omitempty"`
	Kind        string         `json:"kind,omitempty"`
	Attrs       map[string]any `json:"attrs,omitempty"`
	Parent      uint64         `json:"parent,omitempty"`
	Slot        int            `json:"slot,omitempty"`
	Index       int            `json:"index,omitempty"`
	Nodes       []NodeSpec     `json:"nodes,omitempty"`
	IDs         []uint64       `json:"ids,omitempty"`
}
