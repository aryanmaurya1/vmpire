package kube

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"net"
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
	"k8s.io/apimachinery/pkg/api/resource"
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
	nadGVR = schema.GroupVersionResource{
		Group:    "k8s.cni.cncf.io",
		Version:  "v1",
		Resource: "network-attachment-definitions",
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
	Protected bool      `json:"protected,omitempty"`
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
	GuestOS         string            `json:"guestOS,omitempty"`
	Hostname        string            `json:"hostname,omitempty"`
	CPUCores        int64             `json:"cpuCores,omitempty"`
	MemoryGuest     string            `json:"memoryGuest,omitempty"`
	DefaultUsername string            `json:"defaultUsername,omitempty"`
	DefaultPassword string            `json:"defaultPassword,omitempty"`
	Labels          map[string]string `json:"labels,omitempty"`
	Disks        []VMDisk          `json:"disks,omitempty"`
	Interfaces   []VMInterface     `json:"interfaces,omitempty"`
	Conditions   []VMCondition     `json:"conditions,omitempty"`
}

// VMUpdate represents mutable fields for updating a VM specification.
type VMUpdate struct {
	CPU         *int64            `json:"cpu,omitempty"`
	Memory      *string           `json:"memory,omitempty"`
	RunStrategy *string           `json:"runStrategy,omitempty"`
	Hostname    *string           `json:"hostname,omitempty"`
	Labels      map[string]string `json:"labels,omitempty"`
}

// VMTemplate defines a preset QCOW2 cloud-image VM template.
type VMTemplate struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	OS          string `json:"os"`
	Size        string `json:"size"` // "small" or "medium"
	CPU         int64  `json:"cpu"`
	Memory      string `json:"memory"`
	Disk        string `json:"disk"`
	ImageURL    string `json:"imageUrl"`
	Description string `json:"description"`
}

// StorageClassInfo describes an available Kubernetes StorageClass.
type StorageClassInfo struct {
	Name      string `json:"name"`
	IsDefault bool   `json:"isDefault,omitempty"`
}

// ListStorageClasses returns available Kubernetes StorageClasses sorted by name.
func (c *Client) ListStorageClasses(ctx context.Context) ([]StorageClassInfo, error) {
	list, err := c.Typed.StorageV1().StorageClasses().List(ctx, metav1.ListOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("list storageclasses: %w", err)
	}

	classes := make([]StorageClassInfo, 0, len(list.Items))
	for _, sc := range list.Items {
		isDefault := sc.Annotations["storageclass.kubernetes.io/is-default-class"] == "true" ||
			sc.Annotations["storageclass.beta.kubernetes.io/is-default-class"] == "true"
		classes = append(classes, StorageClassInfo{
			Name:      sc.Name,
			IsDefault: isDefault,
		})
	}
	sort.Slice(classes, func(i, j int) bool {
		return classes[i].Name < classes[j].Name
	})
	return classes, nil
}

// ListNetworks returns available Multus NetworkAttachmentDefinitions formatted as "namespace/name".
func (c *Client) ListNetworks(ctx context.Context) ([]string, error) {
	list, err := c.Dynamic.Resource(nadGVR).Namespace("").List(ctx, metav1.ListOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("list network-attachment-definitions: %w", err)
	}

	networks := make([]string, 0, len(list.Items))
	for _, item := range list.Items {
		networks = append(networks, item.GetNamespace()+"/"+item.GetName())
	}
	sort.Strings(networks)
	return networks, nil
}

