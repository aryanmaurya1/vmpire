package api

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8sfake "k8s.io/client-go/kubernetes/fake"

	"github.com/aryanmaurya1/vmpire/internal/kube"
)

func newTestKubeClient(objs ...runtime.Object) *kube.Client {
	scheme := runtime.NewScheme()
	gvrToListKind := map[schema.GroupVersionResource]string{
		{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines"}:                "VirtualMachineList",
		{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachineinstances"}:        "VirtualMachineInstanceList",
		{Group: "k8s.cni.cncf.io", Version: "v1", Resource: "network-attachment-definitions"}: "NetworkAttachmentDefinitionList",
	}
	return &kube.Client{
		Dynamic: dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, gvrToListKind, objs...),
		Typed:   k8sfake.NewClientset(),
	}
}

func makeUnstructuredVM(ns, name string, protected bool) *unstructured.Unstructured {
	annotations := map[string]any{}
	if protected {
		annotations["vmpire.io/protected"] = "true"
	}
	return &unstructured.Unstructured{
		Object: map[string]any{
			"apiVersion": "kubevirt.io/v1",
			"kind":       "VirtualMachine",
			"metadata": map[string]any{
				"name":        name,
				"namespace":   ns,
				"annotations": annotations,
			},
			"spec": map[string]any{
				"runStrategy": "Always",
				"template": map[string]any{
					"spec": map[string]any{
						"domain": map[string]any{
							"cpu":    map[string]any{"cores": int64(2)},
							"memory": map[string]any{"guest": "2Gi"},
						},
					},
				},
			},
			"status": map[string]any{
				"printableStatus": "Running",
				"ready":           true,
			},
		},
	}
}

func newAuthedTestServer(t *testing.T, objs ...runtime.Object) (*http.ServeMux, *http.Cookie) {
	t.Helper()
	authCfg, err := NewAuthConfig("admin", "secret-pass", "test-session-secret")
	if err != nil {
		t.Fatalf("NewAuthConfig: %v", err)
	}
	srv := NewServer(newTestKubeClient(objs...), authCfg)
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	cookie := &http.Cookie{
		Name:  sessionCookieName,
		Value: srv.signSession("admin", time.Now().Add(time.Hour)),
	}
	return mux, cookie
}

func TestTemplatesListAndVMCRUDHandlers(t *testing.T) {
	mux, cookie := newAuthedTestServer(t, makeUnstructuredVM("default", "web-01", false))

	// GET /api/templates
	req := httptest.NewRequest(http.MethodGet, "/api/templates", nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/templates: status %d", rec.Code)
	}
	var tplResp struct {
		Count int `json:"count"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &tplResp); err != nil || tplResp.Count == 0 {
		t.Fatalf("unexpected templates response: %s (err=%v)", rec.Body.String(), err)
	}

	// GET /api/vms
	req = httptest.NewRequest(http.MethodGet, "/api/vms", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/vms: status %d (%s)", rec.Code, rec.Body.String())
	}
	var listResp struct {
		Items []kube.VM `json:"items"`
		Count int       `json:"count"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode /api/vms: %v", err)
	}
	if listResp.Count != 1 || listResp.Items[0].Name != "web-01" {
		t.Fatalf("unexpected VM list: %+v", listResp)
	}

	// POST /api/vms/{ns}/{name}/protect -> protect, then verify delete is blocked and unprotect checks password.
	req = httptest.NewRequest(http.MethodPost, "/api/vms/default/web-01/protect", strings.NewReader(`{"protected":true}`))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("protect VM: status %d (%s)", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodDelete, "/api/vms/default/web-01", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 deleting protected VM, got %d", rec.Code)
	}

	// Unprotect with wrong password -> 403.
	req = httptest.NewRequest(http.MethodPost, "/api/vms/default/web-01/protect", strings.NewReader(`{"protected":false,"password":"wrong"}`))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 unprotecting with wrong password, got %d", rec.Code)
	}

	// Unprotect with right password -> 200, then delete -> 200.
	req = httptest.NewRequest(http.MethodPost, "/api/vms/default/web-01/protect", strings.NewReader(`{"protected":false,"password":"secret-pass"}`))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("unprotect VM: status %d (%s)", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodDelete, "/api/vms/default/web-01", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete VM: status %d (%s)", rec.Code, rec.Body.String())
	}

	// Invalid action -> 400.
	req = httptest.NewRequest(http.MethodPost, "/api/vms/default/web-01/explode", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid action, got %d", rec.Code)
	}
}

func TestVMEventsSSEShutdownViaBaseContext(t *testing.T) {
	mux, cookie := newAuthedTestServer(t, makeUnstructuredVM("default", "sse-vm", false))

	baseCtx, cancelBase := context.WithCancel(context.Background())
	defer cancelBase()

	ts := httptest.NewUnstartedServer(SecurityHeaders(mux))
	ts.Config.BaseContext = func(net.Listener) context.Context { return baseCtx }
	ts.Start()
	defer ts.Close()

	req, err := http.NewRequest(http.MethodGet, ts.URL+"/api/vms/events", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.AddCookie(cookie)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("connect SSE: %v", err)
	}
	defer resp.Body.Close()

	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("expected text/event-stream, got %q", ct)
	}

	reader := bufio.NewReader(resp.Body)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read initial SSE event: %v", err)
		}
		if strings.HasPrefix(line, "data: ") {
			if !strings.Contains(line, `"sse-vm"`) {
				t.Fatalf("expected sse-vm in initial SSE payload, got %q", line)
			}
			break
		}
	}

	cancelBase()
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancelShutdown()

	start := time.Now()
	if err := ts.Config.Shutdown(shutdownCtx); err != nil {
		t.Fatalf("Shutdown failed with active SSE client: %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("Shutdown took too long (%v); SSE handler did not exit on BaseContext cancel", elapsed)
	}
}
