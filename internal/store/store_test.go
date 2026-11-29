package store

import "testing"

func TestStepStatusTerminal(t *testing.T) {
	tests := []struct {
		status   StepStatus
		terminal bool
	}{
		{status: StepStatusPending, terminal: false},
		{status: StepStatusRunning, terminal: false},
		{status: StepStatusPassed, terminal: true},
		{status: StepStatusFailed, terminal: true},
		{status: StepStatusErrored, terminal: true},
		{status: StepStatusSkipped, terminal: true},
		{status: StepStatusCancelled, terminal: true},
	}

	for _, tt := range tests {
		t.Run(string(tt.status), func(t *testing.T) {
			if got := tt.status.Terminal(); got != tt.terminal {
				t.Errorf("Terminal() = %t, want %t", got, tt.terminal)
			}
		})
	}
}
