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
    type VMAction,
    type VMDetail,
    type VMTemplate,
  } from './lib/api';
  import {
    createBlankCustomTemplate,
    deleteSavedTemplate,
    loadSavedTemplates,
    saveCustomTemplate,
    type NewSavedTemplateInput,
  } from './lib/templates';
  import { copyToClipboard } from './lib/clipboard';
  import { applyTheme, getInitialTheme, type Theme } from './lib/theme';
  import CloneVMModal from './lib/CloneVMModal.svelte';
  import EditVMModal from './lib/EditVMModal.svelte';
  import ProvisionVMModal from './lib/ProvisionVMModal.svelte';
  import VMDetailPage from './lib/VMDetailPage.svelte';

  let checkingAuth = $state(true);
  let authenticatedUser = $state<string | null>(null);
  let loginUsername = $state('');
  let loginPassword = $state('');
  let loginError = $state('');
  let loggingIn = $state(false);

  let allVMs = $state<VM[]>([]);
  let search = $state('');
  let selectedNamespace = $state('');
  let loading = $state(true);
  let error = $state('');
  let updatedAt = $state('');
  type ConfirmAction = VMAction | 'delete';
  let pendingActions = $state<Record<string, ConfirmAction>>({});
  let confirmTarget = $state<{ vm: VM; action: ConfirmAction } | null>(null);
  let editTarget = $state<VM | null>(null);
  let cloneTarget = $state<VM | null>(null);
  let unprotectTarget = $state<VM | null>(null);
  let unprotectPassword = $state('');
  let unprotectError = $state('');
  let unprotecting = $state(false);
  let templates = $state<VMTemplate[]>([]);
  let savedTemplates = $state<VMTemplate[]>(loadSavedTemplates());
  let deleteTemplateTarget = $state<VMTemplate | null>(null);
  let provisionTemplate = $state<VMTemplate | null>(null);
  let provisionNotice = $state('');
  let selectedKeys = $state<Record<string, boolean>>({});
  let bulkConfirmAction = $state<ConfirmAction | null>(null);
  let bulkRunning = $state(false);
  let sseConnected = $state(false);
  let copiedKey = $state('');
  let copyTimer: ReturnType<typeof setTimeout> | null = null;
  function readStorage(key: string): string | null {
    try {
      return localStorage.getItem(key);
    } catch {
      return null;
    }
  }

  function writeStorage(key: string, value: string) {
    try {
      localStorage.setItem(key, value);
    } catch {
      // Ignore storage errors when storage is blocked or full.
    }
  }

  let theme = $state<Theme>(getInitialTheme());
  let viewMode = $state<'table' | 'grid'>(
    readStorage('vmpire-view') === 'grid' ? 'grid' : 'table'
  );
  let selectedVMRef = $state<{ namespace: string; name: string } | null>(null);
  let vmDetail = $state<VMDetail | null>(null);
  let detailLoading = $state(false);
  let detailError = $state('');

  let pollTimer: ReturnType<typeof setInterval> | null = null;
  let stopSSE: (() => void) | null = null;
  let lastSelectedSnapshot = '';

  let selectedVM = $derived.by(() => {
    if (!selectedVMRef) return null;
    const found = allVMs.find(
      (v) => v.namespace === selectedVMRef!.namespace && v.name === selectedVMRef!.name
    );
    if (found) return found;
    if (vmDetail && vmDetail.namespace === selectedVMRef.namespace && vmDetail.name === selectedVMRef.name) {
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

  let namespaces = $derived(
    [...new Set(allVMs.map((vm) => vm.namespace))].sort()
  );

  let filteredVMs = $derived(
    allVMs
      .filter((vm) => {
        if (selectedNamespace && vm.namespace !== selectedNamespace) return false;
        if (search.trim() && !vm.name.toLowerCase().includes(search.trim().toLowerCase())) {
          return false;
        }
        return true;
      })
      .sort((a, b) => Number(Boolean(b.protected)) - Number(Boolean(a.protected)))
  );

  let allTemplates = $derived([...templates, ...savedTemplates]);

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
      const stopped = vm.status.toLowerCase() === 'stopped';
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

  function setIndeterminate(node: HTMLInputElement, value: boolean) {
    node.indeterminate = value;
    return {
      update(next: boolean) {
        node.indeterminate = next;
      },
    };
  }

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

  function statusClass(status: string): string {
    const s = (status || '').toLowerCase();
    if (s === 'running') return 'running';
    if (s === 'stopped' || s === 'terminating') return 'stopped';
    if (s.includes('error') || s.includes('crash')) return 'error';
    return '';
  }

  function toggleTheme() {
    theme = theme === 'light' ? 'dark' : 'light';
    applyTheme(theme);
  }

  function setViewMode(mode: 'table' | 'grid') {
    viewMode = mode;
    writeStorage('vmpire-view', mode);
  }

  function formatResources(vm: VM): string {
    return [vm.cpu, vm.memory, vm.disk].filter(Boolean).join(' / ') || '—';
  }

  function vmKey(vm: VM): string {
    return `${vm.namespace}/${vm.name}`;
  }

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
        authenticatedUser = null;
        allVMs = [];
        selectedVMRef = null;
        vmDetail = null;
        stopPolling();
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

  function handleCardKeydown(event: KeyboardEvent, vm: VM) {
    if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault();
      openVM(vm);
    }
  }

  async function copyIP(key: string, ip: string) {
    const ok = await copyToClipboard(ip);
    if (!ok) {
      error = `Failed to copy ${ip}`;
      return;
    }
    copiedKey = key;
    if (copyTimer) clearTimeout(copyTimer);
    copyTimer = setTimeout(() => {
      copiedKey = '';
    }, 1500);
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
    provisionNotice = '';
    cloneTarget = vm;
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
      await loadVMs();
    } catch (err) {
      if (err instanceof UnauthorizedError) {
        authenticatedUser = null;
        allVMs = [];
        templates = [];
        selectedVMRef = null;
        vmDetail = null;
        stopPolling();
        return;
      }
      error = err instanceof Error ? err.message : String(err);
    }
  }

  async function confirmUnprotect(event: SubmitEvent) {
    event.preventDefault();
    if (!unprotectTarget) return;
    unprotectError = '';
    unprotecting = true;
    try {
      await setVMProtected(unprotectTarget.namespace, unprotectTarget.name, false, unprotectPassword);
      unprotectTarget = null;
      unprotectPassword = '';
      await loadVMs();
    } catch (err) {
      if (err instanceof UnauthorizedError) {
        authenticatedUser = null;
        allVMs = [];
        templates = [];
        selectedVMRef = null;
        vmDetail = null;
        unprotectTarget = null;
        stopPolling();
        return;
      }
      unprotectError = err instanceof Error ? err.message : String(err);
    } finally {
      unprotecting = false;
    }
  }

  async function handleVMSaved(updated: VMDetail) {
    editTarget = null;
    if (selectedVMRef?.namespace === updated.namespace && selectedVMRef?.name === updated.name) {
      vmDetail = updated;
    }
    await loadVMs();
  }

  function actionLabel(action: ConfirmAction): string {
    if (action === 'stop') return 'Shutdown';
    if (action === 'restart') return 'Restart';
    if (action === 'delete') return 'Delete';
    return 'Start';
  }

  function openProvisionModal(tpl: VMTemplate) {
    provisionNotice = '';
    provisionTemplate = tpl;
  }

  function openCustomImageModal() {
    provisionNotice = '';
    provisionTemplate = createBlankCustomTemplate();
  }

  function handleSaveCustomTemplate(input: NewSavedTemplateInput) {
    savedTemplates = saveCustomTemplate(input);
  }

  function confirmDeleteSavedTemplate() {
    if (!deleteTemplateTarget) return;
    savedTemplates = deleteSavedTemplate(deleteTemplateTarget.id);
    deleteTemplateTarget = null;
  }

  async function handleProvisioned(created: VM) {
    provisionTemplate = null;
    provisionNotice = `Provisioned ${created.namespace}/${created.name} (disk image importing...)`;
    await loadVMs();
  }

  async function handleCloned(created: VM) {
    cloneTarget = null;
    provisionNotice = `Cloned ${created.namespace}/${created.name} (cloning disk volumes...)`;
    await loadVMs();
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
        } else if (action === 'delete') {
          delete nextSelected[vmKey(vm)];
          if (selectedVMRef?.namespace === vm.namespace && selectedVMRef?.name === vm.name) {
            closeVM();
          }
        }
      }
      selectedKeys = nextSelected;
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

  async function confirmAction() {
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
      } else {
        await runVMAction(vm.namespace, vm.name, action);
      }
      await loadVMs();
    } catch (err) {
      if (err instanceof UnauthorizedError) {
        authenticatedUser = null;
        allVMs = [];
        selectedVMRef = null;
        vmDetail = null;
        stopPolling();
        return;
      }
      error = err instanceof Error ? err.message : String(err);
    } finally {
      const next = { ...pendingActions };
      delete next[key];
      pendingActions = next;
    }
  }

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

  function applyVMList(vms: VM[], live = false) {
    allVMs = vms;
    loading = false;
    updatedAt = `${live ? 'Live • ' : 'Updated '}${new Date().toLocaleTimeString()}`;

    // Prune deleted VMs from multi-select state.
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

  async function handleLogin(event: SubmitEvent) {
    event.preventDefault();
    loginError = '';
    loggingIn = true;
    try {
      const session = await login(loginUsername.trim(), loginPassword);
      authenticatedUser = session.username;
      loginPassword = '';
      loading = true;
      await Promise.all([loadVMs(), loadTemplates()]);
      startPolling();
    } catch (err) {
      loginError = err instanceof Error ? err.message : String(err);
    } finally {
      loggingIn = false;
    }
  }

  async function loadTemplates() {
    try {
      templates = await fetchTemplates();
    } catch (err) {
      if (err instanceof UnauthorizedError) {
        authenticatedUser = null;
        allVMs = [];
        templates = [];
        stopPolling();
      }
    }
  }

  async function handleLogout() {
    stopPolling();
    await logout();
    handleUnauthorized();
    loginPassword = '';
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
  {@const ipv4s = (vm.ips ?? []).filter((ip) => !ip.includes(':'))}
  {#if ipv4s.length}
    <div class="ip-list">
      {#each ipv4s as ip}
        {@const key = `${vmKey(vm)}:${ip}`}
        <span class="ip-item mono">
          <span>{ip}</span>
          <button
            type="button"
            class="icon-btn copy-btn"
            class:copied={copiedKey === key}
            onclick={(e) => {
              e.stopPropagation();
              copyIP(key, ip);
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
    <span class="mono">—</span>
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
    title={vm.protected ? 'Protected — click to unprotect' : 'Protect VM (prevent edit/delete)'}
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

{#snippet selectCheckbox(vm: VM)}
  <input
    type="checkbox"
    class="vm-select-cb"
    checked={Boolean(selectedKeys[vmKey(vm)])}
    aria-label={`Select ${vm.namespace}/${vm.name}`}
    onclick={(e) => e.stopPropagation()}
    onkeydown={(e) => e.stopPropagation()}
    onchange={() => toggleSelectVM(vm)}
  />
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
  {#if vm.status.toLowerCase() === 'stopped'}
    <button
      type="button"
      class="icon-btn"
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
      class="icon-btn"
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
      title={busy === 'stop' ? 'Stopping...' : 'Shutdown'}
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

<header>
  <div class="brand">
    <svg class="brand-logo" viewBox="0 0 64 64" aria-hidden="true">
      <rect width="64" height="64" rx="14" fill="#0f1117" />
      <path d="M16 18l16 28 16-28" fill="none" stroke="#3b82f6" stroke-width="7" stroke-linecap="round" stroke-linejoin="round" />
      <path d="M25 22l3 8 4-8 4 8 3-8" fill="none" stroke="#ef4444" stroke-width="3" stroke-linecap="round" stroke-linejoin="round" />
    </svg>
    <h1>vmpire</h1>
  </div>
  <div class="controls">
    {#if authenticatedUser && !selectedVM}
      <input bind:value={search} type="search" placeholder="Filter by name..." />
      <select bind:value={selectedNamespace}>
        <option value="">All namespaces</option>
        {#each namespaces as ns}
          <option value={ns}>{ns}</option>
        {/each}
      </select>
      <button
        id="refresh-btn"
        type="button"
        onclick={loadVMs}
        aria-label="Refresh VMs"
        title="Refresh"
      >
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M21 12a9 9 0 1 1-2.64-6.36" />
          <polyline points="21 3 21 9 15 9" />
        </svg>
      </button>
      <div class="view-toggle" role="group" aria-label="View mode">
        <button
          type="button"
          class:active={viewMode === 'table'}
          onclick={() => setViewMode('table')}
          aria-label="Table view"
          title="Table view"
        >
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M3 6h18M3 12h18M3 18h18" />
          </svg>
        </button>
        <button
          type="button"
          class:active={viewMode === 'grid'}
          onclick={() => setViewMode('grid')}
          aria-label="Grid view"
          title="Grid view"
        >
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <rect x="3" y="3" width="7" height="7" rx="1" />
            <rect x="14" y="3" width="7" height="7" rx="1" />
            <rect x="3" y="14" width="7" height="7" rx="1" />
            <rect x="14" y="14" width="7" height="7" rx="1" />
          </svg>
        </button>
      </div>
    {/if}
    <button
      id="theme-toggle"
      type="button"
      onclick={toggleTheme}
      aria-label={theme === 'light' ? 'Switch to dark theme' : 'Switch to light theme'}
      title={theme === 'light' ? 'Switch to dark theme' : 'Switch to light theme'}
    >
      {#if theme === 'light'}
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z" />
        </svg>
      {:else}
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <circle cx="12" cy="12" r="4" />
          <path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41" />
        </svg>
      {/if}
    </button>
    {#if authenticatedUser}
      <button type="button" onclick={handleLogout}>Logout</button>
    {/if}
  </div>
</header>

<main>
  {#if checkingAuth}
    <div class="auth-wrap">
      <div class="auth-card">Checking session...</div>
    </div>
  {:else if !authenticatedUser}
    <div class="auth-wrap">
      <form class="auth-card" onsubmit={handleLogin}>
        <h2>Sign in to vmpire</h2>
        {#if loginError}
          <div class="auth-error">{loginError}</div>
        {/if}
        <label>
          <span>Username</span>
          <input
            bind:value={loginUsername}
            type="text"
            autocomplete="username"
            required
          />
        </label>
        <label>
          <span>Password</span>
          <input
            bind:value={loginPassword}
            type="password"
            autocomplete="current-password"
            required
          />
        </label>
        <button type="submit" class="primary" disabled={loggingIn}>
          {loggingIn ? 'Signing in...' : 'Sign in'}
        </button>
      </form>
    </div>
  {:else if selectedVM}
    <VMDetailPage
      vm={selectedVM}
      detail={vmDetail}
      loading={detailLoading}
      error={detailError}
      busy={pendingActions[vmKey(selectedVM)]}
      {copiedKey}
      onBack={closeVM}
      onCopyIP={copyIP}
      {statusClass}
      {actionButtons}
    />
  {:else}
    <div class="meta">
      <div class="meta-left">
        {#if viewMode === 'grid' && filteredVMs.length > 0 && !loading}
          <label class="select-all-grid">
            <input
              type="checkbox"
              class="vm-select-cb"
              checked={allFilteredSelected}
              use:setIndeterminate={someFilteredSelected}
              onchange={toggleSelectAllFiltered}
              aria-label="Select all shown VMs"
            />
            <span>Select all</span>
          </label>
        {/if}
        <span>
          {#if error}
            Error: {error}
          {:else if loading}
            Loading VMs...
          {:else}
            {filteredVMs.length} VM{filteredVMs.length === 1 ? '' : 's'} shown ({allVMs.length} total)
          {/if}
        </span>
      </div>
      <span class="meta-status">
        {#if sseConnected}
          <span class="live-dot" title="Real-time SSE watch active"></span>
        {/if}
        <span>{updatedAt}</span>
      </span>
    </div>

    {#if selectedVMs.length > 0}
      <div class="bulk-bar" role="region" aria-label="Bulk VM actions">
        <div class="bulk-count">
          <strong>{selectedVMs.length}</strong> VM{selectedVMs.length === 1 ? '' : 's'} selected
        </div>
        <div class="bulk-actions">
          <button
            type="button"
            disabled={bulkRunning || bulkEligibleStart.length === 0}
            onclick={() => (bulkConfirmAction = 'start')}
            title="Start selected stopped VMs"
          >
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <polygon points="6 4 20 12 6 20 6 4" />
            </svg>
            <span>Start ({bulkEligibleStart.length})</span>
          </button>
          <button
            type="button"
            disabled={bulkRunning || bulkEligibleRestart.length === 0}
            onclick={() => (bulkConfirmAction = 'restart')}
            title="Restart selected running VMs"
          >
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M21 12a9 9 0 1 1-2.64-6.36" />
              <polyline points="21 3 21 9 15 9" />
            </svg>
            <span>Restart ({bulkEligibleRestart.length})</span>
          </button>
          <button
            type="button"
            disabled={bulkRunning || bulkEligibleStop.length === 0}
            onclick={() => (bulkConfirmAction = 'stop')}
            title="Shutdown selected running VMs"
          >
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M18.36 6.64a9 9 0 1 1-12.73 0" />
              <line x1="12" y1="2" x2="12" y2="12" />
            </svg>
            <span>Shutdown ({bulkEligibleStop.length})</span>
          </button>
          <button
            type="button"
            class="bulk-danger"
            disabled={bulkRunning || bulkEligibleDelete.length === 0}
            onclick={() => (bulkConfirmAction = 'delete')}
            title="Delete selected unprotected VMs"
          >
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <polyline points="3 6 5 6 21 6" />
              <path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6" />
              <path d="M10 11v6M14 11v6" />
              <path d="M9 6V4a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2" />
            </svg>
            <span>Delete ({bulkEligibleDelete.length})</span>
          </button>
          <button type="button" onclick={clearSelection} disabled={bulkRunning}>
            Clear
          </button>
        </div>
      </div>
    {/if}

    {#if viewMode === 'table'}
      <table>
        <thead>
          <tr>
            <th class="select-col">
              <input
                type="checkbox"
                class="vm-select-cb"
                checked={allFilteredSelected}
                disabled={loading || filteredVMs.length === 0}
                use:setIndeterminate={someFilteredSelected}
                onchange={toggleSelectAllFiltered}
                aria-label="Select all shown VMs"
              />
            </th>
            <th>Name</th>
            <th>Namespace</th>
            <th>Status</th>
            <th>Ready</th>
            <th>CPU / Memory / Disk</th>
            <th>Node</th>
            <th>IPs</th>
            <th>Actions</th>
          </tr>
        </thead>
        <tbody>
          {#if loading}
            <tr><td colspan="9" class="empty">Loading...</td></tr>
          {:else if filteredVMs.length === 0}
            <tr><td colspan="9" class="empty">No virtual machines found</td></tr>
          {:else}
            {#each filteredVMs as vm (`${vm.namespace}/${vm.name}`)}
              {@const busy = pendingActions[vmKey(vm)]}
              {@const isSelected = Boolean(selectedKeys[vmKey(vm)])}
              <tr
                class="vm-row-clickable"
                class:selected={isSelected}
                tabindex="0"
                onclick={() => openVM(vm)}
                onkeydown={(e) => handleCardKeydown(e, vm)}
              >
                <td class="select-col" onclick={(e) => e.stopPropagation()}>
                  {@render selectCheckbox(vm)}
                </td>
                <td>
                  <div class="name-with-protect">
                    {@render protectButton(vm)}
                    <strong>{vm.name}</strong>
                  </div>
                </td>
                <td class="mono">{vm.namespace}</td>
                <td><span class={`badge ${statusClass(vm.status)}`}>{vm.status}</span></td>
                <td>{vm.ready ? 'True' : 'False'}</td>
                <td class="mono">{formatResources(vm)}</td>
                <td class="mono">{vm.node || '—'}</td>
                <td>{@render ipList(vm)}</td>
                <td>
                  <div class="row-actions">
                    {@render actionButtons(vm, busy)}
                  </div>
                </td>
              </tr>
            {/each}
          {/if}
        </tbody>
      </table>
    {:else if loading}
      <div class="empty-card">Loading...</div>
    {:else if filteredVMs.length === 0}
      <div class="empty-card">No virtual machines found</div>
    {:else}
      <div class="vm-grid">
        {#each filteredVMs as vm (`${vm.namespace}/${vm.name}`)}
          {@const busy = pendingActions[vmKey(vm)]}
          {@const isSelected = Boolean(selectedKeys[vmKey(vm)])}
          <div
            class="vm-card"
            class:selected={isSelected}
            role="button"
            tabindex="0"
            onclick={() => openVM(vm)}
            onkeydown={(e) => handleCardKeydown(e, vm)}
          >
            <div class="vm-card-head">
              <div class="vm-card-title">
                {@render selectCheckbox(vm)}
                {@render protectButton(vm)}
                <div>
                  <div class="vm-name">{vm.name}</div>
                  <div class="vm-ns mono">{vm.namespace}</div>
                </div>
              </div>
              <span class={`badge ${statusClass(vm.status)}`}>{vm.status}</span>
            </div>
            <div class="vm-card-rows">
              <div class="vm-row">
                <span class="vm-label">Ready</span>
                <span>{vm.ready ? 'True' : 'False'}</span>
              </div>
              <div class="vm-row">
                <span class="vm-label">Resources</span>
                <span class="mono">{formatResources(vm)}</span>
              </div>
              <div class="vm-row">
                <span class="vm-label">Node</span>
                <span class="mono">{vm.node || '—'}</span>
              </div>
              <div class="vm-row">
                <span class="vm-label">IPs</span>
                {@render ipList(vm)}
              </div>
            </div>
            <div class="card-actions">
              {@render actionButtons(vm, busy)}
            </div>
          </div>
        {/each}
      </div>
    {/if}

    <section class="templates-section" aria-label="Quick provision VM templates">
      <div class="templates-head">
        <div>
          <h2>Quick Provision Templates</h2>
          <p class="templates-sub">
            One-click QCOW2 or custom cloud images in namespace <span class="mono">{selectedNamespace || 'default'}</span> (default login: <span class="mono">root / vmpire</span>)
          </p>
        </div>
        <div class="templates-head-actions">
          {#if provisionNotice}
            <div class="provision-notice">{provisionNotice}</div>
          {/if}
          <button type="button" class="custom-img-btn" onclick={openCustomImageModal}>
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <line x1="12" y1="5" x2="12" y2="19" />
              <line x1="5" y1="12" x2="19" y2="12" />
            </svg>
            <span>Custom Image URL</span>
          </button>
        </div>
      </div>
      {#if allTemplates.length > 0}
        <div class="template-grid">
          {#each allTemplates as tpl (tpl.id)}
            <div class="template-card">
              <div class="template-top">
                <div class="template-title-wrap">
                  <div class="distro-logo" aria-hidden="true">
                    {#if tpl.os.toLowerCase().includes('alpine')}
                      <svg viewBox="0 0 24 24" fill="none">
                        <polygon points="12,3 21,8.2 21,15.8 12,21 3,15.8 3,8.2" fill="#0d597f" />
                        <path d="M5.5 15.5l4-5.5 2.5 3.2 2.5-4.2 4 6.5h-13z" fill="#fff" />
                      </svg>
                    {:else if tpl.os.toLowerCase().includes('debian')}
                      <svg viewBox="0 0 24 24" fill="none">
                        <circle cx="12" cy="12" r="10" fill="#a80030" fill-opacity="0.14" />
                        <path
                          d="M12.7 14.2c-.8.4-1.8-.2-1.8-1.1 0-1.2 1.2-2 2.4-1.7 1.7.4 2.4 2.4 1.6 4-1.1 2.2-4.1 2.7-6.1 1.3-2.6-1.8-2.9-5.6-.7-8 2.6-2.9 7.5-2.6 9.7.6 1.5 2.2 1.4 5.2-.1 7.3"
                          stroke="#d70a53"
                          stroke-width="2"
                          stroke-linecap="round"
                        />
                      </svg>
                    {:else if tpl.os.toLowerCase().includes('ubuntu')}
                      <svg viewBox="0 0 24 24" fill="none">
                        <circle cx="12" cy="12" r="10" fill="#e95420" />
                        <circle cx="12" cy="12" r="4.3" stroke="#fff" stroke-width="2" />
                        <circle cx="12" cy="5.7" r="1.5" fill="#fff" />
                        <circle cx="6.6" cy="15.1" r="1.5" fill="#fff" />
                        <circle cx="17.4" cy="15.1" r="1.5" fill="#fff" />
                      </svg>
                    {:else if tpl.os.toLowerCase().includes('alma')}
                      <svg viewBox="0 0 24 24" fill="none">
                        <circle cx="12" cy="12" r="10" fill="#0f4266" fill-opacity="0.2" />
                        <path d="M12 4.5l2.1 4.4-2.1 2.1-2.1-2.1L12 4.5z" fill="#ee3d4a" />
                        <path d="M19.1 9.7l-3.6 3.3-2.8-.9.9-2.8 5.5.4z" fill="#ffcb05" />
                        <path d="M16.4 18.1l-4.2-2.4-.2-2.9 2.6-1.4 1.8 6.7z" fill="#00a3e0" />
                        <path d="M7.6 18.1l1.8-6.7 2.6 1.4-.2 2.9-4.2 2.4z" fill="#86be43" />
                        <path d="M4.9 9.7l5.5-.4.9 2.8-2.8.9-3.6-3.3z" fill="#38bdf8" />
                      </svg>
                    {:else if tpl.os.toLowerCase().includes('rocky')}
                      <svg viewBox="0 0 24 24" fill="none">
                        <circle cx="12" cy="12" r="10" fill="#10b981" />
                        <path d="M7 16l4.2-6 3 3.8 2.8-3.3L19 16H7z" fill="#fff" />
                      </svg>
                    {:else}
                      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                        <path d="M21 16V8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16z" />
                        <polyline points="3.27 6.96 12 12.01 20.73 6.96" />
                        <line x1="12" y1="22.08" x2="12" y2="12" />
                      </svg>
                    {/if}
                  </div>
                  <div>
                    <div class="template-name">{tpl.name}</div>
                    <div class="template-desc">{tpl.description}</div>
                  </div>
                </div>
                <span class={`size-badge ${tpl.size}`}>{tpl.size}</span>
              </div>
              <div class="template-footer">
                <div class="template-meta mono">
                  <span>{tpl.cpu} vCPU / {tpl.memory} / {tpl.disk}</span>
                  <span class="qcow-tag">{tpl.custom ? 'Saved' : 'QCOW2'}</span>
                </div>
                <div class="template-card-btns">
                  {#if tpl.custom}
                    <button
                      type="button"
                      class="icon-btn danger"
                      onclick={() => (deleteTemplateTarget = tpl)}
                      aria-label={`Delete saved template ${tpl.name}`}
                      title="Delete saved template"
                    >
                      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                        <polyline points="3 6 5 6 21 6" />
                        <path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6" />
                      </svg>
                    </button>
                  {/if}
                  <button
                    type="button"
                    class="icon-btn"
                    onclick={() => openProvisionModal(tpl)}
                    aria-label={`Provision ${tpl.name} (${tpl.size})`}
                    title="Provision VM"
                  >
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                      <line x1="12" y1="5" x2="12" y2="19" />
                      <line x1="5" y1="12" x2="19" y2="12" />
                    </svg>
                  </button>
                </div>
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </section>
  {/if}
</main>

<svelte:window
  onkeydown={(e) => {
    if (e.key === 'Escape') {
      if (unprotectTarget && !unprotecting) {
        unprotectTarget = null;
      } else if (confirmTarget) {
        confirmTarget = null;
      } else if (bulkConfirmAction && !bulkRunning) {
        bulkConfirmAction = null;
      } else if (deleteTemplateTarget) {
        deleteTemplateTarget = null;
      }
    }
  }}
/>

{#if unprotectTarget}
  <div
    class="modal-backdrop"
    role="presentation"
    onclick={(e) => {
      if (e.target === e.currentTarget && !unprotecting) unprotectTarget = null;
    }}
  >
    <div class="modal" role="dialog" aria-modal="true" aria-labelledby="unprotect-title">
      <form class="unprotect-form" onsubmit={confirmUnprotect}>
        <h2 id="unprotect-title">Unprotect VM</h2>
        <p>
          Enter your password to disable protection on
          <strong class="mono">{unprotectTarget.namespace}/{unprotectTarget.name}</strong>.
        </p>
        {#if unprotectError}
          <div class="auth-error">{unprotectError}</div>
        {/if}
        <label class="modal-field">
          <span>Password</span>
          <input
            bind:value={unprotectPassword}
            type="password"
            autocomplete="current-password"
            required
            disabled={unprotecting}
          />
        </label>
        <div class="modal-actions">
          <button type="button" onclick={() => (unprotectTarget = null)} disabled={unprotecting}>Cancel</button>
          <button type="submit" class="btn-primary" disabled={unprotecting}>
            {unprotecting ? 'Verifying...' : 'Unprotect'}
          </button>
        </div>
      </form>
    </div>
  </div>
{/if}

{#if provisionTemplate}
  <ProvisionVMModal
    template={provisionTemplate}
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

{#if deleteTemplateTarget}
  <div
    class="modal-backdrop"
    role="presentation"
    onclick={(e) => {
      if (e.target === e.currentTarget) deleteTemplateTarget = null;
    }}
  >
    <div class="modal" role="dialog" aria-modal="true" aria-labelledby="del-tpl-title">
      <h2 id="del-tpl-title">Delete Saved Template</h2>
      <p>
        Remove saved template <strong>{deleteTemplateTarget.name}</strong> from Quick Provision Templates?
      </p>
      <div class="modal-actions">
        <button type="button" onclick={() => (deleteTemplateTarget = null)}>Cancel</button>
        <button type="button" class="btn-danger" onclick={confirmDeleteSavedTemplate}>
          Delete
        </button>
      </div>
    </div>
  </div>
{/if}

{#if bulkConfirmAction}
  {@const label = actionLabel(bulkConfirmAction)}
  {@const skipped = selectedVMs.length - bulkConfirmTargets.length}
  <div
    class="modal-backdrop"
    role="presentation"
    onclick={(e) => {
      if (e.target === e.currentTarget && !bulkRunning) bulkConfirmAction = null;
    }}
  >
    <div class="modal bulk-modal" role="dialog" aria-modal="true" aria-labelledby="bulk-confirm-title">
      <h2 id="bulk-confirm-title">{label} {bulkConfirmTargets.length} VM{bulkConfirmTargets.length === 1 ? '' : 's'}</h2>
      <p>
        Are you sure you want to {label.toLowerCase()} the following virtual machine{bulkConfirmTargets.length === 1 ? '' : 's'}?
      </p>
      <div class="bulk-target-list">
        {#each bulkConfirmTargets as t (`${t.namespace}/${t.name}`)}
          <span class="bulk-target-chip mono">{t.namespace}/{t.name}</span>
        {/each}
      </div>
      {#if skipped > 0}
        <p class="bulk-skip-note">
          {skipped} selected VM{skipped === 1 ? ' is' : 's are'} ineligible ({bulkConfirmAction === 'delete' ? 'protected' : 'already in target state'}) and will be skipped.
        </p>
      {/if}
      <div class="modal-actions">
        <button type="button" onclick={() => (bulkConfirmAction = null)} disabled={bulkRunning}>Cancel</button>
        <button
          type="button"
          class={bulkConfirmAction === 'stop' || bulkConfirmAction === 'delete' ? 'btn-danger' : 'btn-primary'}
          disabled={bulkRunning || bulkConfirmTargets.length === 0}
          onclick={confirmBulkAction}
        >
          {label} ({bulkConfirmTargets.length})
        </button>
      </div>
    </div>
  </div>
{/if}

{#if confirmTarget}
  {@const label = actionLabel(confirmTarget.action)}
  <div
    class="modal-backdrop"
    role="presentation"
    onclick={(e) => {
      if (e.target === e.currentTarget) confirmTarget = null;
    }}
  >
    <div class="modal" role="dialog" aria-modal="true" aria-labelledby="confirm-title">
      <h2 id="confirm-title">{label} VM</h2>
      <p>
        Are you sure you want to {label.toLowerCase()}
        <strong class="mono">{confirmTarget.vm.namespace}/{confirmTarget.vm.name}</strong>?
      </p>
      <div class="modal-actions">
        <button type="button" onclick={() => (confirmTarget = null)}>Cancel</button>
        <button
          type="button"
          class={confirmTarget.action === 'stop' || confirmTarget.action === 'delete' ? 'btn-danger' : 'btn-primary'}
          onclick={confirmAction}
        >
          {label}
        </button>
      </div>
    </div>
  </div>
{/if}

<style>
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 16px 24px;
    border-bottom: 1px solid var(--border);
    background: var(--surface);
  }
  header h1 {
    margin: 0;
    font-size: 16px;
    font-weight: 600;
    letter-spacing: 0.2px;
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .brand-logo {
    width: 24px;
    height: 24px;
    display: block;
    flex-shrink: 0;
    border-radius: 6px;
    border: 1px solid var(--border);
  }
  .controls {
    display: flex;
    gap: 10px;
    align-items: center;
  }
  #theme-toggle,
  #refresh-btn {
    width: 30px;
    height: 30px;
    padding: 0;
  }
  #theme-toggle svg,
  #refresh-btn svg,
  .view-toggle svg {
    width: 15px;
    height: 15px;
    display: block;
  }
  .view-toggle {
    display: inline-flex;
    border: 1px solid var(--border);
    border-radius: 6px;
    overflow: hidden;
  }
  .view-toggle button {
    border: none;
    border-radius: 0;
    width: 30px;
    height: 28px;
    padding: 0;
  }
  .view-toggle button + button {
    border-left: 1px solid var(--border);
  }
  .view-toggle button.active {
    background: var(--blue);
    color: #fff;
  }
  main {
    padding: 24px;
    max-width: 1200px;
    margin: 0 auto;
  }
  .auth-wrap {
    display: flex;
    justify-content: center;
    padding-top: 64px;
  }
  .auth-card {
    width: 100%;
    max-width: 340px;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 24px;
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .auth-card h2 {
    margin: 0 0 4px;
    font-size: 16px;
    font-weight: 600;
  }
  .auth-card label {
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: 12px;
    color: var(--muted);
  }
  .auth-card button.primary {
    margin-top: 4px;
    background: var(--blue);
    border-color: var(--blue);
    color: #fff;
    font-weight: 500;
    padding: 8px 12px;
  }
  .auth-card button.primary:disabled {
    opacity: 0.6;
    cursor: not-allowed;
  }
  .auth-error {
    color: var(--red);
    background: rgba(239, 68, 68, 0.12);
    border: 1px solid rgba(239, 68, 68, 0.3);
    border-radius: 6px;
    padding: 8px 10px;
    font-size: 12px;
  }
  .meta {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    color: var(--muted);
    margin-bottom: 12px;
    font-size: 12px;
    flex-wrap: wrap;
  }
  .meta-left {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .select-all-grid {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    cursor: pointer;
    user-select: none;
    color: var(--text);
  }
  .meta-status {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .live-dot {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--green);
    display: inline-block;
  }
  .vm-select-cb {
    width: 15px;
    height: 15px;
    margin: 0;
    padding: 0;
    accent-color: var(--blue);
    cursor: pointer;
    flex-shrink: 0;
  }
  .select-col {
    width: 36px;
    padding-right: 4px;
  }
  .bulk-bar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    flex-wrap: wrap;
    background: var(--surface);
    border: 1px solid var(--blue);
    border-radius: 8px;
    padding: 10px 14px;
    margin-bottom: 12px;
  }
  .bulk-count {
    font-size: 13px;
    color: var(--text);
  }
  .bulk-actions {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .bulk-actions button {
    gap: 6px;
    padding: 6px 10px;
  }
  .bulk-actions button:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }
  .bulk-actions button svg {
    width: 13px;
    height: 13px;
    display: block;
  }
  .bulk-actions button.bulk-danger:hover:not(:disabled) {
    border-color: var(--red);
    color: var(--red);
  }
  .bulk-modal {
    max-width: 440px;
  }
  .bulk-target-list {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    max-height: 150px;
    overflow-y: auto;
    padding: 8px;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
  }
  .bulk-target-chip {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 4px;
    padding: 2px 7px;
    color: var(--text);
  }
  .bulk-skip-note {
    font-size: 12px;
    color: var(--amber);
  }
  table {
    width: 100%;
    border-collapse: collapse;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 8px;
    overflow: hidden;
  }
  th,
  td {
    text-align: left;
    padding: 12px 14px;
    border-bottom: 1px solid var(--border);
  }
  th {
    color: var(--muted);
    font-weight: 500;
    font-size: 12px;
    text-transform: uppercase;
    letter-spacing: 0.4px;
  }
  tr:last-child td {
    border-bottom: none;
  }
  .vm-row-clickable {
    cursor: pointer;
    transition: background-color 0.15s ease;
  }
  .vm-row-clickable:hover {
    background: rgba(59, 130, 246, 0.06);
  }
  .vm-row-clickable.selected {
    background: rgba(59, 130, 246, 0.1);
  }
  .vm-row-clickable:focus-visible,
  .vm-card:focus-visible {
    outline: 2px solid var(--blue);
    outline-offset: -2px;
  }
  .badge {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 2px 8px;
    border-radius: 999px;
    font-size: 12px;
    font-weight: 500;
    background: rgba(139, 147, 167, 0.14);
  }
  .badge.running {
    color: var(--green);
    background: rgba(34, 197, 94, 0.14);
  }
  .badge.stopped {
    color: var(--muted);
  }
  .badge.error {
    color: var(--red);
    background: rgba(239, 68, 68, 0.14);
  }
  .empty {
    text-align: center;
    color: var(--muted);
    padding: 32px;
  }
  .empty-card {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 8px;
    text-align: center;
    color: var(--muted);
    padding: 32px;
  }
  .vm-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(290px, 1fr));
    gap: 14px;
  }
  .vm-card {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 16px;
    display: flex;
    flex-direction: column;
    gap: 12px;
    cursor: pointer;
    transition: border-color 0.15s ease;
  }
  .vm-card:hover {
    border-color: var(--blue);
  }
  .vm-card.selected {
    border-color: var(--blue);
    background: rgba(59, 130, 246, 0.06);
  }
  .vm-card-head {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 10px;
  }
  .vm-card-title,
  .name-with-protect {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .protect-btn {
    color: var(--muted);
    flex-shrink: 0;
  }
  .protect-btn.active {
    color: var(--amber);
    border-color: rgba(245, 158, 11, 0.45);
    background: rgba(245, 158, 11, 0.12);
  }
  .vm-name {
    font-weight: 600;
    font-size: 15px;
  }
  .vm-ns {
    color: var(--muted);
    margin-top: 2px;
  }
  .vm-card-rows {
    display: flex;
    flex-direction: column;
    gap: 6px;
    border-top: 1px solid var(--border);
    padding-top: 10px;
  }
  .vm-row {
    display: flex;
    justify-content: space-between;
    gap: 12px;
    font-size: 13px;
  }
  .vm-label {
    color: var(--muted);
  }
  .row-actions,
  .card-actions {
    display: flex;
    gap: 6px;
    align-items: center;
  }
  .card-actions {
    border-top: 1px solid var(--border);
    padding-top: 10px;
    justify-content: flex-end;
  }
  .ip-list {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    align-items: center;
  }
  .ip-item {
    display: inline-flex;
    align-items: center;
    gap: 5px;
  }
  .icon-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 28px;
    height: 28px;
    padding: 0;
    line-height: 1;
    flex-shrink: 0;
  }
  .icon-btn svg {
    width: 14px;
    height: 14px;
    display: block;
  }
  .copy-btn {
    width: 22px;
    height: 22px;
    padding: 0;
    background: transparent;
    border-color: transparent;
    color: var(--muted);
  }
  .copy-btn:hover {
    border-color: var(--border);
    color: var(--text);
  }
  .copy-btn.copied {
    color: var(--green);
  }
  .icon-btn.danger:hover:not(:disabled) {
    border-color: var(--red);
    color: var(--red);
  }
  .icon-btn:disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }
  .icon-btn.spinning svg {
    animation: spin 0.9s linear infinite;
  }
  @keyframes spin {
    from {
      transform: rotate(0deg);
    }
    to {
      transform: rotate(360deg);
    }
  }
  .modal-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(0, 0, 0, 0.55);
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 16px;
    z-index: 50;
  }
  .modal {
    width: 100%;
    max-width: 380px;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 20px;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .modal h2 {
    margin: 0;
    font-size: 16px;
    font-weight: 600;
  }
  .modal p {
    margin: 0;
    color: var(--muted);
    line-height: 1.5;
  }
  .modal p strong {
    color: var(--text);
  }
  .modal-field {
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: 12px;
    color: var(--muted);
  }
  .unprotect-form {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .modal-actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 6px;
  }
  .btn-primary {
    background: var(--blue);
    border-color: var(--blue);
    color: #fff;
    font-weight: 500;
  }
  .btn-danger {
    background: var(--red);
    border-color: var(--red);
    color: #fff;
    font-weight: 500;
  }
  .templates-section {
    margin-top: 28px;
    padding-top: 20px;
    border-top: 1px solid var(--border);
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .templates-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    flex-wrap: wrap;
  }
  .templates-head h2 {
    margin: 0;
    font-size: 15px;
    font-weight: 600;
  }
  .templates-sub {
    margin: 4px 0 0;
    color: var(--muted);
    font-size: 12px;
  }
  .templates-head-actions {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
  }
  .custom-img-btn {
    gap: 6px;
    font-weight: 500;
  }
  .custom-img-btn svg {
    width: 14px;
    height: 14px;
    display: block;
  }
  .template-card-btns {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .size-badge.custom {
    background: transparent;
    border: 1px solid var(--blue);
    color: var(--blue);
  }
  .provision-notice {
    color: var(--green);
    background: rgba(34, 197, 94, 0.12);
    border: 1px solid rgba(34, 197, 94, 0.3);
    border-radius: 6px;
    padding: 6px 10px;
    font-size: 12px;
  }
  .template-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
    gap: 12px;
  }
  .template-card {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 14px;
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .template-top {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 10px;
  }
  .template-title-wrap {
    display: flex;
    align-items: flex-start;
    gap: 10px;
  }
  .distro-logo {
    width: 32px;
    height: 32px;
    flex-shrink: 0;
    border-radius: 8px;
    background: var(--bg);
    border: 1px solid var(--border);
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 4px;
  }
  .distro-logo svg {
    width: 100%;
    height: 100%;
    display: block;
  }
  .template-name {
    font-weight: 600;
    font-size: 14px;
    line-height: 1.3;
    min-height: calc(2 * 1.3em);
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }
  .template-desc {
    color: var(--muted);
    font-size: 12px;
    line-height: 1.35;
    min-height: calc(2 * 1.35em);
    margin-top: 4px;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }
  .size-badge {
    text-transform: uppercase;
    font-size: 11px;
    font-weight: 600;
    padding: 2px 8px;
    border-radius: 999px;
    background: rgba(59, 130, 246, 0.14);
    color: var(--blue);
    flex-shrink: 0;
  }
  .size-badge.mini {
    background: rgba(34, 197, 94, 0.14);
    color: var(--green);
  }
  .size-badge.medium {
    background: rgba(245, 158, 11, 0.14);
    color: var(--amber);
  }
  .template-footer {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
    padding-top: 8px;
    border-top: 1px solid var(--border);
  }
  .template-meta {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
    color: var(--muted);
  }
  .qcow-tag {
    border: 1px solid var(--border);
    border-radius: 4px;
    padding: 1px 6px;
    font-size: 11px;
  }
</style>
