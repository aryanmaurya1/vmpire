package kube

import (
	"context"
	"sort"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/watch"
)

// vmWatchHub multiplexes Kubernetes watch streams for a single namespace scope
// (or all namespaces when namespace == "") across active SSE subscribers.
type vmWatchHub struct {
	client    *Client
	namespace string

	mu          sync.Mutex
	subs        map[uint64]chan []VM
	nextID      uint64
	last        []VM
	hasSnapshot bool
	cancelWatch context.CancelFunc
	running     bool
}

func newVMWatchHub(client *Client, namespace string) *vmWatchHub {
	return &vmWatchHub{
		client:    client,
		namespace: namespace,
		subs:      make(map[uint64]chan []VM),
	}
}

// Subscribe registers a listener channel that immediately receives the latest
// VM snapshot (once available) and subsequent real-time updates until ctx ends.
func (c *Client) SubscribeVMs(ctx context.Context, namespace string) <-chan []VM {
	c.watchMu.Lock()
	if c.watchHubs == nil {
		c.watchHubs = make(map[string]*vmWatchHub)
	}
	hub, ok := c.watchHubs[namespace]
	if !ok {
		hub = newVMWatchHub(c, namespace)
		c.watchHubs[namespace] = hub
	}
	c.watchMu.Unlock()

	return hub.subscribe(ctx)
}

func (h *vmWatchHub) subscribe(ctx context.Context) <-chan []VM {
	ch := make(chan []VM, 4)

	h.mu.Lock()
	h.nextID++
	id := h.nextID
	h.subs[id] = ch
	if h.hasSnapshot {
		snapshot := make([]VM, len(h.last))
		copy(snapshot, h.last)
		ch <- snapshot
	}
	if !h.running {
		watchCtx, cancel := context.WithCancel(context.Background())
		h.cancelWatch = cancel
		h.running = true
		go h.run(watchCtx)
	}
	h.mu.Unlock()

	go func() {
		<-ctx.Done()
		h.unsubscribe(id)
	}()

	return ch
}

func (h *vmWatchHub) unsubscribe(id uint64) {
	h.mu.Lock()
	if ch, ok := h.subs[id]; ok {
		delete(h.subs, id)
		close(ch)
	}
	empty := len(h.subs) == 0
	cancel := h.cancelWatch
	if empty && h.running {
		h.running = false
		h.cancelWatch = nil
		h.hasSnapshot = false
		h.last = nil
	}
	h.mu.Unlock()

	if empty && cancel != nil {
		cancel()
	}
}

func (h *vmWatchHub) broadcast(vms []VM) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.running {
		return
	}

	copied := make([]VM, len(vms))
	copy(copied, vms)
	h.last = copied
	h.hasSnapshot = true

	for _, ch := range h.subs {
		// Drop stale unread snapshot in buffer so slow readers always see latest state.
		select {
		case ch <- copied:
		default:
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- copied:
			default:
			}
		}
	}
}

