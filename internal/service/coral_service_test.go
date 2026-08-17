package service

import (
	"context"
	"sync"
	"testing"
	"time"

	"coral-nursery/internal/domain"
	"coral-nursery/internal/storage"
)

type fakeClock struct {
	t time.Time
}

func (f *fakeClock) Now() time.Time { return f.t }

func newTestService() (*CoralService, *fakeClock) {
	store := storage.NewMemoryStore()
	clock := &fakeClock{t: time.Date(2024, 1, 1, 10, 0, 0, 0, time.UTC)}
	svc := NewCoralService(store, clock)
	return svc, clock
}

func TestContinuousBusinessFlow(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestService()

	// 1. 创建珊瑚苗
	coral, err := svc.CreateCoral(ctx, "Acropora", 12.0)
	if err != nil {
		t.Fatalf("CreateCoral failed: %v", err)
	}
	if coral.Status != domain.CoralStatusNursery {
		t.Errorf("expected nursery status, got %s", coral.Status)
	}

	// 2. 创建苗圃架
	rack, err := svc.AddRack(ctx, "Rack-A", 2)
	if err != nil {
		t.Fatalf("AddRack failed: %v", err)
	}

	// 3. 入架
	err = svc.PlaceCoralInRack(ctx, coral.ID, rack.ID)
	if err != nil {
		t.Fatalf("PlaceCoralInRack failed: %v", err)
	}
	coral, _ = svc.GetCoral(ctx, coral.ID)
	if coral.Status != domain.CoralStatusInRack || coral.RackID == nil || *coral.RackID != rack.ID {
		t.Errorf("coral not correctly placed in rack: %+v", coral)
	}

	// 4. 创建海区样方
	quadrat, err := svc.AddQuadrat(ctx, "Quadrat-1", "Acropora", 10.0, 15.0)
	if err != nil {
		t.Fatalf("AddQuadrat failed: %v", err)
	}

	// 5. 创建移栽任务
	task, err := svc.CreateTransplantTask(ctx, coral.ID, quadrat.ID)
	if err != nil {
		t.Fatalf("CreateTransplantTask failed: %v", err)
	}
	if task.Status != domain.TaskStatusInProgress {
		t.Errorf("expected task in_progress, got %s", task.Status)
	}
	coral, _ = svc.GetCoral(ctx, coral.ID)
	if coral.Status != domain.CoralStatusInTransit || coral.RackID != nil {
		t.Errorf("coral should be in_transit and not in rack: %+v", coral)
	}

	// 6. 完成移栽（出架+入区）
	err = svc.CompleteTransplant(ctx, task.ID)
	if err != nil {
		t.Fatalf("CompleteTransplant failed: %v", err)
	}
	coral, _ = svc.GetCoral(ctx, coral.ID)
	if coral.Status != domain.CoralStatusTransplanted || coral.QuadratID == nil || *coral.QuadratID != quadrat.ID {
		t.Errorf("coral not transplanted correctly: %+v", coral)
	}
	task, err = svc.GetTask(ctx, task.ID)
	if err != nil || task.Status != domain.TaskStatusCompleted {
		t.Fatalf("task should be completed: task=%+v err=%v", task, err)
	}
}

func TestFailedTransplantLeavesStateUnchanged(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestService()

	coral, _ := svc.CreateCoral(ctx, "Acropora", 12.0)
	rack, _ := svc.AddRack(ctx, "Rack-A", 2)
	_ = svc.PlaceCoralInRack(ctx, coral.ID, rack.ID)

	// 创建一个目标物种不匹配的样方
	quadrat, _ := svc.AddQuadrat(ctx, "Quadrat-B", "Pocillopora", 10.0, 15.0)

	_, err := svc.CreateTransplantTask(ctx, coral.ID, quadrat.ID)
	if err == nil {
		t.Fatal("expected error due to species mismatch")
	}
	if err != domain.ErrConstraintViolation {
		t.Errorf("expected ErrConstraintViolation, got %v", err)
	}
	// 珊瑚状态应保持不变
	coral, _ = svc.GetCoral(ctx, coral.ID)
	if coral.Status != domain.CoralStatusInRack {
		t.Errorf("expected coral to remain in_rack, got %s", coral.Status)
	}
}

