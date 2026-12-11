package main

import (
	"testing"

	"github.com/prusa3d/prusa-connect/sdk/routesapi"
)

// The host refuses a module whose fragment it cannot parse; check it here first.
func TestTheFragmentParses(t *testing.T) {
	if _, err := routesapi.ParseFragment(openAPI); err != nil {
		t.Fatal(err)
	}
}
