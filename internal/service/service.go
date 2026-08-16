package service

import (
	"fmt"
	"sync"
	"time"

	"reserve-patrol/internal/domain"
	"reserve-patrol/internal/notify"
	"reserve-patrol/internal/store"
)

type Service struct {
	store             *store.Store
	notifier          notify.Notifier
	escalationTimeout time.Duration
	minCoverage       float64
	trajQueue         *TrajectoryQueue
	idCounter         int64
	idMu              sync.Mutex
}

type Option func(*Service)

func WithEscalationTimeout(d time.Duration) Option {
	return func(s *Service) { s.escalationTimeout = d }
}

func WithMinCoverage(c float64) Option {
	return func(s *Service) { s.minCoverage = c }
}

func New(s *store.Store, n notify.Notifier, opts ...Option) *Service {
	svc := &Service{
		store:             s,
		notifier:          n,
		escalationTimeout: 2 * time.Hour,
		minCoverage:       80.0,
		trajQueue:         NewTrajectoryQueue(),
	}
	for _, opt := range opts {
		opt(svc)
	}
	return svc
}

func (s *Service) nextID(prefix string) string {
	s.idMu.Lock()
	defer s.idMu.Unlock()
	s.idCounter++
	return fmt.Sprintf("%s-%d-%d", prefix, time.Now().UnixNano(), s.idCounter)
}

