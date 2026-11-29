package window

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/caelyreth/incipit/internal/app/library"
	"github.com/caelyreth/incipit/internal/app/markdown"
	"github.com/caelyreth/incipit/internal/app/storage"
	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/engine"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/store"
	"github.com/caelyreth/incipit/internal/editor/vocab"
)

// The vault globals a plugin's service sees: the notebook as sheets of
// opaque documents. A plugin syncs documents without understanding their
// nodes, and the host reads and writes them through the editor's own store
// format, so marks, tables, figures and unknown fields survive a round
// trip.

// serviceSheetInfo is one sheet as storage.sheets() reports it.
type serviceSheetInfo struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	CreatedMs int64  `json:"createdMs"`
	UpdatedMs int64  `json:"updatedMs"`
}

// serviceDocument is one sheet's document: its root id, id seed and stored
// rows. Ids travel as decimal strings because a JavaScript number loses
// precision above 2^53; a row's byte fields travel as base64.
type serviceDocument struct {
	Version int          `json:"version"`
	Root    string       `json:"root"`
	Seed    string       `json:"seed"`
	Rows    []serviceRow `json:"rows"`
}

type serviceRow struct {
	ID     string `json:"id"`
	Parent string `json:"parent"`
	Slot   int    `json:"slot"`
	Ord    string `json:"ord"`
	Kind   uint16 `json:"kind"`
	Attrs  string `json:"attrs"`
	Text   string `json:"text"`
	Runs   string `json:"runs"`
}

// serviceSheets lists the notebook's live sheets for a plugin.
func (a *AppState) serviceSheets() []serviceSheetInfo {
	if a == nil || a.library == nil {
		return nil
	}
	sessions := a.sessionsBySheet()
	sheets := a.library.Live()
	out := make([]serviceSheetInfo, 0, len(sheets))
	for _, sheet := range sheets {
		session, ok := sessions[sheet.ID]
		if !ok {
			continue
		}
		out = append(out, serviceSheetInfo{
			ID:        int64(sheet.ID),
			Title:     session.summary.Title,
			CreatedMs: sheet.Created.UnixMilli(),
			UpdatedMs: sheet.Updated.UnixMilli(),
		})
	}
	return out
}

// serviceReadDoc returns one sheet's document.
func (a *AppState) serviceReadDoc(rawID any) (map[string]any, error) {
	id, err := serviceID(rawID)
	if err != nil {
		return nil, err
	}
	value, err := onUIValue(a, func() (any, error) {
		session, ok := a.sessionFor(library.SheetID(id))
		if !ok {
			return nil, fmt.Errorf("no sheet %d", id)
		}
		snap, err := a.sessionSnapshot(session)
		if err != nil {
			return nil, err
		}
		return jsonReady(wireDocument(snap)), nil
	})
	if err != nil {
		return nil, err
	}
	document, _ := value.(map[string]any)
	return document, nil
}

// serviceWriteDoc replaces one sheet's document.
func (a *AppState) serviceWriteDoc(rawID any, raw any) error {
	id, err := serviceID(rawID)
	if err != nil {
		return err
	}
	_, err = onUIValue(a, func() (any, error) {
		session, ok := a.sessionFor(library.SheetID(id))
		if !ok {
			return nil, fmt.Errorf("no sheet %d", id)
		}
		next, err := decodeServiceDocument(raw)
		if err != nil {
			return nil, err
		}
		return nil, a.replaceSessionDoc(session, next)
	})
	return err
}

