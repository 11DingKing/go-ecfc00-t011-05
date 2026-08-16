package domain

import (
	"testing"
	"time"
)

func TestTaskValidTransitions(t *testing.T) {
	tests := []struct {
		name    string
		from    TaskStatus
		to      TaskStatus
		wantErr bool
	}{
		{"draft_to_assigned", StatusDraft, StatusAssigned, false},
		{"assigned_to_active", StatusAssigned, StatusActive, false},
		{"active_to_submitted", StatusActive, StatusSubmitted, false},
		{"submitted_to_accepted", StatusSubmitted, StatusAccepted, false},
		{"submitted_to_active", StatusSubmitted, StatusActive, false},
		{"accepted_to_archived", StatusAccepted, StatusArchived, false},
		{"assigned_to_cancelled", StatusAssigned, StatusCancelled, false},
		{"active_to_cancelled", StatusActive, StatusCancelled, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task := &PatrolTask{Status: tt.from}
			if err := task.CanTransitionTo(tt.to); err != nil {
				t.Errorf("expected success %s -> %s, got error: %v", tt.from, tt.to, err)
			}
		})
	}
}

func TestTaskInvalidTransitions(t *testing.T) {
	tests := []struct {
		name string
		from TaskStatus
		to   TaskStatus
	}{
		{"draft_to_active", StatusDraft, StatusActive},
		{"draft_to_submitted", StatusDraft, StatusSubmitted},
		{"assigned_to_submitted", StatusAssigned, StatusSubmitted},
		{"assigned_to_accepted", StatusAssigned, StatusAccepted},
		{"active_to_accepted", StatusActive, StatusAccepted},
		{"active_to_archived", StatusActive, StatusArchived},
		{"submitted_to_archived", StatusSubmitted, StatusArchived},
		{"accepted_to_active", StatusAccepted, StatusActive},
		{"archived_to_draft", StatusArchived, StatusDraft},
		{"cancelled_to_active", StatusCancelled, StatusActive},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task := &PatrolTask{Status: tt.from}
			err := task.CanTransitionTo(tt.to)
			if err == nil {
				t.Errorf("expected error %s -> %s, got nil", tt.from, tt.to)
			}
			if !isErrInvalidTransition(err) {
				t.Errorf("expected ErrInvalidTransition, got: %v", err)
			}
		})
	}
}

func isErrInvalidTransition(err error) bool {
	return err != nil && (err == ErrInvalidTransition || (err != nil && containsStr(err.Error(), "invalid state transition")))
}

func containsStr(s, substr string) bool {
	for i := 0; i+len(substr) <= len(s); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func TestTaskIsUnfinished(t *testing.T) {
	tests := []struct {
		status TaskStatus
		want   bool
	}{
		{StatusDraft, true},
		{StatusAssigned, true},
		{StatusActive, true},
		{StatusSubmitted, true},
		{StatusAccepted, false},
		{StatusArchived, false},
		{StatusCancelled, false},
	}
	for _, tt := range tests {
		task := &PatrolTask{Status: tt.status}
		if got := task.IsUnfinished(); got != tt.want {
			t.Errorf("status %s: IsUnfinished() = %v, want %v", tt.status, got, tt.want)
		}
	}
}

func TestTaskCoverageCalculation(t *testing.T) {
	route := []RouteWaypoint{
		{Lat: 30.0, Lng: 120.0},
		{Lat: 30.001, Lng: 120.0},
		{Lat: 30.002, Lng: 120.0},
		{Lat: 30.003, Lng: 120.0},
		{Lat: 30.004, Lng: 120.0},
	}
	t.Run("four_of_five_waypoints", func(t *testing.T) {
		task := &PatrolTask{
			Route: route,
			Points: []TrajectoryPoint{
				{Seq: 1, Lat: 30.0, Lng: 120.0, Timestamp: time.Now()},
				{Seq: 2, Lat: 30.001, Lng: 120.0, Timestamp: time.Now()},
				{Seq: 3, Lat: 30.002, Lng: 120.0, Timestamp: time.Now()},
				{Seq: 4, Lat: 30.003, Lng: 120.0, Timestamp: time.Now()},
			},
		}
		task.CalculateCoverage()
		if task.Coverage != 80.0 {
			t.Errorf("coverage = %.2f, want 80.0", task.Coverage)
		}
	})
	t.Run("all_waypoints", func(t *testing.T) {
		task := &PatrolTask{
			Route: route,
			Points: []TrajectoryPoint{
				{Seq: 1, Lat: 30.0, Lng: 120.0, Timestamp: time.Now()},
				{Seq: 2, Lat: 30.001, Lng: 120.0, Timestamp: time.Now()},
				{Seq: 3, Lat: 30.002, Lng: 120.0, Timestamp: time.Now()},
				{Seq: 4, Lat: 30.003, Lng: 120.0, Timestamp: time.Now()},
				{Seq: 5, Lat: 30.004, Lng: 120.0, Timestamp: time.Now()},
			},
		}
		task.CalculateCoverage()
		if task.Coverage != 100.0 {
			t.Errorf("coverage = %.2f, want 100.0", task.Coverage)
		}
	})
	t.Run("empty_route", func(t *testing.T) {
		task := &PatrolTask{Route: nil, Points: nil}
		task.CalculateCoverage()
		if task.Coverage != 100 {
			t.Errorf("empty route coverage = %.2f, want 100", task.Coverage)
		}
	})
}

func TestTaskHasUnreturnedEquipment(t *testing.T) {
	now := time.Now()
	t.Run("borrowed_not_returned", func(t *testing.T) {
		task := &PatrolTask{EquipmentBorrowedAt: &now, EquipmentReturnedAt: nil}
		if !task.HasUnreturnedEquipment() {
			t.Error("expected unreturned equipment")
		}
	})
	t.Run("borrowed_and_returned", func(t *testing.T) {
		task := &PatrolTask{EquipmentBorrowedAt: &now, EquipmentReturnedAt: &now}
		if task.HasUnreturnedEquipment() {
			t.Error("expected returned equipment")
		}
	})
	t.Run("never_borrowed", func(t *testing.T) {
		task := &PatrolTask{}
		if task.HasUnreturnedEquipment() {
			t.Error("expected no equipment borrowed")
		}
	})
}

func TestTaskClone(t *testing.T) {
	now := time.Now()
	original := &PatrolTask{
		ID:        "task-1",
		Status:    StatusActive,
		Route:     []RouteWaypoint{{Lat: 30, Lng: 120}},
		Points:    []TrajectoryPoint{{Seq: 1, Lat: 30, Lng: 120, Timestamp: now}},
		StartedAt: &now,
	}
	clone := original.Clone()
	if clone.ID != original.ID || clone.Status != original.Status {
		t.Error("clone fields mismatch")
	}
	clone.Points[0].Seq = 999
	if original.Points[0].Seq == 999 {
		t.Error("clone should not share slice memory with original")
	}
}
