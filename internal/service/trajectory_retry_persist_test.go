package service

import (
	"errors"
	"testing"

	"reserve-patrol/internal/domain"
)

// TestQueuedTrajectorySurvivesFailedRetry caches a trajectory batch while the
// terminal has no signal, then retries it at a moment when the task cannot
// accept points yet. The batch must stay queued and be delivered by a later
// retry instead of being lost.
func TestQueuedTrajectorySurvivesFailedRetry(t *testing.T) {
	svc := newTestService(t)
	gridID, officerID := setupGridAndOfficer(t, svc)

	task, err := svc.CreateTask(gridID, "2026-08-17", route5())
	if err != nil {
		t.Fatal(err)
	}
	task, err = svc.AssignTask(task.ID, officerID)
	if err != nil {
		t.Fatal(err)
	}

	// No signal: the terminal caches the batch locally.
	svc.SetTrajectoryFailMode(true)
	if _, err := svc.UploadTrajectory(task.ID, pointsForRoute(3)); !errors.Is(err, domain.ErrTrajectoryQueued) {
		t.Fatalf("upload during outage: err = %v, want ErrTrajectoryQueued", err)
	}
	if got := svc.PendingTrajectoryCount(); got != 1 {
		t.Fatalf("pending batches = %d, want 1", got)
	}

	// Signal is back, but the officer has not checked in yet, so the replay
	// cannot be applied. Nothing may be dropped.
	svc.SetTrajectoryFailMode(false)
	if processed := svc.ProcessTrajectoryQueue(); processed != 0 {
		t.Fatalf("processed = %d, want 0 while the task cannot accept points", processed)
	}
	if got := svc.PendingTrajectoryCount(); got != 1 {
		t.Fatalf("pending batches after a failed retry = %d, want 1 (batch kept for retry)", got)
	}

	// After check-in the queued batch is delivered.
	if _, err := svc.CheckIn(task.ID); err != nil {
		t.Fatal(err)
	}
	if processed := svc.ProcessTrajectoryQueue(); processed != 1 {
		t.Fatalf("processed = %d, want 1 after check-in", processed)
	}
	if got := svc.PendingTrajectoryCount(); got != 0 {
		t.Fatalf("pending batches = %d, want 0", got)
	}

	stored, err := svc.GetTask(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Points) != 3 {
		t.Fatalf("stored points = %d, want 3 (the cached batch must not be lost)", len(stored.Points))
	}
	if stored.Coverage != 60.0 {
		t.Fatalf("coverage = %.2f%%, want 60.00%%", stored.Coverage)
	}
}
