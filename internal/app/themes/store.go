package themes

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Entry is one loaded theme, either embedded (Builtin) or stored on disk.
type Entry struct {
	Spec    ThemeSpec
	Palette ResolvedPalette
	Builtin bool
	Path    string
}

// LoadIssue describes a custom theme file in the themes folder that could not
// be loaded or collided with an earlier theme id.
type LoadIssue struct {
	Path string
	Name string
	Err  error
}

// ImportPlan is the validated result of InspectImport, ready to confirm on
// Conflict and commit.
type ImportPlan struct {
	Entry        Entry
	Data         []byte
	Conflict     bool
	ConflictPath string
}

// Store manages custom theme JSON files inside Dir.
type Store struct {
	Dir string
}

// LoadAll returns built-in themes followed by valid custom themes from Dir,
// plus any issues encountered while scanning Dir. Missing Dir is not an error.
func (s *Store) LoadAll() ([]Entry, []LoadIssue) {
	builtins := Builtins()
	if s == nil || s.Dir == "" {
		return builtins, nil
	}
	dirEntries, err := os.ReadDir(s.Dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return builtins, nil
		}
		return builtins, []LoadIssue{{Path: s.Dir, Name: filepath.Base(s.Dir), Err: err}}
	}

	seen := make(map[string]string, len(builtins))
	var custom []Entry
	var issues []LoadIssue
	for _, de := range dirEntries {
		name := de.Name()
		if de.IsDir() || strings.HasPrefix(name, ".") || !strings.HasSuffix(strings.ToLower(name), ".json") {
			continue
		}
		path := filepath.Join(s.Dir, name)
		data, err := os.ReadFile(path)
		if err != nil {
			issues = append(issues, LoadIssue{Path: path, Name: name, Err: err})
			continue
		}
		spec, resolved, err := Parse(data, name)
		if err != nil {
			issues = append(issues, LoadIssue{Path: path, Name: name, Err: err})
			continue
		}
		if _, isBuiltin := Builtin(spec.ID); isBuiltin {
			issues = append(issues, LoadIssue{Path: path, Name: name, Err: fmt.Errorf("%w: %s", ErrBuiltinID, spec.ID)})
			continue
		}
		if prev, dup := seen[spec.ID]; dup {
			issues = append(issues, LoadIssue{Path: path, Name: name, Err: fmt.Errorf("%w: %s (already loaded from %s)", ErrConflict, spec.ID, prev)})
			continue
		}
		seen[spec.ID] = name
		custom = append(custom, Entry{Spec: spec, Palette: resolved, Path: path})
	}

	slices.SortFunc(custom, func(a, b Entry) int {
		return cmp.Or(
			strings.Compare(strings.ToLower(a.Spec.Name), strings.ToLower(b.Spec.Name)),
			strings.Compare(a.Spec.ID, b.Spec.ID),
		)
	})
	return append(builtins, custom...), issues
}

// InspectImport validates raw theme JSON (from a file picker or future global
// dropover) and checks whether importing it conflicts with a built-in or
// existing custom theme.
func (s *Store) InspectImport(data []byte, filename string) (ImportPlan, error) {
	spec, resolved, err := Parse(data, filename)
	if err != nil {
		return ImportPlan{}, err
	}
	if _, isBuiltin := Builtin(spec.ID); isBuiltin {
		return ImportPlan{}, fmt.Errorf("%w: %s", ErrBuiltinID, spec.ID)
	}
	target := filepath.Join(s.Dir, spec.ID+FileExtension)
	plan := ImportPlan{
		Entry: Entry{Spec: spec, Palette: resolved, Path: target},
		Data:  bytes.Clone(data),
	}
	if conflictPath := s.findCustomPath(spec.ID); conflictPath != "" {
		plan.Conflict = true
		plan.ConflictPath = conflictPath
	}
	return plan, nil
}

