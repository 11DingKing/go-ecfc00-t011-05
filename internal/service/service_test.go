package service

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"reserve-patrol/internal/domain"
	"reserve-patrol/internal/notify"
	"reserve-patrol/internal/store"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	st := store.New("")
	n := notify.NewInMemory()
	return New(st, n, WithEscalationTimeout(2*time.Hour), WithMinCoverage(80.0))
}

func setupGridAndOfficer(t *testing.T, svc *Service) (string, string) {
	t.Helper()
	grid, err := svc.CreateGrid("G001", "北山网格")
	if err != nil {
		t.Fatal(err)
	}
	officer, err := svc.CreateOfficer("张三", "13800000001")
	if err != nil {
		t.Fatal(err)
	}
	return grid.ID, officer.ID
}

func route5() []domain.RouteWaypoint {
	return []domain.RouteWaypoint{
		{Lat: 30.0, Lng: 120.0},
		{Lat: 30.001, Lng: 120.0},
		{Lat: 30.002, Lng: 120.0},
		{Lat: 30.003, Lng: 120.0},
		{Lat: 30.004, Lng: 120.0},
	}
}

func pointsForRoute(n int) []domain.TrajectoryPoint {
	r := route5()
	pts := make([]domain.TrajectoryPoint, n)
	for i := 0; i < n && i < len(r); i++ {
		pts[i] = domain.TrajectoryPoint{
			Seq:       i + 1,
			Lat:       r[i].Lat,
			Lng:       r[i].Lng,
			Timestamp: time.Now(),
		}
	}
	return pts
}