// VMTemplates returns the built-in Mini, Small, and Medium QCOW2 cloud-image templates.
func VMTemplates() []VMTemplate {
	return []VMTemplate{
		{
			ID:          "alpine-321-mini",
			Name:        "Alpine Linux 3.21",
			OS:          "Alpine 3.21",
			Size:        "mini",
			CPU:         1,
			Memory:      "512Mi",
			Disk:        "4Gi",
			ImageURL:    "https://dl-cdn.alpinelinux.org/alpine/v3.21/releases/cloud/nocloud_alpine-3.21.0-x86_64-bios-cloudinit-r0.qcow2",
			Description: "Minimal Alpine 3.21 QCOW2 cloud image",
		},
		{
			ID:          "debian-12-small",
			Name:        "Debian 12 (Bookworm)",
			OS:          "Debian 12",
			Size:        "small",
			CPU:         1,
			Memory:      "1Gi",
			Disk:        "10Gi",
			ImageURL:    "https://cloud.debian.org/images/cloud/bookworm/latest/debian-12-genericcloud-amd64.qcow2",
			Description: "Lightweight Debian 12 QCOW2 cloud image",
		},
		{
			ID:          "ubuntu-2404-small",
			Name:        "Ubuntu 24.04 LTS",
			OS:          "Ubuntu 24.04",
			Size:        "small",
			CPU:         1,
			Memory:      "1Gi",
			Disk:        "10Gi",
			ImageURL:    "https://cloud-images.ubuntu.com/noble/current/noble-server-cloudimg-amd64.img",
			Description: "Ubuntu 24.04 Noble QCOW2 cloud image",
		},
		{
			ID:          "almalinux-9-small",
			Name:        "AlmaLinux 9",
			OS:          "AlmaLinux 9",
			Size:        "small",
			CPU:         1,
			Memory:      "1Gi",
			Disk:        "10Gi",
			ImageURL:    "https://repo.almalinux.org/almalinux/9/cloud/x86_64/images/AlmaLinux-9-GenericCloud-latest.x86_64.qcow2",
			Description: "Enterprise Linux 9 QCOW2 cloud image",
		},
		{
			ID:          "ubuntu-2404-medium",
			Name:        "Ubuntu 24.04 LTS",
			OS:          "Ubuntu 24.04",
			Size:        "medium",
			CPU:         2,
			Memory:      "4Gi",
			Disk:        "20Gi",
			ImageURL:    "https://cloud-images.ubuntu.com/noble/current/noble-server-cloudimg-amd64.img",
			Description: "Ubuntu 24.04 Noble QCOW2 cloud image",
		},
		{
			ID:          "debian-12-medium",
			Name:        "Debian 12 (Bookworm)",
			OS:          "Debian 12",
			Size:        "medium",
			CPU:         2,
			Memory:      "4Gi",
			Disk:        "20Gi",
			ImageURL:    "https://cloud.debian.org/images/cloud/bookworm/latest/debian-12-genericcloud-amd64.qcow2",
			Description: "Debian 12 Bookworm QCOW2 cloud image",
		},
		{
			ID:          "rocky-9-medium",
			Name:        "Rocky Linux 9",
			OS:          "Rocky Linux 9",
			Size:        "medium",
			CPU:         2,
			Memory:      "4Gi",
			Disk:        "20Gi",
			ImageURL:    "https://dl.rockylinux.org/pub/rocky/9/images/x86_64/Rocky-9-GenericCloud-Base.latest.x86_64.qcow2",
			Description: "Rocky Linux 9 QCOW2 cloud image",
		},
	}
}

// ProvisionRequest defines customizable parameters when provisioning a VM from a template.
type ProvisionRequest struct {
	TemplateID    string `json:"templateId"`
	Name          string `json:"name,omitempty"`
	Namespace     string `json:"namespace,omitempty"`
	CPU           *int64 `json:"cpu,omitempty"`
	Memory        string `json:"memory,omitempty"`
	Disk          string `json:"disk,omitempty"`
	StorageClass  string `json:"storageClass,omitempty"`
	NetworkType   string `json:"networkType,omitempty"`
	NetworkName   string `json:"networkName,omitempty"`
	EnableRootSSH bool   `json:"enableRootSSH,omitempty"`
	RootPassword  string `json:"rootPassword,omitempty"`
}

