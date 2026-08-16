package domain

import (
	"fmt"
	"math"
	"time"
)

type TaskStatus string

const (
	StatusDraft     TaskStatus = "draft"
	StatusAssigned  TaskStatus = "assigned"
	StatusActive    TaskStatus = "active"
	StatusSubmitted TaskStatus = "submitted"
	StatusAccepted  TaskStatus = "accepted"
	StatusArchived  TaskStatus = "archived"
	StatusCancelled TaskStatus = "cancelled"
)

type RouteWaypoint struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

type TrajectoryPoint struct {
	Seq       int       `json:"seq"`
	Lat       float64   `json:"lat"`
	Lng       float64   `json:"lng"`
	Timestamp time.Time `json:"timestamp"`
}

type PatrolTask struct {
	ID                  string            `json:"id"`
	GridID              string            `json:"grid_id"`
	OfficerID           string            `json:"officer_id"`
	Status              TaskStatus        `json:"status"`
	Date                string            `json:"date"`
	Route               []RouteWaypoint   `json:"route"`
	Points              []TrajectoryPoint `json:"points,omitempty"`
	Record              string            `json:"record"`
	Coverage            float64           `json:"coverage"`
	CheckedIn           bool              `json:"checked_in"`
	EquipmentBorrowedAt *time.Time        `json:"equipment_borrowed_at,omitempty"`
	EquipmentReturnedAt *time.Time        `json:"equipment_returned_at,omitempty"`
	CreatedAt           time.Time         `json:"created_at"`
	AssignedAt          *time.Time        `json:"assigned_at,omitempty"`
	StartedAt           *time.Time        `json:"started_at,omitempty"`
	SubmittedAt         *time.Time        `json:"submitted_at,omitempty"`
	AcceptedAt          *time.Time        `json:"accepted_at,omitempty"`
	ArchivedAt          *time.Time        `json:"archived_at,omitempty"`
	Version             int               `json:"version"`
}

func (t *PatrolTask) CanTransitionTo(target TaskStatus) error {
	allowed := map[TaskStatus][]TaskStatus{
		StatusDraft:     {StatusAssigned},
		StatusAssigned:  {StatusActive, StatusCancelled},
		StatusActive:    {StatusSubmitted, StatusCancelled},
		StatusSubmitted: {StatusAccepted, StatusActive},
		StatusAccepted:  {StatusArchived},
		StatusArchived:  {},
		StatusCancelled: {},
	}
	targets, ok := allowed[t.Status]
	if !ok {
		return fmt.Errorf("%w: unknown source status %q", ErrInvalidTransition, t.Status)
	}
	for _, s := range targets {
		if s == target {
			return nil
		}
	}
	return fmt.Errorf("%w: %q -> %q", ErrInvalidTransition, t.Status, target)
}

func (t *PatrolTask) IsUnfinished() bool {
	return t.Status != StatusAccepted && t.Status != StatusArchived && t.Status != StatusCancelled
}

func (t *PatrolTask) IsOnDuty() bool {
	return t.Status == StatusAssigned || t.Status == StatusActive
}

func (t *PatrolTask) HasUnreturnedEquipment() bool {
	return t.EquipmentBorrowedAt != nil && t.EquipmentReturnedAt == nil
}

func (t *PatrolTask) CalculateCoverage() {
	if len(t.Route) == 0 {
		t.Coverage = 100
		return
	}
	threshold := 0.0001
	visited := 0
	for _, wp := range t.Route {
		for _, p := range t.Points {
			dlat := p.Lat - wp.Lat
			dlng := p.Lng - wp.Lng
			if dlat*dlat+dlng*dlng <= threshold*threshold {
				visited++
				break
			}
		}
	}
	t.Coverage = math.Round(float64(visited)/float64(len(t.Route))*10000) / 100
}

func (t *PatrolTask) Clone() *PatrolTask {
	if t == nil {
		return nil
	}
	c := *t
	if t.Route != nil {
		c.Route = append([]RouteWaypoint(nil), t.Route...)
	}
	if t.Points != nil {
		c.Points = append([]TrajectoryPoint(nil), t.Points...)
	}
	return &c
}
