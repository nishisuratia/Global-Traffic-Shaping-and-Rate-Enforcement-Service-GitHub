package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/gorilla/mux"
)

// APIResponse represents a standard API response
type APIResponse struct {
	Allowed  bool  `json:"allowed"`
	Remaining int64 `json:"remaining,omitempty"`
	Error    string `json:"error,omitempty"`
}

// Server wraps the HTTP server and traffic shaping service
type Server struct {
	service *TrafficShapingService
	router  *mux.Router
}

// NewServer creates a new HTTP server
func NewServer(service *TrafficShapingService) *Server {
	s := &Server{
		service: service,
		router:  mux.NewRouter(),
	}
	s.setupRoutes()
	return s
}

// setupRoutes configures HTTP routes
func (s *Server) setupRoutes() {
	s.router.HandleFunc("/health", s.healthHandler).Methods("GET")
	s.router.HandleFunc("/quota/check", s.checkQuotaHandler).Methods("POST")
	s.router.HandleFunc("/quota/remaining", s.getRemainingHandler).Methods("GET")
	s.router.HandleFunc("/quota/register", s.registerQuotaHandler).Methods("POST")
}

// healthHandler returns server health status
func (s *Server) healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "healthy"})
}

// checkQuotaHandler checks if a request is allowed
func (s *Server) checkQuotaHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID    string `json:"user_id"`
		ServiceID string `json:"service_id"`
	}
	
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	
	if req.UserID == "" || req.ServiceID == "" {
		respondError(w, http.StatusBadRequest, "user_id and service_id are required")
		return
	}
	
	ctx, cancel := context.WithTimeout(r.Context(), 100*time.Millisecond)
	defer cancel()
	
	allowed, err := s.service.CheckQuota(ctx, req.UserID, req.ServiceID)
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	
	remaining, _ := s.service.GetRemainingQuota(ctx, req.UserID, req.ServiceID)
	
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(APIResponse{
		Allowed:   allowed,
		Remaining: remaining,
	})
}

// getRemainingHandler returns remaining quota
func (s *Server) getRemainingHandler(w http.ResponseWriter, r *http.Request) {
	userID := r.URL.Query().Get("user_id")
	serviceID := r.URL.Query().Get("service_id")
	
	if userID == "" || serviceID == "" {
		respondError(w, http.StatusBadRequest, "user_id and service_id are required")
		return
	}
	
	ctx, cancel := context.WithTimeout(r.Context(), 100*time.Millisecond)
	defer cancel()
	
	remaining, err := s.service.GetRemainingQuota(ctx, userID, serviceID)
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(APIResponse{
		Remaining: remaining,
	})
}

// registerQuotaHandler registers a new quota configuration
func (s *Server) registerQuotaHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID     string  `json:"user_id"`
		ServiceID  string  `json:"service_id"`
		Limit      int64   `json:"limit"`
		Window     string  `json:"window"` // e.g., "1m", "1h", "30s"
		Algorithm  string  `json:"algorithm"`
		RefillRate float64 `json:"refill_rate"`
	}
	
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	
	if req.UserID == "" || req.ServiceID == "" {
		respondError(w, http.StatusBadRequest, "user_id and service_id are required")
		return
	}
	
	config := &QuotaConfig{
		UserID:     req.UserID,
		ServiceID:  req.ServiceID,
		Limit:      req.Limit,
		Algorithm:  req.Algorithm,
		RefillRate: req.RefillRate,
	}
	
	// Parse window duration if provided
	if req.Window != "" {
		window, err := time.ParseDuration(req.Window)
		if err != nil {
			respondError(w, http.StatusBadRequest, fmt.Sprintf("invalid window duration: %v", err))
			return
		}
		config.Window = window
	}
	
	if err := s.service.RegisterQuota(config); err != nil {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "registered"})
}

// respondError sends an error response
func respondError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(APIResponse{
		Error: message,
	})
}

// ServeHTTP implements http.Handler
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.router.ServeHTTP(w, r)
}