// ProvisionFromTemplate creates a new VirtualMachine backed by a DataVolume QCOW2 image.
func (c *Client) ProvisionFromTemplate(ctx context.Context, req ProvisionRequest) (VM, error) {
	namespace := strings.TrimSpace(req.Namespace)
	if namespace == "" {
		namespace = "default"
	}

	var tpl *VMTemplate
	for _, t := range VMTemplates() {
		if t.ID == req.TemplateID {
			copyT := t
			tpl = &copyT
			break
		}
	}
	if tpl == nil {
		return VM{}, fmt.Errorf("%w: unknown template %q", ErrInvalidVMUpdate, req.TemplateID)
	}

	vmName := strings.TrimSpace(req.Name)
	if vmName == "" {
		vmName = generateFunnyVMName(tpl.ID)
	}

	cpuCores := tpl.CPU
	if req.CPU != nil {
		if *req.CPU < 1 || *req.CPU > 256 {
			return VM{}, fmt.Errorf("%w: cpu must be between 1 and 256", ErrInvalidVMUpdate)
		}
		cpuCores = *req.CPU
	}

	memory := tpl.Memory
	if strings.TrimSpace(req.Memory) != "" {
		memStr := strings.TrimSpace(req.Memory)
		qty, err := resource.ParseQuantity(memStr)
		if err != nil || qty.Sign() <= 0 {
			return VM{}, fmt.Errorf("%w: invalid memory quantity %q", ErrInvalidVMUpdate, req.Memory)
		}
		memory = memStr
	}

	disk := tpl.Disk
	if strings.TrimSpace(req.Disk) != "" {
		diskStr := strings.TrimSpace(req.Disk)
		qty, err := resource.ParseQuantity(diskStr)
		if err != nil || qty.Sign() <= 0 {
			return VM{}, fmt.Errorf("%w: invalid disk quantity %q", ErrInvalidVMUpdate, req.Disk)
		}
		disk = diskStr
	}

	netType := strings.TrimSpace(req.NetworkType)
	if netType == "" {
		netType = "masquerade"
	}
	macAddr := generateMACAddress()
	var ifaceSpec map[string]any
	var netSpec map[string]any
	switch netType {
	case "masquerade":
		ifaceSpec = map[string]any{"name": "default", "macAddress": macAddr, "masquerade": map[string]any{}}
		netSpec = map[string]any{"name": "default", "pod": map[string]any{}}
	case "bridge":
		ifaceSpec = map[string]any{"name": "default", "macAddress": macAddr, "bridge": map[string]any{}}
		netSpec = map[string]any{"name": "default", "pod": map[string]any{}}
	case "multus":
		netName := strings.TrimSpace(req.NetworkName)
		if netName == "" {
			return VM{}, fmt.Errorf("%w: multus networkName is required", ErrInvalidVMUpdate)
		}
		ifaceSpec = map[string]any{"name": "default", "macAddress": macAddr, "bridge": map[string]any{}}
		netSpec = map[string]any{"name": "default", "multus": map[string]any{"networkName": netName}}
	default:
		return VM{}, fmt.Errorf("%w: unsupported networkType %q", ErrInvalidVMUpdate, netType)
	}

	dvName := vmName + "-rootdisk"
	cloudInit := buildCloudInitUserData(vmName, req.EnableRootSSH, req.RootPassword)

	storageSpec := map[string]any{
		"accessModes": []any{"ReadWriteOnce"},
		"resources": map[string]any{
			"requests": map[string]any{
				"storage": disk,
			},
		},
	}
	if sc := strings.TrimSpace(req.StorageClass); sc != "" {
		storageSpec["storageClassName"] = sc
	}

	vmObj := &unstructured.Unstructured{
		Object: map[string]any{
			"apiVersion": "kubevirt.io/v1",
			"kind":       "VirtualMachine",
			"metadata": map[string]any{
				"name":      vmName,
				"namespace": namespace,
				"labels": map[string]any{
					"vmpire.io/template": tpl.ID,
					"vmpire.io/size":     tpl.Size,
				},
			},
			"spec": map[string]any{
				"runStrategy": "Always",
				"dataVolumeTemplates": []any{
					map[string]any{
						"metadata": map[string]any{
							"name": dvName,
						},
						"spec": map[string]any{
							"source": map[string]any{
								"http": map[string]any{
									"url": tpl.ImageURL,
								},
							},
							"storage": storageSpec,
						},
					},
				},
				"template": map[string]any{
					"metadata": map[string]any{
						"labels": map[string]any{
							"vmpire.io/vm": vmName,
						},
					},
					"spec": map[string]any{
						"domain": map[string]any{
							"cpu": map[string]any{
								"cores":   cpuCores,
								"sockets": int64(1),
								"threads": int64(1),
							},
							"memory": map[string]any{
								"guest": memory,
							},
							"devices": map[string]any{
								"disks": []any{
									map[string]any{
										"name":      "rootdisk",
										"bootOrder": int64(1),
										"disk": map[string]any{
											"bus": "virtio",
										},
									},
									map[string]any{
										"name": "cloudinitdisk",
										"disk": map[string]any{
											"bus": "virtio",
										},
									},
								},
								"interfaces": []any{ifaceSpec},
							},
						},
						"networks": []any{netSpec},
						"volumes": []any{
							map[string]any{
								"name": "rootdisk",
								"dataVolume": map[string]any{
									"name": dvName,
								},
							},
							map[string]any{
								"name": "cloudinitdisk",
								"cloudInitNoCloud": map[string]any{
									"userData": cloudInit,
								},
							},
						},
					},
				},
			},
		},
	}

	created, err := c.Dynamic.Resource(vmGVR).Namespace(namespace).Create(ctx, vmObj, metav1.CreateOptions{})
	if err != nil {
		return VM{}, fmt.Errorf("create vm %s/%s: %w", namespace, vmName, err)
	}

	return buildVM(*created, unstructured.Unstructured{}, false, map[string]string{
		namespace + "/" + dvName: disk,
	}), nil
}

