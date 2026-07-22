package platform

import (
	"errors"
	"testing"
)

func TestBeginMutationRejectsEmergencyStopState(t *testing.T) {
	runtime := &Runtime{}
	release, err := runtime.BeginMutation()
	if err != nil {
		t.Fatal(err)
	}
	release()

	runtime.stopping.Store(true)
	if _, err := runtime.BeginMutation(); !errors.Is(err, ErrEmergencyStopInProgress) {
		t.Fatalf("BeginMutation error = %v, want %v", err, ErrEmergencyStopInProgress)
	}
}