// serviceCreateDoc makes a sheet holding a document and returns it.
func (a *AppState) serviceCreateDoc(raw any, title string) (serviceSheetInfo, error) {
	value, err := onUIValue(a, func() (any, error) {
		next, err := decodeServiceDocument(raw)
		if err != nil {
			return nil, err
		}
		id, err := a.Workspace.NewPage()
		if err != nil {
			return nil, err
		}
		session, ok := a.sessions[id]
		if !ok {
			return nil, errors.New("new page has no session")
		}
		nodes := freshBlocks(next.Root())
		if title != "" {
			if summary := storage.Summarize(next.Root()); summary.Title != title {
				heading := vocab.NewBlock(profile.Schema(), profile.Heading, doc.Attrs{}, doc.TextItem(title, nil))
				nodes = append([]*doc.Node{heading}, nodes...)
			}
		}
		if err := a.replaceSessionNodes(session, nodes); err != nil {
			_ = a.discardUnfiledPage(id, err)
			return nil, err
		}
		if err := a.library.AddSheet(library.SheetID(session.key), library.Inbox, time.Now()); err != nil {
			_ = a.discardUnfiledPage(id, err)
			return nil, err
		}
		a.summarize()
		a.libraryChanged()
		return a.sheetInfoFor(session), nil
	})
	if err != nil {
		return serviceSheetInfo{}, err
	}
	info, _ := value.(serviceSheetInfo)
	return info, nil
}

// serviceCreateText makes a sheet from Markdown text and returns it.
func (a *AppState) serviceCreateText(title, text string) (serviceSheetInfo, error) {
	value, err := onUIValue(a, func() (any, error) {
		id, err := a.Workspace.NewPage()
		if err != nil {
			return nil, err
		}
		session, ok := a.sessions[id]
		if !ok {
			return nil, errors.New("new page has no session")
		}
		if err := a.writeSessionText(session, text); err != nil {
			_ = a.discardUnfiledPage(id, err)
			return nil, err
		}
		if err := a.library.AddSheet(library.SheetID(session.key), library.Inbox, time.Now()); err != nil {
			_ = a.discardUnfiledPage(id, err)
			return nil, err
		}
		a.summarize()
		a.libraryChanged()
		info := a.sheetInfoFor(session)
		if info.Title == "" {
			info.Title = title
		}
		return info, nil
	})
	if err != nil {
		return serviceSheetInfo{}, err
	}
	info, _ := value.(serviceSheetInfo)
	return info, nil
}

// serviceWriteText replaces one sheet's content with Markdown text.
func (a *AppState) serviceWriteText(rawID any, text string) error {
	id, err := serviceID(rawID)
	if err != nil {
		return err
	}
	_, err = onUIValue(a, func() (any, error) {
		session, ok := a.sessionFor(library.SheetID(id))
		if !ok {
			return nil, fmt.Errorf("no sheet %d", id)
		}
		if err := a.writeSessionText(session, text); err != nil {
			return nil, err
		}
		a.summarize()
		return nil, nil
	})
	return err
}

// serviceDeleteSheet removes one sheet for good, through the trash as the
// field does.
func (a *AppState) serviceDeleteSheet(rawID any) error {
	id, err := serviceID(rawID)
	if err != nil {
		return err
	}
	_, err = onUIValue(a, func() (any, error) {
		session, ok := a.sessionFor(library.SheetID(id))
		if !ok {
			return nil, fmt.Errorf("no sheet %d", id)
		}
		sheet := library.SheetID(session.key)
		if err := a.library.TrashSheet(sheet, time.Now()); err != nil {
			return nil, err
		}
		if err := a.library.DeleteSheet(sheet); err != nil {
			return nil, err
		}
		a.discard([]library.SheetID{sheet})
		return nil, nil
	})
	return err
}

func (a *AppState) sheetInfoFor(session *sheetSession) serviceSheetInfo {
	info := serviceSheetInfo{
		ID:        int64(session.key),
		Title:     session.summary.Title,
		CreatedMs: time.Now().UnixMilli(),
		UpdatedMs: time.Now().UnixMilli(),
	}
	if sheet, ok := a.library.Sheet(library.SheetID(session.key)); ok {
		info.CreatedMs = sheet.Created.UnixMilli()
		info.UpdatedMs = sheet.Updated.UnixMilli()
	}
	return info
}

func (a *AppState) sessionSnapshot(session *sheetSession) (*doc.Snapshot, error) {
	if session.engine == nil {
		engine, err := a.openEngine(session)
		if err != nil {
			return nil, err
		}
		session.engine = engine
	}
	return session.engine.Snapshot(), nil
}

