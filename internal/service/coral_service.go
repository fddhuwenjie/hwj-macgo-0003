package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sort"
	"sync"
	"time"

	"coral-nursery/internal/domain"
)

type CoralServiceInterface interface {
	CreateCoral(ctx context.Context, species string, sizeCM float64) (*domain.Coral, error)
	AddRack(ctx context.Context, name string, capacity int) (*domain.Rack, error)
	AddQuadrat(ctx context.Context, name, targetSpecies string, minSize, maxSize float64) (*domain.Quadrat, error)
	PlaceCoralInRack(ctx context.Context, coralID, rackID string) error
	CreateTransplantTask(ctx context.Context, coralID, targetQuadratID string) (*domain.TransplantTask, error)
	CompleteTransplant(ctx context.Context, taskID string) error
	RollbackTransplant(ctx context.Context, taskID, reason string) error
	AddObservation(ctx context.Context, coralID, observer string, lengthCM float64, health domain.HealthStatus, notes string) (*domain.Observation, error)
	AddObservationAt(ctx context.Context, coralID, observer string, lengthCM float64, health domain.HealthStatus, observedAt time.Time, notes string) (*domain.Observation, error)
	GetCoral(ctx context.Context, id string) (*domain.Coral, error)
	GetTask(ctx context.Context, id string) (*domain.TransplantTask, error)
	ListQuadratsWithSurvivalRate(ctx context.Context) ([]QuadratSurvival, error)
	ListQuadratRisks(ctx context.Context, minimumRate float64, overdueAfter time.Duration) ([]QuadratRisk, error)
}

type QuadratSurvival struct {
	QuadratID    string  `json:"quadrat_id"`
	Name         string  `json:"name"`
	AliveCount   int     `json:"alive_count"`
	TotalCount   int     `json:"total_count"`
	SurvivalRate float64 `json:"survival_rate"`
}

type QuadratRisk struct {
	QuadratSurvival
	SurvivalDeclined   bool       `json:"survival_declined"`
	ObservationOverdue bool       `json:"observation_overdue"`
	LastObservedAt     *time.Time `json:"last_observed_at,omitempty"`
}

type CoralService struct {
	store domain.Store
	clock domain.Clock
	mu    sync.Mutex
}

func NewCoralService(store domain.Store, clock domain.Clock) *CoralService {
	return &CoralService{store: store, clock: clock}
}