func generateMACAddress() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	// Set locally administered bit (0x02) and clear multicast bit (0x01).
	b[0] = (b[0] | 0x02) & 0xfe
	return fmt.Sprintf("%02x:%02x:%02x:%02x:%02x:%02x", b[0], b[1], b[2], b[3], b[4], b[5])
}

func generateFunnyVMName(templateID string) string {
	distro := strings.SplitN(templateID, "-", 2)[0]
	adjectives := []string{
		"sleepy", "spicy", "feral", "soggy", "turbo", "cosmic",
		"chaotic", "grumpy", "toasted", "sneaky", "dizzy", "crispy",
		"chonky", "quantum", "rogue", "fluffy", "glitchy", "neon",
		"caffeine", "velvet",
	}
	nouns := []string{
		"capybara", "noodle", "potato", "waffle", "raccoon", "bagel",
		"goose", "penguin", "muffin", "narwhal", "platypus", "taco",
		"otter", "pickle", "alpaca", "toaster", "ferret", "kraken",
		"hamster", "goblin",
	}
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	adj := adjectives[int(b[0])%len(adjectives)]
	noun := nouns[int(b[1])%len(nouns)]
	num := int(b[2]) % 100
	return fmt.Sprintf("%s-%s-%s-%02d", distro, adj, noun, num)
}

func buildCloudInitUserData(vmName string, enableRootSSH bool, rootPassword string) string {
	if !enableRootSSH {
		return fmt.Sprintf("#cloud-config\nhostname: %s\n", vmName)
	}
	pw := strings.TrimSpace(rootPassword)
	if pw == "" {
		pw = "vmpire"
	}
	return fmt.Sprintf(`#cloud-config
hostname: %s
disable_root: false
ssh_pwauth: true
chpasswd:
  list: |
    root:%s
  expire: false
runcmd:
  - sed -i 's/^#\?PermitRootLogin.*/PermitRootLogin yes/' /etc/ssh/sshd_config
  - sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication yes/' /etc/ssh/sshd_config
  - systemctl restart sshd || systemctl restart ssh || service sshd restart || service ssh restart || true
`, vmName, pw)
}

