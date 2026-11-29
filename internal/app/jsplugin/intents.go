package jsplugin

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"time"
	"unicode"

	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
)

// intentBuilders construct the vocab and profile intents a plugin may name
// in a command. An intent kind whose payload the bridge cannot build is
// still matchable by a rule; it just cannot be the intent a command
// declares.
//
// Intent payloads use lowerCamel JSON wire names both ways, not Go field
// names: a field's leading capitals lowercase ("Stop" -> "stop", "ID" ->
// "id", "GoalX" -> "goalX", "AtSurfaceEdge" -> "atSurfaceEdge"), and
// nested structs, slices and maps follow, and a time field is RFC3339
// text. encoding/json matches members case-insensitively, so a payload
// coming in needs no per-type table; a doc.ID field is a handle either
// way.
var intentBuilders = map[string]func([]byte) (vocab.Intent, error){
	"Type":              typedIntent[vocab.Type],
	"Delete":            typedIntent[vocab.Delete],
	"Break":             typedIntent[vocab.Break],
	"SoftBreak":         typedIntent[vocab.SoftBreak],
	"Paste":             typedIntent[vocab.Paste],
	"Cut":               typedIntent[vocab.Cut],
	"Compose":           typedIntent[vocab.Compose],
	"CancelComposition": typedIntent[vocab.CancelComposition],
	"Move":              typedIntent[vocab.Move],
	"VisualMove":        typedIntent[vocab.VisualMove],
	"Place":             typedIntent[vocab.Place],
	"Leave":             typedIntent[vocab.Leave],
	"Return":            typedIntent[vocab.Return],
	"SelectScope":       typedIntent[vocab.SelectScope],
	"Dismiss":           typedIntent[vocab.Dismiss],
	"MoveNode":          typedIntent[vocab.MoveNode],
	"Timer":             typedIntent[vocab.Timer],
	"Undo":              typedIntent[vocab.Undo],
	"Redo":              typedIntent[vocab.Redo],
	"Command":           typedIntent[vocab.Command],

	"ExpandSelection":   typedIntent[vocab.ExpandSelection],
	"ShrinkSelection":   typedIntent[vocab.ShrinkSelection],
	"SelectLine":        typedIntent[vocab.SelectLine],
	"MatchPair":         typedIntent[vocab.MatchPair],
	"Format":            typedIntent[profile.Format],
	"Retype":            typedIntent[profile.Retype],
	"JumpHeading":       typedIntent[profile.JumpHeading],
	"PickTag":           typedIntent[profile.PickTag],
	"WrapQuote":         typedIntent[profile.WrapQuote],
	"MakeList":          typedIntent[profile.MakeList],
	"Nest":              typedIntent[profile.Nest],
	"ToggleTask":        typedIntent[profile.ToggleTask],
	"MoveBlock":         typedIntent[profile.MoveBlock],
	"PickPictures":      typedIntent[profile.PickPictures],
	"PlaceFigures":      typedIntent[profile.PlaceFigures],
	"ResizeFigure":      typedIntent[profile.ResizeFigure],
	"AlignFigure":       typedIntent[profile.AlignFigure],
	"UsePicture":        typedIntent[profile.UsePicture],
	"ReplacePicture":    typedIntent[profile.ReplacePicture],
	"InsertTable":       typedIntent[profile.InsertTable],
	"EditGrid":          typedIntent[profile.EditGrid],
	"ResizeTable":       typedIntent[profile.ResizeTable],
	"ShapeColumn":       typedIntent[profile.ShapeColumn],
	"AlignColumns":      typedIntent[profile.AlignColumns],
	"ToggleHeader":      typedIntent[profile.ToggleHeader],
	"DeleteTable":       typedIntent[profile.DeleteTable],
	"SetMathDialect":    typedIntent[profile.SetMathDialect],
	"ToggleMathDialect": typedIntent[profile.ToggleMathDialect],
	"LookUp":            typedIntent[profile.LookUp],
	"LearnSpelling":     typedIntent[profile.LearnSpelling],
	"IgnoreSpelling":    typedIntent[profile.IgnoreSpelling],
	"CorrectSpelling":   typedIntent[profile.CorrectSpelling],
	"RevertCorrection":  typedIntent[profile.RevertCorrection],
	"SetSuggestion":     typedIntent[profile.SetSuggestion],
}

func typedIntent[T vocab.Intent](raw []byte) (vocab.Intent, error) {
	var v T
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
	}
	return v, nil
}

// intentFromWire builds the intent a command declares from its lowerCamel
// payload.
func (b *bridge) intentFromWire(in Intent) (vocab.Intent, error) {
	if _, ok := intentKindNamed(in.Kind); !ok {
		return nil, fmt.Errorf("unknown intent kind %q", in.Kind)
	}
	build, ok := intentBuilders[in.Kind]
	if !ok {
		return nil, fmt.Errorf("intent kind %q cannot hold a command payload", in.Kind)
	}
	var raw []byte
	if in.Payload != nil {
		b, err := json.Marshal(in.Payload)
		if err != nil {
			return nil, fmt.Errorf("payload: %w", err)
		}
		raw = b
	}
	v, err := build(raw)
	if err != nil {
		return nil, fmt.Errorf("payload: %w", err)
	}
	return b.translateIntent(v)
}

