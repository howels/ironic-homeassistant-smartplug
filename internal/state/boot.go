package state

import (
	"fmt"
	"regexp"
)

// BootOverride is the ComputerSystem.Boot object Ironic reads back after a PATCH.
// The proxy stores it in memory. Firmware boot order is unchanged.
type BootOverride struct {
	Enabled string
	Mode    string
	Target  string
}

// DefaultBoot is the value returned before Ironic has patched the system.
func DefaultBoot() BootOverride {
	return BootOverride{Enabled: "Disabled", Mode: "UEFI", Target: "None"}
}

var (
	bootEnabled = map[string]struct{}{
		"Disabled":   {},
		"Once":       {},
		"Continuous": {},
	}
	bootMode = map[string]struct{}{
		"UEFI":   {},
		"Legacy": {},
	}
	bootTargetPattern = regexp.MustCompile(`^[A-Za-z0-9]{1,32}$`)
)

func validateBoot(next BootOverride) error {
	if _, ok := bootEnabled[next.Enabled]; !ok {
		return fmt.Errorf("BootSourceOverrideEnabled %q is not supported", next.Enabled)
	}
	if _, ok := bootMode[next.Mode]; !ok {
		return fmt.Errorf("BootSourceOverrideMode %q is not supported", next.Mode)
	}
	if !bootTargetPattern.MatchString(next.Target) {
		return fmt.Errorf("BootSourceOverrideTarget %q is not supported", next.Target)
	}
	return nil
}