// DeleteVM deletes a VirtualMachine (and its owned DataVolume/PVC).
func (c *Client) DeleteVM(ctx context.Context, namespace, name string) error {
	vmObj, err := c.Dynamic.Resource(vmGVR).Namespace(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return err
	}
	if isVMProtected(*vmObj) {
		return fmt.Errorf("%w: virtual machine is protected", ErrInvalidVMUpdate)
	}
	return c.Dynamic.Resource(vmGVR).Namespace(namespace).Delete(ctx, name, metav1.DeleteOptions{})
}

// SetVMProtected toggles the vmpire.io/protected annotation on a VirtualMachine.
func (c *Client) SetVMProtected(ctx context.Context, namespace, name string, protected bool) error {
	vmObj, err := c.Dynamic.Resource(vmGVR).Namespace(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return err
	}
	ann := vmObj.GetAnnotations()
	if ann == nil {
		ann = make(map[string]string)
	}
	if protected {
		ann["vmpire.io/protected"] = "true"
	} else {
		delete(ann, "vmpire.io/protected")
	}
	vmObj.SetAnnotations(ann)
	_, err = c.Dynamic.Resource(vmGVR).Namespace(namespace).Update(ctx, vmObj, metav1.UpdateOptions{})
	return err
}

func isVMProtected(vmObj unstructured.Unstructured) bool {
	ann := vmObj.GetAnnotations()
	return ann != nil && ann["vmpire.io/protected"] == "true"
}

// ErrInvalidVMUpdate indicates a client validation error when updating a VM.
var ErrInvalidVMUpdate = errors.New("invalid vm update")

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
		if vms[i].Protected != vms[j].Protected {
			return vms[i].Protected
		}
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

	if vmDomain, ok, _ := unstructured.NestedMap(vmObj.Object, "spec", "template", "spec", "domain"); ok {
		detail.CPUCores = extractCPUCount(vmDomain)
		detail.MemoryGuest = extractMemory(vmDomain)
	}

	detail.Disks = extractDisks(*vmObj, vmiObj, hasVMI, pvcByName)
	detail.Interfaces = extractInterfaces(*vmObj, vmiObj, hasVMI)
	detail.Conditions = extractConditions(*vmObj)
	detail.DefaultUsername, detail.DefaultPassword = extractCloudInitCredentials(*vmObj)

	return detail, nil
}

