package jsplugin

// The wire protocol: JSON shapes crossing the sandbox boundary. A
// plugin's build(host) fills Decls through host functions; handlers
// receive Ctx or Unit and return Result or facts. Names of kinds, marks,
// groups and intents are the profile's and vocab's own strings; the
// bridge maps them, and an unknown name is a build error.
//
// Every uint64 id field carries a per-plugin handle, not a raw doc id:
// doc ids are 64-bit and JS numbers lose precision above 2^53. Handles
// are small, stable for the plugin's lifetime, and the bridge translates
// them both ways. Intent payloads use lowerCamel JSON names, not Go
// field names. Attrs name fields the schema knows: scalars map to
// doc.Value, and a list value fills a nested-record field (as a table's
// columns), keyed by the schema's field numbers. An unknown attr name is
// a build error; the store keeps unknown fields only in documents it
// reads, not in names a plugin supplies.

// Decls is what one build(host) call declares.
type Decls struct {
	Options     []OptionDecl     `json:"options"`
	Facts       []FactDecl       `json:"facts"`
	Analyzers   []AnalyzerDecl   `json:"analyzers"`
	Rules       []RuleDecl       `json:"rules"`
	Rewrites    []RewriteDecl    `json:"rewrites"`
	Observers   []ObserverDecl   `json:"observers"`
	Commands    []CommandDecl    `json:"commands"`
	Paints      []PaintDecl      `json:"paints"`
	Guides      []string         `json:"guides"`
	Annotations []AnnotationDecl `json:"annotations"`
	Services    []ServiceDecl    `json:"services"`
	Showcase    *ShowcaseDecl    `json:"showcase,omitempty"`
}

// ServiceDecl declares an async service the host runs outside dispatch,
// in the plugin's service runtime with its granted capabilities. Handler
// is an exported async function; EveryMS, when positive, schedules it in
// the background (its result enters the engine as an Agent intent).
// Effect-named exports (predict, media, lookUp, learnWord) are routed
// from dispatch effects without a declaration.
//
// WhileHidden opts a service into the host's background heartbeat: while
// the window is hidden the host runs ONE coarse heartbeat (not each
// service's own fast ticker) and batch-calls every opted-in service, so
// background wakeups coalesce instead of scattering. The plugin panel
// discloses it. A service still in flight is skipped that beat. The host
// also calls a visibility(hidden) export, when the module has one, as the
// window hides and shows.
type ServiceDecl struct {
	Handler     string `json:"handler"`
	EveryMS     int64  `json:"everyMs,omitempty"`
	WhileHidden bool   `json:"whileHidden,omitempty"`
	// Label is the palette-free action a plugin panel offers for a service
	// that is not scheduled, such as a manual sync.
	Label string `json:"label,omitempty"`
	// TimeoutMS bounds one call; zero takes the host's default.
	TimeoutMS int64 `json:"timeoutMs,omitempty"`
}

// PaintDecl styles where a place stands, as p.Paint.
type PaintDecl struct {
	Group string `json:"group"`
	Place Place  `json:"place"`
}

