package migrate

import (
	"encoding/json"
	"errors"
	"fmt"
)

var (
	// ErrNewerVersion reports a persisted record written by a newer build whose
	// schema version exceeds what this build supports.
	ErrNewerVersion = errors.New("migrate: record is from a newer version")

	// ErrUnknownVersion reports a persisted record with an invalid version (< 1).
	ErrUnknownVersion = errors.New("migrate: unknown schema version")

	// ErrInvalidRecord reports a persisted record whose legacy fields cannot be
	// migrated cleanly.
	ErrInvalidRecord = errors.New("migrate: invalid legacy record")
)

// JSONStep mutates a versioned JSON object in place to advance it from version
// v to v+1. The runner updates the "version" field automatically after each step.
type JSONStep func(raw map[string]json.RawMessage) error

// JSON upgrades a versioned JSON object through steps until it reaches the
// current version (len(steps)+1). Records already at the current version are
// returned untouched without re-marshaling.
func JSON(data []byte, steps []JSONStep) ([]byte, error) {
	current := len(steps) + 1
	var head struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, fmt.Errorf("migrate: decode version: %w", err)
	}
	if head.Version > current {
		return nil, fmt.Errorf("%w (%d > %d)", ErrNewerVersion, head.Version, current)
	}
	if head.Version < 1 {
		return nil, fmt.Errorf("%w %d", ErrUnknownVersion, head.Version)
	}
	if head.Version == current {
		return data, nil
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("migrate: decode object: %w", err)
	}
	for v := head.Version; v < current; v++ {
		if err := steps[v-1](raw); err != nil {
			return nil, fmt.Errorf("migrate v%d->v%d: %w", v, v+1, err)
		}
		raw["version"] = json.RawMessage(fmt.Sprintf("%d", v+1))
	}
	return json.Marshal(raw)
}
