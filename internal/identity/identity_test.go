package identity

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlueprintSelectorMatches(t *testing.T) {
	path := filepath.Join("..", "..", "home-assistant", "blueprints", "ironic_redfish_smart_plug.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, line := range []string{
		"manufacturer: " + Manufacturer,
		"model: " + Model,
	} {
		if !strings.Contains(text, line) {
			t.Fatalf("blueprint missing %q", line)
		}
	}
}
