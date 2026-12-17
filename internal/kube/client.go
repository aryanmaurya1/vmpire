package kube

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

var (
	vmGVR = schema.GroupVersionResource{
		Group:    "kubevirt.io",
		Version:  "v1",
		Resource: "virtualmachines",
	}
	vmiGVR = schema.GroupVersionResource{
		Group:    "kubevirt.io",
		Version:  "v1",
		Resource: "virtualmachineinstances",
	}
)

// VM represents a summary of a KubeVirt VirtualMachine merged with its VMI runtime state.
type VM struct {
	Name      string    `json:"name"`
	Namespace string    `json:"namespace"`
	Status    string    `json:"status"`
	Ready     bool      `json:"ready"`
	Node      string    `json:"node,omitempty"`
	IPs       []string  `json:"ips,omitempty"`
	CPU       string    `json:"cpu,omitempty"`
	Memory    string    `json:"memory,omitempty"`
	Disk      string    `json:"disk,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// Client wraps Kubernetes dynamic and typed clients for KubeVirt operations.
type Client struct {
	Dynamic dynamic.Interface
	Typed   kubernetes.Interface
}

// NewClient creates a Kubernetes client using in-cluster config or kubeconfig.
func NewClient() (*Client, error) {
	cfg, err := loadConfig()
	if err != nil {
		return nil, fmt.Errorf("load kubernetes config: %w", err)
	}

	dyn, err := dynamic.NewForConfig(cfg)
	if err != nil {
		return nil, fmt.Errorf("create dynamic client: %w", err)
	}

	typed, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, fmt.Errorf("create typed client: %w", err)
	}

	return &Client{
		Dynamic: dyn,
		Typed:   typed,
	}, nil
}

func loadConfig() (*rest.Config, error) {
	if cfg, err := rest.InClusterConfig(); err == nil {
		return cfg, nil
	}

	kubeconfig := os.Getenv("KUBECONFIG")
	if kubeconfig == "" {
		if home, err := os.UserHomeDir(); err == nil {
			kubeconfig = filepath.Join(home, ".kube", "config")
		}
	}

	return clientcmd.BuildConfigFromFlags("", kubeconfig)
}

// ListVMs lists KubeVirt VirtualMachines (all namespaces if namespace is empty)
// enriched with runtime details from matching VirtualMachineInstances.
func (c *Client) ListVMs(ctx context.Context, namespace string) ([]VM, error) {
	vmList, err := c.Dynamic.Resource(vmGVR).Namespace(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list virtualmachines: %w", err)
	}

	vmiList, err := c.Dynamic.Resource(vmiGVR).Namespace(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list virtualmachineinstances: %w", err)
	}

	vmiByKey := make(map[string]unstructured.Unstructured, len(vmiList.Items))
	for _, vmi := range vmiList.Items {
		key := vmi.GetNamespace() + "/" + vmi.GetName()
		vmiByKey[key] = vmi
	}

	pvcSizeByKey := make(map[string]string)
	if pvcList, err := c.Typed.CoreV1().PersistentVolumeClaims(namespace).List(ctx, metav1.ListOptions{}); err == nil {
		for _, pvc := range pvcList.Items {
			key := pvc.Namespace + "/" + pvc.Name
			if qty, ok := pvc.Status.Capacity[corev1.ResourceStorage]; ok && !qty.IsZero() {
				pvcSizeByKey[key] = qty.String()
			} else if qty, ok := pvc.Spec.Resources.Requests[corev1.ResourceStorage]; ok && !qty.IsZero() {
				pvcSizeByKey[key] = qty.String()
			}
		}
	}

	vms := make([]VM, 0, len(vmList.Items))
	for _, item := range vmList.Items {
		key := item.GetNamespace() + "/" + item.GetName()
		vmi, hasVMI := vmiByKey[key]
		vms = append(vms, buildVM(item, vmi, hasVMI, pvcSizeByKey))
	}

	sort.Slice(vms, func(i, j int) bool {
		if vms[i].Namespace != vms[j].Namespace {
			return vms[i].Namespace < vms[j].Namespace
		}
		return vms[i].Name < vms[j].Name
	})

	return vms, nil
}

// VMAction executes a KubeVirt VirtualMachine power subresource ("start", "stop", or "restart").
func (c *Client) VMAction(ctx context.Context, namespace, name, action string) error {
	switch action {
	case "start", "stop", "restart":
	default:
		return fmt.Errorf("unsupported action %q", action)
	}

	res := c.Typed.Discovery().RESTClient().
		Put().
		AbsPath("apis", "subresources.kubevirt.io", "v1", "namespaces", namespace, "virtualmachines", name, action).
		Do(ctx)
	if err := res.Error(); err != nil {
		return fmt.Errorf("%s vm %s/%s: %w", action, namespace, name, err)
	}
	return nil
}

func buildVM(vmObj, vmiObj unstructured.Unstructured, hasVMI bool, pvcSizeByKey map[string]string) VM {
	vm := VM{
		Name:      vmObj.GetName(),
		Namespace: vmObj.GetNamespace(),
		CreatedAt: vmObj.GetCreationTimestamp().Time,
	}

	if status, ok, _ := unstructured.NestedString(vmObj.Object, "status", "printableStatus"); ok && status != "" {
		vm.Status = status
	} else if hasVMI {
		if phase, ok, _ := unstructured.NestedString(vmiObj.Object, "status", "phase"); ok && phase != "" {
			vm.Status = phase
		}
	}
	if vm.Status == "" {
		vm.Status = "Unknown"
	}

	if ready, ok, _ := unstructured.NestedBool(vmObj.Object, "status", "ready"); ok {
		vm.Ready = ready
	}

	if hasVMI {
		if vmiDomain, ok, _ := unstructured.NestedMap(vmiObj.Object, "spec", "domain"); ok {
			vm.CPU = extractCPU(vmiDomain)
			vm.Memory = extractMemory(vmiDomain)
		}
		if node, ok, _ := unstructured.NestedString(vmiObj.Object, "status", "nodeName"); ok {
			vm.Node = node
		}
		vm.IPs = extractIPs(vmiObj)
	}

	if vm.CPU == "" || vm.Memory == "" {
		if vmDomain, ok, _ := unstructured.NestedMap(vmObj.Object, "spec", "template", "spec", "domain"); ok {
			if vm.CPU == "" {
				vm.CPU = extractCPU(vmDomain)
			}
			if vm.Memory == "" {
				vm.Memory = extractMemory(vmDomain)
			}
		}
	}

	vm.Disk = extractBootDiskSize(vmObj, vmiObj, hasVMI, pvcSizeByKey)

	return vm
}

func extractBootDiskSize(vmObj, vmiObj unstructured.Unstructured, hasVMI bool, pvcSizeByKey map[string]string) string {
	bootDiskName := findBootDiskName(vmObj)
	if bootDiskName == "" && hasVMI {
		bootDiskName = findBootDiskNameFromDomain(vmiObj, "spec", "domain")
	}
	if bootDiskName == "" {
		return ""
	}

	claimName := findVolumeClaimName(vmObj, bootDiskName, "spec", "template", "spec", "volumes")
	if claimName == "" && hasVMI {
		claimName = findVolumeClaimName(vmiObj, bootDiskName, "spec", "volumes")
	}
	if claimName == "" {
		return ""
	}

	if size, ok := pvcSizeByKey[vmObj.GetNamespace()+"/"+claimName]; ok {
		return size
	}
	return ""
}

func findBootDiskName(vmObj unstructured.Unstructured) string {
	return findBootDiskNameFromDomain(vmObj, "spec", "template", "spec", "domain")
}

func findBootDiskNameFromDomain(obj unstructured.Unstructured, domainPath ...string) string {
	disksPath := append(domainPath, "devices", "disks")
	disks, ok, _ := unstructured.NestedSlice(obj.Object, disksPath...)
	if !ok || len(disks) == 0 {
		return ""
	}

	var bestName string
	var bestOrder int64 = 1<<62 - 1
	var firstName string

	for _, raw := range disks {
		d, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		name, _ := d["name"].(string)
		if name == "" {
			continue
		}
		if firstName == "" {
			firstName = name
		}
		if order, ok := d["bootOrder"].(int64); ok && order < bestOrder {
			bestOrder = order
			bestName = name
		}
	}

	if bestName != "" {
		return bestName
	}
	return firstName
}

func findVolumeClaimName(obj unstructured.Unstructured, volumeName string, volumesPath ...string) string {
	volumes, ok, _ := unstructured.NestedSlice(obj.Object, volumesPath...)
	if !ok {
		return ""
	}

	for _, raw := range volumes {
		v, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if name, _ := v["name"].(string); name != volumeName {
			continue
		}
		if pvc, ok := v["persistentVolumeClaim"].(map[string]any); ok {
			if claimName, _ := pvc["claimName"].(string); claimName != "" {
				return claimName
			}
		}
		if dv, ok := v["dataVolume"].(map[string]any); ok {
			if dvName, _ := dv["name"].(string); dvName != "" {
				return dvName
			}
		}
	}
	return ""
}

func extractCPU(domain map[string]any) string {
	cores, hasCores, _ := unstructured.NestedInt64(domain, "cpu", "cores")
	sockets, hasSockets, _ := unstructured.NestedInt64(domain, "cpu", "sockets")
	threads, hasThreads, _ := unstructured.NestedInt64(domain, "cpu", "threads")

	if hasCores || hasSockets || hasThreads {
		if cores <= 0 {
			cores = 1
		}
		if sockets <= 0 {
			sockets = 1
		}
		if threads <= 0 {
			threads = 1
		}
		return fmt.Sprintf("%d vCPU", cores*sockets*threads)
	}

	if reqCPU, ok, _ := unstructured.NestedString(domain, "resources", "requests", "cpu"); ok && reqCPU != "" {
		return reqCPU
	}
	return ""
}

func extractMemory(domain map[string]any) string {
	if guest, ok, _ := unstructured.NestedString(domain, "memory", "guest"); ok && guest != "" {
		return guest
	}
	if reqMem, ok, _ := unstructured.NestedString(domain, "resources", "requests", "memory"); ok && reqMem != "" {
		return reqMem
	}
	return ""
}

func extractIPs(vmiObj unstructured.Unstructured) []string {
	ifaces, ok, _ := unstructured.NestedSlice(vmiObj.Object, "status", "interfaces")
	if !ok {
		return nil
	}

	var ips []string
	seen := make(map[string]struct{})
	for _, raw := range ifaces {
		iface, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		ip, _ := iface["ipAddress"].(string)
		if ip == "" {
			continue
		}
		if _, exists := seen[ip]; !exists {
			seen[ip] = struct{}{}
			ips = append(ips, ip)
		}
	}
	return ips
}
