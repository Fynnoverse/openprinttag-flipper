package main

import (
	"context"
	"fmt"
	"net/http"
	"os"

	"github.com/prusa3d/prusa-connect/sdk/accessapi"
	"github.com/prusa3d/prusa-connect/sdk/fault"
	"github.com/prusa3d/prusa-connect/sdk/routesapi"
)

// Every route asks the host whether the person calling may take its action on
// this module's resource kind (module.yaml, checks):
//
//   - view_resource reads what the module knows: its state, the field schema
//     and the tag links.
//   - operate_resource uses the Flipper (ports, Bluetooth, connect, pair, read,
//     write) or changes data (the editor's tag, the links).
//
// A request that did not come through the host has no principal and is
// refused before anything else runs.
const (
	actionView    = "view_resource"
	actionOperate = "operate_resource"
	objectKind    = "resource_kind"
)

// accessChecker is the part of accessapi.Client the routes use.
type accessChecker interface {
	Check(ctx context.Context, params accessapi.CheckParams) (accessapi.Decision, error)
}

// resourceKind is the kind this module is installed as, the object every
// question is about.
//
//nolint:gochecknoglobals // read once from the embedded manifest.
var resourceKind = manifestScalar(manifestYAML, "kind")

// may answers nil when the host says the caller may take action, and the fault
// to answer with otherwise.
func (s *server) may(r *http.Request, action string) *fault.Fault {
	principal := routesapi.PrincipalOf(r)
	if principal == "" {
		return Forbidden.New("the request did not come through Prusa Connect").
			With(fault.StringParam("reason", "no caller"))
	}
	s.mu.Lock()
	access := s.access
	s.mu.Unlock()
	if access == nil {
		return NotAsked.New("the server could not say who may use the Flipper").
			With(fault.StringParam("reason", "no connection to the host"))
	}
	decision, err := access.Check(r.Context(), accessapi.CheckParams{
		Subject:    principal,
		Action:     action,
		ObjectType: objectKind,
		ObjectID:   resourceKind,
	})
	if err != nil {
		// The details stay in the module's log; the caller gets a fixed text.
		fmt.Fprintf(os.Stderr, "openprinttag: access check for %s failed: %v\n", action, err)
		return NotAsked.New("the server could not say who may use the Flipper").
			With(fault.StringParam("reason", "the access check failed"))
	}
	if !decision.Allowed {
		return Forbidden.New("this takes " + action + " on " + resourceKind + " modules").
			With(fault.StringParam("reason", action+" missing"))
	}
	return nil
}
