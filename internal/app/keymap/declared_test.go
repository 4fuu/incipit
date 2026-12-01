package keymap

import "github.com/caelyreth/incipit/internal/app/manifest"

// declared is the product's commands for the current platform.
func declared() []Command {
	return declaredFor(PlatformCurrent)
}

func declaredFor(platform Platform) []Command {
	prog, err := manifest.Compile(nil, false)
	if err != nil {
		panic(err)
	}
	return DeclaredFor(prog.Catalog(), platform)
}

// defaulted are the declared commands with a default key.
func defaulted() []Command {
	return defaultedFor(PlatformCurrent)
}

func defaultedFor(platform Platform) []Command {
	var out []Command
	for _, c := range declaredFor(platform) {
		if c.Default.Valid() {
			out = append(out, c)
		}
	}
	return out
}