// replaceSessionDoc swaps a session's whole document for next's blocks.
func (a *AppState) replaceSessionDoc(session *sheetSession, next *doc.Snapshot) error {
	return a.replaceSessionNodes(session, freshBlocks(next.Root()))
}

// replaceSessionNodes swaps a session's whole document for nodes.
func (a *AppState) replaceSessionNodes(session *sheetSession, nodes []*doc.Node) error {
	engine, err := a.sessionEngine(session)
	if err != nil {
		return err
	}
	if len(nodes) == 0 {
		nodes = []*doc.Node{profile.NewParagraph()}
	}
	return a.applyDocumentNodes(session, engine, nodes)
}

// writeSessionText swaps a session's document for parsed Markdown.
func (a *AppState) writeSessionText(session *sheetSession, text string) error {
	engine, err := a.sessionEngine(session)
	if err != nil {
		return err
	}
	slice, ok := markdown.Parse(text)
	var nodes []*doc.Node
	if ok && len(slice.Nodes) > 0 {
		nodes = slice.Nodes
	} else {
		nodes = []*doc.Node{profile.NewParagraph(doc.TextItem(text, nil))}
	}
	return a.applyDocumentNodes(session, engine, nodes)
}

func (a *AppState) sessionEngine(session *sheetSession) (*engine.Engine, error) {
	if session.engine == nil {
		opened, err := a.openEngine(session)
		if err != nil {
			return nil, err
		}
		session.engine = opened
	}
	return session.engine, nil
}

func (a *AppState) applyDocumentNodes(session *sheetSession, engine *engine.Engine, nodes []*doc.Node) error {
	root := engine.Snapshot().Root()
	var remove []doc.ID
	for _, slot := range root.Slots() {
		if slot.IsInline() {
			continue
		}
		for _, child := range slot.Children() {
			remove = append(remove, child.ID())
		}
	}
	var ops []doc.Op
	if len(remove) > 0 {
		ops = append(ops, doc.Remove{IDs: remove})
	}
	ops = append(ops, doc.Insert{Parent: root.ID(), Slot: 0, Index: 0, Nodes: nodes})
	a.nextView++
	view := a.nextView
	engine.OpenView(view)
	defer engine.CloseView(view)
	if _, err := engine.Do(view, vocab.Input{
		Intent: vocab.Agent{Ops: ops},
		At:     time.Now(),
		Class:  doc.OriginAgent,
	}); err != nil {
		return err
	}
	a.summarize()
	if a.notebook != nil && !a.notebook.closed {
		a.savePage(session)
	}
	return nil
}

// serviceID reads a sheet id from a service call: moejs numbers arrive as
// int64 or float64.
func serviceID(value any) (int64, error) {
	switch v := value.(type) {
	case int64:
		return v, nil
	case int:
		return int64(v), nil
	case float64:
		return int64(v), nil
	case json.Number:
		n, err := v.Int64()
		return n, err
	default:
		return 0, fmt.Errorf("invalid sheet id %v", value)
	}
}

func decodeServiceDocument(raw any) (*doc.Snapshot, error) {
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("document: %w", err)
	}
	var wire serviceDocument
	if err := json.Unmarshal(encoded, &wire); err != nil {
		return nil, fmt.Errorf("document: %w", err)
	}
	if wire.Version != 1 {
		return nil, fmt.Errorf("document: unsupported version %d", wire.Version)
	}
	root, err := parseUint(wire.Root)
	if err != nil {
		return nil, fmt.Errorf("document: root: %w", err)
	}
	seed, err := parseUint(wire.Seed)
	if err != nil {
		return nil, fmt.Errorf("document: seed: %w", err)
	}
	rows := make([]store.Row, len(wire.Rows))
	for i, row := range wire.Rows {
		id, err := parseUint(row.ID)
		if err != nil {
			return nil, fmt.Errorf("document: row %d id: %w", i, err)
		}
		parent, err := parseUint(row.Parent)
		if err != nil {
			return nil, fmt.Errorf("document: row %d parent: %w", i, err)
		}
		attrs, err := base64.StdEncoding.DecodeString(row.Attrs)
		if err != nil {
			return nil, fmt.Errorf("document: row %d attrs: %w", i, err)
		}
		runs, err := base64.StdEncoding.DecodeString(row.Runs)
		if err != nil {
			return nil, fmt.Errorf("document: row %d runs: %w", i, err)
		}
		rows[i] = store.Row{
			ID: doc.ID(id), Parent: doc.ID(parent), Slot: row.Slot, Ord: row.Ord,
			Kind: doc.Kind(row.Kind), Attrs: attrs, Text: row.Text, Runs: runs,
		}
	}
	snap, err := store.Load(profile.Schema(), doc.NewInterner(), doc.ID(root), seed, rows)
	if err != nil {
		return nil, fmt.Errorf("document: %w", err)
	}
	return snap, nil
}

