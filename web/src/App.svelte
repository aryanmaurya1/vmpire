<script lang="ts">
  import { onMount } from 'svelte';
  import {
    checkSession,
    deleteVM,
    fetchTemplates,
    fetchVMDetail,
    fetchVMs,
    login,
    logout,
    runVMAction,
    setVMProtected,
    subscribeVMEvents,
    UnauthorizedError,
    type VM,
    type VMDetail,
    type VMTemplate,
  } from './lib/api';
  import CloneVMModal from './lib/CloneVMModal.svelte';
  import EditVMModal from './lib/EditVMModal.svelte';
  import FleetSummary, { type StatusFilter } from './lib/FleetSummary.svelte';
  import {
    computeFleetTotals,
    extractIPv4s,
    isStoppedStatus,
    parseCPUCores,
    parseQuantityGiB,
    statusTone,
    vmKey,
  } from './lib/format';
  import LoginView from './lib/LoginView.svelte';
  import Modal from './lib/Modal.svelte';
  import ProvisionVMModal from './lib/ProvisionVMModal.svelte';
  import TemplateCatalog from './lib/TemplateCatalog.svelte';
  import {
    createBlankCustomTemplate,
    deleteSavedTemplate,
    loadSavedTemplates,
    saveCustomTemplate,
    type NewSavedTemplateInput,
  } from './lib/templates';
  import { applyTheme, getInitialTheme, type Theme } from './lib/theme';
  import ToastStack, { type ToastItem } from './lib/ToastStack.svelte';
  import TopBar from './lib/TopBar.svelte';
  import VMDetailPage from './lib/VMDetailPage.svelte';
  import VMInventory, { type ConfirmAction, type SortBy } from './lib/VMInventory.svelte';

  // Auth state
  let checkingAuth = $state(true);
  let authenticatedUser = $state<string | null>(null);
  let loginError = $state('');
  let loggingIn = $state(false);

  // Fleet & filter state
  let allVMs = $state<VM[]>([]);
  let loading = $state(true);
  let error = $state('');
  let updatedAt = $state('');
  let sseConnected = $state(false);

  let search = $state('');
  let selectedNamespace = $state('');
  let statusFilter = $state<StatusFilter>('all');
  let sortBy = $state<SortBy>('protected');
  let theme = $state<Theme>(getInitialTheme());
  let viewMode = $state<'table' | 'grid'>(
    localStorage.getItem('vmpire-view') === 'grid' ? 'grid' : 'table'
  );

  // Selection & action state
  let selectedKeys = $state<Record<string, boolean>>({});
  let pendingActions = $state<Record<string, ConfirmAction>>({});
  let confirmTarget = $state<{ vm: VM; action: ConfirmAction } | null>(null);
  let bulkConfirmAction = $state<ConfirmAction | null>(null);
  let bulkRunning = $state(false);

  // Modals & detail navigation
  let editTarget = $state<VM | null>(null);
  let cloneTarget = $state<VM | null>(null);
  let unprotectTarget = $state<VM | null>(null);
  let unprotectPassword = $state('');
  let unprotectError = $state('');
  let unprotecting = $state(false);

  let templates = $state<VMTemplate[]>([]);
  let savedTemplates = $state<VMTemplate[]>(loadSavedTemplates());
  let provisionTemplate = $state<VMTemplate | null>(null);
  let deleteTemplateTarget = $state<VMTemplate | null>(null);

  let selectedVMRef = $state<{ namespace: string; name: string } | null>(null);
  let vmDetail = $state<VMDetail | null>(null);
  let detailLoading = $state(false);
  let detailError = $state('');

  // Clipboard & toast notifications
  let copiedKey = $state('');
  let copyTimer: ReturnType<typeof setTimeout> | null = null;
  let toasts = $state<ToastItem[]>([]);
  let nextToastId = 1;

  let pollTimer: ReturnType<typeof setInterval> | null = null;
  let stopSSE: (() => void) | null = null;
  let lastSelectedSnapshot = '';

  function pushToast(message: string, tone: ToastItem['tone'] = 'success') {
    const id = nextToastId++;
    toasts = [...toasts.slice(-3), { id, tone, message }];
    setTimeout(() => {
      dismissToast(id);
    }, 4500);
  }

  function dismissToast(id: number) {
    toasts = toasts.filter((t) => t.id !== id);
  }

  // Derived collections
  let allTemplates = $derived([...templates, ...savedTemplates]);

  let namespaces = $derived(
    [...new Set(allVMs.map((vm) => vm.namespace))].sort()
  );

  let namespaceScopedVMs = $derived(
    selectedNamespace ? allVMs.filter((vm) => vm.namespace === selectedNamespace) : allVMs
  );

  let fleetTotals = $derived(computeFleetTotals(namespaceScopedVMs));

  let filteredVMs = $derived.by(() => {
    const q = search.trim().toLowerCase();
    const list = namespaceScopedVMs.filter((vm) => {
      if (statusFilter === 'running' && statusTone(vm.status) !== 'running') return false;
      if (statusFilter === 'stopped' && statusTone(vm.status) !== 'stopped') return false;
      if (statusFilter === 'attention') {
        const tone = statusTone(vm.status);
        if (tone === 'running' || tone === 'stopped') return false;
      }
      if (statusFilter === 'protected' && !vm.protected) return false;

      if (q) {
        const haystack = [
          vm.name,
          vm.namespace,
          vm.node ?? '',
          ...(vm.ips ?? []),
        ]
          .join(' ')
          .toLowerCase();
        if (!haystack.includes(q)) return false;
      }
      return true;
    });

    return list.sort((a, b) => {
      if (sortBy === 'name') {
        return a.name.localeCompare(b.name) || a.namespace.localeCompare(b.namespace);
      }
      if (sortBy === 'status') {
        return a.status.localeCompare(b.status) || a.name.localeCompare(b.name);
      }
      if (sortBy === 'newest') {
        return (new Date(b.createdAt).getTime() || 0) - (new Date(a.createdAt).getTime() || 0);
      }
      if (sortBy === 'resources') {
        const scoreB = parseCPUCores(b.cpu) * 4 + parseQuantityGiB(b.memory);
        const scoreA = parseCPUCores(a.cpu) * 4 + parseQuantityGiB(a.memory);
        return scoreB - scoreA || a.name.localeCompare(b.name);
      }
      return (
        Number(Boolean(b.protected)) - Number(Boolean(a.protected)) ||
        a.name.localeCompare(b.name)
      );
    });
  });

  let selectedVM = $derived.by(() => {
    if (!selectedVMRef) return null;
    const found = allVMs.find(
      (v) => v.namespace === selectedVMRef!.namespace && v.name === selectedVMRef!.name
    );
    if (found) return found;
    if (
      vmDetail &&
      vmDetail.namespace === selectedVMRef.namespace &&
      vmDetail.name === selectedVMRef.name
    ) {
      return vmDetail;
    }
    return {
      name: selectedVMRef.name,
      namespace: selectedVMRef.namespace,
      status: 'Loading',
      ready: false,
      createdAt: '',
    } satisfies VM;
  });

  let selectedVMs = $derived(allVMs.filter((vm) => Boolean(selectedKeys[vmKey(vm)])));
  let allFilteredSelected = $derived(
    filteredVMs.length > 0 && filteredVMs.every((vm) => Boolean(selectedKeys[vmKey(vm)]))
  );
  let someFilteredSelected = $derived(
    filteredVMs.some((vm) => Boolean(selectedKeys[vmKey(vm)])) && !allFilteredSelected
  );

  function eligibleBulkVMs(action: ConfirmAction, list: VM[]): VM[] {
    return list.filter((vm) => {
      if (pendingActions[vmKey(vm)]) return false;
      const stopped = isStoppedStatus(vm.status);
      if (action === 'start') return stopped;
      if (action === 'stop' || action === 'restart') return !stopped;
      if (action === 'delete') return !vm.protected;
      return false;
    });
  }

  let bulkEligibleStart = $derived(eligibleBulkVMs('start', selectedVMs));
  let bulkEligibleRestart = $derived(eligibleBulkVMs('restart', selectedVMs));
  let bulkEligibleStop = $derived(eligibleBulkVMs('stop', selectedVMs));
  let bulkEligibleDelete = $derived(eligibleBulkVMs('delete', selectedVMs));
  let bulkConfirmTargets = $derived(
    bulkConfirmAction ? eligibleBulkVMs(bulkConfirmAction, selectedVMs) : []
  );

  // Preferences
  function toggleTheme() {
    theme = theme === 'light' ? 'dark' : 'light';
    applyTheme(theme);
  }

  function setViewMode(mode: 'table' | 'grid') {
    viewMode = mode;
    localStorage.setItem('vmpire-view', mode);
  }

  // Selection helpers
  function toggleSelectVM(vm: VM) {
    const key = vmKey(vm);
    const next = { ...selectedKeys };
    if (next[key]) {
      delete next[key];
    } else {
      next[key] = true;
    }
    selectedKeys = next;
  }

  function toggleSelectAllFiltered() {
    const next = { ...selectedKeys };
    if (allFilteredSelected) {
      for (const vm of filteredVMs) {
        delete next[vmKey(vm)];
      }
    } else {
      for (const vm of filteredVMs) {
        next[vmKey(vm)] = true;
      }
    }
    selectedKeys = next;
  }

  function clearSelection() {
    selectedKeys = {};
  }

  // Routing & detail inspector
  function parseVMHash(): { namespace: string; name: string } | null {
    const hash = window.location.hash;
    if (!hash.startsWith('#vm/')) return null;
    const rest = hash.slice(4);
    const slash = rest.indexOf('/');
    if (slash <= 0 || slash === rest.length - 1) return null;
    return {
      namespace: decodeURIComponent(rest.slice(0, slash)),
      name: decodeURIComponent(rest.slice(slash + 1)),
    };
  }

  async function loadVMDetail(namespace: string, name: string) {
    detailLoading = true;
    detailError = '';
    try {
      const detail = await fetchVMDetail(namespace, name);
      if (selectedVMRef?.namespace === namespace && selectedVMRef?.name === name) {
        vmDetail = detail;
      }
    } catch (err) {
      if (err instanceof UnauthorizedError) {
        handleUnauthorized();
        return;
      }
      detailError = err instanceof Error ? err.message : String(err);
    } finally {
      detailLoading = false;
    }
  }

  function openVM(vm: VM) {
    selectedVMRef = { namespace: vm.namespace, name: vm.name };
    vmDetail = null;
    detailError = '';
    const nextHash = `#vm/${encodeURIComponent(vm.namespace)}/${encodeURIComponent(vm.name)}`;
    if (window.location.hash !== nextHash) {
      window.location.hash = nextHash;
    }
    void loadVMDetail(vm.namespace, vm.name);
  }

  function closeVM() {
    selectedVMRef = null;
    vmDetail = null;
    detailError = '';
    if (window.location.hash.startsWith('#vm/')) {
      window.location.hash = '';
    }
  }

  // Clipboard
  async function copyText(key: string, text: string) {
    try {
      if (navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(text);
      } else {
        const ta = document.createElement('textarea');
        ta.value = text;
        ta.style.position = 'fixed';
        ta.style.opacity = '0';
        document.body.appendChild(ta);
        ta.select();
        document.execCommand('copy');
        document.body.removeChild(ta);
      }
      copiedKey = key;
      if (copyTimer) clearTimeout(copyTimer);
      copyTimer = setTimeout(() => {
        copiedKey = '';
      }, 1500);
    } catch {
      pushToast(`Failed to copy ${text}`, 'error');
    }
  }

  // Actions & Modals
  function actionLabel(action: ConfirmAction): string {
    if (action === 'stop') return 'Shutdown';
    if (action === 'restart') return 'Restart';
    if (action === 'delete') return 'Delete';
    return 'Start';
  }

  function triggerAction(vm: VM, action: ConfirmAction) {
    if (action === 'delete' && vm.protected) return;
    confirmTarget = { vm, action };
  }

  function openEdit(vm: VM) {
    if (vm.protected) return;
    editTarget = vm;
  }

  function openClone(vm: VM) {
    cloneTarget = vm;
  }

  function openNewVMModal() {
    provisionTemplate = allTemplates[0] ?? createBlankCustomTemplate();
  }

  function openProvisionModal(tpl: VMTemplate) {
    provisionTemplate = tpl;
  }

  function openCustomImageModal() {
    provisionTemplate = createBlankCustomTemplate();
  }

  function handleSaveCustomTemplate(input: NewSavedTemplateInput) {
    savedTemplates = saveCustomTemplate(input);
  }

  function confirmDeleteSavedTemplate() {
    if (!deleteTemplateTarget) return;
    const removedName = deleteTemplateTarget.name;
    savedTemplates = deleteSavedTemplate(deleteTemplateTarget.id);
    deleteTemplateTarget = null;
    pushToast(`Removed saved template "${removedName}"`, 'info');
  }

  async function handleProvisioned(created: VM) {
    provisionTemplate = null;
    pushToast(`Provisioned ${created.namespace}/${created.name} (importing boot volume...)`);
    await loadVMs();
  }

  async function handleCloned(created: VM) {
    cloneTarget = null;
    pushToast(`Cloned ${created.namespace}/${created.name} (cloning disk volumes...)`);
    await loadVMs();
  }

  async function handleVMSaved(updated: VMDetail) {
    editTarget = null;
    if (selectedVMRef?.namespace === updated.namespace && selectedVMRef?.name === updated.name) {
      vmDetail = updated;
    }
    pushToast(`Saved configuration for ${updated.namespace}/${updated.name}`);
    await loadVMs();
  }

  async function toggleProtect(vm: VM) {
    const key = vmKey(vm);
    if (pendingActions[key]) return;
    if (vm.protected) {
      unprotectTarget = vm;
      unprotectPassword = '';
      unprotectError = '';
      return;
    }
    error = '';
    try {
      await setVMProtected(vm.namespace, vm.name, true);
      pushToast(`Protected ${vm.namespace}/${vm.name}`, 'info');
      await loadVMs();
    } catch (err) {
      if (err instanceof UnauthorizedError) {
        handleUnauthorized();
        return;
      }
      const msg = err instanceof Error ? err.message : String(err);
      error = msg;
      pushToast(msg, 'error');
    }
  }

  async function confirmUnprotect(event: SubmitEvent) {
    event.preventDefault();
    if (!unprotectTarget) return;
    const target = unprotectTarget;
    unprotectError = '';
    unprotecting = true;
    try {
      await setVMProtected(target.namespace, target.name, false, unprotectPassword);
      unprotectTarget = null;
      unprotectPassword = '';
      pushToast(`Removed protection on ${target.namespace}/${target.name}`, 'info');
      await loadVMs();
    } catch (err) {
      if (err instanceof UnauthorizedError) {
        handleUnauthorized();
        return;
      }
      unprotectError = err instanceof Error ? err.message : String(err);
    } finally {
      unprotecting = false;
    }
  }

  async function confirmSingleAction() {
    if (!confirmTarget) return;
    const { vm, action } = confirmTarget;
    confirmTarget = null;

    const key = vmKey(vm);
    pendingActions = { ...pendingActions, [key]: action };
    error = '';
    try {
      if (action === 'delete') {
        await deleteVM(vm.namespace, vm.name);
        if (selectedVMRef?.namespace === vm.namespace && selectedVMRef?.name === vm.name) {
          closeVM();
        }
        pushToast(`Deleted ${vm.namespace}/${vm.name}`, 'info');
      } else {
        await runVMAction(vm.namespace, vm.name, action);
        pushToast(`${actionLabel(action)} requested for ${vm.namespace}/${vm.name}`);
      }
      await loadVMs();
    } catch (err) {
      if (err instanceof UnauthorizedError) {
        handleUnauthorized();
        return;
      }
      const msg = err instanceof Error ? err.message : String(err);
      error = msg;
      pushToast(msg, 'error');
    } finally {
      const next = { ...pendingActions };
      delete next[key];
      pendingActions = next;
    }
  }

  async function confirmBulkAction() {
    if (!bulkConfirmAction) return;
    const action = bulkConfirmAction;
    const targets = eligibleBulkVMs(action, selectedVMs);
    bulkConfirmAction = null;
    if (targets.length === 0) return;

    const busyPatch: Record<string, ConfirmAction> = {};
    for (const vm of targets) {
      busyPatch[vmKey(vm)] = action;
    }
    pendingActions = { ...pendingActions, ...busyPatch };
    bulkRunning = true;
    error = '';

    try {
      const results = await Promise.allSettled(
        targets.map(async (vm) => {
          if (action === 'delete') {
            await deleteVM(vm.namespace, vm.name);
          } else {
            await runVMAction(vm.namespace, vm.name, action);
          }
          return vm;
        })
      );

      const failures: string[] = [];
      let succeeded = 0;
      const nextSelected = { ...selectedKeys };

      for (let i = 0; i < results.length; i++) {
        const res = results[i];
        const vm = targets[i];
        if (res.status === 'rejected') {
          if (res.reason instanceof UnauthorizedError) {
            handleUnauthorized();
            return;
          }
          const msg = res.reason instanceof Error ? res.reason.message : String(res.reason);
          failures.push(`${vm.namespace}/${vm.name}: ${msg}`);
        } else {
          succeeded++;
          if (action === 'delete') {
            delete nextSelected[vmKey(vm)];
            if (selectedVMRef?.namespace === vm.namespace && selectedVMRef?.name === vm.name) {
              closeVM();
            }
          }
        }
      }

      selectedKeys = nextSelected;
      if (succeeded > 0) {
        pushToast(`${actionLabel(action)} applied to ${succeeded} VM${succeeded === 1 ? '' : 's'}`);
      }
      if (failures.length > 0) {
        error = failures.join(' | ');
      }
      await loadVMs();
    } finally {
      const nextPending = { ...pendingActions };
      for (const vm of targets) {
        delete nextPending[vmKey(vm)];
      }
      pendingActions = nextPending;
      bulkRunning = false;
    }
  }

  // Session & Live SSE Streaming
  function stopFallbackPolling() {
    if (pollTimer) {
      clearInterval(pollTimer);
      pollTimer = null;
    }
  }

  function startFallbackPolling() {
    if (pollTimer) return;
    pollTimer = setInterval(loadVMs, 10000);
  }

  function stopPolling() {
    stopFallbackPolling();
    if (stopSSE) {
      stopSSE();
      stopSSE = null;
    }
    sseConnected = false;
  }

  function handleUnauthorized() {
    stopPolling();
    authenticatedUser = null;
    allVMs = [];
    templates = [];
    selectedKeys = {};
    selectedVMRef = null;
    vmDetail = null;
    editTarget = null;
    cloneTarget = null;
    provisionTemplate = null;
    unprotectTarget = null;
    confirmTarget = null;
    bulkConfirmAction = null;
    deleteTemplateTarget = null;
  }

  function applyVMList(vms: VM[], live = false) {
    allVMs = vms;
    loading = false;
    updatedAt = `${live ? 'Live · ' : 'Synced '}${new Date().toLocaleTimeString()}`;

    const valid = new Set(vms.map((v) => vmKey(v)));
    let pruned = false;
    const nextSel: Record<string, boolean> = {};
    for (const k of Object.keys(selectedKeys)) {
      if (valid.has(k)) {
        nextSel[k] = true;
      } else {
        pruned = true;
      }
    }
    if (pruned) {
      selectedKeys = nextSel;
    }

    if (selectedVMRef) {
      const match = vms.find(
        (v) => v.namespace === selectedVMRef!.namespace && v.name === selectedVMRef!.name
      );
      const snap = match ? JSON.stringify(match) : '';
      if (!live || snap !== lastSelectedSnapshot) {
        lastSelectedSnapshot = snap;
        void loadVMDetail(selectedVMRef.namespace, selectedVMRef.name);
      }
    } else {
      lastSelectedSnapshot = '';
    }
  }

  function startPolling() {
    stopPolling();
    stopSSE = subscribeVMEvents({
      onOpen: () => {
        sseConnected = true;
        stopFallbackPolling();
      },
      onVMs: (vms) => {
        sseConnected = true;
        stopFallbackPolling();
        error = '';
        applyVMList(vms, true);
      },
      onError: () => {
        sseConnected = false;
        void (async () => {
          try {
            const session = await checkSession();
            if (!session?.authenticated) {
              handleUnauthorized();
              return;
            }
          } catch {
            // Network interruption — fall back to polling while EventSource retries.
          }
          if (authenticatedUser) {
            startFallbackPolling();
          }
        })();
      },
    });
  }

  async function loadVMs() {
    try {
      error = '';
      const vms = await fetchVMs();
      applyVMList(vms, sseConnected);
    } catch (err) {
      if (err instanceof UnauthorizedError) {
        handleUnauthorized();
        return;
      }
      error = err instanceof Error ? err.message : String(err);
    } finally {
      loading = false;
    }
  }

  async function loadTemplates() {
    try {
      templates = await fetchTemplates();
    } catch (err) {
      if (err instanceof UnauthorizedError) {
        handleUnauthorized();
      }
    }
  }

  async function handleLogin(username: string, password: string) {
    loginError = '';
    loggingIn = true;
    try {
      const session = await login(username, password);
      authenticatedUser = session.username;
      loading = true;
      await Promise.all([loadVMs(), loadTemplates()]);
      const parsed = parseVMHash();
      if (parsed) {
        selectedVMRef = parsed;
        void loadVMDetail(parsed.namespace, parsed.name);
      }
      startPolling();
    } catch (err) {
      loginError = err instanceof Error ? err.message : String(err);
    } finally {
      loggingIn = false;
    }
  }

  async function handleLogout() {
    stopPolling();
    await logout();
    handleUnauthorized();
  }

  onMount(() => {
    applyTheme(theme);

    const syncFromHash = () => {
      editTarget = null;
      cloneTarget = null;
      provisionTemplate = null;
      confirmTarget = null;
      bulkConfirmAction = null;
      deleteTemplateTarget = null;
      unprotectTarget = null;

      const parsed = parseVMHash();
      if (parsed) {
        selectedVMRef = parsed;
        vmDetail = null;
        if (authenticatedUser) {
          void loadVMDetail(parsed.namespace, parsed.name);
        }
      } else {
        selectedVMRef = null;
        vmDetail = null;
        detailError = '';
      }
    };

    window.addEventListener('hashchange', syncFromHash);

    (async () => {
      try {
        const session = await checkSession();
        if (session?.authenticated) {
          authenticatedUser = session.username;
          await Promise.all([loadVMs(), loadTemplates()]);
          syncFromHash();
          startPolling();
        }
      } catch (err) {
        loginError = err instanceof Error ? err.message : String(err);
      } finally {
        checkingAuth = false;
      }
    })();

    return () => {
      stopPolling();
      window.removeEventListener('hashchange', syncFromHash);
    };
  });
