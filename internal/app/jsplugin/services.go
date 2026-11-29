package jsplugin

import (
	"context"
	"errors"

	"github.com/caelyreth/incipit/internal/editor/doc"
)

// The service runtime runs a plugin's async exports OUTSIDE the
// deterministic dispatch: a second moejs VM per plugin with an event
// loop and webapi fetch, reaching only the granted network hosts, on the
// real clock, under its own memory limit and call timeout. Dispatch
// stays sealed; a service's result enters the engine as data (an Agent
// intent or a suggestion), so a replay reproduces it without the network.
//
// Storage, when granted, arrives as host globals the window builds from
// the notebook: "storage" with snapshot() returning the sheets as JSON
// ({id, title, text, updatedMs} per sheet). A service proposes changes
// by returning {edits: [Op...]} in the wire protocol's op shapes; the
// window applies them as vocab.Agent with Class OriginAgent.

// ServiceRuntime is one plugin's service VM. One call runs at a time;
// calls are safe from any goroutine.
type ServiceRuntime struct{}

// NewServiceRuntime loads the plugin's module into a service VM. network
// is the granted host allowlist (empty: fetch is not installed); storage
// holds the host globals to install when storage is granted (nil: none).
func NewServiceRuntime(p Plugin, network []string, storage map[string]any) (*ServiceRuntime, error) {
	return nil, errors.New("jsplugin: service runtime not implemented")
}

// Has reports whether the module exports the named function.
func (r *ServiceRuntime) Has(export string) bool { return false }

// Call runs an exported async function with a JSON-ready request and
// returns its JSON-ready result. The context cancels the call.
func (r *ServiceRuntime) Call(ctx context.Context, export string, req any) (any, error) {
	return nil, errors.New("jsplugin: service runtime not implemented")
}

// Close stops the loop and frees the VM.
func (r *ServiceRuntime) Close() {}

// ServiceDecls runs the module's build(host) once to collect its service
// declarations, for the host's background scheduler.
func ServiceDecls(p Plugin) ([]ServiceDecl, error) {
	return nil, errors.New("jsplugin: service declarations not implemented")
}

// DecodeOps converts wire ops to doc primitives in a plugin's id space,
// for the host applying a service's result as an Agent intent.
func DecodeOps(pluginID string, r doc.Reader, ops []Op) ([]doc.Op, error) {
	return nil, errors.New("jsplugin: op decoding not implemented")
}
