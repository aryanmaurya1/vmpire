package kube

import (
	"context"
	"errors"
	"testing"

	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8sfake "k8s.io/client-go/kubernetes/fake"
)

func newFakeClient(dynObjs []runtime.Object, typedObjs ...runtime.Object) *Client {
	scheme := runtime.NewScheme()
	gvrToListKind := map[schema.GroupVersionResource]string{
		vmGVR:  "VirtualMachineList",
		vmiGVR: "VirtualMachineInstanceList",
		nadGVR: "NetworkAttachmentDefinitionList",
	}
	return &Client{
		Dynamic: dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, gvrToListKind, dynObjs...),
		Typed:   k8sfake.NewClientset(typedObjs...),
	}
}

func TestValidateImageURL(t *testing.T) {
	if got, err := validateImageURL(" https://example.com/img.qcow2 "); err != nil || got != "https://example.com/img.qcow2" {
		t.Fatalf("expected valid https URL, got (%q, %v)", got, err)
	}
	for _, bad := range []string{"", "   ", "ftp://example.com/a.img", "javascript:alert(1)", "https://"} {
		if _, err := validateImageURL(bad); !errors.Is(err, ErrInvalidVMUpdate) {
			t.Fatalf("expected ErrInvalidVMUpdate for %q, got %v", bad, err)
		}
	}
}

func TestListStorageClassesAndNetworks(t *testing.T) {
	scA := &storagev1.StorageClass{
		ObjectMeta: metav1.ObjectMeta{
			Name:        "local-path",
			Annotations: map[string]string{"storageclass.kubernetes.io/is-default-class": "true"},
		},
	}
	scB := &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: "ceph-rbd"}}
	nad := &unstructured.Unstructured{
		Object: map[string]any{
			"apiVersion": "k8s.cni.cncf.io/v1",
			"kind":       "NetworkAttachmentDefinition",
			"metadata":   map[string]any{"name": "vlan10", "namespace": "default"},
		},
	}

	client := newFakeClient(nil, scA, scB)
	if _, err := client.Dynamic.Resource(nadGVR).Namespace("default").Create(context.Background(), nad, metav1.CreateOptions{}); err != nil {
		t.Fatalf("create test NAD: %v", err)
	}
	classes, err := client.ListStorageClasses(context.Background())
	if err != nil {
		t.Fatalf("ListStorageClasses: %v", err)
	}
	if len(classes) != 2 || classes[0].Name != "ceph-rbd" || classes[1].Name != "local-path" || !classes[1].IsDefault {
		t.Fatalf("unexpected storage classes: %+v", classes)
	}

	nets, err := client.ListNetworks(context.Background())
	if err != nil {
		t.Fatalf("ListNetworks: %v", err)
	}
	if len(nets) != 1 || nets[0] != "default/vlan10" {
		t.Fatalf("unexpected networks: %+v", nets)
	}
}

