package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

const defaultCSP = "default-src 'self'; img-src 'self' data: blob:; connect-src 'self' ws: wss:; base-uri 'none'; form-action 'self'; frame-ancestors 'none'; object-src 'none'"

// SecurityHeaders wraps an http.Handler to attach baseline browser security headers.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", defaultCSP)
		next.ServeHTTP(w, r)
	})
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
	mux.HandleFunc("GET /api/vms/events", s.requireAuth(s.handleVMEvents))
	mux.HandleFunc("GET /api/templates", s.requireAuth(s.handleListTemplates))
	mux.HandleFunc("GET /api/networks", s.requireAuth(s.handleListNetworks))
	mux.HandleFunc("GET /api/storageclasses", s.requireAuth(s.handleListStorageClasses))
	mux.HandleFunc("POST /api/vms", s.requireAuth(s.handleProvisionVM))
	mux.HandleFunc("GET /api/vms/{namespace}/{name}", s.requireAuth(s.handleGetVM))
	mux.HandleFunc("PATCH /api/vms/{namespace}/{name}", s.requireAuth(s.handleUpdateVM))
	mux.HandleFunc("DELETE /api/vms/{namespace}/{name}", s.requireAuth(s.handleDeleteVM))
	mux.HandleFunc("POST /api/vms/{namespace}/{name}/protect", s.requireAuth(s.handleProtectVM))
	mux.HandleFunc("POST /api/vms/{namespace}/{name}/clone", s.requireAuth(s.handleCloneVM))
	mux.HandleFunc("GET /api/vms/{namespace}/{name}/vnc", s.requireAuth(s.handleVMVNC))
	mux.HandleFunc("GET /api/vms/{namespace}/{name}/console", s.requireAuth(s.handleVMConsole))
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

func (s *Server) handleListTemplates(w http.ResponseWriter, r *http.Request) {
	templates := kube.VMTemplates()
	writeJSON(w, http.StatusOK, map[string]any{
		"items": templates,
		"count": len(templates),
	})
}

func (s *Server) handleListNetworks(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	networks, err := s.kube.ListNetworks(ctx)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": err.Error(),
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": networks,
		"count": len(networks),
	})
}

func (s *Server) handleListStorageClasses(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	storageClasses, err := s.kube.ListStorageClasses(ctx)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": err.Error(),
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": storageClasses,
		"count": len(storageClasses),
	})
}

func (s *Server) handleProvisionVM(w http.ResponseWriter, r *http.Request) {
	var req kube.ProvisionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	vm, err := s.kube.ProvisionFromTemplate(ctx, req)
	if err != nil {
		if errors.Is(err, kube.ErrInvalidVMUpdate) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusCreated, vm)
}

func (s *Server) handleDeleteVM(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue("namespace")
	name := r.PathValue("name")

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	if err := s.kube.DeleteVM(ctx, namespace, name); err != nil {
		if errors.Is(err, kube.ErrInvalidVMUpdate) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if apierrors.IsNotFound(err) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "virtual machine not found"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleProtectVM(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue("namespace")
	name := r.PathValue("name")

	var req struct {
		Protected bool   `json:"protected"`
		Password  string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	if !req.Protected && !s.checkCredentials(s.auth.Username, req.Password) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "invalid password"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	if err := s.kube.SetVMProtected(ctx, namespace, name, req.Protected); err != nil {
		if apierrors.IsNotFound(err) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "virtual machine not found"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "ok",
		"protected": req.Protected,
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

func (s *Server) handleUpdateVM(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue("namespace")
	name := r.PathValue("name")

	var req kube.VMUpdate
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	updated, err := s.kube.UpdateVM(ctx, namespace, name, req)
	if err != nil {
		switch {
		case errors.Is(err, kube.ErrInvalidVMUpdate):
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		case apierrors.IsNotFound(err):
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "virtual machine not found"})
		case apierrors.IsInvalid(err), apierrors.IsBadRequest(err):
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		default:
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return
	}

	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleVMEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "streaming unsupported",
		})
		return
	}

	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()

	namespace := r.URL.Query().Get("namespace")
	updates := s.kube.SubscribeVMs(r.Context(), namespace)

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case vms, open := <-updates:
			if !open {
				return
			}
			payload, err := json.Marshal(map[string]any{
				"items": vms,
				"count": len(vms),
			})
			if err != nil {
				continue
			}
			if _, err := fmt.Fprintf(w, "event: vms\ndata: %s\n\n", payload); err != nil {
				return
			}
			flusher.Flush()
		case <-heartbeat.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (s *Server) handleCloneVM(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue("namespace")
	name := r.PathValue("name")

	var req kube.CloneRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	cloned, err := s.kube.CloneVM(ctx, namespace, name, req)
	if err != nil {
		switch {
		case errors.Is(err, kube.ErrInvalidVMUpdate):
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		case apierrors.IsNotFound(err):
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "virtual machine not found"})
		case apierrors.IsAlreadyExists(err):
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		default:
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return
	}

	writeJSON(w, http.StatusCreated, cloned)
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

func (s *Server) handleVMConsole(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue("namespace")
	name := r.PathValue("name")

	proxy, err := s.kube.SerialConsoleProxy(namespace, name)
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
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
