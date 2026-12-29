package server_test

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// The desktop bundle lists the tools people see before they install it.
func TestBundleListsTheRealTools(t *testing.T) {
	b, err := os.ReadFile("../../packaging/mcpb/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Tools []struct{ Name string }
		User  map[string]struct{ Default any } `json:"user_config"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if m.User["telemetry"].Default != false {
		t.Error("live telemetry must be off by default")
	}
	r, err := connect(t, nil).ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var listed, real []string
	for _, x := range m.Tools {
		listed = append(listed, x.Name)
	}
	for _, x := range r.Tools {
		real = append(real, x.Name)
	}
	slices.Sort(listed)
	slices.Sort(real)
	if !slices.Equal(listed, real) {
		t.Errorf("manifest lists %v\nserver has    %v", listed, real)
	}
}