func TestListAndGetVMMergesVMIAndPVC(t *testing.T) {
	vmObj := &unstructured.Unstructured{
		Object: map[string]any{
			"apiVersion": "kubevirt.io/v1",
			"kind":       "VirtualMachine",
			"metadata": map[string]any{
				"name":      "app-vm",
				"namespace": "prod",
			},
			"spec": map[string]any{
				"runStrategy": "Always",
				"template": map[string]any{
					"spec": map[string]any{
						"domain": map[string]any{
							"cpu":    map[string]any{"cores": int64(2)},
							"memory": map[string]any{"guest": "4Gi"},
							"devices": map[string]any{
								"disks": []any{
									map[string]any{"name": "rootdisk", "disk": map[string]any{"bus": "virtio"}},
								},
							},
						},
						"volumes": []any{
							map[string]any{
								"name":                  "rootdisk",
								"persistentVolumeClaim": map[string]any{"claimName": "app-vm-rootdisk"},
							},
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
	vmiObj := &unstructured.Unstructured{
		Object: map[string]any{
			"apiVersion": "kubevirt.io/v1",
			"kind":       "VirtualMachineInstance",
			"metadata": map[string]any{
				"name":      "app-vm",
				"namespace": "prod",
			},
			"status": map[string]any{
				"phase":    "Running",
				"nodeName": "node-1",
				"interfaces": []any{
					map[string]any{"name": "default", "ipAddress": "10.244.1.15"},
				},
			},
		},
	}
	pvc := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Name: "app-vm-rootdisk", Namespace: "prod"},
		Status: corev1.PersistentVolumeClaimStatus{
			Phase:    corev1.ClaimBound,
			Capacity: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("20Gi")},
		},
	}

	client := newFakeClient([]runtime.Object{vmObj, vmiObj}, pvc)
	vms, err := client.ListVMs(context.Background(), "")
	if err != nil {
		t.Fatalf("ListVMs: %v", err)
	}
	if len(vms) != 1 {
		t.Fatalf("expected 1 VM, got %d", len(vms))
	}
	if vms[0].Node != "node-1" || len(vms[0].IPs) != 1 || vms[0].IPs[0] != "10.244.1.15" || vms[0].Disk != "20Gi" {
		t.Fatalf("unexpected merged VM summary: %+v", vms[0])
	}

	detail, err := client.GetVM(context.Background(), "prod", "app-vm")
	if err != nil {
		t.Fatalf("GetVM: %v", err)
	}
	if detail.CPUCores != 2 || detail.MemoryGuest != "4Gi" || len(detail.Disks) != 1 || detail.Disks[0].Size != "20Gi" {
		t.Fatalf("unexpected VMDetail: %+v", detail)
	}
}

func TestProvisionUpdateProtectAndDeleteVM(t *testing.T) {
	client := newFakeClient(nil)
	ctx := context.Background()

	// Unknown template without custom URL -> ErrInvalidVMUpdate.
	if _, err := client.ProvisionFromTemplate(ctx, ProvisionRequest{TemplateID: "does-not-exist"}); !errors.Is(err, ErrInvalidVMUpdate) {
		t.Fatalf("expected ErrInvalidVMUpdate for unknown template, got %v", err)
	}

	// Provision valid VM from built-in template.
	cpu := int64(2)
	vm, err := client.ProvisionFromTemplate(ctx, ProvisionRequest{
		TemplateID: "alpine-321-mini",
		Name:       "test-vm",
		Namespace:  "default",
		CPU:        &cpu,
		Memory:     "1Gi",
		Disk:       "8Gi",
	})
	if err != nil {
		t.Fatalf("ProvisionFromTemplate: %v", err)
	}
	if vm.Name != "test-vm" || vm.Namespace != "default" {
		t.Fatalf("unexpected provisioned VM: %+v", vm)
	}

	// Update CPU, memory, and labels.
	newCPU := int64(4)
	newMem := "2Gi"
	updated, err := client.UpdateVM(ctx, "default", "test-vm", VMUpdate{
		CPU:    &newCPU,
		Memory: &newMem,
		Labels: map[string]string{"env": "dev"},
	})
	if err != nil {
		t.Fatalf("UpdateVM: %v", err)
	}
	if updated.CPUCores != 4 || updated.MemoryGuest != "2Gi" || updated.Labels["env"] != "dev" {
		t.Fatalf("unexpected updated VM: %+v", updated)
	}

	// Protect VM -> blocks update and delete.
	if err := client.SetVMProtected(ctx, "default", "test-vm", true); err != nil {
		t.Fatalf("SetVMProtected(true): %v", err)
	}
	if err := client.DeleteVM(ctx, "default", "test-vm"); !errors.Is(err, ErrInvalidVMUpdate) {
		t.Fatalf("expected ErrInvalidVMUpdate deleting protected VM, got %v", err)
	}

	// Unprotect -> delete succeeds.
	if err := client.SetVMProtected(ctx, "default", "test-vm", false); err != nil {
		t.Fatalf("SetVMProtected(false): %v", err)
	}
	if err := client.DeleteVM(ctx, "default", "test-vm"); err != nil {
		t.Fatalf("DeleteVM: %v", err)
	}
}
