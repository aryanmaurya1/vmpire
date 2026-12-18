package kube

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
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

// VMDisk describes a virtual machine disk and its backing volume/PVC details.
type VMDisk struct {
	Name         string `json:"name"`
	BootOrder    int64  `json:"bootOrder,omitempty"`
	Bus          string `json:"bus,omitempty"`
	Type         string `json:"type,omitempty"`
	VolumeType   string `json:"volumeType,omitempty"`
	ClaimName    string `json:"claimName,omitempty"`
	Size         string `json:"size,omitempty"`
	StorageClass string `json:"storageClass,omitempty"`
	PVCStatus    string `json:"pvcStatus,omitempty"`
}

// VMInterface describes a virtual machine network interface.
type VMInterface struct {
	Name          string   `json:"name"`
	Network       string   `json:"network,omitempty"`
	Model         string   `json:"model,omitempty"`
	Type          string   `json:"type,omitempty"`
	MAC           string   `json:"mac,omitempty"`
	IPs           []string `json:"ips,omitempty"`
	InterfaceName string   `json:"interfaceName,omitempty"`
}

// VMCondition describes a status condition on the VM.
type VMCondition struct {
	Type               string `json:"type"`
	Status             string `json:"status"`
	Reason             string `json:"reason,omitempty"`
	Message            string `json:"message,omitempty"`
	LastTransitionTime string `json:"lastTransitionTime,omitempty"`
}

// VMDetail contains full runtime and specification details for a single VM.
type VMDetail struct {
	VM
	RunStrategy  string            `json:"runStrategy,omitempty"`
	MachineType  string            `json:"machineType,omitempty"`
	Instancetype string            `json:"instancetype,omitempty"`
	Preference   string            `json:"preference,omitempty"`
	GuestOS      string            `json:"guestOS,omitempty"`
	Hostname     string            `json:"hostname,omitempty"`
	Labels       map[string]string `json:"labels,omitempty"`
	Disks        []VMDisk          `json:"disks,omitempty"`
	Interfaces   []VMInterface     `json:"interfaces,omitempty"`
	Conditions   []VMCondition     `json:"conditions,omitempty"`
}