// AnnotationDecl declares an annotation kind the plugin creates, as
// p.Annotation. Scoped kinds anchor to a slot range.
type AnnotationDecl struct {
	Name   string `json:"name"`
	Scoped bool   `json:"scoped,omitempty"`
	Group  string `json:"group,omitempty"` // decoration group, as p.Decorate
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
	// Secret hides a text option's value as it is typed.
	Secret bool `json:"secret,omitempty"`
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
	Intent  string `json:"intent"` // vocab.IntentKind's own name, e.g. "Type", "Command"
	Place   Place  `json:"place"`
	Handler string `json:"handler"`
	// Shapes selects the selection shapes the rule answers: caret, range,
	// node, cells, any. Empty means caret, as policy.On defaults.
	Shapes []string `json:"shapes,omitempty"`
	// Conditions are caret conditions: rich, prose, takes:<kind>,
	// prevChar:<class>, nextChar:<class>, as policy.When.
	Conditions []string `json:"conditions,omitempty"`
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
	Name     string   `json:"name,omitempty"` // defaults to the handler
	Phase    string   `json:"phase"`
	Handler  string   `json:"handler"`
	Produces []string `json:"produces"`
	// Trigger selects the records that fire the rewrite; empty fires on
	// every record, as policy.Trigger{}.
	Trigger *TriggerDecl `json:"trigger,omitempty"`
	// Extent is what the rewrite visits: touchedLines, touchedSlots,
	// changedRanges. Empty means touchedSlots.
	Extent string `json:"extent,omitempty"`
	// Spares leaves sites alone where a fact providing one of these
	// vocab roles stands.
	Spares []string `json:"spares,omitempty"`
	// Before and After name policies whose rewrites this one runs before
	// or after in the phase, by policy id ("markdown", "js.other").
	// Without them plugin rewrites run after every built-in's. Ordering
	// is per policy and phase: one plugin cannot run one rewrite before
	// and another after the same policy in the same phase.
	Before []string `json:"before,omitempty"`
	After  []string `json:"after,omitempty"`
}

// TriggerDecl selects journal records: kinds and origin classes. Empty
// sets match anything. Kinds are doc.RecordKind names (textInserted,
// textDeleted, marks, nodeChanged, nodesInserted, nodesRemoved,
// nodeMoved, transferred, selection, view); classes are doc.OriginClass
// names (typing, paste, command, pointer, agent, history, timer).
type TriggerDecl struct {
	Kinds   []string `json:"kinds,omitempty"`
	Classes []string `json:"classes,omitempty"`
}

// ObserverDecl binds a handler run after a transaction, as p.Observe.
type ObserverDecl struct {
	Handler string       `json:"handler"`
	Trigger *TriggerDecl `json:"trigger,omitempty"`
}

// CommandDecl declares a palette command, as p.Command.
type CommandDecl struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Intent Intent `json:"intent"`
	Key    string `json:"key,omitempty"`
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
	// Line is the line's or sentence's index, -1 for a whole slot.
	Line int `json:"line"`
	// Enclosing are the owner's ancestor kinds, outermost first.
	Enclosing []string `json:"enclosing,omitempty"`
	// Context is what the slot's place in the structure adds, as the
	// profile reports it.
	Context any `json:"context,omitempty"`
	// Mode is the plugin's view mode, as Ctx.Mode.
	Mode any `json:"mode,omitempty"`
}

// Record is one journal entry a rewrite site or observer reads.
type Record struct {
	Kind   string  `json:"kind"`
	Class  string  `json:"class"`
	Policy string  `json:"policy,omitempty"`
	Slot   SlotRef `json:"slot"`
	From   int     `json:"from"`
	To     int     `json:"to"`
}

// NodeInfo locates a node in the tree, enough to address insert and move.
type NodeInfo struct {
	ID     uint64 `json:"id"`
	Kind   string `json:"kind"`
	Parent uint64 `json:"parent,omitempty"`
	// Slot and Index are where the node stands in its parent.
	Slot  int `json:"slot"`
	Index int `json:"index"`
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
	// Root is the page node's handle; Node locates the caret's owner.
	Root uint64    `json:"root,omitempty"`
	Node *NodeInfo `json:"node,omitempty"`
	// Records are the journal entries that fired this call: a rewrite
	// site's records, or an observer's transaction's.
	Records []Record `json:"records,omitempty"`
	// Site is the range a rewrite visits.
	Site *Site `json:"site,omitempty"`
	// Composition, Suggestion, Pending and TypedMarks are the view's
	// active writing state; Annotations are the plugin's own.
	Composition *CompositionInfo `json:"composition,omitempty"`
	Suggestion  *SuggestionInfo  `json:"suggestion,omitempty"`
	Pending     []Mark           `json:"pending,omitempty"`
	TypedMarks  []Mark           `json:"typedMarks,omitempty"`
	Annotations []AnnotationInfo `json:"annotations,omitempty"`
}