func TestFullPatrolFlow(t *testing.T) {
	svc := newTestService(t)
	gridID, officerID := setupGridAndOfficer(t, svc)

	task, err := svc.CreateTask(gridID, "2026-08-17", route5())
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != domain.StatusDraft {
		t.Fatalf("expected draft, got %s", task.Status)
	}

	task, err = svc.AssignTask(task.ID, officerID)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != domain.StatusAssigned {
		t.Fatalf("expected assigned, got %s", task.Status)
	}

	task, err = svc.CheckIn(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != domain.StatusActive {
		t.Fatalf("expected active, got %s", task.Status)
	}
	if !task.CheckedIn {
		t.Error("expected CheckedIn=true")
	}
	if task.EquipmentBorrowedAt == nil {
		t.Error("expected equipment borrowed")
	}

	task, err = svc.UploadTrajectory(task.ID, pointsForRoute(5))
	if err != nil {
		t.Fatal(err)
	}
	if task.Coverage != 100.0 {
		t.Fatalf("expected 100%% coverage, got %.2f%%", task.Coverage)
	}

	task, err = svc.ReturnEquipment(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if task.HasUnreturnedEquipment() {
		t.Error("expected equipment returned")
	}

	task, err = svc.SubmitTask(task.ID, "巡护正常，未发现异常")
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != domain.StatusSubmitted {
		t.Fatalf("expected submitted, got %s", task.Status)
	}

	task, err = svc.AcceptTask(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != domain.StatusAccepted {
		t.Fatalf("expected accepted, got %s", task.Status)
	}

	task, err = svc.ArchiveTask(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != domain.StatusArchived {
		t.Fatalf("expected archived, got %s", task.Status)
	}
}

func TestAssignGridOccupied(t *testing.T) {
	svc := newTestService(t)
	gridID, officerID := setupGridAndOfficer(t, svc)
	officer2, _ := svc.CreateOfficer("李四", "13800000002")

	task1, _ := svc.CreateTask(gridID, "2026-08-17", route5())
	_, err := svc.AssignTask(task1.ID, officerID)
	if err != nil {
		t.Fatal(err)
	}

	task2, _ := svc.CreateTask(gridID, "2026-08-17", route5())
	_, err = svc.AssignTask(task2.ID, officer2.ID)
	if !errors.Is(err, domain.ErrGridOccupied) {
		t.Fatalf("expected ErrGridOccupied, got %v", err)
	}

	task3, _ := svc.CreateTask(gridID, "2026-08-18", route5())
	_, err = svc.AssignTask(task3.ID, officer2.ID)
	if err != nil {
		t.Fatalf("expected success for different date, got %v", err)
	}
}

func TestAssignOfficerBusy(t *testing.T) {
	svc := newTestService(t)
	gridID, officerID := setupGridAndOfficer(t, svc)
	grid2, _ := svc.CreateGrid("G002", "南山网格")

	task1, _ := svc.CreateTask(gridID, "2026-08-17", route5())
	_, err := svc.AssignTask(task1.ID, officerID)
	if err != nil {
		t.Fatal(err)
	}

	task2, _ := svc.CreateTask(grid2.ID, "2026-08-17", route5())
	_, err = svc.AssignTask(task2.ID, officerID)
	if !errors.Is(err, domain.ErrOfficerBusy) {
		t.Fatalf("expected ErrOfficerBusy, got %v", err)
	}
}

func TestConcurrentAssignSameGrid(t *testing.T) {
	svc := newTestService(t)
	gridID, _ := setupGridAndOfficer(t, svc)
	off1, _ := svc.CreateOfficer("off1", "13800000001")
	off2, _ := svc.CreateOfficer("off2", "13800000002")

	task1, _ := svc.CreateTask(gridID, "2026-08-17", route5())
	task2, _ := svc.CreateTask(gridID, "2026-08-17", route5())

	var wg sync.WaitGroup
	var err1, err2 error
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, err1 = svc.AssignTask(task1.ID, off1.ID)
	}()
	go func() {
		defer wg.Done()
		_, err2 = svc.AssignTask(task2.ID, off2.ID)
	}()
	wg.Wait()

	successCount := 0
	if err1 == nil {
		successCount++
	}
	if err2 == nil {
		successCount++
	}
	if successCount != 1 {
		t.Fatalf("expected exactly 1 success, got %d (err1=%v, err2=%v)", successCount, err1, err2)
	}

	var failedErr error
	if err1 != nil {
		failedErr = err1
	} else {
		failedErr = err2
	}
	if !errors.Is(failedErr, domain.ErrGridOccupied) {
		t.Errorf("expected ErrGridOccupied, got %v", failedErr)
	}
}

func TestEquipmentUnreturned(t *testing.T) {
	svc := newTestService(t)
	gridID, officerID := setupGridAndOfficer(t, svc)
	grid2, _ := svc.CreateGrid("G002", "南山网格")

	task1, _ := svc.CreateTask(gridID, "2026-08-17", route5())
	task1, _ = svc.AssignTask(task1.ID, officerID)
	task1, _ = svc.CheckIn(task1.ID)
	task1, _ = svc.CancelTask(task1.ID)

	if task1.Status != domain.StatusCancelled {
		t.Fatalf("expected cancelled, got %s", task1.Status)
	}
	if !task1.HasUnreturnedEquipment() {
		t.Error("cancelled task should still have unreturned equipment")
	}

	task2, _ := svc.CreateTask(grid2.ID, "2026-08-17", route5())
	task2, _ = svc.AssignTask(task2.ID, officerID)

	_, err := svc.CheckIn(task2.ID)
	if !errors.Is(err, domain.ErrEquipmentUnreturned) {
		t.Fatalf("expected ErrEquipmentUnreturned, got %v", err)
	}

	task1, _ = svc.ReturnEquipment(task1.ID)
	task2, _ = svc.CheckIn(task2.ID)
	if task2.Status != domain.StatusActive {
		t.Fatalf("expected active after returning equipment, got %s", task2.Status)
	}
}

func TestAcceptLowCoverage(t *testing.T) {
	svc := newTestService(t)
	gridID, officerID := setupGridAndOfficer(t, svc)

	task, _ := svc.CreateTask(gridID, "2026-08-17", route5())
	task, _ = svc.AssignTask(task.ID, officerID)
	task, _ = svc.CheckIn(task.ID)

	task, _ = svc.UploadTrajectory(task.ID, pointsForRoute(2))
	if task.Coverage != 40.0 {
		t.Fatalf("expected 40%% coverage, got %.2f%%", task.Coverage)
	}

	task, _ = svc.ReturnEquipment(task.ID)
	task, _ = svc.SubmitTask(task.ID, "记录")

	_, err := svc.AcceptTask(task.ID)
	if !errors.Is(err, domain.ErrLowCoverage) {
		t.Fatalf("expected ErrLowCoverage, got %v", err)
	}

	svc.UploadTrajectory(task.ID, pointsForRoute(4))

	task, err = svc.AcceptTask(task.ID)
	if err != nil {
		t.Fatalf("expected success at 80%%, got %v", err)
	}
	if task.Status != domain.StatusAccepted {
		t.Fatalf("expected accepted, got %s", task.Status)
	}
}

func TestSubmitRequiresEquipmentReturned(t *testing.T) {
	svc := newTestService(t)
	gridID, officerID := setupGridAndOfficer(t, svc)

	task, _ := svc.CreateTask(gridID, "2026-08-17", route5())
	task, _ = svc.AssignTask(task.ID, officerID)
	task, _ = svc.CheckIn(task.ID)

	_, err := svc.SubmitTask(task.ID, "记录")
	if !errors.Is(err, domain.ErrEquipmentUnreturned) {
		t.Fatalf("expected ErrEquipmentUnreturned, got %v", err)
	}

	task, _ = svc.ReturnEquipment(task.ID)
	task, _ = svc.SubmitTask(task.ID, "巡护记录")
	if task.Status != domain.StatusSubmitted {
		t.Fatalf("expected submitted, got %s", task.Status)
	}
}

func TestSubmitRequiresRecord(t *testing.T) {
	svc := newTestService(t)
	gridID, officerID := setupGridAndOfficer(t, svc)

	task, _ := svc.CreateTask(gridID, "2026-08-17", route5())
	task, _ = svc.AssignTask(task.ID, officerID)
	task, _ = svc.CheckIn(task.ID)
	task, _ = svc.ReturnEquipment(task.ID)

	_, err := svc.SubmitTask(task.ID, "")
	if !errors.Is(err, domain.ErrIncompleteRecord) {
		t.Fatalf("expected ErrIncompleteRecord, got %v", err)
	}
}

func TestRejectTaskReturnsToActive(t *testing.T) {
	svc := newTestService(t)
	gridID, officerID := setupGridAndOfficer(t, svc)

	task, _ := svc.CreateTask(gridID, "2026-08-17", route5())
	task, _ = svc.AssignTask(task.ID, officerID)
	task, _ = svc.CheckIn(task.ID)
	task, _ = svc.ReturnEquipment(task.ID)
	task, _ = svc.SubmitTask(task.ID, "记录")

	task, _ = svc.RejectTask(task.ID)
	if task.Status != domain.StatusActive {
		t.Fatalf("expected active after reject, got %s", task.Status)
	}
}

func TestTrajectoryIdempotent(t *testing.T) {
	svc := newTestService(t)
	gridID, officerID := setupGridAndOfficer(t, svc)

	task, _ := svc.CreateTask(gridID, "2026-08-17", route5())
	task, _ = svc.AssignTask(task.ID, officerID)
	task, _ = svc.CheckIn(task.ID)

	pts := pointsForRoute(3)
	task, _ = svc.UploadTrajectory(task.ID, pts)
	if len(task.Points) != 3 {
		t.Fatalf("expected 3 points, got %d", len(task.Points))
	}

	task, _ = svc.UploadTrajectory(task.ID, pts)
	if len(task.Points) != 3 {
		t.Fatalf("expected 3 points after duplicate upload, got %d", len(task.Points))
	}

	task, _ = svc.UploadTrajectory(task.ID, []domain.TrajectoryPoint{
		{Seq: 3, Lat: 30.002, Lng: 120.0, Timestamp: time.Now()},
		{Seq: 4, Lat: 30.003, Lng: 120.0, Timestamp: time.Now()},
	})
	if len(task.Points) != 4 {
		t.Fatalf("expected 4 points after partial duplicate, got %d", len(task.Points))
	}
}

func TestTrajectoryRetryRecovery(t *testing.T) {
	svc := newTestService(t)
	gridID, officerID := setupGridAndOfficer(t, svc)

	task, _ := svc.CreateTask(gridID, "2026-08-17", route5())
	task, _ = svc.AssignTask(task.ID, officerID)
	task, _ = svc.CheckIn(task.ID)

	svc.SetTrajectoryFailMode(true)

	pts := pointsForRoute(3)
	_, err := svc.UploadTrajectory(task.ID, pts)
	if !errors.Is(err, domain.ErrTrajectoryQueued) {
		t.Fatalf("expected ErrTrajectoryQueued, got %v", err)
	}
	if svc.PendingTrajectoryCount() != 1 {
		t.Fatalf("expected 1 pending batch, got %d", svc.PendingTrajectoryCount())
	}

	task, _ = svc.GetTask(task.ID)
	if len(task.Points) != 0 {
		t.Fatalf("expected 0 stored points during outage, got %d", len(task.Points))
	}

	svc.SetTrajectoryFailMode(false)
	processed := svc.ProcessTrajectoryQueue()
	if processed != 1 {
		t.Fatalf("expected 1 processed batch, got %d", processed)
	}
	if svc.PendingTrajectoryCount() != 0 {
		t.Fatalf("expected 0 pending after processing, got %d", svc.PendingTrajectoryCount())
	}

	task, _ = svc.GetTask(task.ID)
	if len(task.Points) != 3 {
		t.Fatalf("expected 3 stored points after recovery, got %d", len(task.Points))
	}
	if task.Coverage != 60.0 {
		t.Fatalf("expected 60%% coverage, got %.2f%%", task.Coverage)
	}
}

func TestEventLifecycle(t *testing.T) {
	svc := newTestService(t)
	gridID, officerID := setupGridAndOfficer(t, svc)

	task, _ := svc.CreateTask(gridID, "2026-08-17", route5())
	task, _ = svc.AssignTask(task.ID, officerID)
	task, _ = svc.CheckIn(task.ID)

	event, err := svc.ReportEvent(task.ID, domain.EventFire, "发现火情", []string{"photo1", "photo2"})
	if err != nil {
		t.Fatal(err)
	}
	if event.Status != domain.EventReported {
		t.Fatalf("expected reported, got %s", event.Status)
	}

	event, _ = svc.StartReview(event.ID)
	if event.Status != domain.EventReviewing {
		t.Fatalf("expected reviewing, got %s", event.Status)
	}

	event, _ = svc.FillConclusion(event.ID, "火已扑灭")
	if event.Status != domain.EventHandled {
		t.Fatalf("expected handled, got %s", event.Status)
	}
	if event.Conclusion != "火已扑灭" {
		t.Fatalf("expected conclusion, got %s", event.Conclusion)
	}

	event, _ = svc.CloseEvent(event.ID)
	if event.Status != domain.EventClosed {
		t.Fatalf("expected closed, got %s", event.Status)
	}

	events := svc.EventsByTask(task.ID)
	if len(events) != 1 {
		t.Fatalf("expected 1 event for task, got %d", len(events))
	}
}

func TestEventEscalationAutoTrigger(t *testing.T) {
	st := store.New("")
	notifier := notify.NewInMemory()
	svc := New(st, notifier, WithEscalationTimeout(100*time.Millisecond))

	gridID, officerID := setupGridAndOfficer(t, svc)
	task, _ := svc.CreateTask(gridID, "2026-08-17", route5())
	task, _ = svc.AssignTask(task.ID, officerID)
	task, _ = svc.CheckIn(task.ID)

	event, _ := svc.ReportEvent(task.ID, domain.EventPoaching, "发现盗猎陷阱", nil)

	time.Sleep(200 * time.Millisecond)

	pending := svc.ListPendingEscalations()
	if len(pending) != 1 {
		t.Fatalf("expected 1 pending escalation, got %d", len(pending))
	}

	event, err := svc.EscalateEvent(event.ID)
	if err != nil {
		t.Fatal(err)
	}
	if event.Status != domain.EventEscalated {
		t.Fatalf("expected escalated, got %s", event.Status)
	}
	if event.EscalatedAt == nil {
		t.Error("expected EscalatedAt to be set")
	}

	msgs := notifier.Messages()
	if len(msgs) != 1 {
		t.Fatalf("expected 1 SMS, got %d", len(msgs))
	}
	if msgs[0].To != "13800000001" {
		t.Errorf("expected SMS to officer phone, got %s", msgs[0].To)
	}
}

func TestEventCannotCloseWithoutConclusion(t *testing.T) {
	svc := newTestService(t)
	gridID, officerID := setupGridAndOfficer(t, svc)

	task, _ := svc.CreateTask(gridID, "2026-08-17", route5())
	task, _ = svc.AssignTask(task.ID, officerID)
	task, _ = svc.CheckIn(task.ID)

	event, _ := svc.ReportEvent(task.ID, domain.EventLogging, "发现盗伐", nil)

	_, err := svc.CloseEvent(event.ID)
	if err == nil {
		t.Error("expected error closing event without review/conclusion")
	}

	_, err = svc.StartReview(event.ID)
	if err != nil {
		t.Fatal(err)
	}

	_, err = svc.FillConclusion(event.ID, "")
	if err == nil {
		t.Error("expected error with empty conclusion")
	}

	event, _ = svc.FillConclusion(event.ID, "已处罚")
	event, err = svc.CloseEvent(event.ID)
	if err != nil {
		t.Fatalf("expected close to succeed, got %v", err)
	}
	if event.Status != domain.EventClosed {
		t.Fatalf("expected closed, got %s", event.Status)
	}
}

func TestDuplicateGridCode(t *testing.T) {
	svc := newTestService(t)
	_, err := svc.CreateGrid("G001", "北山")
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.CreateGrid("G001", "南山")
	if !errors.Is(err, domain.ErrDuplicateGridCode) {
		t.Fatalf("expected ErrDuplicateGridCode, got %v", err)
	}
}

func TestTaskNotFound(t *testing.T) {
	svc := newTestService(t)
	_, err := svc.AssignTask("nonexistent", "officer1")
	if !errors.Is(err, domain.ErrTaskNotFound) {
		t.Fatalf("expected ErrTaskNotFound, got %v", err)
	}
	_, err = svc.GetEvent("nonexistent")
	if !errors.Is(err, domain.ErrEventNotFound) {
		t.Fatalf("expected ErrEventNotFound, got %v", err)
	}
}

func TestPersistenceRoundTrip(t *testing.T) {
	tmpPath := fmt.Sprintf("/tmp/patrol-test-%d.json", time.Now().UnixNano())
	st1 := store.New(tmpPath)
	n1 := notify.NewInMemory()
	svc1 := New(st1, n1)

	grid, _ := svc1.CreateGrid("G001", "北山")
	officer, _ := svc1.CreateOfficer("张三", "13800000001")
	task, _ := svc1.CreateTask(grid.ID, "2026-08-17", route5())
	_, _ = svc1.AssignTask(task.ID, officer.ID)
	_, _ = svc1.CheckIn(task.ID)

	if err := st1.Snapshot(); err != nil {
		t.Fatal(err)
	}

	st2 := store.New(tmpPath)
	n2 := notify.NewInMemory()
	svc2 := New(st2, n2)

	restored, err := svc2.GetTask(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Status != domain.StatusActive {
		t.Fatalf("expected active after restore, got %s", restored.Status)
	}
	if restored.OfficerID != officer.ID {
		t.Fatalf("expected officer ID %s, got %s", officer.ID, restored.OfficerID)
	}
	if restored.EquipmentBorrowedAt == nil {
		t.Error("expected equipment borrowed after restore")
	}

	grids := svc2.ListGrids()
	if len(grids) != 1 {
		t.Fatalf("expected 1 grid after restore, got %d", len(grids))
	}
}