func (h *vmWatchHub) run(ctx context.Context) {
	vmsByKey := make(map[string]unstructured.Unstructured)
	vmisByKey := make(map[string]unstructured.Unstructured)
	pvcSizeByKey := make(map[string]string)

	var vmWatcher, vmiWatcher, pvcWatcher watch.Interface
	stopAll := func() {
		if vmWatcher != nil {
			vmWatcher.Stop()
			vmWatcher = nil
		}
		if vmiWatcher != nil {
			vmiWatcher.Stop()
			vmiWatcher = nil
		}
		if pvcWatcher != nil {
			pvcWatcher.Stop()
			pvcWatcher = nil
		}
	}
	defer stopAll()

	syncVMs := func() (string, error) {
		listCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		list, err := h.client.Dynamic.Resource(vmGVR).Namespace(h.namespace).List(listCtx, metav1.ListOptions{})
		if err != nil {
			return "", err
		}
		clear(vmsByKey)
		for _, item := range list.Items {
			vmsByKey[item.GetNamespace()+"/"+item.GetName()] = item
		}
		return list.GetResourceVersion(), nil
	}

	syncVMIs := func() (string, error) {
		listCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		list, err := h.client.Dynamic.Resource(vmiGVR).Namespace(h.namespace).List(listCtx, metav1.ListOptions{})
		if err != nil {
			return "", err
		}
		clear(vmisByKey)
		for _, item := range list.Items {
			vmisByKey[item.GetNamespace()+"/"+item.GetName()] = item
		}
		return list.GetResourceVersion(), nil
	}

	syncPVCs := func() string {
		listCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		list, err := h.client.Typed.CoreV1().PersistentVolumeClaims(h.namespace).List(listCtx, metav1.ListOptions{})
		if err != nil {
			return ""
		}
		clear(pvcSizeByKey)
		for _, pvc := range list.Items {
			if size := pvcSize(pvc); size != "" {
				pvcSizeByKey[pvc.Namespace+"/"+pvc.Name] = size
			}
		}
		return list.ResourceVersion
	}

	buildSnapshot := func() []VM {
		vms := make([]VM, 0, len(vmsByKey))
		for key, item := range vmsByKey {
			vmi, hasVMI := vmisByKey[key]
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
		return vms
	}

	openVMWatch := func(rv string) watch.Interface {
		w, err := h.client.Dynamic.Resource(vmGVR).Namespace(h.namespace).Watch(ctx, metav1.ListOptions{
			ResourceVersion:     rv,
			AllowWatchBookmarks: true,
		})
		if err != nil {
			return nil
		}
		return w
	}

	openVMIWatch := func(rv string) watch.Interface {
		w, err := h.client.Dynamic.Resource(vmiGVR).Namespace(h.namespace).Watch(ctx, metav1.ListOptions{
			ResourceVersion:     rv,
			AllowWatchBookmarks: true,
		})
		if err != nil {
			return nil
		}
		return w
	}

	openPVCWatch := func(rv string) watch.Interface {
		if rv == "" {
			return nil
		}
		w, err := h.client.Typed.CoreV1().PersistentVolumeClaims(h.namespace).Watch(ctx, metav1.ListOptions{
			ResourceVersion:     rv,
			AllowWatchBookmarks: true,
		})
		if err != nil {
			return nil
		}
		return w
	}

	// Initial list & watch bootstrap loop.
	for {
		if ctx.Err() != nil {
			return
		}
		vmRV, err1 := syncVMs()
		vmiRV, err2 := syncVMIs()
		pvcRV := syncPVCs()
		if err1 == nil && err2 == nil {
			h.broadcast(buildSnapshot())
			vmWatcher = openVMWatch(vmRV)
			vmiWatcher = openVMIWatch(vmiRV)
			pvcWatcher = openPVCWatch(pvcRV)
			break
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}

	const debounceDelay = 120 * time.Millisecond
	var debounceTimer *time.Timer
	var debounceCh <-chan time.Time
	scheduleEmit := func() {
		if debounceTimer == nil {
			debounceTimer = time.NewTimer(debounceDelay)
			debounceCh = debounceTimer.C
		}
	}
	defer func() {
		if debounceTimer != nil {
			debounceTimer.Stop()
		}
	}()

	reconnectTicker := time.NewTicker(4 * time.Second)
	defer reconnectTicker.Stop()

	for {
		var vmCh, vmiCh, pvcCh <-chan watch.Event
		if vmWatcher != nil {
			vmCh = vmWatcher.ResultChan()
		}
		if vmiWatcher != nil {
			vmiCh = vmiWatcher.ResultChan()
		}
		if pvcWatcher != nil {
			pvcCh = pvcWatcher.ResultChan()
		}

		select {
		case <-ctx.Done():
			return

		case ev, ok := <-vmCh:
			if !ok || ev.Type == watch.Error {
				if vmWatcher != nil {
					vmWatcher.Stop()
					vmWatcher = nil
				}
				if rv, err := syncVMs(); err == nil {
					vmWatcher = openVMWatch(rv)
					scheduleEmit()
				}
				continue
			}
			obj, ok := ev.Object.(*unstructured.Unstructured)
			if !ok {
				continue
			}
			key := obj.GetNamespace() + "/" + obj.GetName()
			switch ev.Type {
			case watch.Added, watch.Modified:
				vmsByKey[key] = *obj.DeepCopy()
				scheduleEmit()
			case watch.Deleted:
				delete(vmsByKey, key)
				scheduleEmit()
			}

		case ev, ok := <-vmiCh:
			if !ok || ev.Type == watch.Error {
				if vmiWatcher != nil {
					vmiWatcher.Stop()
					vmiWatcher = nil
				}
				if rv, err := syncVMIs(); err == nil {
					vmiWatcher = openVMIWatch(rv)
					scheduleEmit()
				}
				continue
			}
			obj, ok := ev.Object.(*unstructured.Unstructured)
			if !ok {
				continue
			}
			key := obj.GetNamespace() + "/" + obj.GetName()
			switch ev.Type {
			case watch.Added, watch.Modified:
				vmisByKey[key] = *obj.DeepCopy()
				scheduleEmit()
			case watch.Deleted:
				delete(vmisByKey, key)
				scheduleEmit()
			}

		case ev, ok := <-pvcCh:
			if !ok || ev.Type == watch.Error {
				if pvcWatcher != nil {
					pvcWatcher.Stop()
					pvcWatcher = nil
				}
				if rv := syncPVCs(); rv != "" {
					pvcWatcher = openPVCWatch(rv)
					scheduleEmit()
				}
				continue
			}
			pvc, ok := ev.Object.(*corev1.PersistentVolumeClaim)
			if !ok {
				continue
			}
			key := pvc.Namespace + "/" + pvc.Name
			switch ev.Type {
			case watch.Added, watch.Modified:
				if size := pvcSize(*pvc); size != "" {
					if pvcSizeByKey[key] != size {
						pvcSizeByKey[key] = size
						scheduleEmit()
					}
				}
			case watch.Deleted:
				if _, existed := pvcSizeByKey[key]; existed {
					delete(pvcSizeByKey, key)
					scheduleEmit()
				}
			}

		case <-debounceCh:
			debounceTimer = nil
			debounceCh = nil
			h.broadcast(buildSnapshot())

		case <-reconnectTicker.C:
			// Recover any watch stream that failed to open earlier.
			changed := false
			if vmWatcher == nil {
				if rv, err := syncVMs(); err == nil {
					vmWatcher = openVMWatch(rv)
					changed = true
				}
			}
			if vmiWatcher == nil {
				if rv, err := syncVMIs(); err == nil {
					vmiWatcher = openVMIWatch(rv)
					changed = true
				}
			}
			if pvcWatcher == nil {
				if rv := syncPVCs(); rv != "" {
					pvcWatcher = openPVCWatch(rv)
					changed = true
				}
			}
			if changed {
				scheduleEmit()
			}
		}
	}
}
