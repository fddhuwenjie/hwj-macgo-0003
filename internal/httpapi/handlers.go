package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"coral-nursery/internal/domain"
	"coral-nursery/internal/service"
)

type Server struct {
	svc service.CoralServiceInterface
}

func NewServer(svc service.CoralServiceInterface) *Server {
	return &Server{svc: svc}
}

func (s *Server) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/corals", s.handleCorals)
	mux.HandleFunc("/corals/", s.handleCoralByID)
	mux.HandleFunc("/racks", s.handleRacks)
	mux.HandleFunc("/quadrats", s.handleQuadrats)
	mux.HandleFunc("/tasks", s.handleTasks)
	mux.HandleFunc("/tasks/", s.handleTaskByID)
	mux.HandleFunc("/quadrats/survival-rate", s.handleSurvivalRate)
	mux.HandleFunc("/quadrats/risks", s.handleQuadratRisks)
}

func (s *Server) handleCorals(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		var req struct {
			Species string  `json:"species"`
			SizeCM  float64 `json:"size_cm"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		coral, err := s.svc.CreateCoral(r.Context(), req.Species, req.SizeCM)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, coral)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleCoralByID(w http.ResponseWriter, r *http.Request) {
	path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/corals/"), "/")
	parts := strings.Split(path, "/")
	if len(parts) == 0 || parts[0] == "" {
		http.Error(w, "missing coral id", http.StatusBadRequest)
		return
	}
	id := parts[0]
	switch r.Method {
	case http.MethodGet:
		if len(parts) != 1 {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		coral, err := s.svc.GetCoral(r.Context(), id)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, coral)
	case http.MethodPost:
		// 入架: /corals/{id}/rack
		if len(parts) == 2 && parts[1] == "rack" {
			var req struct {
				RackID string `json:"rack_id"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, "invalid request body", http.StatusBadRequest)
				return
			}
			if err := s.svc.PlaceCoralInRack(r.Context(), id, req.RackID); err != nil {
				writeError(w, err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		// 添加观察: /corals/{id}/observations
		if len(parts) == 2 && parts[1] == "observations" {
			var req struct {
				Observer   string              `json:"observer"`
				LengthCM   float64             `json:"length_cm"`
				Health     domain.HealthStatus `json:"health"`
				ObservedAt string              `json:"observed_at"`
				Notes      string              `json:"notes"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, "invalid request body", http.StatusBadRequest)
				return
			}
			observedAt, err := time.Parse(time.RFC3339, req.ObservedAt)
			if err != nil {
				http.Error(w, "invalid observed_at format, expect RFC3339", http.StatusBadRequest)
				return
			}
			obs, err := s.svc.AddObservationAt(r.Context(), id, req.Observer, req.LengthCM, req.Health, observedAt, req.Notes)
			if err != nil {
				writeError(w, err)
				return
			}
			writeJSON(w, http.StatusCreated, obs)
			return
		}
		http.Error(w, "not found", http.StatusNotFound)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleRacks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Name     string `json:"name"`
		Capacity int    `json:"capacity"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	rack, err := s.svc.AddRack(r.Context(), req.Name, req.Capacity)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rack)
}

func (s *Server) handleQuadrats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Name          string  `json:"name"`
		TargetSpecies string  `json:"target_species"`
		MinSizeCM     float64 `json:"min_size_cm"`
		MaxSizeCM     float64 `json:"max_size_cm"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	quadrat, err := s.svc.AddQuadrat(r.Context(), req.Name, req.TargetSpecies, req.MinSizeCM, req.MaxSizeCM)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, quadrat)
}

func (s *Server) handleTasks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		CoralID         string `json:"coral_id"`
		TargetQuadratID string `json:"target_quadrat_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	task, err := s.svc.CreateTransplantTask(r.Context(), req.CoralID, req.TargetQuadratID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, task)
}

func (s *Server) handleTaskByID(w http.ResponseWriter, r *http.Request) {
	// /tasks/{id}/complete 或 /tasks/{id}/rollback
	path := strings.TrimPrefix(r.URL.Path, "/tasks/")
	parts := strings.Split(path, "/")
	if len(parts) < 2 {
		http.Error(w, "invalid path", http.StatusBadRequest)
		return
	}
	taskID := parts[0]
	action := parts[1]
	switch action {
	case "complete":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if err := s.svc.CompleteTransplant(r.Context(), taskID); err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case "rollback":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Reason string `json:"reason"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		if err := s.svc.RollbackTransplant(r.Context(), taskID, req.Reason); err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "not found", http.StatusNotFound)
	}
}

func (s *Server) handleSurvivalRate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	result, err := s.svc.ListQuadratsWithSurvivalRate(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleQuadratRisks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	minimumRate := 100.0
	if raw := r.URL.Query().Get("minimum_rate"); raw != "" {
		value, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			http.Error(w, "invalid minimum_rate", http.StatusBadRequest)
			return
		}
		minimumRate = value
	}
	overdueHours := 168.0
	if raw := r.URL.Query().Get("overdue_hours"); raw != "" {
		value, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			http.Error(w, "invalid overdue_hours", http.StatusBadRequest)
			return
		}
		overdueHours = value
	}
	result, err := s.svc.ListQuadratRisks(r.Context(), minimumRate, time.Duration(overdueHours*float64(time.Hour)))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch err {
	case domain.ErrNotFound:
		status = http.StatusNotFound
	case domain.ErrInvalidState, domain.ErrInvalidInput, domain.ErrConstraintViolation:
		status = http.StatusBadRequest
	case domain.ErrConflict:
		status = http.StatusConflict
	}
	http.Error(w, err.Error(), status)
}
