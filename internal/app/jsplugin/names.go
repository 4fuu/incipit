package jsplugin

import (
	"fmt"
	"sync"

	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/internal/editor/vocab"
)

// The wire's names for the framework's enumerations. A declaration names
// them and a Ctx reports them back, so they are the protocol's strings and
// never follow Go identifiers.

var recordKinds = map[string]doc.RecordKind{
	"textInserted":  doc.RecordTextInserted,
	"textDeleted":   doc.RecordTextDeleted,
	"marks":         doc.RecordMarks,
	"nodeChanged":   doc.RecordNodeChanged,
	"nodesInserted": doc.RecordNodesInserted,
	"nodesRemoved":  doc.RecordNodesRemoved,
	"nodeMoved":     doc.RecordNodeMoved,
	"transferred":   doc.RecordTransferred,
	"selection":     doc.RecordSelection,
	"view":          doc.RecordView,
}

func recordKindNamed(name string) (doc.RecordKind, bool) {
	k, ok := recordKinds[name]
	return k, ok
}

func recordKindName(k doc.RecordKind) string {
	for name, kind := range recordKinds {
		if kind == k {
			return name
		}
	}
	return fmt.Sprintf("recordKind(%d)", k)
}

var originClasses = map[string]doc.OriginClass{
	"typing":  doc.OriginTyping,
	"paste":   doc.OriginPaste,
	"command": doc.OriginCommand,
	"pointer": doc.OriginPointer,
	"agent":   doc.OriginAgent,
	"history": doc.OriginHistory,
	"timer":   doc.OriginTimer,
}

func originClassNamed(name string) (doc.OriginClass, bool) {
	c, ok := originClasses[name]
	return c, ok
}

func originClassName(c doc.OriginClass) string {
	for name, class := range originClasses {
		if class == c {
			return name
		}
	}
	return fmt.Sprintf("originClass(%d)", c)
}

var effectKinds = map[string]policy.EffectKind{
	"reveal":    policy.EffectReveal,
	"beep":      policy.EffectBeep,
	"media":     policy.EffectMedia,
	"lookUp":    policy.EffectLookUp,
	"learnWord": policy.EffectLearnWord,
	"predict":   policy.EffectPredict,
}

func effectKindNamed(name string) (policy.EffectKind, bool) {
	k, ok := effectKinds[name]
	return k, ok
}

var lifetimeKinds = map[string]policy.LifetimeKind{
	"nextIntent":  policy.NextIntent,
	"caretLeaves": policy.CaretLeaves,
	"untilEdited": policy.UntilEdit,
	"deadline":    policy.Deadline,
	"transaction": policy.Transaction,
	"withView":    policy.ForView,
}

func lifetimeKindNamed(name string) (policy.LifetimeKind, bool) {
	k, ok := lifetimeKinds[name]
	return k, ok
}

var extents = map[string]policy.Extent{
	"touchedLines":  policy.TouchedLines,
	"touchedSlots":  policy.TouchedSlots,
	"changedRanges": policy.ChangedRanges,
}

func extentNamed(name string) (policy.Extent, bool) {
	e, ok := extents[name]
	return e, ok
}

// shapes are the selection shapes a rule answers, by the rule's refinements.
var shapes = map[string]func(*policy.Rule) *policy.Rule{
	"caret": (*policy.Rule).Caret,
	"range": (*policy.Rule).Range,
	"node":  (*policy.Rule).Node,
	"cells": (*policy.Rule).Cells,
	"any":   (*policy.Rule).Any,
}

func shapeNamed(name string) (func(*policy.Rule) *policy.Rule, bool) {
	s, ok := shapes[name]
	return s, ok
}

// charClasses are the classes PrevChar and NextChar test, by name.
var charClasses = map[string]vocab.CharClass{
	"word":  vocab.ClassWord,
	"space": vocab.ClassSpace,
	"cjk":   vocab.ClassCJK,
	"digit": vocab.ClassDigit,
}

func charClassNamed(name string) (vocab.CharClass, bool) {
	c, ok := charClasses[name]
	return c, ok
}

// annotationKinds keeps one annotation kind per plugin and name, so a
// program rebuilt after a settings change keeps the kind its views'
// annotations carry.
var annotationKinds = struct {
	sync.Mutex
	of map[string]policy.AnnotationKind
}{of: map[string]policy.AnnotationKind{}}

func stableAnnotationKind(policyID, name string, scoped bool) policy.AnnotationKind {
	annotationKinds.Lock()
	defer annotationKinds.Unlock()
	key := policyID + "." + name
	if k, ok := annotationKinds.of[key]; ok {
		return k
	}
	k := policy.NewAnnotationKind(name, scoped)
	annotationKinds.of[key] = k
	return k
}