// UpdateVM validates and applies specification updates to a VirtualMachine.
func (c *Client) UpdateVM(ctx context.Context, namespace, name string, req VMUpdate) (VMDetail, error) {
	if req.RunStrategy != nil {
		switch *req.RunStrategy {
		case "Always", "RerunOnFailure", "Manual", "Halted", "Once":
		default:
			return VMDetail{}, fmt.Errorf("%w: unsupported runStrategy %q", ErrInvalidVMUpdate, *req.RunStrategy)
		}
	}
	if req.CPU != nil && (*req.CPU < 1 || *req.CPU > 256) {
		return VMDetail{}, fmt.Errorf("%w: cpu must be between 1 and 256", ErrInvalidVMUpdate)
	}
	if req.Memory != nil {
		memStr := strings.TrimSpace(*req.Memory)
		qty, err := resource.ParseQuantity(memStr)
		if err != nil || qty.Sign() <= 0 {
			return VMDetail{}, fmt.Errorf("%w: invalid memory quantity %q", ErrInvalidVMUpdate, *req.Memory)
		}
		req.Memory = &memStr
	}

	vmObj, err := c.Dynamic.Resource(vmGVR).Namespace(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return VMDetail{}, err
	}
	if isVMProtected(*vmObj) {
		return VMDetail{}, fmt.Errorf("%w: virtual machine is protected", ErrInvalidVMUpdate)
	}

	if (req.CPU != nil || req.Memory != nil) {
		if it, ok, _ := unstructured.NestedString(vmObj.Object, "spec", "instancetype", "name"); ok && it != "" {
			return VMDetail{}, fmt.Errorf("%w: CPU and memory are managed by instance type %q", ErrInvalidVMUpdate, it)
		}
	}

	if req.RunStrategy != nil {
		unstructured.RemoveNestedField(vmObj.Object, "spec", "running")
		if err := unstructured.SetNestedField(vmObj.Object, *req.RunStrategy, "spec", "runStrategy"); err != nil {
			return VMDetail{}, fmt.Errorf("set runStrategy: %w", err)
		}
	}

	if req.CPU != nil {
		if err := unstructured.SetNestedField(vmObj.Object, *req.CPU, "spec", "template", "spec", "domain", "cpu", "cores"); err != nil {
			return VMDetail{}, fmt.Errorf("set cpu cores: %w", err)
		}
		_ = unstructured.SetNestedField(vmObj.Object, int64(1), "spec", "template", "spec", "domain", "cpu", "sockets")
		_ = unstructured.SetNestedField(vmObj.Object, int64(1), "spec", "template", "spec", "domain", "cpu", "threads")
	}

	if req.Memory != nil {
		if err := unstructured.SetNestedField(vmObj.Object, *req.Memory, "spec", "template", "spec", "domain", "memory", "guest"); err != nil {
			return VMDetail{}, fmt.Errorf("set memory guest: %w", err)
		}
		if _, ok, _ := unstructured.NestedString(vmObj.Object, "spec", "template", "spec", "domain", "resources", "requests", "memory"); ok {
			_ = unstructured.SetNestedField(vmObj.Object, *req.Memory, "spec", "template", "spec", "domain", "resources", "requests", "memory")
		}
	}

	if req.Hostname != nil {
		hn := strings.TrimSpace(*req.Hostname)
		if hn == "" {
			unstructured.RemoveNestedField(vmObj.Object, "spec", "template", "spec", "hostname")
		} else if err := unstructured.SetNestedField(vmObj.Object, hn, "spec", "template", "spec", "hostname"); err != nil {
			return VMDetail{}, fmt.Errorf("set hostname: %w", err)
		}
	}

	if req.Labels != nil {
		cleaned := make(map[string]string, len(req.Labels))
		for k, v := range req.Labels {
			k = strings.TrimSpace(k)
			if k != "" {
				cleaned[k] = strings.TrimSpace(v)
			}
		}
		vmObj.SetLabels(cleaned)
	}

	if _, err := c.Dynamic.Resource(vmGVR).Namespace(namespace).Update(ctx, vmObj, metav1.UpdateOptions{}); err != nil {
		return VMDetail{}, fmt.Errorf("update vm %s/%s: %w", namespace, name, err)
	}

	return c.GetVM(ctx, namespace, name)
}

func pvcSize(pvc corev1.PersistentVolumeClaim) string {
	if qty, ok := pvc.Status.Capacity[corev1.ResourceStorage]; ok && !qty.IsZero() {
		return formatStorageQuantity(qty)
	}
	if qty, ok := pvc.Spec.Resources.Requests[corev1.ResourceStorage]; ok && !qty.IsZero() {
		return formatStorageQuantity(qty)
	}
	return ""
}

func formatStorageQuantity(qty resource.Quantity) string {
	const (
		gib = int64(1024 * 1024 * 1024)
		mib = int64(1024 * 1024)
	)
	bytes := qty.Value()
	if bytes >= gib {
		if bytes%gib == 0 {
			return fmt.Sprintf("%dGi", bytes/gib)
		}
		return fmt.Sprintf("%.1fGi", float64(bytes)/float64(gib))
	}
	if bytes >= mib {
		return fmt.Sprintf("%dMi", bytes/mib)
	}
	return qty.String()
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
		Protected: isVMProtected(vmObj),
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

func extractCPUCount(domain map[string]any) int64 {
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
		return cores * sockets * threads
	}
	return 0
}

