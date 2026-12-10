package power

import "testing"

func TestMapResetType(t *testing.T) {
	tests := []struct {
		in       string
		wantName string
		wantErr  bool
	}{
		{"On", "power_on", false},
		{"ForceOn", "power_on", false},
		{"ForceOff", "power_off", false},
		{"GracefulShutdown", "power_shutdown", false},
		{"GracefulRestart", "power_graceful_restart", false},
		{"ForceRestart", "power_cycle", false},
		{"PowerCycle", "power_cycle", false},
		{"Nmi", "", true},
		{"PushPowerButton", "", true},
		{"", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			action, err := MapResetType(tt.in)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if action.Name != tt.wantName || action.ResetType != tt.in {
				t.Fatalf("got %+v", action)
			}
		})
	}
}
