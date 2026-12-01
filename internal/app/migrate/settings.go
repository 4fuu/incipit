package migrate

import "encoding/json"

// settingsSteps holds sequential migrations for Incipit's persisted settings
// record: settingsSteps[v-1] upgrades version v to v+1.
var settingsSteps = []JSONStep{
	migrateSettingsV1ToV2,
}

// SettingsVersion is the current persisted settings schema version.
const SettingsVersion = 2

func init() {
	if SettingsVersion != len(settingsSteps)+1 {
		panic("migrate: SettingsVersion does not match len(settingsSteps)+1")
	}
}

// Settings upgrades a persisted settings JSON record to SettingsVersion.
func Settings(data []byte) ([]byte, error) {
	return JSON(data, settingsSteps)
}

// migrateSettingsV1ToV2 renames v1's "theme" ("starfield" / "daybreak" /
// "system") to v2's "appearance" ("dark" / "light" / "system"), leaving all
// other persisted fields intact.
func migrateSettingsV1ToV2(raw map[string]json.RawMessage) error {
	var legacy string
	if field, ok := raw["theme"]; ok {
		if err := json.Unmarshal(field, &legacy); err != nil {
			return ErrInvalidRecord
		}
	}
	var appearance string
	switch legacy {
	case "starfield", "dark":
		appearance = "dark"
	case "daybreak", "light":
		appearance = "light"
	case "system":
		appearance = "system"
	default:
		return ErrInvalidRecord
	}
	delete(raw, "theme")
	encoded, err := json.Marshal(appearance)
	if err != nil {
		return err
	}
	raw["appearance"] = encoded
	return nil
}