func (s *CoralService) CreateCoral(ctx context.Context, species string, sizeCM float64) (*domain.Coral, error) {
	if species == "" || sizeCM <= 0 {
		return nil, domain.ErrInvalidInput
	}
	now := s.clock.Now()
	coral := &domain.Coral{
		ID:        newID(),
		Species:   species,
		SizeCM:    sizeCM,
		Status:    domain.CoralStatusNursery,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.store.CreateCoral(ctx, coral); err != nil {
		return nil, err
	}
	return coral, nil
}

func (s *CoralService) AddRack(ctx context.Context, name string, capacity int) (*domain.Rack, error) {
	if name == "" || capacity <= 0 {
		return nil, domain.ErrInvalidInput
	}
	now := s.clock.Now()
	rack := &domain.Rack{
		ID:        newID(),
		Name:      name,
		Capacity:  capacity,
		CreatedAt: now,
	}
	if err := s.store.CreateRack(ctx, rack); err != nil {
		return nil, err
	}
	return rack, nil
}

func (s *CoralService) AddQuadrat(ctx context.Context, name, targetSpecies string, minSize, maxSize float64) (*domain.Quadrat, error) {
	if name == "" || targetSpecies == "" || minSize <= 0 || maxSize <= 0 || minSize > maxSize {
		return nil, domain.ErrInvalidInput
	}
	now := s.clock.Now()
	quadrat := &domain.Quadrat{
		ID:            newID(),
		Name:          name,
		TargetSpecies: targetSpecies,
		MinSizeCM:     minSize,
		MaxSizeCM:     maxSize,
		CreatedAt:     now,
	}
	if err := s.store.CreateQuadrat(ctx, quadrat); err != nil {
		return nil, err
	}
	return quadrat, nil
}

func (s *CoralService) PlaceCoralInRack(ctx context.Context, coralID, rackID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	coral, err := s.store.GetCoral(ctx, coralID)
	if err != nil {
		return err
	}
	if coral.Status != domain.CoralStatusNursery {
		return domain.ErrInvalidState
	}
	rack, err := s.store.GetRack(ctx, rackID)
	if err != nil {
		return err
	}
	// 检查架上容量
	rackCorals, err := s.store.ListCorals(ctx, domain.CoralFilter{
		Status: domain.CoralStatusInRack,
		RackID: &rackID,
	})
	if err != nil {
		return err
	}
	if len(rackCorals) >= rack.Capacity {
		return domain.ErrConstraintViolation
	}
	// 更新珊瑚状态
	now := s.clock.Now()
	coral.Status = domain.CoralStatusInRack
	coral.RackID = &rackID
	coral.UpdatedAt = now
	return s.store.UpdateCoral(ctx, coral)
}

func (s *CoralService) CreateTransplantTask(ctx context.Context, coralID, targetQuadratID string) (*domain.TransplantTask, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	coral, err := s.store.GetCoral(ctx, coralID)
	if err != nil {
		return nil, err
	}
	if coral.Status != domain.CoralStatusInRack {
		return nil, domain.ErrInvalidState
	}
	if coral.RackID == nil {
		return nil, domain.ErrInvalidState
	}
	quadrat, err := s.store.GetQuadrat(ctx, targetQuadratID)
	if err != nil {
		return nil, err
	}
	// 检查物种和尺寸
	if coral.Species != quadrat.TargetSpecies {
		return nil, domain.ErrConstraintViolation
	}
	if coral.SizeCM < quadrat.MinSizeCM || coral.SizeCM > quadrat.MaxSizeCM {
		return nil, domain.ErrConstraintViolation
	}
	// 创建任务并更新珊瑚状态
	now := s.clock.Now()
	task := &domain.TransplantTask{
		ID:              newID(),
		CoralID:         coral.ID,
		FromRackID:      *coral.RackID,
		TargetQuadratID: targetQuadratID,
		Status:          domain.TaskStatusInProgress,
		CreatedAt:       now,
	}
	if err := s.store.CreateTask(ctx, task); err != nil {
		return nil, err
	}
	coral.Status = domain.CoralStatusInTransit
	coral.RackID = nil // 出架
	coral.UpdatedAt = now
	if err := s.store.UpdateCoral(ctx, coral); err != nil {
		// 回滚任务创建
		_ = s.store.UpdateTask(ctx, &domain.TransplantTask{ID: task.ID, Status: domain.TaskStatusRolledBack})
		return nil, err
	}
	return task, nil
}

func (s *CoralService) CompleteTransplant(ctx context.Context, taskID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	task, err := s.store.GetTask(ctx, taskID)
	if err != nil {
		return err
	}
	if task.Status != domain.TaskStatusInProgress {
		return domain.ErrInvalidState
	}
	coral, err := s.store.GetCoral(ctx, task.CoralID)
	if err != nil {
		return err
	}
	if coral.Status != domain.CoralStatusInTransit {
		return domain.ErrInvalidState
	}
	now := s.clock.Now()
	previousCoral := *coral
	// 更新珊瑚：入区
	coral.Status = domain.CoralStatusTransplanted
	coral.QuadratID = &task.TargetQuadratID
	coral.UpdatedAt = now
	if err := s.store.UpdateCoral(ctx, coral); err != nil {
		return err
	}
	// 更新任务
	task.Status = domain.TaskStatusCompleted
	task.CompletedAt = &now
	if err := s.store.UpdateTask(ctx, task); err != nil {
		_ = s.store.UpdateCoral(ctx, &previousCoral)
		return err
	}
	return nil
}

func (s *CoralService) RollbackTransplant(ctx context.Context, taskID, reason string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	task, err := s.store.GetTask(ctx, taskID)
	if err != nil {
		return err
	}
	if task.Status != domain.TaskStatusInProgress {
		return domain.ErrInvalidState
	}
	coral, err := s.store.GetCoral(ctx, task.CoralID)
	if err != nil {
		return err
	}
	if coral.Status != domain.CoralStatusInTransit {
		return domain.ErrInvalidState
	}
	now := s.clock.Now()
	previousCoral := *coral
	// 恢复珊瑚到架上
	coral.Status = domain.CoralStatusInRack
	coral.RackID = &task.FromRackID
	coral.UpdatedAt = now
	if err := s.store.UpdateCoral(ctx, coral); err != nil {
		return err
	}
	// 更新任务
	task.Status = domain.TaskStatusRolledBack
	task.RolledBackAt = &now
	task.Reason = reason
	if err := s.store.UpdateTask(ctx, task); err != nil {
		_ = s.store.UpdateCoral(ctx, &previousCoral)
		return err
	}
	return nil
}

func (s *CoralService) AddObservation(ctx context.Context, coralID, observer string, lengthCM float64, health domain.HealthStatus, notes string) (*domain.Observation, error) {
	return s.AddObservationAt(ctx, coralID, observer, lengthCM, health, s.clock.Now(), notes)
}

func (s *CoralService) AddObservationAt(ctx context.Context, coralID, observer string, lengthCM float64, health domain.HealthStatus, observedAt time.Time, notes string) (*domain.Observation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if observer == "" || lengthCM <= 0 || (health != domain.HealthStatusAlive && health != domain.HealthStatusDead) {
		return nil, domain.ErrInvalidInput
	}
	if observedAt.IsZero() || observedAt.After(s.clock.Now()) {
		return nil, domain.ErrInvalidInput
	}
	_, err := s.store.GetCoral(ctx, coralID)
	if err != nil {
		return nil, err
	}
	// 获取已有观察
	obsList, err := s.store.ListObservations(ctx, coralID)
	if err != nil {
		return nil, err
	}
	// 按时间排序
	sort.Slice(obsList, func(i, j int) bool {
		return obsList[i].ObservedAt.Before(obsList[j].ObservedAt)
	})
	// 检查时间递增
	if len(obsList) > 0 {
		lastObs := obsList[len(obsList)-1]
		if !observedAt.After(lastObs.ObservedAt) {
			return nil, domain.ErrInvalidInput
		}
		// 检查死亡不可恢复
		if lastObs.Health == domain.HealthStatusDead && health == domain.HealthStatusAlive {
			return nil, domain.ErrInvalidState
		}
	}
	// 创建观察
	obs := &domain.Observation{
		ID:         newID(),
		CoralID:    coralID,
		Observer:   observer,
		LengthCM:   lengthCM,
		Health:     health,
		ObservedAt: observedAt,
		Notes:      notes,
		CreatedAt:  s.clock.Now(),
	}
	if err := s.store.AddObservation(ctx, obs); err != nil {
		return nil, err
	}
	return obs, nil
}

func (s *CoralService) GetCoral(ctx context.Context, id string) (*domain.Coral, error) {
	return s.store.GetCoral(ctx, id)
}

func (s *CoralService) GetTask(ctx context.Context, id string) (*domain.TransplantTask, error) {
	return s.store.GetTask(ctx, id)
}

func (s *CoralService) ListQuadratsWithSurvivalRate(ctx context.Context) ([]QuadratSurvival, error) {
	quadrats, err := s.store.ListQuadrats(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]QuadratSurvival, 0, len(quadrats))
	for _, q := range quadrats {
		// 获取该样方所有已移栽珊瑚
		corals, err := s.store.ListCorals(ctx, domain.CoralFilter{
			Status:    domain.CoralStatusTransplanted,
			QuadratID: &q.ID,
		})
		if err != nil {
			return nil, err
		}
		total := len(corals)
		alive := 0
		for _, c := range corals {
			// 获取该珊瑚的观察记录
			obsList, err := s.store.ListObservations(ctx, c.ID)
			if err != nil {
				return nil, err
			}
			// 以时间最新的有效观察为准；存储返回顺序不保证按时间排列
			if len(obsList) == 0 {
				// 没有观察记录的已移栽珊瑚按存活处理
				alive++
				continue
			}
			latest := latestObservation(obsList)
			if latest.Health == domain.HealthStatusAlive {
				alive++
			}
		}
		var rate float64
		if total > 0 {
			rate = float64(alive) / float64(total) * 100
		}
		result = append(result, QuadratSurvival{
			QuadratID:    q.ID,
			Name:         q.Name,
			AliveCount:   alive,
			TotalCount:   total,
			SurvivalRate: rate,
		})
	}
	// 排序：存活率降序，若相同按名称升序
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].SurvivalRate != result[j].SurvivalRate {
			return result[i].SurvivalRate > result[j].SurvivalRate
		}
		return result[i].Name < result[j].Name
	})
	return result, nil
}