func TestRollbackTransplantRestoresRack(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestService()

	coral, _ := svc.CreateCoral(ctx, "Acropora", 12.0)
	rack, _ := svc.AddRack(ctx, "Rack-A", 2)
	_ = svc.PlaceCoralInRack(ctx, coral.ID, rack.ID)
	quadrat, _ := svc.AddQuadrat(ctx, "Quadrat-1", "Acropora", 10.0, 15.0)

	task, err := svc.CreateTransplantTask(ctx, coral.ID, quadrat.ID)
	if err != nil {
		t.Fatalf("CreateTransplantTask failed: %v", err)
	}
	// 回滚
	err = svc.RollbackTransplant(ctx, task.ID, "入区失败")
	if err != nil {
		t.Fatalf("RollbackTransplant failed: %v", err)
	}
	coral, _ = svc.GetCoral(ctx, coral.ID)
	if coral.Status != domain.CoralStatusInRack || coral.RackID == nil || *coral.RackID != rack.ID {
		t.Errorf("coral should be back in rack: %+v", coral)
	}
	task, err = svc.GetTask(ctx, task.ID)
	if err != nil || task.Status != domain.TaskStatusRolledBack {
		t.Fatalf("task should be rolled back: task=%+v err=%v", task, err)
	}
}

func TestObservationTimeIncreaseAndDeathPermanent(t *testing.T) {
	ctx := context.Background()
	svc, clock := newTestService()

	coral, _ := svc.CreateCoral(ctx, "Acropora", 12.0)
	// 注意：添加观察需要珊瑚已存在即可，不要求特定状态
	// 第一次观察
	_, err := svc.AddObservation(ctx, coral.ID, "observer1", 12.0, domain.HealthStatusAlive, "first")
	if err != nil {
		t.Fatalf("first observation failed: %v", err)
	}
	// 时间前进
	clock.t = clock.t.Add(time.Hour)
	// 第二次观察时间必须递增
	_, err = svc.AddObservation(ctx, coral.ID, "observer1", 12.5, domain.HealthStatusAlive, "second")
	if err != nil {
		t.Fatalf("second observation failed: %v", err)
	}
	// 尝试添加更早时间的观察，应失败
	clock.t = clock.t.Add(-2 * time.Hour)
	_, err = svc.AddObservation(ctx, coral.ID, "observer1", 12.0, domain.HealthStatusAlive, "older")
	if err == nil {
		t.Fatal("expected error for non-increasing time")
	}
	// 恢复时间
	clock.t = time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	// 添加死亡观察
	_, err = svc.AddObservation(ctx, coral.ID, "observer1", 12.2, domain.HealthStatusDead, "dead")
	if err != nil {
		t.Fatalf("dead observation failed: %v", err)
	}
	// 尝试添加 alive，应失败
	clock.t = clock.t.Add(time.Hour)
	_, err = svc.AddObservation(ctx, coral.ID, "observer1", 12.3, domain.HealthStatusAlive, "resurrect")
	if err == nil {
		t.Fatal("expected error when trying to revive dead coral")
	}
}

func TestSurvivalRateCalculationAndSorting(t *testing.T) {
	ctx := context.Background()
	svc, clock := newTestService()

	// 创建两个样方
	q1, _ := svc.AddQuadrat(ctx, "Quadrat-1", "Acropora", 10.0, 15.0)
	q2, _ := svc.AddQuadrat(ctx, "Quadrat-2", "Acropora", 10.0, 15.0)

	// 为 q1 移栽两个珊瑚
	c1, _ := svc.CreateCoral(ctx, "Acropora", 12.0)
	c2, _ := svc.CreateCoral(ctx, "Acropora", 13.0)
	rack, _ := svc.AddRack(ctx, "Rack", 10)
	_ = svc.PlaceCoralInRack(ctx, c1.ID, rack.ID)
	_ = svc.PlaceCoralInRack(ctx, c2.ID, rack.ID)
	task1, _ := svc.CreateTransplantTask(ctx, c1.ID, q1.ID)
	_ = svc.CompleteTransplant(ctx, task1.ID)
	task2, _ := svc.CreateTransplantTask(ctx, c2.ID, q1.ID)
	_ = svc.CompleteTransplant(ctx, task2.ID)

	// 为 q2 移栽一个珊瑚
	c3, _ := svc.CreateCoral(ctx, "Acropora", 14.0)
	_ = svc.PlaceCoralInRack(ctx, c3.ID, rack.ID)
	task3, _ := svc.CreateTransplantTask(ctx, c3.ID, q2.ID)
	_ = svc.CompleteTransplant(ctx, task3.ID)

	// 添加观察：c1 alive, c2 dead, c3 无观察（默认 alive）
	_, _ = svc.AddObservation(ctx, c1.ID, "obs", 12.0, domain.HealthStatusAlive, "")
	clock.t = clock.t.Add(time.Hour)
	_, _ = svc.AddObservation(ctx, c2.ID, "obs", 13.0, domain.HealthStatusDead, "")

	// 查询存活率
	result, err := svc.ListQuadratsWithSurvivalRate(ctx)
	if err != nil {
		t.Fatalf("ListQuadratsWithSurvivalRate failed: %v", err)
	}
	// 期望：q1: alive=1, total=2 => 50%
	//       q2: alive=1, total=1 => 100%
	if len(result) != 2 {
		t.Fatalf("expected 2 quadrats, got %d", len(result))
	}
	// 排序：存活率降序，q2(100%) 在 q1(50%) 前
	if result[0].QuadratID != q2.ID || result[0].SurvivalRate != 100.0 {
		t.Errorf("expected q2 first with 100%%, got %+v", result[0])
	}
	if result[1].QuadratID != q1.ID || result[1].SurvivalRate != 50.0 {
		t.Errorf("expected q1 second with 50%%, got %+v", result[1])
	}
}