// Site is one place a rewrite visits.
type Site struct {
	Slot SlotRef `json:"slot"`
	From int     `json:"from"`
	To   int     `json:"to"`
}

// CompositionInfo is an active IME composition.
type CompositionInfo struct {
	At       Caret  `json:"at"`
	Text     string `json:"text"`
	Selected [2]int `json:"selected"`
}

// SuggestionInfo is an active inline prediction.
type SuggestionInfo struct {
	At   Caret  `json:"at"`
	Text string `json:"text"`
}

// AnnotationInfo is one annotation the plugin owns.
type AnnotationInfo struct {
	ID     uint64     `json:"id"`
	Kind   string     `json:"kind"`
	Anchor AnchorDecl `json:"anchor"`
	Data   any        `json:"data,omitempty"`
}

// Result is what a handler returns: edits to run, a selection to set, or
// pass to decline. Mode stores plugin-owned view state for later calls.
type Result struct {
	Pass      bool       `json:"pass,omitempty"`
	Edits     []Op       `json:"edits,omitempty"`
	Selection *Selection `json:"selection,omitempty"`
	Mode      any        `json:"mode,omitempty"`
	DropMode  bool       `json:"dropMode,omitempty"`
	// Pending sets the marks typed text takes at the resulting caret;
	// DropPending clears them.
	Pending     []Mark `json:"pending,omitempty"`
	DropPending bool   `json:"dropPending,omitempty"`
	// Deadlines are timer intents' times in ms; the engine schedules them
	// as explicit Timer intents, never a clock read.
	Deadlines []int64        `json:"deadlines,omitempty"`
	Effects   []EffectDecl   `json:"effects,omitempty"`
	Annotate  []AnnotateDecl `json:"annotate,omitempty"`
	// DropKinds drops the plugin's annotations of these kinds.
	DropKinds []string `json:"dropKinds,omitempty"`
	// SeparateUndo lands a rewrite's edits in their own undo step.
	SeparateUndo bool `json:"separateUndo,omitempty"`
	// Reveal scrolls the selection head into view.
	Reveal bool `json:"reveal,omitempty"`
}

// EffectDecl asks the renderer or host for an effect: reveal, beep,
// media, lookUp, learnWord, predict. Data is the profile's payload.
type EffectDecl struct {
	Kind string `json:"kind"`
	Data any    `json:"data,omitempty"`
}

// AnchorDecl anchors an annotation between two carets of one slot.
type AnchorDecl struct {
	From Caret `json:"from"`
	To   Caret `json:"to"`
}

// AnnotateDecl creates an annotation of a declared kind.
type AnnotateDecl struct {
	Kind     string       `json:"kind"`
	Anchor   AnchorDecl   `json:"anchor"`
	Data     any          `json:"data,omitempty"`
	Lifetime LifetimeDecl `json:"lifetime"`
}

// LifetimeDecl is how long an annotation lives: nextIntent, caretLeaves,
// untilEdited, deadline (AtMS), transaction, withView.
type LifetimeDecl struct {
	Kind string      `json:"kind"`
	AtMS int64       `json:"atMs,omitempty"`
	Span *AnchorDecl `json:"span,omitempty"`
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

// Selection is a text range, a node selection, or a cell range.
type Selection struct {
	Kind   string     `json:"kind"` // text, node, cells
	Anchor Caret      `json:"anchor"`
	Head   Caret      `json:"head"`
	Node   uint64     `json:"node,omitempty"`
	Cells  *CellRange `json:"cells,omitempty"`
}

// CellRange selects a table's cells between anchor and head, or whole
// rows or columns of it.
type CellRange struct {
	Table        uint64 `json:"table"`
	AnchorRow    int    `json:"anchorRow"`
	AnchorColumn int    `json:"anchorColumn"`
	HeadRow      int    `json:"headRow"`
	HeadColumn   int    `json:"headColumn"`
	WholeRows    bool   `json:"wholeRows,omitempty"`
	WholeColumns bool   `json:"wholeColumns,omitempty"`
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
