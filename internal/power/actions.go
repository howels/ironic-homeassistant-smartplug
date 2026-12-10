// Package power maps Redfish ComputerSystem.Reset ResetType values onto the
// proxy's power actions.
package power

import "fmt"

// Action is one accepted ResetType.
type Action struct {
	// Name identifies the transition. A second request with the same Name,
	// while that transition is running, does not restart the timer.
	// ForceRestart and PowerCycle share power_cycle. The state machine
	// selects steps by Name. The settled mains state is not a field here:
	// a restart targets On and still runs when the host is already On.
	Name      string
	ResetType string
}

// MapResetType converts a Redfish ResetType into an Action.
// PushPowerButton and Nmi have no smart-plug equivalent.
func MapResetType(resetType string) (Action, error) {
	switch resetType {
	case "On", "ForceOn":
		return Action{Name: "power_on", ResetType: resetType}, nil
	case "ForceOff":
		return Action{Name: "power_off", ResetType: resetType}, nil
	case "GracefulShutdown":
		return Action{Name: "power_shutdown", ResetType: resetType}, nil
	case "GracefulRestart":
		return Action{Name: "power_graceful_restart", ResetType: resetType}, nil
	case "ForceRestart", "PowerCycle":
		return Action{Name: "power_cycle", ResetType: resetType}, nil
	case "PushPowerButton", "Nmi", "Suspend", "Pause", "Resume", "FullPowerCycle", "Sleep", "Hibernate":
		return Action{}, fmt.Errorf("unsupported ResetType %q", resetType)
	default:
		return Action{}, fmt.Errorf("unknown ResetType %q", resetType)
	}
}
