package storage

import (
	"context"
	"sync"

	"coral-nursery/internal/domain"
)

type MemoryStore struct {
	mu           sync.RWMutex
	corals       map[string]*domain.Coral
	racks        map[string]*domain.Rack
	quadrats     map[string]*domain.Quadrat
	observations map[string][]*domain.Observation // key: coralID
	tasks        map[string]*domain.TransplantTask
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		corals:       make(map[string]*domain.Coral),
		racks:        make(map[string]*domain.Rack),
		quadrats:     make(map[string]*domain.Quadrat),
		observations: make(map[string][]*domain.Observation),
		tasks:        make(map[string]*domain.TransplantTask),
	}
}

func (s *MemoryStore) CreateCoral(ctx context.Context, coral *domain.Coral) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.corals[coral.ID]; exists {
		return domain.ErrConflict
	}
	s.corals[coral.ID] = cloneCoral(coral)
	return nil
}

func (s *MemoryStore) GetCoral(ctx context.Context, id string) (*domain.Coral, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c, ok := s.corals[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return cloneCoral(c), nil
}

func (s *MemoryStore) UpdateCoral(ctx context.Context, coral *domain.Coral) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.corals[coral.ID]; !exists {
		return domain.ErrNotFound
	}
	s.corals[coral.ID] = cloneCoral(coral)
	return nil
}

func (s *MemoryStore) ListCorals(ctx context.Context, filter domain.CoralFilter) ([]*domain.Coral, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var result []*domain.Coral
	for _, c := range s.corals {
		if filter.Status != "" && c.Status != filter.Status {
			continue
		}
		if filter.RackID != nil && (c.RackID == nil || *c.RackID != *filter.RackID) {
			continue
		}
		if filter.QuadratID != nil && (c.QuadratID == nil || *c.QuadratID != *filter.QuadratID) {
			continue
		}
		result = append(result, cloneCoral(c))
	}
	return result, nil
}

func (s *MemoryStore) CreateRack(ctx context.Context, rack *domain.Rack) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.racks[rack.ID]; exists {
		return domain.ErrConflict
	}
	s.racks[rack.ID] = cloneRack(rack)
	return nil
}

func (s *MemoryStore) GetRack(ctx context.Context, id string) (*domain.Rack, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.racks[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return cloneRack(r), nil
}

func (s *MemoryStore) ListRacks(ctx context.Context) ([]*domain.Rack, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]*domain.Rack, 0, len(s.racks))
	for _, r := range s.racks {
		result = append(result, cloneRack(r))
	}
	return result, nil
}

func (s *MemoryStore) CreateQuadrat(ctx context.Context, quadrat *domain.Quadrat) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.quadrats[quadrat.ID]; exists {
		return domain.ErrConflict
	}
	s.quadrats[quadrat.ID] = cloneQuadrat(quadrat)
	return nil
}

func (s *MemoryStore) GetQuadrat(ctx context.Context, id string) (*domain.Quadrat, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	q, ok := s.quadrats[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return cloneQuadrat(q), nil
}

func (s *MemoryStore) ListQuadrats(ctx context.Context) ([]*domain.Quadrat, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]*domain.Quadrat, 0, len(s.quadrats))
	for _, q := range s.quadrats {
		result = append(result, cloneQuadrat(q))
	}
	return result, nil
}

func (s *MemoryStore) AddObservation(ctx context.Context, obs *domain.Observation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.observations[obs.CoralID] = append([]*domain.Observation{cloneObservation(obs)}, s.observations[obs.CoralID]...)
	return nil
}

func (s *MemoryStore) ListObservations(ctx context.Context, coralID string) ([]*domain.Observation, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := s.observations[coralID]
	result := make([]*domain.Observation, 0, len(list))
	for _, o := range list {
		result = append(result, cloneObservation(o))
	}
	return result, nil
}

func (s *MemoryStore) CreateTask(ctx context.Context, task *domain.TransplantTask) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.tasks[task.ID]; exists {
		return domain.ErrConflict
	}
	s.tasks[task.ID] = cloneTask(task)
	return nil
}

func (s *MemoryStore) GetTask(ctx context.Context, id string) (*domain.TransplantTask, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t, ok := s.tasks[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return cloneTask(t), nil
}

func (s *MemoryStore) UpdateTask(ctx context.Context, task *domain.TransplantTask) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.tasks[task.ID]; !exists {
		return domain.ErrNotFound
	}
	s.tasks[task.ID] = cloneTask(task)
	return nil
}

func (s *MemoryStore) ListTasks(ctx context.Context, filter domain.TaskFilter) ([]*domain.TransplantTask, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var result []*domain.TransplantTask
	for _, t := range s.tasks {
		if filter.Status != "" && t.Status != filter.Status {
			continue
		}
		if filter.CoralID != "" && t.CoralID != filter.CoralID {
			continue
		}
		result = append(result, cloneTask(t))
	}
	return result, nil
}

// 克隆辅助函数，避免外部修改内部数据
func cloneCoral(c *domain.Coral) *domain.Coral {
	cc := *c
	if c.RackID != nil {
		rid := *c.RackID
		cc.RackID = &rid
	}
	if c.QuadratID != nil {
		qid := *c.QuadratID
		cc.QuadratID = &qid
	}
	return &cc
}

func cloneRack(r *domain.Rack) *domain.Rack {
	rr := *r
	return &rr
}

func cloneQuadrat(q *domain.Quadrat) *domain.Quadrat {
	qq := *q
	return &qq
}

func cloneObservation(o *domain.Observation) *domain.Observation {
	oo := *o
	return &oo
}

func cloneTask(t *domain.TransplantTask) *domain.TransplantTask {
	tt := *t
	if t.CompletedAt != nil {
		ct := *t.CompletedAt
		tt.CompletedAt = &ct
	}
	if t.RolledBackAt != nil {
		rt := *t.RolledBackAt
		tt.RolledBackAt = &rt
	}
	return &tt
}