func wireDocument(snap *doc.Snapshot) serviceDocument {
	rows := store.Rows(snap)
	out := serviceDocument{
		Version: 1,
		Root:    strconv.FormatUint(uint64(snap.Root().ID()), 10),
		Seed:    strconv.FormatUint(snap.Seed(), 10),
		Rows:    make([]serviceRow, len(rows)),
	}
	for i, row := range rows {
		out.Rows[i] = serviceRow{
			ID:     strconv.FormatUint(uint64(row.ID), 10),
			Parent: strconv.FormatUint(uint64(row.Parent), 10),
			Slot:   row.Slot,
			Ord:    row.Ord,
			Kind:   uint16(row.Kind),
			Attrs:  base64.StdEncoding.EncodeToString(row.Attrs),
			Text:   row.Text,
			Runs:   base64.StdEncoding.EncodeToString(row.Runs),
		}
	}
	return out
}

func parseUint(value string) (uint64, error) {
	if value == "" {
		return 0, errors.New("empty id")
	}
	return strconv.ParseUint(value, 10, 64)
}

// freshBlocks copies a snapshot's root blocks as new nodes, with ids the
// destination page assigns. Marks are re-interned when the transaction
// takes them.
func freshBlocks(root *doc.Node) []*doc.Node {
	var out []*doc.Node
	for _, slot := range root.Slots() {
		if slot.IsInline() {
			continue
		}
		for _, child := range slot.Children() {
			out = append(out, freshNode(child))
		}
	}
	return out
}

func freshNode(n *doc.Node) *doc.Node {
	slots := make([]doc.Slot, len(n.Slots()))
	for i, slot := range n.Slots() {
		if slot.IsInline() {
			var items []doc.Item
			slot.Content().Each(func(_ int, item doc.Item) bool {
				if item.Node != nil {
					item.Node = freshNode(item.Node)
				}
				items = append(items, item)
				return true
			})
			slots[i] = doc.InlineSlot(items...)
			continue
		}
		var children []*doc.Node
		for _, child := range slot.Children() {
			children = append(children, freshNode(child))
		}
		slots[i] = doc.BlockSlot(children...)
	}
	return doc.NewNode(n.Kind(), n.Attrs(), slots...)
}

// jsonReady turns a Go value into what moejs carries: JSON's own shapes.
func jsonReady(value any) any {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	var out any
	if err := json.Unmarshal(encoded, &out); err != nil {
		return nil
	}
	return out
}

// onUIValue runs fn on the UI thread and waits for its result, so a
// service's storage call sees the notebook as the field does.
func onUIValue(a *AppState, fn func() (any, error)) (any, error) {
	if a == nil {
		return nil, errors.New("no notebook")
	}
	if a.closing.Load() {
		return nil, errors.New("the notebook is closing")
	}
	type result struct {
		value any
		err   error
	}
	done := make(chan result, 1)
	a.onUI(func() {
		value, err := fn()
		done <- result{value: value, err: err}
	})
	select {
	case out := <-done:
		return out.value, out.err
	case <-time.After(10 * time.Second):
		return nil, errors.New("the notebook did not answer in time")
	}
}
