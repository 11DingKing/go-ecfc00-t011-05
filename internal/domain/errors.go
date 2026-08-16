package domain

import "errors"

var (
	ErrTaskNotFound        = errors.New("task not found")
	ErrEventNotFound       = errors.New("event not found")
	ErrGridNotFound        = errors.New("grid not found")
	ErrOfficerNotFound     = errors.New("officer not found")
	ErrInvalidTransition   = errors.New("invalid state transition")
	ErrGridOccupied        = errors.New("grid is occupied for this time slot")
	ErrOfficerBusy         = errors.New("officer has unfinished tasks")
	ErrEquipmentUnreturned = errors.New("officer has unreturned equipment")
	ErrLowCoverage         = errors.New("trajectory coverage below threshold")
	ErrIncompleteRecord    = errors.New("patrol record is incomplete")
	ErrDuplicateGridCode   = errors.New("grid code already exists")
	ErrTrajectoryQueued    = errors.New("trajectory queued for retry")
	ErrInvalidStatus       = errors.New("task is not in a valid status for this operation")
)