func TestObservationAtAndQuadratRisks(t *testing.T) {
	ctx := context.Background()
	svc, clock := newTestService()

	quadrat, err := svc.AddQuadrat(ctx, "过期样方", "Acropora", 10, 15)
	if err != nil {
		t.Fatal(err)
	}
	rack, _ := svc.AddRack(ctx, "Rack", 2)
	coral, _ := svc.CreateCoral(ctx, "Acropora", 12)
	_ = svc.PlaceCoralInRack(ctx, coral.ID, rack.ID)
	task, _ := svc.CreateTransplantTask(ctx, coral.ID, quadrat.ID)
	_ = svc.CompleteTransplant(ctx, task.ID)

	observedAt := clock.t.Add(-48 * time.Hour)
	if _, err := svc.AddObservationAt(ctx, coral.ID, "observer", 12, domain.HealthStatusDead, observedAt, "白化死亡"); err != nil {
		t.Fatalf("AddObservationAt failed: %v", err)
	}
	risks, err := svc.ListQuadratRisks(ctx, 80, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if len(risks) != 1 {
		t.Fatalf("expected one risk, got %+v", risks)
	}
	if !risks[0].SurvivalDeclined || !risks[0].ObservationOverdue || risks[0].SurvivalRate != 0 {
		t.Fatalf("unexpected risk summary: %+v", risks[0])
	}
	if risks[0].LastObservedAt == nil || !risks[0].LastObservedAt.Equal(observedAt) {
		t.Fatalf("unexpected last observation time: %+v", risks[0].LastObservedAt)
	}
}

func TestRackCapacityIsAtomicUnderConcurrency(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestService()
	rack, err := svc.AddRack(ctx, "single-slot", 1)
	if err != nil {
		t.Fatal(err)
	}
	corals := make([]*domain.Coral, 12)
	for i := range corals {
		corals[i], err = svc.CreateCoral(ctx, "Acropora", 12)
		if err != nil {
			t.Fatal(err)
		}
	}

	var wg sync.WaitGroup
	results := make(chan error, len(corals))
	for _, coral := range corals {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			results <- svc.PlaceCoralInRack(ctx, id, rack.ID)
		}(coral.ID)
	}
	wg.Wait()
	close(results)

	successes := 0
	for err := range results {
		if err == nil {
			successes++
		} else if err != domain.ErrConstraintViolation {
			t.Fatalf("unexpected placement error: %v", err)
		}
	}
	if successes != 1 {
		t.Fatalf("expected exactly one placement, got %d", successes)
	}
}

func TestLatestObservationDrivesSurvivalAndRisk(t *testing.T) {
	ctx := context.Background()
	svc, clock := newTestService()

	quadrat, _ := svc.AddQuadrat(ctx, "变化样方", "Acropora", 10, 15)
	rack, _ := svc.AddRack(ctx, "Rack", 1)
	coral, _ := svc.CreateCoral(ctx, "Acropora", 12)
	_ = svc.PlaceCoralInRack(ctx, coral.ID, rack.ID)
	task, _ := svc.CreateTransplantTask(ctx, coral.ID, quadrat.ID)
	_ = svc.CompleteTransplant(ctx, task.ID)

	aliveAt := clock.t.Add(-2 * time.Hour)
	deadAt := clock.t.Add(-time.Hour)
	if _, err := svc.AddObservationAt(ctx, coral.ID, "observer", 12, domain.HealthStatusAlive, aliveAt, "状态正常"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddObservationAt(ctx, coral.ID, "observer", 12, domain.HealthStatusDead, deadAt, "确认死亡"); err != nil {
		t.Fatal(err)
	}

	summaries, err := svc.ListQuadratsWithSurvivalRate(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(summaries) != 1 || summaries[0].SurvivalRate != 0 || summaries[0].AliveCount != 0 {
		t.Fatalf("latest dead observation must produce 0%% survival, got %+v", summaries)
	}

	risks, err := svc.ListQuadratRisks(ctx, 80, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if len(risks) != 1 || !risks[0].SurvivalDeclined {
		t.Fatalf("latest dead observation must mark survival decline, got %+v", risks)
	}
	if risks[0].LastObservedAt == nil || !risks[0].LastObservedAt.Equal(deadAt) {
		t.Fatalf("risk must report latest observation %s, got %+v", deadAt, risks[0].LastObservedAt)
	}
}
