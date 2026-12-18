package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"

	"github.com/aryanmaurya1/vmpire/internal/kube"
)

// Server exposes HTTP endpoints for managing VMs.
type Server struct {
	kube *kube.Client
	auth AuthConfig
}

// NewServer creates a new API server backed by the given Kubernetes client and auth config.
func NewServer(kubeClient *kube.Client, auth AuthConfig) *Server {
	return &Server{kube: kubeClient, auth: auth}
}

// RegisterRoutes registers API routes on the given ServeMux.
func (s *Server) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	mux.HandleFunc("GET /api/auth/me", s.handleMe)
	mux.HandleFunc("GET /api/vms", s.requireAuth(s.handleListVMs))
	mux.HandleFunc("GET /api/vms/{namespace}/{name}", s.requireAuth(s.handleGetVM))
	mux.HandleFunc("GET /api/vms/{namespace}/{name}/vnc", s.requireAuth(s.handleVMVNC))
	mux.HandleFunc("POST /api/vms/{namespace}/{name}/{action}", s.requireAuth(s.handleVMAction))
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleListVMs(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	namespace := r.URL.Query().Get("namespace")
	vms, err := s.kube.ListVMs(ctx, namespace)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": err.Error(),
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": vms,
		"count": len(vms),
	})
}

func (s *Server) handleGetVM(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue("namespace")
	name := r.PathValue("name")

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	vm, err := s.kube.GetVM(ctx, namespace, name)
	if err != nil {
		if apierrors.IsNotFound(err) {
			writeJSON(w, http.StatusNotFound, map[string]string{
				"error": "virtual machine not found",
			})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": err.Error(),
		})
		return
	}

	writeJSON(w, http.StatusOK, vm)
}

func (s *Server) handleVMVNC(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue("namespace")
	name := r.PathValue("name")

	proxy, err := s.kube.VNCProxy(namespace, name)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": err.Error(),
		})
		return
	}

	proxy.ServeHTTP(w, r)
}

func (s *Server) handleVMAction(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue("namespace")
	name := r.PathValue("name")
	action := r.PathValue("action")

	switch action {
	case "start", "stop", "restart":
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid action"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	if err := s.kube.VMAction(ctx, namespace, name, action); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": err.Error(),
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"status": "ok",
		"action": action,
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
