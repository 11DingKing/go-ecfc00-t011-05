package store

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"sync"
	"time"

	"reserve-patrol/internal/domain"
)

type data struct {
	Grids    map[string]*domain.Grid        `json:"grids"`
	Officers map[string]*domain.Officer     `json:"officers"`
	Tasks    map[string]*domain.PatrolTask  `json:"tasks"`
	Events   map[string]*domain.PatrolEvent `json:"events"`
}

type Store struct {
	mu   sync.Mutex
	data data
	path string
}

func New(path string) *Store {
	s := &Store{
		data: data{
			Grids:    make(map[string]*domain.Grid),
			Officers: make(map[string]*domain.Officer),
			Tasks:    make(map[string]*domain.PatrolTask),
			Events:   make(map[string]*domain.PatrolEvent),
		},
		path: path,
	}
	if path != "" {
		s.load()
	}
	return s
}

func (s *Store) Tx(fn func(tx *Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fn(&Tx{data: &s.data})
}

type Tx struct {
	data *data
}

func (tx *Tx) GetGrid(id string) (*domain.Grid, bool) {
	g, ok := tx.data.Grids[id]
	return g, ok
}

func (tx *Tx) GetOfficer(id string) (*domain.Officer, bool) {
	o, ok := tx.data.Officers[id]
	return o, ok
}

func (tx *Tx) GetTask(id string) (*domain.PatrolTask, bool) {
	t, ok := tx.data.Tasks[id]
	return t, ok
}

func (tx *Tx) GetEvent(id string) (*domain.PatrolEvent, bool) {
	e, ok := tx.data.Events[id]
	return e, ok
}

func (tx *Tx) AllGrids() []*domain.Grid {
	result := make([]*domain.Grid, 0, len(tx.data.Grids))
	for _, g := range tx.data.Grids {
		result = append(result, g)
	}
	return result
}

func (tx *Tx) AllOfficers() []*domain.Officer {
	result := make([]*domain.Officer, 0, len(tx.data.Officers))
	for _, o := range tx.data.Officers {
		result = append(result, o)
	}
	return result
}

func (tx *Tx) AllTasks() []*domain.PatrolTask {
	result := make([]*domain.PatrolTask, 0, len(tx.data.Tasks))
	for _, t := range tx.data.Tasks {
		result = append(result, t)
	}
	return result
}

func (tx *Tx) AllEvents() []*domain.PatrolEvent {
	result := make([]*domain.PatrolEvent, 0, len(tx.data.Events))
	for _, e := range tx.data.Events {
		result = append(result, e)
	}
	return result
}

func (tx *Tx) EventsByTask(taskID string) []*domain.PatrolEvent {
	var result []*domain.PatrolEvent
	for _, e := range tx.data.Events {
		if e.TaskID == taskID {
			result = append(result, e)
		}
	}
	return result
}

func (tx *Tx) PutGrid(g *domain.Grid) {
	tx.data.Grids[g.ID] = g
}

func (tx *Tx) PutOfficer(o *domain.Officer) {
	tx.data.Officers[o.ID] = o
}

func (tx *Tx) PutTask(t *domain.PatrolTask) {
	tx.data.Tasks[t.ID] = t
}

func (tx *Tx) PutEvent(e *domain.PatrolEvent) {
	tx.data.Events[e.ID] = e
}

func (tx *Tx) DeleteTask(id string) {
	delete(tx.data.Tasks, id)
}

func (s *Store) Snapshot() error {
	if s.path == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tmp := s.path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(s.data); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) load() {
	f, err := os.Open(s.path)
	if err != nil {
		return
	}
	defer f.Close()
	var d data
	dec := json.NewDecoder(f)
	if err := dec.Decode(&d); err != nil {
		slog.Warn("failed to decode store snapshot, starting fresh", "error", err)
		return
	}
	if d.Grids != nil {
		s.data.Grids = d.Grids
	}
	if d.Officers != nil {
		s.data.Officers = d.Officers
	}
	if d.Tasks != nil {
		s.data.Tasks = d.Tasks
	}
	if d.Events != nil {
		s.data.Events = d.Events
	}
}

func (s *Store) StartSnapshotter(ctx context.Context, interval time.Duration) {
	if s.path == "" {
		return
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				s.Snapshot()
				return
			case <-ticker.C:
				if err := s.Snapshot(); err != nil {
					slog.Warn("snapshot failed", "error", err)
				}
			}
		}
	}()
}