func (s *CoralService) ListQuadratRisks(ctx context.Context, minimumRate float64, overdueAfter time.Duration) ([]QuadratRisk, error) {
	if minimumRate < 0 || minimumRate > 100 || overdueAfter <= 0 {
		return nil, domain.ErrInvalidInput
	}
	survival, err := s.ListQuadratsWithSurvivalRate(ctx)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	risks := make([]QuadratRisk, 0)
	for _, summary := range survival {
		quadratID := summary.QuadratID
		corals, err := s.store.ListCorals(ctx, domain.CoralFilter{
			Status: domain.CoralStatusTransplanted, QuadratID: &quadratID,
		})
		if err != nil {
			return nil, err
		}
		declined := false
		overdue := false
		var lastObservedAt *time.Time
		for _, coral := range corals {
			observations, err := s.store.ListObservations(ctx, coral.ID)
			if err != nil {
				return nil, err
			}
			if len(observations) == 0 {
				overdue = overdue || now.Sub(coral.UpdatedAt) > overdueAfter
				continue
			}
			// 以时间最新的有效观察为准；存储返回顺序不保证按时间排列
			latest := latestObservation(observations)
			if lastObservedAt == nil || latest.ObservedAt.After(*lastObservedAt) {
				t := latest.ObservedAt
				lastObservedAt = &t
			}
			overdue = overdue || now.Sub(latest.ObservedAt) > overdueAfter
			if latest.Health == domain.HealthStatusDead {
				declined = true
			}
		}
		if summary.SurvivalRate < minimumRate || declined || overdue {
			risks = append(risks, QuadratRisk{
				QuadratSurvival:    summary,
				SurvivalDeclined:   declined,
				ObservationOverdue: overdue,
				LastObservedAt:     lastObservedAt,
			})
		}
	}
	sort.SliceStable(risks, func(i, j int) bool {
		if risks[i].ObservationOverdue != risks[j].ObservationOverdue {
			return risks[i].ObservationOverdue
		}
		if risks[i].SurvivalRate != risks[j].SurvivalRate {
			return risks[i].SurvivalRate < risks[j].SurvivalRate
		}
		if risks[i].Name != risks[j].Name {
			return risks[i].Name < risks[j].Name
		}
		return risks[i].QuadratID < risks[j].QuadratID
	})
	return risks, nil
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// latestObservation 返回给定观察列表中 ObservedAt 最新的那条；
// 列表为空时返回 nil。
//
// 汇总（存活率、风险）一律以时间最新的有效观察为准，
// 不依赖存储的返回顺序——存储可能按插入倒序等任意顺序返回记录。
func latestObservation(obs []*domain.Observation) *domain.Observation {
	if len(obs) == 0 {
		return nil
	}
	latest := obs[0]
	for _, o := range obs[1:] {
		if o.ObservedAt.After(latest.ObservedAt) {
			latest = o
		}
	}
	return latest
}