// Client wraps Kubernetes dynamic and typed clients for KubeVirt operations.
type Client struct {
	Config  *rest.Config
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
		Config:  cfg,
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
			if size := pvcSize(pvc); size != "" {
				pvcSizeByKey[pvc.Namespace+"/"+pvc.Name] = size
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

// GetVM returns detailed specification and runtime information for a single VM.
func (c *Client) GetVM(ctx context.Context, namespace, name string) (VMDetail, error) {
	vmObj, err := c.Dynamic.Resource(vmGVR).Namespace(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return VMDetail{}, err
	}

	var vmiObj unstructured.Unstructured
	hasVMI := false
	if vmi, err := c.Dynamic.Resource(vmiGVR).Namespace(namespace).Get(ctx, name, metav1.GetOptions{}); err == nil {
		vmiObj = *vmi
		hasVMI = true
	} else if !apierrors.IsNotFound(err) {
		return VMDetail{}, fmt.Errorf("get virtualmachineinstance: %w", err)
	}

	pvcSizeByKey := make(map[string]string)
	pvcByName := make(map[string]corev1.PersistentVolumeClaim)
	if pvcList, err := c.Typed.CoreV1().PersistentVolumeClaims(namespace).List(ctx, metav1.ListOptions{}); err == nil {
		for _, pvc := range pvcList.Items {
			pvcByName[pvc.Name] = pvc
			if size := pvcSize(pvc); size != "" {
				pvcSizeByKey[pvc.Namespace+"/"+pvc.Name] = size
			}
		}
	}

	detail := VMDetail{
		VM:     buildVM(*vmObj, vmiObj, hasVMI, pvcSizeByKey),
		Labels: vmObj.GetLabels(),
	}

	if rs, ok, _ := unstructured.NestedString(vmObj.Object, "spec", "runStrategy"); ok && rs != "" {
		detail.RunStrategy = rs
	} else if running, ok, _ := unstructured.NestedBool(vmObj.Object, "spec", "running"); ok {
		if running {
			detail.RunStrategy = "Always"
		} else {
			detail.RunStrategy = "Halted"
		}
	}

	if it, ok, _ := unstructured.NestedString(vmObj.Object, "spec", "instancetype", "name"); ok {
		detail.Instancetype = it
	}
	if pref, ok, _ := unstructured.NestedString(vmObj.Object, "spec", "preference", "name"); ok {
		detail.Preference = pref
	}

	if hasVMI {
		if mt, ok, _ := unstructured.NestedString(vmiObj.Object, "spec", "domain", "machine", "type"); ok {
			detail.MachineType = mt
		}
		if hn, ok, _ := unstructured.NestedString(vmiObj.Object, "spec", "hostname"); ok {
			detail.Hostname = hn
		}
		detail.GuestOS = extractGuestOS(vmiObj)
	}
	if detail.MachineType == "" {
		if mt, ok, _ := unstructured.NestedString(vmObj.Object, "spec", "template", "spec", "domain", "machine", "type"); ok {
			detail.MachineType = mt
		}
	}
	if detail.Hostname == "" {
		if hn, ok, _ := unstructured.NestedString(vmObj.Object, "spec", "template", "spec", "hostname"); ok {
			detail.Hostname = hn
		}
	}

	detail.Disks = extractDisks(*vmObj, vmiObj, hasVMI, pvcByName)
	detail.Interfaces = extractInterfaces(*vmObj, vmiObj, hasVMI)
	detail.Conditions = extractConditions(*vmObj)

	return detail, nil
}

func pvcSize(pvc corev1.PersistentVolumeClaim) string {
	if qty, ok := pvc.Status.Capacity[corev1.ResourceStorage]; ok && !qty.IsZero() {
		return qty.String()
	}
	if qty, ok := pvc.Spec.Resources.Requests[corev1.ResourceStorage]; ok && !qty.IsZero() {
		return qty.String()
	}
	return ""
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

// VNCProxy returns an HTTP handler that proxies WebSocket VNC traffic to the VM instance.
func (c *Client) VNCProxy(namespace, name string) (http.Handler, error) {
	if c.Config == nil {
		return nil, fmt.Errorf("kubernetes config not initialized")
	}
	targetURL, err := url.Parse(c.Config.Host)
	if err != nil {
		return nil, fmt.Errorf("parse kubernetes host: %w", err)
	}

	cfg := rest.CopyConfig(c.Config)
	cfg.TLSClientConfig.NextProtos = []string{"http/1.1"}
	rt, err := rest.TransportFor(cfg)
	if err != nil {
		return nil, fmt.Errorf("create vnc transport: %w", err)
	}

	subresourcePath := strings.TrimRight(targetURL.Path, "/") +
		fmt.Sprintf("/apis/subresources.kubevirt.io/v1/namespaces/%s/virtualmachineinstances/%s/vnc",
			url.PathEscape(namespace), url.PathEscape(name))

	proxy := &httputil.ReverseProxy{
		Transport: rt,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(targetURL)
			pr.Out.URL.Path = subresourcePath
			pr.Out.URL.RawPath = ""
			pr.Out.Host = targetURL.Host
			pr.Out.Header.Del("Cookie")
			pr.Out.Header.Del("Origin")
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Printf("vnc proxy error for %s/%s: %v", namespace, name, err)
			http.Error(w, err.Error(), http.StatusBadGateway)
		},
	}
	return proxy, nil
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

func extractGuestOS(vmiObj unstructured.Unstructured) string {
	if pretty, ok, _ := unstructured.NestedString(vmiObj.Object, "status", "guestOSInfo", "prettyName"); ok && pretty != "" {
		return pretty
	}
	name, _, _ := unstructured.NestedString(vmiObj.Object, "status", "guestOSInfo", "name")
	version, _, _ := unstructured.NestedString(vmiObj.Object, "status", "guestOSInfo", "version")
	if name != "" && version != "" {
		return name + " " + version
	}
	return name
}

func extractDisks(vmObj, vmiObj unstructured.Unstructured, hasVMI bool, pvcByName map[string]corev1.PersistentVolumeClaim) []VMDisk {
	var rawDisks []any
	if hasVMI {
		rawDisks, _, _ = unstructured.NestedSlice(vmiObj.Object, "spec", "domain", "devices", "disks")
	}
	if len(rawDisks) == 0 {
		rawDisks, _, _ = unstructured.NestedSlice(vmObj.Object, "spec", "template", "spec", "domain", "devices", "disks")
	}

	var rawVolumes []any
	if hasVMI {
		rawVolumes, _, _ = unstructured.NestedSlice(vmiObj.Object, "spec", "volumes")
	}
	if len(rawVolumes) == 0 {
		rawVolumes, _, _ = unstructured.NestedSlice(vmObj.Object, "spec", "template", "spec", "volumes")
	}

	volByName := make(map[string]map[string]any, len(rawVolumes))
	for _, raw := range rawVolumes {
		if v, ok := raw.(map[string]any); ok {
			if name, _ := v["name"].(string); name != "" {
				volByName[name] = v
			}
		}
	}

	var disks []VMDisk
	for _, raw := range rawDisks {
		d, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		name, _ := d["name"].(string)
		if name == "" {
			continue
		}

		disk := VMDisk{Name: name}
		if order, ok := d["bootOrder"].(int64); ok {
			disk.BootOrder = order
		}

		for _, devType := range []string{"disk", "cdrom", "lun"} {
			if cfg, ok := d[devType].(map[string]any); ok {
				disk.Type = devType
				disk.Bus, _ = cfg["bus"].(string)
				break
			}
		}

		if vol, ok := volByName[name]; ok {
			disk.VolumeType, disk.ClaimName = classifyVolume(vol)
			if disk.ClaimName != "" {
				if pvc, found := pvcByName[disk.ClaimName]; found {
					disk.Size = pvcSize(pvc)
					disk.PVCStatus = string(pvc.Status.Phase)
					if pvc.Spec.StorageClassName != nil {
						disk.StorageClass = *pvc.Spec.StorageClassName
					}
				}
			}
		}

		disks = append(disks, disk)
	}
	return disks
}

func classifyVolume(vol map[string]any) (volType, claimName string) {
	if pvc, ok := vol["persistentVolumeClaim"].(map[string]any); ok {
		claim, _ := pvc["claimName"].(string)
		return "PVC", claim
	}
	if dv, ok := vol["dataVolume"].(map[string]any); ok {
		name, _ := dv["name"].(string)
		return "DataVolume", name
	}
	for _, key := range []string{"containerDisk", "cloudInitNoCloud", "cloudInitConfigDrive", "emptyDisk", "ephemeral", "configMap", "secret", "serviceAccount"} {
		if _, ok := vol[key]; ok {
			return key, ""
		}
	}
	return "", ""
}

func extractInterfaces(vmObj, vmiObj unstructured.Unstructured, hasVMI bool) []VMInterface {
	var rawIfaces []any
	if hasVMI {
		rawIfaces, _, _ = unstructured.NestedSlice(vmiObj.Object, "spec", "domain", "devices", "interfaces")
	}
	if len(rawIfaces) == 0 {
		rawIfaces, _, _ = unstructured.NestedSlice(vmObj.Object, "spec", "template", "spec", "domain", "devices", "interfaces")
	}

	var rawNets []any
	if hasVMI {
		rawNets, _, _ = unstructured.NestedSlice(vmiObj.Object, "spec", "networks")
	}
	if len(rawNets) == 0 {
		rawNets, _, _ = unstructured.NestedSlice(vmObj.Object, "spec", "template", "spec", "networks")
	}

	netByName := make(map[string]string, len(rawNets))
	for _, raw := range rawNets {
		n, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		name, _ := n["name"].(string)
		if name == "" {
			continue
		}
		if _, ok := n["pod"]; ok {
			netByName[name] = "pod"
		} else if multus, ok := n["multus"].(map[string]any); ok {
			if netName, _ := multus["networkName"].(string); netName != "" {
				netByName[name] = netName
			} else {
				netByName[name] = "multus"
			}
		}
	}

	type statusIface struct {
		mac           string
		ips           []string
		interfaceName string
	}
	statusByName := make(map[string]statusIface)
	if hasVMI {
		if statusIfaces, ok, _ := unstructured.NestedSlice(vmiObj.Object, "status", "interfaces"); ok {
			for _, raw := range statusIfaces {
				si, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				name, _ := si["name"].(string)
				if name == "" {
					continue
				}
				var ips []string
				if rawIPs, ok := si["ipAddresses"].([]any); ok {
					for _, rip := range rawIPs {
						if s, ok := rip.(string); ok && s != "" {
							ips = append(ips, s)
						}
					}
				}
				if len(ips) == 0 {
					if ip, _ := si["ipAddress"].(string); ip != "" {
						ips = append(ips, ip)
					}
				}
				mac, _ := si["mac"].(string)
				ifName, _ := si["interfaceName"].(string)
				statusByName[name] = statusIface{
					mac:           mac,
					ips:           ips,
					interfaceName: ifName,
				}
			}
		}
	}

	var result []VMInterface
	seen := make(map[string]struct{})
	for _, raw := range rawIfaces {
		iface, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		name, _ := iface["name"].(string)
		if name == "" {
			continue
		}
		seen[name] = struct{}{}

		item := VMInterface{
			Name:    name,
			Network: netByName[name],
		}
		item.Model, _ = iface["model"].(string)
		item.MAC, _ = iface["macAddress"].(string)
		for _, kind := range []string{"bridge", "masquerade", "sriov", "slirp", "macvtap"} {
			if _, ok := iface[kind]; ok {
				item.Type = kind
				break
			}
		}
		if st, ok := statusByName[name]; ok {
			if st.mac != "" {
				item.MAC = st.mac
			}
			item.IPs = st.ips
			item.InterfaceName = st.interfaceName
		}
		result = append(result, item)
	}

	for name, st := range statusByName {
		if _, ok := seen[name]; ok {
			continue
		}
		result = append(result, VMInterface{
			Name:          name,
			Network:       netByName[name],
			MAC:           st.mac,
			IPs:           st.ips,
			InterfaceName: st.interfaceName,
		})
	}

	return result
}

func extractConditions(vmObj unstructured.Unstructured) []VMCondition {
	rawConds, ok, _ := unstructured.NestedSlice(vmObj.Object, "status", "conditions")
	if !ok {
		return nil
	}
	var conds []VMCondition
	for _, raw := range rawConds {
		c, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		cond := VMCondition{}
		cond.Type, _ = c["type"].(string)
		cond.Status, _ = c["status"].(string)
		cond.Reason, _ = c["reason"].(string)
		cond.Message, _ = c["message"].(string)
		cond.LastTransitionTime, _ = c["lastTransitionTime"].(string)
		if cond.Type != "" {
			conds = append(conds, cond)
		}
	}
	return conds
}