func (s *Service) CreateGrid(code, name string) (*domain.Grid, error) {
	grid := &domain.Grid{
		ID:        s.nextID("grid"),
		Code:      code,
		Name:      name,
		CreatedAt: time.Now(),
	}
	err := s.store.Tx(func(tx *store.Tx) error {
		for _, g := range tx.AllGrids() {
			if g.Code == code {
				return fmt.Errorf("%w: %s", domain.ErrDuplicateGridCode, code)
			}
		}
		tx.PutGrid(grid)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return grid.Clone(), nil
}

func (s *Service) CreateOfficer(name, phone string) (*domain.Officer, error) {
	officer := &domain.Officer{
		ID:        s.nextID("officer"),
		Name:      name,
		Phone:     phone,
		CreatedAt: time.Now(),
	}
	err := s.store.Tx(func(tx *store.Tx) error {
		tx.PutOfficer(officer)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return officer.Clone(), nil
}

func (s *Service) CreateTask(gridID, date string, route []domain.RouteWaypoint) (*domain.PatrolTask, error) {
	task := &domain.PatrolTask{
		ID:        s.nextID("task"),
		GridID:    gridID,
		Date:      date,
		Route:     append([]domain.RouteWaypoint(nil), route...),
		Status:    domain.StatusDraft,
		CreatedAt: time.Now(),
	}
	err := s.store.Tx(func(tx *store.Tx) error {
		if _, ok := tx.GetGrid(gridID); !ok {
			return domain.ErrGridNotFound
		}
		tx.PutTask(task)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return task.Clone(), nil
}

func (s *Service) AssignTask(taskID, officerID string) (*domain.PatrolTask, error) {
	var result *domain.PatrolTask
	err := s.store.Tx(func(tx *store.Tx) error {
		task, ok := tx.GetTask(taskID)
		if !ok {
			return domain.ErrTaskNotFound
		}
		if err := task.CanTransitionTo(domain.StatusAssigned); err != nil {
			return err
		}
		if _, ok := tx.GetOfficer(officerID); !ok {
			return domain.ErrOfficerNotFound
		}
		for _, t := range tx.AllTasks() {
			if t.ID == taskID {
				continue
			}
			if t.GridID == task.GridID && t.Date == task.Date && t.IsOnDuty() {
				return domain.ErrGridOccupied
			}
		}
		for _, t := range tx.AllTasks() {
			if t.ID == taskID {
				continue
			}
			if t.OfficerID == officerID && t.IsUnfinished() {
				return domain.ErrOfficerBusy
			}
		}
		task.OfficerID = officerID
		task.Status = domain.StatusAssigned
		now := time.Now()
		task.AssignedAt = &now
		task.Version++
		result = task.Clone()
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) CheckIn(taskID string) (*domain.PatrolTask, error) {
	var result *domain.PatrolTask
	err := s.store.Tx(func(tx *store.Tx) error {
		task, ok := tx.GetTask(taskID)
		if !ok {
			return domain.ErrTaskNotFound
		}
		if err := task.CanTransitionTo(domain.StatusActive); err != nil {
			return err
		}
		for _, t := range tx.AllTasks() {
			if t.ID == taskID {
				continue
			}
			if t.OfficerID == task.OfficerID && t.HasUnreturnedEquipment() {
				return domain.ErrEquipmentUnreturned
			}
		}
		now := time.Now()
		task.EquipmentBorrowedAt = &now
		task.CheckedIn = true
		task.Status = domain.StatusActive
		task.StartedAt = &now
		task.Version++
		result = task.Clone()
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) ReturnEquipment(taskID string) (*domain.PatrolTask, error) {
	var result *domain.PatrolTask
	err := s.store.Tx(func(tx *store.Tx) error {
		task, ok := tx.GetTask(taskID)
		if !ok {
			return domain.ErrTaskNotFound
		}
		if task.Status != domain.StatusActive && task.Status != domain.StatusCancelled {
			return fmt.Errorf("%w: cannot return equipment in status %q", domain.ErrInvalidTransition, task.Status)
		}
		if !task.HasUnreturnedEquipment() {
			return fmt.Errorf("equipment already returned for task %s", taskID)
		}
		now := time.Now()
		task.EquipmentReturnedAt = &now
		task.Version++
		result = task.Clone()
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) UploadTrajectory(taskID string, points []domain.TrajectoryPoint) (*domain.PatrolTask, error) {
	if s.trajQueue.IsFailMode() {
		s.trajQueue.Enqueue(TrajectoryBatch{TaskID: taskID, Points: points})
		return nil, fmt.Errorf("%w: trajectory cached locally for retry", domain.ErrTrajectoryQueued)
	}
	return s.storeTrajectory(taskID, points)
}

func (s *Service) storeTrajectory(taskID string, points []domain.TrajectoryPoint) (*domain.PatrolTask, error) {
	var result *domain.PatrolTask
	err := s.store.Tx(func(tx *store.Tx) error {
		task, ok := tx.GetTask(taskID)
		if !ok {
			return domain.ErrTaskNotFound
		}
		if task.Status != domain.StatusActive && task.Status != domain.StatusSubmitted {
			return fmt.Errorf("%w: cannot upload trajectory in status %q", domain.ErrInvalidTransition, task.Status)
		}
		existing := make(map[int]bool)
		for _, p := range task.Points {
			existing[p.Seq] = true
		}
		for _, p := range points {
			if !existing[p.Seq] {
				task.Points = append(task.Points, p)
				existing[p.Seq] = true
			}
		}
		task.CalculateCoverage()
		task.Version++
		result = task.Clone()
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) ProcessTrajectoryQueue() int {
	processed := 0
	for {
		batch, ok := s.trajQueue.Dequeue()
		if !ok {
			break
		}
		_, err := s.storeTrajectory(batch.TaskID, batch.Points)
		if err != nil {
			batch.Attempts++
			s.trajQueue.Requeue(batch)
			break
		}
		processed++
	}
	return processed
}

func (s *Service) PendingTrajectoryCount() int {
	return s.trajQueue.Len()
}

func (s *Service) SetTrajectoryFailMode(fail bool) {
	s.trajQueue.SetFailMode(fail)
}

func (s *Service) SubmitTask(taskID, record string) (*domain.PatrolTask, error) {
	var result *domain.PatrolTask
	err := s.store.Tx(func(tx *store.Tx) error {
		task, ok := tx.GetTask(taskID)
		if !ok {
			return domain.ErrTaskNotFound
		}
		if err := task.CanTransitionTo(domain.StatusSubmitted); err != nil {
			return err
		}
		if record == "" {
			return domain.ErrIncompleteRecord
		}
		if task.HasUnreturnedEquipment() {
			return domain.ErrEquipmentUnreturned
		}
		task.Record = record
		task.Status = domain.StatusSubmitted
		now := time.Now()
		task.SubmittedAt = &now
		task.CalculateCoverage()
		task.Version++
		result = task.Clone()
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) AcceptTask(taskID string) (*domain.PatrolTask, error) {
	var result *domain.PatrolTask
	err := s.store.Tx(func(tx *store.Tx) error {
		task, ok := tx.GetTask(taskID)
		if !ok {
			return domain.ErrTaskNotFound
		}
		if err := task.CanTransitionTo(domain.StatusAccepted); err != nil {
			return err
		}
		if task.Coverage < s.minCoverage {
			return fmt.Errorf("%w: coverage %.2f%% < %.2f%%", domain.ErrLowCoverage, task.Coverage, s.minCoverage)
		}
		task.Status = domain.StatusAccepted
		now := time.Now()
		task.AcceptedAt = &now
		task.Version++
		result = task.Clone()
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) RejectTask(taskID string) (*domain.PatrolTask, error) {
	var result *domain.PatrolTask
	err := s.store.Tx(func(tx *store.Tx) error {
		task, ok := tx.GetTask(taskID)
		if !ok {
			return domain.ErrTaskNotFound
		}
		if err := task.CanTransitionTo(domain.StatusActive); err != nil {
			return err
		}
		task.Status = domain.StatusActive
		task.Version++
		result = task.Clone()
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) ArchiveTask(taskID string) (*domain.PatrolTask, error) {
	var result *domain.PatrolTask
	err := s.store.Tx(func(tx *store.Tx) error {
		task, ok := tx.GetTask(taskID)
		if !ok {
			return domain.ErrTaskNotFound
		}
		if err := task.CanTransitionTo(domain.StatusArchived); err != nil {
			return err
		}
		task.Status = domain.StatusArchived
		now := time.Now()
		task.ArchivedAt = &now
		task.Version++
		result = task.Clone()
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) CancelTask(taskID string) (*domain.PatrolTask, error) {
	var result *domain.PatrolTask
	err := s.store.Tx(func(tx *store.Tx) error {
		task, ok := tx.GetTask(taskID)
		if !ok {
			return domain.ErrTaskNotFound
		}
		if err := task.CanTransitionTo(domain.StatusCancelled); err != nil {
			return err
		}
		task.Status = domain.StatusCancelled
		task.Version++
		result = task.Clone()
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) ReportEvent(taskID string, eventType domain.EventType, description string, photos []string) (*domain.PatrolEvent, error) {
	event := &domain.PatrolEvent{
		ID:          s.nextID("event"),
		TaskID:      taskID,
		Type:        eventType,
		Description: description,
		Photos:      append([]string(nil), photos...),
		Status:      domain.EventReported,
		CreatedAt:   time.Now(),
	}
	err := s.store.Tx(func(tx *store.Tx) error {
		if _, ok := tx.GetTask(taskID); !ok {
			return domain.ErrTaskNotFound
		}
		tx.PutEvent(event)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return event.Clone(), nil
}

func (s *Service) StartReview(eventID string) (*domain.PatrolEvent, error) {
	var result *domain.PatrolEvent
	err := s.store.Tx(func(tx *store.Tx) error {
		event, ok := tx.GetEvent(eventID)
		if !ok {
			return domain.ErrEventNotFound
		}
		if err := event.CanTransitionTo(domain.EventReviewing); err != nil {
			return err
		}
		event.Status = domain.EventReviewing
		now := time.Now()
		event.ReviewedAt = &now
		result = event.Clone()
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) FillConclusion(eventID, conclusion string) (*domain.PatrolEvent, error) {
	var result *domain.PatrolEvent
	err := s.store.Tx(func(tx *store.Tx) error {
		event, ok := tx.GetEvent(eventID)
		if !ok {
			return domain.ErrEventNotFound
		}
		if err := event.CanTransitionTo(domain.EventHandled); err != nil {
			return err
		}
		if conclusion == "" {
			return fmt.Errorf("conclusion is required")
		}
		event.Conclusion = conclusion
		event.Status = domain.EventHandled
		result = event.Clone()
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) CloseEvent(eventID string) (*domain.PatrolEvent, error) {
	var result *domain.PatrolEvent
	err := s.store.Tx(func(tx *store.Tx) error {
		event, ok := tx.GetEvent(eventID)
		if !ok {
			return domain.ErrEventNotFound
		}
		if err := event.CanTransitionTo(domain.EventClosed); err != nil {
			return err
		}
		event.Status = domain.EventClosed
		now := time.Now()
		event.ClosedAt = &now
		result = event.Clone()
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) EscalateEvent(eventID string) (*domain.PatrolEvent, error) {
	var result *domain.PatrolEvent
	var phone string
	err := s.store.Tx(func(tx *store.Tx) error {
		event, ok := tx.GetEvent(eventID)
		if !ok {
			return domain.ErrEventNotFound
		}
		if err := event.CanTransitionTo(domain.EventEscalated); err != nil {
			return err
		}
		event.Status = domain.EventEscalated
		now := time.Now()
		event.EscalatedAt = &now
		if task, ok := tx.GetTask(event.TaskID); ok {
			if officer, ok := tx.GetOfficer(task.OfficerID); ok {
				phone = officer.Phone
			}
		}
		result = event.Clone()
		return nil
	})
	if err != nil {
		return nil, err
	}
	if s.notifier != nil && phone != "" {
		_ = s.notifier.Send(phone, fmt.Sprintf("事件 %s 已升级至保护区管理局，请尽快处理", eventID))
	}
	return result, nil
}

func (s *Service) ListPendingEscalations() []*domain.PatrolEvent {
	var result []*domain.PatrolEvent
	_ = s.store.Tx(func(tx *store.Tx) error {
		for _, e := range tx.AllEvents() {
			if e.NeedsEscalation(s.escalationTimeout) {
				result = append(result, e.Clone())
			}
		}
		return nil
	})
	return result
}

func (s *Service) GetTask(taskID string) (*domain.PatrolTask, error) {
	var task *domain.PatrolTask
	err := s.store.Tx(func(tx *store.Tx) error {
		t, ok := tx.GetTask(taskID)
		if !ok {
			return domain.ErrTaskNotFound
		}
		task = t.Clone()
		return nil
	})
	return task, err
}

func (s *Service) GetEvent(eventID string) (*domain.PatrolEvent, error) {
	var event *domain.PatrolEvent
	err := s.store.Tx(func(tx *store.Tx) error {
		e, ok := tx.GetEvent(eventID)
		if !ok {
			return domain.ErrEventNotFound
		}
		event = e.Clone()
		return nil
	})
	return event, err
}

func (s *Service) ListTasks() []*domain.PatrolTask {
	var tasks []*domain.PatrolTask
	_ = s.store.Tx(func(tx *store.Tx) error {
		for _, t := range tx.AllTasks() {
			tasks = append(tasks, t.Clone())
		}
		return nil
	})
	return tasks
}

func (s *Service) ListEvents() []*domain.PatrolEvent {
	var events []*domain.PatrolEvent
	_ = s.store.Tx(func(tx *store.Tx) error {
		for _, e := range tx.AllEvents() {
			events = append(events, e.Clone())
		}
		return nil
	})
	return events
}

func (s *Service) ListGrids() []*domain.Grid {
	var grids []*domain.Grid
	_ = s.store.Tx(func(tx *store.Tx) error {
		for _, g := range tx.AllGrids() {
			grids = append(grids, g.Clone())
		}
		return nil
	})
	return grids
}

func (s *Service) ListOfficers() []*domain.Officer {
	var officers []*domain.Officer
	_ = s.store.Tx(func(tx *store.Tx) error {
		for _, o := range tx.AllOfficers() {
			officers = append(officers, o.Clone())
		}
		return nil
	})
	return officers
}

func (s *Service) EventsByTask(taskID string) []*domain.PatrolEvent {
	var events []*domain.PatrolEvent
	_ = s.store.Tx(func(tx *store.Tx) error {
		for _, e := range tx.EventsByTask(taskID) {
			events = append(events, e.Clone())
		}
		return nil
	})
	return events
}

func (s *Service) IsGridOccupied(gridID, date string) bool {
	occupied := false
	_ = s.store.Tx(func(tx *store.Tx) error {
		for _, t := range tx.AllTasks() {
			if t.GridID == gridID && t.Date == date && t.IsOnDuty() {
				occupied = true
				break
			}
		}
		return nil
	})
	return occupied
}
