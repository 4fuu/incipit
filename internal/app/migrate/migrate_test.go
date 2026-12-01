package migrate

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestJSONChainsMultipleStepsAndSkipsCurrent(t *testing.T) {
	t.Parallel()
	steps := []JSONStep{
		func(raw map[string]json.RawMessage) error {
			raw["step1"] = json.RawMessage(`true`)
			return nil
		},
		func(raw map[string]json.RawMessage) error {
			raw["step2"] = json.RawMessage(`"ok"`)
			return nil
		},
	}

	// Already at current version (3): returned untouched.
	latest := []byte(`{"version":3,"keep":1}`)
	got, err := JSON(latest, steps)
	if err != nil || string(got) != string(latest) {
		t.Fatalf("latest pass-through = %s, %v", got, err)
	}

	// Upgrade v1 -> v2 -> v3.
	migrated, err := JSON([]byte(`{"version":1,"keep":1}`), steps)
	if err != nil {
		t.Fatalf("v1->v3 failed: %v", err)
	}
	var obj map[string]any
	if err := json.Unmarshal(migrated, &obj); err != nil {
		t.Fatal(err)
	}
	if obj["version"] != float64(3) || obj["keep"] != float64(1) || obj["step1"] != true || obj["step2"] != "ok" {
		t.Fatalf("unexpected migrated object: %#v", obj)
	}

	// Newer and invalid versions rejected.
	if _, err := JSON([]byte(`{"version":99}`), steps); !errors.Is(err, ErrNewerVersion) {
		t.Fatalf("newer err = %v, want ErrNewerVersion", err)
	}
	if _, err := JSON([]byte(`{"version":0}`), steps); !errors.Is(err, ErrUnknownVersion) {
		t.Fatalf("v0 err = %v, want ErrUnknownVersion", err)
	}
}

func TestSettingsV1ToV2(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in   string
		want string
	}{
		{"starfield", "dark"},
		{"daybreak", "light"},
		{"system", "system"},
	}
	for _, tc := range cases {
		out, err := Settings([]byte(`{"version":1,"theme":"` + tc.in + `","uiFontSize":18}`))
		if err != nil {
			t.Fatalf("%s: %v", tc.in, err)
		}
		var obj map[string]any
		if err := json.Unmarshal(out, &obj); err != nil {
			t.Fatal(err)
		}
		if obj["version"] != float64(SettingsVersion) || obj["appearance"] != tc.want || obj["uiFontSize"] != float64(18) {
			t.Fatalf("%s -> %#v", tc.in, obj)
		}
		if _, hasOld := obj["theme"]; hasOld {
			t.Fatalf("legacy theme key still present: %#v", obj)
		}
	}
	if _, err := Settings([]byte(`{"version":1,"theme":"unknown"}`)); !errors.Is(err, ErrInvalidRecord) {
		t.Fatalf("unknown theme err = %v, want ErrInvalidRecord", err)
	}
}
