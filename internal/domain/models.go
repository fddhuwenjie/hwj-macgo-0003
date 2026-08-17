package domain

import (
	"context"
	"time"
)

type CoralStatus string

const (
	CoralStatusNursery     CoralStatus = "nursery"
	CoralStatusInRack      CoralStatus = "in_rack"
	CoralStatusInTransit   CoralStatus = "in_transit"
	CoralStatusTransplanted CoralStatus = "transplanted"
)

type HealthStatus string

const (
	HealthStatusAlive HealthStatus = "alive"
	HealthStatusDead  HealthStatus = "dead"
)

type TaskStatus string

const (
	TaskStatusPending    TaskStatus = "pending"
	TaskStatusInProgress TaskStatus = "in_progress"
	TaskStatusCompleted  TaskStatus = "completed"
	TaskStatusRolledBack TaskStatus = "rolled_back"
)

type Coral struct {
	ID        string      `json:"id"`
	Species   string      `json:"species"`
	SizeCM    float64     `json:"size_cm"`
	Status    CoralStatus `json:"status"`
	RackID    *string     `json:"rack_id,omitempty"`
	QuadratID *string     `json:"quadrat_id,omitempty"`
	CreatedAt time.Time   `json:"created_at"`
	UpdatedAt time.Time   `json:"updated_at"`
}

type Rack struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Capacity  int       `json:"capacity"`
	CreatedAt time.Time `json:"created_at"`
}

type Quadrat struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	TargetSpecies string    `json:"target_species"`
	MinSizeCM     float64   `json:"min_size_cm"`
	MaxSizeCM     float64   `json:"max_size_cm"`
	CreatedAt     time.Time `json:"created_at"`
}

type Observation struct {
	ID         string       `json:"id"`
	CoralID    string       `json:"coral_id"`
	Observer   string       `json:"observer"`
	LengthCM   float64      `json:"length_cm"`
	Health     HealthStatus `json:"health"`
	ObservedAt time.Time    `json:"observed_at"`
	Notes      string       `json:"notes"`
	CreatedAt  time.Time    `json:"created_at"`
}

type TransplantTask struct {
	ID              string     `json:"id"`
	CoralID         string     `json:"coral_id"`
	FromRackID      string     `json:"from_rack_id"`
	TargetQuadratID string     `json:"target_quadrat_id"`
	Status          TaskStatus `json:"status"`
	Reason          string     `json:"reason,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	CompletedAt     *time.Time `json:"completed_at,omitempty"`
	RolledBackAt    *time.Time `json:"rolled_back_at,omitempty"`
}

type CoralFilter struct {
	Status    CoralStatus
	RackID    *string
	QuadratID *string
}

type TaskFilter struct {
	Status  TaskStatus
	CoralID string
}

type Store interface {
	CreateCoral(ctx context.Context, coral *Coral) error
	GetCoral(ctx context.Context, id string) (*Coral, error)
	UpdateCoral(ctx context.Context, coral *Coral) error
	ListCorals(ctx context.Context, filter CoralFilter) ([]*Coral, error)

	CreateRack(ctx context.Context, rack *Rack) error
	GetRack(ctx context.Context, id string) (*Rack, error)
	ListRacks(ctx context.Context) ([]*Rack, error)

	CreateQuadrat(ctx context.Context, quadrat *Quadrat) error
	GetQuadrat(ctx context.Context, id string) (*Quadrat, error)
	ListQuadrats(ctx context.Context) ([]*Quadrat, error)

	AddObservation(ctx context.Context, obs *Observation) error
	ListObservations(ctx context.Context, coralID string) ([]*Observation, error)

	CreateTask(ctx context.Context, task *TransplantTask) error
	GetTask(ctx context.Context, id string) (*TransplantTask, error)
	UpdateTask(ctx context.Context, task *TransplantTask) error
	ListTasks(ctx context.Context, filter TaskFilter) ([]*TransplantTask, error)
}
