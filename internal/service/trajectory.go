package service

import (
	"sync"

	"reserve-patrol/internal/domain"
)

type TrajectoryBatch struct {
	TaskID   string
	Points   []domain.TrajectoryPoint
	Attempts int
}

type TrajectoryQueue struct {
	mu       sync.Mutex
	batches  []TrajectoryBatch
	failMode bool
}

func NewTrajectoryQueue() *TrajectoryQueue {
	return &TrajectoryQueue{}
}

func (q *TrajectoryQueue) SetFailMode(fail bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.failMode = fail
}

func (q *TrajectoryQueue) IsFailMode() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.failMode
}

func (q *TrajectoryQueue) Enqueue(batch TrajectoryBatch) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.batches = append(q.batches, batch)
}

func (q *TrajectoryQueue) Dequeue() (TrajectoryBatch, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.batches) == 0 {
		return TrajectoryBatch{}, false
	}
	batch := q.batches[0]
	q.batches = q.batches[1:]
	return batch, true
}

func (q *TrajectoryQueue) Requeue(batch TrajectoryBatch) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.batches = append(q.batches, batch)
}

func (q *TrajectoryQueue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.batches)
}
