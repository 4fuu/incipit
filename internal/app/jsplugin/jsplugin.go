package jsplugin

import (
	"errors"

	"github.com/caelyreth/incipit/internal/editor/policy"
)

// Plugin is one loaded plugin: its identity and its module source.
type Plugin struct {
	ID     string
	Name   string
	Source string
}

// Define builds the policy a plugin declares. The policy's id is
// "js.<plugin id>", so its option keys and facts never collide with a
// built-in policy's. The returned policy's build runs the module's
// build(host) in a fresh sandbox per Compile, collects its Decls, and
// registers Go adapters that call the module's handlers on dispatch;
// declaration errors go through policy.P.Fail. The error return covers
// source that does not compile.
//
// The returned policy is a plain *policy.Policy: the manifest orders it
// after every built-in, and the catalog, settings cards, commands and
// showcase work as they do for a built-in policy.
func Define(p Plugin) (*policy.Policy, error) {
	return nil, errors.New("jsplugin: Define not implemented")
}