</script>

{#snippet ipList(vm: VM)}
  {@const ipv4s = extractIPv4s(vm.ips)}
  {#if ipv4s.length}
    <div class="ip-list">
      {#each ipv4s as ip}
        {@const key = `${vmKey(vm)}:${ip}`}
        <span class="ip-chip mono">
          <span>{ip}</span>
          <button
            type="button"
            class="copy-btn"
            class:copied={copiedKey === key}
            onclick={(e) => {
              e.stopPropagation();
              copyText(key, ip);
            }}
            aria-label={`Copy ${ip}`}
            title={copiedKey === key ? 'Copied!' : `Copy ${ip}`}
          >
            {#if copiedKey === key}
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
                <polyline points="20 6 9 17 4 12" />
              </svg>
            {:else}
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <rect x="9" y="9" width="13" height="13" rx="2" ry="2" />
                <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
              </svg>
            {/if}
          </button>
        </span>
      {/each}
    </div>
  {:else}
    <span class="mono" style="color: var(--muted)">—</span>
  {/if}
{/snippet}

{#snippet protectButton(vm: VM)}
  <button
    type="button"
    class="icon-btn protect-btn"
    class:active={Boolean(vm.protected)}
    onclick={(e) => {
      e.stopPropagation();
      toggleProtect(vm);
    }}
    aria-label={vm.protected ? 'Unprotect VM' : 'Protect VM'}
    title={vm.protected ? 'Protected — click to unlock' : 'Protect VM (lock edit & delete)'}
  >
    {#if vm.protected}
      <svg viewBox="0 0 24 24" fill="currentColor" fill-opacity="0.18" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
        <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z" />
        <polyline points="9 12 11 14 15 10" fill="none" />
      </svg>
    {:else}
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
        <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z" />
      </svg>
    {/if}
  </button>
{/snippet}

{#snippet actionButtons(vm: VM, busy?: ConfirmAction)}
  <button
    type="button"
    class="icon-btn"
    disabled={Boolean(busy)}
    onclick={(e) => {
      e.stopPropagation();
      openClone(vm);
    }}
    aria-label="Clone VM"
    title="Clone"
  >
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
      <rect x="9" y="9" width="13" height="13" rx="2" ry="2" />
      <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
    </svg>
  </button>

  <button
    type="button"
    class="icon-btn"
    disabled={Boolean(busy) || Boolean(vm.protected)}
    onclick={(e) => {
      e.stopPropagation();
      openEdit(vm);
    }}
    aria-label="Edit VM"
    title={vm.protected ? 'VM is protected — unprotect to edit' : 'Edit'}
  >
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
      <path d="M12 20h9" />
      <path d="M16.5 3.5a2.121 2.121 0 1 1 3 3L7 19l-4 1 1-4L16.5 3.5z" />
    </svg>
  </button>

  {#if isStoppedStatus(vm.status)}
    <button
      type="button"
      class="icon-btn start-action"
      disabled={Boolean(busy)}
      onclick={(e) => {
        e.stopPropagation();
        triggerAction(vm, 'start');
      }}
      aria-label={busy === 'start' ? 'Starting VM' : 'Start VM'}
      title={busy === 'start' ? 'Starting...' : 'Start'}
    >
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
        <polygon points="6 4 20 12 6 20 6 4" />
      </svg>
    </button>
  {:else}
    <button
      type="button"
      class="icon-btn warn-action"
      class:spinning={busy === 'restart'}
      disabled={Boolean(busy)}
      onclick={(e) => {
        e.stopPropagation();
        triggerAction(vm, 'restart');
      }}
      aria-label={busy === 'restart' ? 'Restarting VM' : 'Restart VM'}
      title={busy === 'restart' ? 'Restarting...' : 'Restart'}
    >
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
        <path d="M21 12a9 9 0 1 1-2.64-6.36" />
        <polyline points="21 3 21 9 15 9" />
      </svg>
    </button>

    <button
      type="button"
      class="icon-btn danger"
      disabled={Boolean(busy)}
      onclick={(e) => {
        e.stopPropagation();
        triggerAction(vm, 'stop');
      }}
      aria-label={busy === 'stop' ? 'Shutting down VM' : 'Shutdown VM'}
      title={busy === 'stop' ? 'Shutting down...' : 'Shutdown'}
    >
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
        <path d="M18.36 6.64a9 9 0 1 1-12.73 0" />
        <line x1="12" y1="2" x2="12" y2="12" />
      </svg>
    </button>
  {/if}

  <button
    type="button"
    class="icon-btn danger"
    disabled={Boolean(busy) || Boolean(vm.protected)}
    onclick={(e) => {
      e.stopPropagation();
      triggerAction(vm, 'delete');
    }}
    aria-label={busy === 'delete' ? 'Deleting VM' : 'Delete VM'}
    title={vm.protected ? 'VM is protected — unprotect to delete' : busy === 'delete' ? 'Deleting...' : 'Delete'}
  >
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
      <polyline points="3 6 5 6 21 6" />
      <path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6" />
      <path d="M10 11v6M14 11v6" />
      <path d="M9 6V4a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2" />
    </svg>
  </button>
{/snippet}

{#if checkingAuth || !authenticatedUser}
  <LoginView
    {checkingAuth}
    {loggingIn}
    error={loginError}
    {theme}
    onToggleTheme={toggleTheme}
    onLogin={handleLogin}
  />
{:else}
  <div class="app-shell">
    <TopBar
      username={authenticatedUser}
      {sseConnected}
      {updatedAt}
      {loading}
      inDetailView={Boolean(selectedVM)}
      {theme}
      onGoHome={closeVM}
      onNewVM={openNewVMModal}
      onRefresh={() => {
        if (selectedVMRef) {
          void loadVMDetail(selectedVMRef.namespace, selectedVMRef.name);
        }
        void loadVMs();
      }}
      onToggleTheme={toggleTheme}
      onLogout={handleLogout}
    />

    <main class="workspace-main">
      {#if selectedVM}
        <VMDetailPage
          vm={selectedVM}
          detail={vmDetail}
          loading={detailLoading}
          error={detailError}
          busy={pendingActions[vmKey(selectedVM)]}
          {copiedKey}
          onBack={closeVM}
          onCopyIP={copyText}
          onRequestStart={(vm) => triggerAction(vm, 'start')}
          {protectButton}
          {actionButtons}
        />
      {:else}
        <FleetSummary
          totals={fleetTotals}
          {statusFilter}
          onSelectFilter={(next) => (statusFilter = next)}
        />

        <VMInventory
          totalCount={namespaceScopedVMs.length}
          {filteredVMs}
          {namespaces}
          {loading}
          {error}
          {search}
          {selectedNamespace}
          {statusFilter}
          {sortBy}
          {viewMode}
          {selectedKeys}
          {pendingActions}
          {bulkRunning}
          selectedCount={selectedVMs.length}
          {allFilteredSelected}
          {someFilteredSelected}
          bulkEligibleStartCount={bulkEligibleStart.length}
          bulkEligibleRestartCount={bulkEligibleRestart.length}
          bulkEligibleStopCount={bulkEligibleStop.length}
          bulkEligibleDeleteCount={bulkEligibleDelete.length}
          onSearchChange={(val) => (search = val)}
          onNamespaceChange={(ns) => (selectedNamespace = ns)}
          onStatusFilterChange={(f) => (statusFilter = f)}
          onSortChange={(s) => (sortBy = s)}
          onViewModeChange={setViewMode}
          onToggleSelectVM={toggleSelectVM}
          onToggleSelectAllFiltered={toggleSelectAllFiltered}
          onClearSelection={clearSelection}
          onRequestBulkAction={(action) => (bulkConfirmAction = action)}
          onOpenVM={openVM}
          onNewVM={openNewVMModal}
          {ipList}
          {protectButton}
          {actionButtons}
        />

        <TemplateCatalog
          templates={allTemplates}
          targetNamespace={selectedNamespace || 'default'}
          onProvision={openProvisionModal}
          onCustomImage={openCustomImageModal}
          onDeleteSaved={(tpl) => (deleteTemplateTarget = tpl)}
        />
      {/if}
    </main>
  </div>
{/if}

{#if provisionTemplate}
  <ProvisionVMModal
    template={provisionTemplate}
    {allTemplates}
    defaultNamespace={selectedNamespace || 'default'}
    onClose={() => (provisionTemplate = null)}
    onProvisioned={handleProvisioned}
    onSaveTemplate={handleSaveCustomTemplate}
    onUnauthorized={handleUnauthorized}
  />
{/if}

{#if cloneTarget}
  <CloneVMModal
    vm={cloneTarget}
    onClose={() => (cloneTarget = null)}
    onCloned={handleCloned}
    onUnauthorized={handleUnauthorized}
  />
{/if}

{#if editTarget}
  <EditVMModal
    vm={editTarget}
    initialDetail={vmDetail}
    onClose={() => (editTarget = null)}
    onSaved={handleVMSaved}
    onUnauthorized={handleUnauthorized}
  />
{/if}

{#if unprotectTarget}
  <Modal
    title="Unlock Protected VM"
    subtitle={`${unprotectTarget.namespace}/${unprotectTarget.name}`}
    titleId="unprotect-vm-title"
    size="sm"
    busy={unprotecting}
    onClose={() => (unprotectTarget = null)}
  >
    <form id="unprotect-vm-form" class="confirm-body" onsubmit={confirmUnprotect}>
      <p class="confirm-text">
        Enter your account password to disable edit and delete protection on
        <strong class="mono">{unprotectTarget.namespace}/{unprotectTarget.name}</strong>.
      </p>
      {#if unprotectError}
        <div class="alert-banner error" role="alert">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <circle cx="12" cy="12" r="10" />
            <line x1="12" y1="8" x2="12" y2="12" />
            <line x1="12" y1="16" x2="12.01" y2="16" />
          </svg>
          <span>{unprotectError}</span>
        </div>
      {/if}
      <label class="field">
        <span class="field-label">Password</span>
        <input
          bind:value={unprotectPassword}
          type="password"
          autocomplete="current-password"
          required
          disabled={unprotecting}
        />
      </label>
    </form>

    {#snippet footer()}
      <button type="button" onclick={() => (unprotectTarget = null)} disabled={unprotecting}>
        Cancel
      </button>
      <button type="submit" form="unprotect-vm-form" class="btn-primary" disabled={unprotecting}>
        {unprotecting ? 'Verifying...' : 'Unprotect VM'}
      </button>
    {/snippet}
  </Modal>
{/if}

{#if confirmTarget}
  {@const label = actionLabel(confirmTarget.action)}
  {@const isDestructive = confirmTarget.action === 'stop' || confirmTarget.action === 'delete'}
  <Modal
    title={`${label} Virtual Machine`}
    titleId="single-confirm-title"
    size="sm"
    onClose={() => (confirmTarget = null)}
  >
    <p class="confirm-text">
      Are you sure you want to {label.toLowerCase()}
      <strong class="mono">{confirmTarget.vm.namespace}/{confirmTarget.vm.name}</strong>?
      {#if confirmTarget.action === 'delete'}
        This action permanently removes the virtual machine and its managed volumes.
      {/if}
    </p>

    {#snippet footer()}
      <button type="button" onclick={() => (confirmTarget = null)}>Cancel</button>
      <button
        type="button"
        class={isDestructive ? 'btn-danger' : 'btn-primary'}
        onclick={confirmSingleAction}
      >
        {label}
      </button>
    {/snippet}
  </Modal>
{/if}

{#if bulkConfirmAction}
  {@const label = actionLabel(bulkConfirmAction)}
  {@const skipped = selectedVMs.length - bulkConfirmTargets.length}
  {@const isDestructive = bulkConfirmAction === 'stop' || bulkConfirmAction === 'delete'}
  <Modal
    title={`${label} ${bulkConfirmTargets.length} VM${bulkConfirmTargets.length === 1 ? '' : 's'}`}
    titleId="bulk-confirm-title"
    size="sm"
    busy={bulkRunning}
    onClose={() => (bulkConfirmAction = null)}
  >
    <p class="confirm-text">
      Confirm {label.toLowerCase()} for the following virtual machine{bulkConfirmTargets.length === 1 ? '' : 's'}:
    </p>
    <div class="bulk-chip-box">
      {#each bulkConfirmTargets as t (vmKey(t))}
        <span class="bulk-chip mono">{t.namespace}/{t.name}</span>
      {/each}
    </div>
    {#if skipped > 0}
      <div class="alert-banner warn">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <circle cx="12" cy="12" r="10" />
          <line x1="12" y1="8" x2="12" y2="12" />
          <line x1="12" y1="16" x2="12.01" y2="16" />
        </svg>
        <span>
          {skipped} selected VM{skipped === 1 ? ' is' : 's are'} ineligible ({bulkConfirmAction === 'delete' ? 'protected' : 'already in target state'}) and will be skipped.
        </span>
      </div>
    {/if}

    {#snippet footer()}
      <button type="button" onclick={() => (bulkConfirmAction = null)} disabled={bulkRunning}>
        Cancel
      </button>
      <button
        type="button"
        class={isDestructive ? 'btn-danger' : 'btn-primary'}
        disabled={bulkRunning || bulkConfirmTargets.length === 0}
        onclick={confirmBulkAction}
      >
        {label} ({bulkConfirmTargets.length})
      </button>
    {/snippet}
  </Modal>
{/if}

{#if deleteTemplateTarget}
  <Modal
    title="Delete Saved Template"
    titleId="delete-tpl-title"
    size="sm"
    onClose={() => (deleteTemplateTarget = null)}
  >
    <p class="confirm-text">
      Remove saved preset <strong>{deleteTemplateTarget.name}</strong> from your Image &amp; Template Catalog?
    </p>

    {#snippet footer()}
      <button type="button" onclick={() => (deleteTemplateTarget = null)}>Cancel</button>
      <button type="button" class="btn-danger" onclick={confirmDeleteSavedTemplate}>
        Delete Preset
      </button>
    {/snippet}
  </Modal>
{/if}

<ToastStack {toasts} onDismiss={dismissToast} />

<style>
  .app-shell {
    min-height: 100vh;
    display: flex;
    flex-direction: column;
  }

  .workspace-main {
    flex: 1;
    width: 100%;
    max-width: 1360px;
    margin: 0 auto;
    padding: 20px 24px 48px;
    display: flex;
    flex-direction: column;
    gap: 18px;
  }

  .confirm-body {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .confirm-text {
    margin: 0;
    color: var(--muted);
    line-height: 1.5;
    font-size: 13.5px;
  }

  .confirm-text strong {
    color: var(--text);
  }

  .bulk-chip-box {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    max-height: 150px;
    overflow-y: auto;
    padding: 9px;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
  }

  .bulk-chip {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 4px;
    padding: 2px 7px;
    font-size: 11.5px;
    color: var(--text);
  }

  @media (max-width: 640px) {
    .workspace-main {
      padding: 14px 14px 36px;
    }
  }
</style>
