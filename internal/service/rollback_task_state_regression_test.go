package service

import (
	"context"
	"testing"

	"coral-nursery/internal/domain"
)

func TestRollbackRetiresOldTaskBeforeCreatingAnother(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestService()

	coral, err := svc.CreateCoral(ctx, "Acropora", 12)
	if err != nil {
		t.Fatal(err)
	}
	rack, err := svc.AddRack(ctx, "Rack-A", 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.PlaceCoralInRack(ctx, coral.ID, rack.ID); err != nil {
		t.Fatal(err)
	}
	quadrat, err := svc.AddQuadrat(ctx, "Quadrat-A", "Acropora", 10, 15)
	if err != nil {
		t.Fatal(err)
	}

	oldTask, err := svc.CreateTransplantTask(ctx, coral.ID, quadrat.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.RollbackTransplant(ctx, oldTask.ID, "海况变化"); err != nil {
		t.Fatalf("回退移栽失败: %v", err)
	}
	coralAfterRollback, err := svc.GetCoral(ctx, coral.ID)
	if err != nil {
		t.Fatal(err)
	}
	if coralAfterRollback.Status != domain.CoralStatusInRack {
		t.Fatalf("回退后珊瑚应回到苗圃架，实际 %s", coralAfterRollback.Status)
	}

	newTask, err := svc.CreateTransplantTask(ctx, coral.ID, quadrat.ID)
	if err != nil {
		t.Fatalf("回退后创建新移栽任务失败: %v", err)
	}
	active, err := svc.store.ListTasks(ctx, domain.TaskFilter{
		Status:  domain.TaskStatusInProgress,
		CoralID: coral.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(active) != 1 || active[0].ID != newTask.ID {
		t.Fatalf("回退后只应保留新任务为进行中，实际进行中任务数 %d", len(active))
	}
}
