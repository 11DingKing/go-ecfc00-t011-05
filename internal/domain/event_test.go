package domain

import (
	"testing"
	"time"
)

func TestEventValidTransitions(t *testing.T) {
	tests := []struct {
		name string
		from EventStatus
		to   EventStatus
	}{
		{"reported_to_reviewing", EventReported, EventReviewing},
		{"reported_to_escalated", EventReported, EventEscalated},
		{"escalated_to_reviewing", EventEscalated, EventReviewing},
		{"reviewing_to_handled", EventReviewing, EventHandled},
		{"handled_to_closed", EventHandled, EventClosed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			event := &PatrolEvent{Status: tt.from}
			if err := event.CanTransitionTo(tt.to); err != nil {
				t.Errorf("expected success %s -> %s, got: %v", tt.from, tt.to, err)
			}
		})
	}
}

func TestEventInvalidTransitions(t *testing.T) {
	tests := []struct {
		name string
		from EventStatus
		to   EventStatus
	}{
		{"reported_to_handled", EventReported, EventHandled},
		{"reported_to_closed", EventReported, EventClosed},
		{"reviewing_to_closed", EventReviewing, EventClosed},
		{"handled_to_reviewing", EventHandled, EventReviewing},
		{"closed_to_reviewing", EventClosed, EventReviewing},
		{"escalated_to_closed", EventEscalated, EventClosed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			event := &PatrolEvent{Status: tt.from}
			err := event.CanTransitionTo(tt.to)
			if err == nil {
				t.Errorf("expected error %s -> %s, got nil", tt.from, tt.to)
			}
		})
	}
}

func TestEventNeedsEscalation(t *testing.T) {
	timeout := 2 * time.Hour
	tests := []struct {
		name  string
		event *PatrolEvent
		want  bool
	}{
		{
			name:  "old_reported_event",
			event: &PatrolEvent{Status: EventReported, CreatedAt: time.Now().Add(-3 * time.Hour)},
			want:  true,
		},
		{
			name:  "fresh_reported_event",
			event: &PatrolEvent{Status: EventReported, CreatedAt: time.Now().Add(-1 * time.Hour)},
			want:  false,
		},
		{
			name:  "old_reviewing_event",
			event: &PatrolEvent{Status: EventReviewing, CreatedAt: time.Now().Add(-5 * time.Hour)},
			want:  false,
		},
		{
			name:  "escalated_event",
			event: &PatrolEvent{Status: EventEscalated, CreatedAt: time.Now().Add(-5 * time.Hour)},
			want:  false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.event.NeedsEscalation(timeout); got != tt.want {
				t.Errorf("NeedsEscalation() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestEventClone(t *testing.T) {
	original := &PatrolEvent{
		ID:     "event-1",
		Status: EventReported,
		Photos: []string{"photo1", "photo2"},
	}
	clone := original.Clone()
	if clone.ID != original.ID {
		t.Error("clone ID mismatch")
	}
	clone.Photos[0] = "modified"
	if original.Photos[0] == "modified" {
		t.Error("clone should not share slice memory")
	}
}