// CommitImport writes a validated ImportPlan into Dir.
func (s *Store) CommitImport(plan ImportPlan, overwrite bool) (Entry, error) {
	id := plan.Entry.Spec.ID
	if !overwrite && (plan.Conflict || s.findCustomPath(id) != "") {
		return Entry{}, fmt.Errorf("%w: %s", ErrConflict, id)
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return Entry{}, err
	}
	target := filepath.Join(s.Dir, id+FileExtension)
	if err := os.WriteFile(target, plan.Data, 0o644); err != nil {
		return Entry{}, err
	}
	if plan.ConflictPath != "" && filepath.Clean(plan.ConflictPath) != filepath.Clean(target) {
		_ = os.Remove(plan.ConflictPath)
	}
	entry := plan.Entry
	entry.Path = target
	return entry, nil
}

// Remove deletes the custom theme file with id. Built-in themes cannot be removed.
func (s *Store) Remove(id string) error {
	if _, isBuiltin := Builtin(id); isBuiltin {
		return fmt.Errorf("%w: %s", ErrBuiltinID, id)
	}
	path := s.findCustomPath(id)
	if path == "" {
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Export formats entry as an indented, fully expanded v1 JSON theme file.
func Export(entry Entry) ([]byte, error) {
	p := entry.Palette
	app := AppearanceLight
	if p.Dark {
		app = AppearanceDark
	}
	fam := func(f ResolvedFamily) FamilySpec {
		return FamilySpec{
			Surface:    f.Surface.Hex(),
			Muted:      f.Muted.Hex(),
			Foreground: f.Foreground.Hex(),
			Emphasis:   f.Emphasis.Hex(),
		}
	}
	spec := ThemeSpec{
		Kind:       Kind,
		Version:    Version,
		ID:         p.ID,
		Name:       p.Name,
		Author:     p.Author,
		Appearance: app,
		Surfaces: SurfacesSpec{
			Background: p.Background.Hex(),
			Page:       p.Page.Hex(),
			Elevated:   p.Elevated.Hex(),
			Inset:      p.Inset.Hex(),
		},
		Borders: BordersSpec{
			Default: p.BorderDefault.Hex(),
			Subtle:  p.BorderSubtle.Hex(),
		},
		Text: TextSpec{
			Primary:  p.TextPrimary.Hex(),
			Emphasis: p.TextEmphasis.Hex(),
			Muted:    p.TextMuted.Hex(),
		},
		Scrollbar: &ScrollbarSpec{
			Thumb:      p.ScrollbarThumb.Hex(),
			ThumbHover: p.ScrollbarThumbHover.Hex(),
		},
		Families: FamiliesSpec{
			Accent:    allFamilyNames[p.DefaultAccent],
			Halo:      fam(p.Families[0]),
			Afterglow: fam(p.Families[1]),
			Remnant:   fam(p.Families[2]),
			Unripe:    fam(p.Families[3]),
			Life:      fam(p.Families[4]),
			Regolith:  fam(p.Families[5]),
		},
		Overrides: entry.Spec.Overrides,
	}
	data, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// Resolve selects the theme matching id and polarity (dark) from entries,
// falling back to Starfield (dark) or Daybreak (light).
func Resolve(entries []Entry, id string, dark bool) Entry {
	for _, e := range entries {
		if e.Spec.ID == id && e.Palette.Dark == dark {
			return e
		}
	}
	if dark {
		return builtinByID[DefaultDarkID]
	}
	return builtinByID[DefaultLightID]
}

func (s *Store) findCustomPath(id string) string {
	if s == nil || s.Dir == "" {
		return ""
	}
	canonical := filepath.Join(s.Dir, id+FileExtension)
	if _, err := os.Stat(canonical); err == nil {
		return canonical
	}
	dirEntries, err := os.ReadDir(s.Dir)
	if err != nil {
		return ""
	}
	for _, de := range dirEntries {
		name := de.Name()
		if de.IsDir() || strings.HasPrefix(name, ".") || !strings.HasSuffix(strings.ToLower(name), ".json") {
			continue
		}
		path := filepath.Join(s.Dir, name)
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var head struct {
			Kind string `json:"kind"`
			ID   string `json:"id"`
		}
		if json.Unmarshal(data, &head) != nil || head.Kind != Kind {
			continue
		}
		foundID := strings.TrimSpace(head.ID)
		if foundID == "" {
			foundID = normalizeID(name)
		}
		if foundID == id {
			return path
		}
	}
	return ""
}