var (
	idType   = reflect.TypeFor[doc.ID]()
	timeType = reflect.TypeFor[time.Time]()
)

// payloadOf is an intent as handlers read it: its JSON fields, with node
// ids replaced by the bridge's handles, since a JavaScript number cannot
// hold a document id.
func (b *bridge) payloadOf(in vocab.Intent) any {
	return b.encodeValue(reflect.ValueOf(in))
}

func (b *bridge) encodeValue(v reflect.Value) any {
	if !v.IsValid() {
		return nil
	}
	if v.Type() == idType {
		return b.ids.handle(doc.ID(v.Uint()))
	}
	if v.Type() == timeType {
		return v.Interface()
	}
	switch v.Kind() {
	case reflect.Ptr, reflect.Interface:
		if v.IsNil() {
			return nil
		}
		return b.encodeValue(v.Elem())
	case reflect.Struct:
		out := map[string]any{}
		b.encodeFields(v, out)
		return out
	case reflect.Slice, reflect.Array:
		out := make([]any, 0, v.Len())
		for i := 0; i < v.Len(); i++ {
			out = append(out, b.encodeValue(v.Index(i)))
		}
		return out
	case reflect.Map:
		out := map[string]any{}
		iter := v.MapRange()
		for iter.Next() {
			out[fmt.Sprint(iter.Key().Interface())] = b.encodeValue(iter.Value())
		}
		return out
	}
	return v.Interface()
}

func (b *bridge) encodeFields(v reflect.Value, out map[string]any) {
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.PkgPath != "" {
			continue
		}
		name, omit, skip := jsonField(f)
		if skip {
			continue
		}
		value := v.Field(i)
		if f.Anonymous && value.Kind() == reflect.Struct {
			b.encodeFields(value, out)
			continue
		}
		if omit && value.IsZero() {
			continue
		}
		out[name] = b.encodeValue(value)
	}
}

func jsonField(f reflect.StructField) (string, bool, bool) {
	tag := f.Tag.Get("json")
	if tag == "-" {
		return "", false, true
	}
	parts := strings.Split(tag, ",")
	name := parts[0]
	if name == "" {
		name = wireName(f.Name)
	}
	omit := false
	for _, p := range parts[1:] {
		omit = omit || p == "omitempty"
	}
	return name, omit, false
}

// wireName is a Go field's lowerCamel wire name.
func wireName(name string) string {
	runes := []rune(name)
	i := 0
	for i < len(runes) && unicode.IsUpper(runes[i]) {
		i++
	}
	switch {
	case i == 0:
	case i == len(runes):
		for j := range runes {
			runes[j] = unicode.ToLower(runes[j])
		}
	case i > 1:
		// An acronym keeps its last capital: it starts the next word.
		i--
		for j := 0; j < i; j++ {
			runes[j] = unicode.ToLower(runes[j])
		}
	default:
		runes[0] = unicode.ToLower(runes[0])
	}
	return string(runes)
}

// translateIntent maps the handles a command payload holds back to the
// document's ids.
func (b *bridge) translateIntent(in vocab.Intent) (vocab.Intent, error) {
	v := reflect.New(reflect.TypeOf(in)).Elem()
	v.Set(reflect.ValueOf(in))
	if err := b.decodeValue(v); err != nil {
		return nil, err
	}
	return v.Interface().(vocab.Intent), nil
}

func (b *bridge) decodeValue(v reflect.Value) error {
	if !v.IsValid() {
		return nil
	}
	if v.Type() == idType {
		h := v.Uint()
		if h == 0 {
			return nil
		}
		id, ok := b.ids.id(h)
		if !ok {
			return fmt.Errorf("no node %d", h)
		}
		v.SetUint(uint64(id))
		return nil
	}
	switch v.Kind() {
	case reflect.Ptr:
		if v.IsNil() {
			return nil
		}
		return b.decodeValue(v.Elem())
	case reflect.Interface:
		if v.IsNil() {
			return nil
		}
		elem := reflect.New(v.Elem().Type()).Elem()
		elem.Set(v.Elem())
		if err := b.decodeValue(elem); err != nil {
			return err
		}
		v.Set(elem)
	case reflect.Struct:
		if v.Type() == timeType {
			return nil
		}
		for i := 0; i < v.NumField(); i++ {
			if f := v.Field(i); f.CanSet() {
				if err := b.decodeValue(f); err != nil {
					return err
				}
			}
		}
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			if err := b.decodeValue(v.Index(i)); err != nil {
				return err
			}
		}
	}
	return nil
}