func extractCPU(domain map[string]any) string {
	if count := extractCPUCount(domain); count > 0 {
		return fmt.Sprintf("%d vCPU", count)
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

func isIPv4(raw string) bool {
	addr := strings.SplitN(strings.TrimSpace(raw), "/", 2)[0]
	parsed := net.ParseIP(addr)
	return parsed != nil && parsed.To4() != nil
}

func extractIPs(vmiObj unstructured.Unstructured) []string {
	ifaces, ok, _ := unstructured.NestedSlice(vmiObj.Object, "status", "interfaces")
	if !ok {
		return nil
	}

	var ips []string
	seen := make(map[string]struct{})
	addIP := func(ip string) {
		if ip == "" || !isIPv4(ip) {
			return
		}
		if _, exists := seen[ip]; !exists {
			seen[ip] = struct{}{}
			ips = append(ips, ip)
		}
	}
	for _, raw := range ifaces {
		iface, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if rawIPs, ok := iface["ipAddresses"].([]any); ok {
			for _, rip := range rawIPs {
				if s, ok := rip.(string); ok {
					addIP(s)
				}
			}
		}
		if ip, _ := iface["ipAddress"].(string); ip != "" {
			addIP(ip)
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
				seenIP := make(map[string]struct{})
				addIfaceIP := func(ip string) {
					if ip == "" {
						return
					}
					if _, exists := seenIP[ip]; !exists {
						seenIP[ip] = struct{}{}
						ips = append(ips, ip)
					}
				}
				if rawIPs, ok := si["ipAddresses"].([]any); ok {
					for _, rip := range rawIPs {
						if s, ok := rip.(string); ok {
							addIfaceIP(s)
						}
					}
				}
				if ip, _ := si["ipAddress"].(string); ip != "" {
					addIfaceIP(ip)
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

func extractCloudInitCredentials(vmObj unstructured.Unstructured) (username, password string) {
	volumes, ok, _ := unstructured.NestedSlice(vmObj.Object, "spec", "template", "spec", "volumes")
	if !ok {
		return "", ""
	}
	for _, raw := range volumes {
		v, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		for _, key := range []string{"cloudInitNoCloud", "cloudInitConfigDrive"} {
			ci, ok := v[key].(map[string]any)
			if !ok {
				continue
			}
			userData, _ := ci["userData"].(string)
			if userData == "" {
				continue
			}
			if u, p := parseCloudInitCredentials(userData); u != "" || p != "" {
				return u, p
			}
		}
	}
	return "", ""
}

func parseCloudInitCredentials(userData string) (username, password string) {
	lines := strings.Split(userData, "\n")
	inChpasswd := false
	inList := false
	for _, rawLine := range lines {
		trimmed := strings.TrimSpace(rawLine)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "chpasswd:") {
			inChpasswd = true
			inList = false
			continue
		}
		if inChpasswd && strings.HasPrefix(trimmed, "list:") {
			inList = true
			continue
		}
		if inList {
			if !strings.HasPrefix(rawLine, " ") && !strings.HasPrefix(rawLine, "\t") {
				inChpasswd = false
				inList = false
			} else if idx := strings.Index(trimmed, ":"); idx > 0 {
				return strings.TrimSpace(trimmed[:idx]), strings.TrimSpace(trimmed[idx+1:])
			}
		}
		if strings.HasPrefix(trimmed, "user:") && username == "" {
			username = strings.TrimSpace(strings.TrimPrefix(trimmed, "user:"))
		} else if strings.HasPrefix(trimmed, "password:") && password == "" {
			password = strings.TrimSpace(strings.TrimPrefix(trimmed, "password:"))
		}
	}
	return username, password
}
