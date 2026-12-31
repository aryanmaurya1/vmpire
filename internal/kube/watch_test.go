package kube

import (
	"context"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
)

func TestSubscribeVMsDeliversInitialSnapshotAndUpdates(t *testing.T) {
	initial := &unstructured.Unstructured{
		Object: map[string]any{
			"apiVersion": "kubevirt.io/v1",
			"kind":       "VirtualMachine",
			"metadata": map[string]any{
				"name":      "vm-one",
				"namespace": "default",
			},
			"status": map[string]any{
				"printableStatus": "Running",
				"ready":           true,
			},
		},
	}

	client := newFakeClient([]runtime.Object{initial})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	updates := client.SubscribeVMs(ctx, "default")

	select {
	case snap := <-updates:
		if len(snap) != 1 || snap[0].Name != "vm-one" {
			t.Fatalf("unexpected initial snapshot: %+v", snap)
		}
	case <-ctx.Done():
		t.Fatal("timed out waiting for initial VM snapshot")
	}

	added := &unstructured.Unstructured{
		Object: map[string]any{
			"apiVersion": "kubevirt.io/v1",
			"kind":       "VirtualMachine",
			"metadata": map[string]any{
				"name":      "vm-two",
				"namespace": "default",
			},
			"status": map[string]any{
				"printableStatus": "Stopped",
			},
		},
	}
	if _, err := client.Dynamic.Resource(vmGVR).Namespace("default").Create(ctx, added, metav1.CreateOptions{}); err != nil {
		t.Fatalf("create second VM: %v", err)
	}

	deadline := time.After(2 * time.Second)
	for {
		select {
		case snap, ok := <-updates:
			if !ok {
				t.Fatal("updates channel closed unexpectedly")
			}
			if len(snap) == 2 {
				cancel()
				return
			}
		case <-deadline:
			t.Fatal("timed out waiting for updated VM snapshot containing 2 VMs")
		}
	}
}
