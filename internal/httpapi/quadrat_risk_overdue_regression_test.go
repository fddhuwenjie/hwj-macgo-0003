package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"coral-nursery/internal/domain"
	"coral-nursery/internal/service"
	"coral-nursery/internal/storage"
)

type riskTestClock struct {
	now time.Time
}

func (c *riskTestClock) Now() time.Time { return c.now }

func TestOverdueHealthyObservationAppearsInRiskQuery(t *testing.T) {
	ctx := context.Background()
	clock := &riskTestClock{now: time.Date(2024, 4, 12, 12, 0, 0, 0, time.UTC)}
	svc := service.NewCoralService(storage.NewMemoryStore(), clock)

	quadrat, err := svc.AddQuadrat(ctx, "北区样方", "Acropora", 10, 15)
	if err != nil {
		t.Fatal(err)
	}
	rack, err := svc.AddRack(ctx, "苗圃架", 1)
	if err != nil {
		t.Fatal(err)
	}
	coral, err := svc.CreateCoral(ctx, "Acropora", 12)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.PlaceCoralInRack(ctx, coral.ID, rack.ID); err != nil {
		t.Fatal(err)
	}
	task, err := svc.CreateTransplantTask(ctx, coral.ID, quadrat.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.CompleteTransplant(ctx, task.ID); err != nil {
		t.Fatal(err)
	}

	observedAt := clock.now.Add(-48 * time.Hour)
	if _, err := svc.AddObservationAt(ctx, coral.ID, "潜水员甲", 12.5, domain.HealthStatusAlive, observedAt, "状态正常"); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	NewServer(svc).RegisterRoutes(mux)
	req := httptest.NewRequest(http.MethodGet, "/quadrats/risks?minimum_rate=50&overdue_hours=24", nil)
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	var risks []service.QuadratRisk
	if err := json.Unmarshal(recorder.Body.Bytes(), &risks); err != nil {
		t.Fatal(err)
	}
	if len(risks) != 1 {
		t.Fatalf("expected overdue quadrat in risk result, got %+v", risks)
	}
	if risks[0].QuadratID != quadrat.ID || !risks[0].ObservationOverdue || risks[0].SurvivalRate != 100 {
		t.Fatalf("unexpected overdue risk: %+v", risks[0])
	}
}
