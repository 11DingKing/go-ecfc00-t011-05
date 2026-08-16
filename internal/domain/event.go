package domain

import (
	"fmt"
	"time"
)

type EventStatus string

const (
	EventReported  EventStatus = "reported"
	EventReviewing EventStatus = "reviewing"
	EventHandled   EventStatus = "handled"
	EventClosed    EventStatus = "closed"
	EventEscalated EventStatus = "escalated"
)

type EventType string

const (
	EventPoaching EventType = "poaching"
	EventLogging  EventType = "logging"
	EventFire     EventType = "fire"
	EventOther    EventType = "other"
)

type PatrolEvent struct {
	ID          string      `json:"id"`
	TaskID      string      `json:"task_id"`
	Type        EventType   `json:"type"`
	Description string      `json:"description"`
	Photos      []string    `json:"photos"`
	Status      EventStatus `json:"status"`
	Conclusion  string      `json:"conclusion"`
	CreatedAt   time.Time   `json:"created_at"`
	ReviewedAt  *time.Time  `json:"reviewed_at,omitempty"`
	ClosedAt    *time.Time  `json:"closed_at,omitempty"`
	EscalatedAt *time.Time  `json:"escalated_at,omitempty"`
}

func (e *PatrolEvent) CanTransitionTo(target EventStatus) error {
	allowed := map[EventStatus][]EventStatus{
		EventReported:  {EventReviewing, EventEscalated},
		EventEscalated: {EventReviewing},
		EventReviewing: {EventHandled},
		EventHandled:   {EventClosed},
		EventClosed:    {},
	}
	targets, ok := allowed[e.Status]
	if !ok {
		return fmt.Errorf("%w: unknown source status %q", ErrInvalidTransition, e.Status)
	}
	for _, s := range targets {
		if s == target {
			return nil
		}
	}
	return fmt.Errorf("%w: %q -> %q", ErrInvalidTransition, e.Status, target)
}

func (e *PatrolEvent) NeedsEscalation(timeout time.Duration) bool {
	return e.Status == EventReported && time.Since(e.CreatedAt) > timeout
}

func (e *PatrolEvent) Clone() *PatrolEvent {
	if e == nil {
		return nil
	}
	c := *e
	if e.Photos != nil {
		c.Photos = append([]string(nil), e.Photos...)
	}
	return &c
}
