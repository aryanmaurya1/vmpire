<script lang="ts">
  import { onMount } from 'svelte';
  import {
    checkSession,
    fetchVMs,
    login,
    logout,
    runVMAction,
    UnauthorizedError,
    type VM,
    type VMAction,
  } from './lib/api';
  import { applyTheme, getInitialTheme, type Theme } from './lib/theme';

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
  let pendingActions = $state<Record<string, VMAction>>({});
  let confirmTarget = $state<{ vm: VM; action: VMAction } | null>(null);
  let copiedKey = $state('');
  let copyTimer: ReturnType<typeof setTimeout> | null = null;
  let theme = $state<Theme>(getInitialTheme());
  let viewMode = $state<'table' | 'grid'>(
    localStorage.getItem('vmpire-view') === 'grid' ? 'grid' : 'table'
  );

  let pollTimer: ReturnType<typeof setInterval> | null = null;

  let namespaces = $derived(
    [...new Set(allVMs.map((vm) => vm.namespace))].sort()
  );

  let filteredVMs = $derived(
    allVMs.filter((vm) => {
      if (selectedNamespace && vm.namespace !== selectedNamespace) return false;
      if (search.trim() && !vm.name.toLowerCase().includes(search.trim().toLowerCase())) {
        return false;
      }
      return true;
    })
  );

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
    localStorage.setItem('vmpire-view', mode);
  }

  function formatResources(vm: VM): string {
    return [vm.cpu, vm.memory, vm.disk].filter(Boolean).join(' / ') || '—';
  }

  function vmKey(vm: VM): string {
    return `${vm.namespace}/${vm.name}`;
  }

  async function copyIP(key: string, ip: string) {
    try {
      if (navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(ip);
      } else {
        const ta = document.createElement('textarea');
        ta.value = ip;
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
      error = `Failed to copy ${ip}`;
    }
  }

  function triggerAction(vm: VM, action: VMAction) {
    confirmTarget = { vm, action };
  }

  function actionLabel(action: VMAction): string {
    if (action === 'stop') return 'Shutdown';
    if (action === 'restart') return 'Restart';
    return 'Start';
  }

  async function confirmAction() {
    if (!confirmTarget) return;
    const { vm, action } = confirmTarget;
    confirmTarget = null;

    const key = vmKey(vm);
    pendingActions = { ...pendingActions, [key]: action };
    error = '';
    try {
      await runVMAction(vm.namespace, vm.name, action);
      await loadVMs();
    } catch (err) {
      if (err instanceof UnauthorizedError) {
        authenticatedUser = null;
        allVMs = [];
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

  function stopPolling() {
    if (pollTimer) {
      clearInterval(pollTimer);
      pollTimer = null;
    }
  }

  function startPolling() {
    stopPolling();
    pollTimer = setInterval(loadVMs, 10000);
  }

  async function loadVMs() {
    try {
      error = '';
      allVMs = await fetchVMs();
      updatedAt = `Updated ${new Date().toLocaleTimeString()}`;
    } catch (err) {
      if (err instanceof UnauthorizedError) {
        authenticatedUser = null;
        allVMs = [];
        stopPolling();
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
      await loadVMs();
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
    authenticatedUser = null;
    allVMs = [];
    loginPassword = '';
  }

  onMount(() => {
    applyTheme(theme);
    (async () => {
      try {
        const session = await checkSession();
        if (session?.authenticated) {
          authenticatedUser = session.username;
          await loadVMs();
          startPolling();
        }
      } catch (err) {
        loginError = err instanceof Error ? err.message : String(err);
      } finally {
        checkingAuth = false;
      }
    })();

    return () => stopPolling();
  });
</script>

{#snippet ipList(vm: VM)}
  {#if vm.ips?.length}
    <div class="ip-list">
      {#each vm.ips as ip}
        {@const key = `${vmKey(vm)}:${ip}`}
        <span class="ip-item mono">
          <span>{ip}</span>
          <button
            type="button"
            class="icon-btn copy-btn"
            class:copied={copiedKey === key}
            onclick={() => copyIP(key, ip)}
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

{#snippet actionButtons(vm: VM, busy?: VMAction)}
  {#if vm.status.toLowerCase() === 'stopped'}
    <button
      type="button"
      class="icon-btn"
      disabled={Boolean(busy)}
      onclick={() => triggerAction(vm, 'start')}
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
      onclick={() => triggerAction(vm, 'restart')}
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
      onclick={() => triggerAction(vm, 'stop')}
      aria-label={busy === 'stop' ? 'Shutting down VM' : 'Shutdown VM'}
      title={busy === 'stop' ? 'Stopping...' : 'Shutdown'}
    >
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
        <path d="M18.36 6.64a9 9 0 1 1-12.73 0" />
        <line x1="12" y1="2" x2="12" y2="12" />
      </svg>
    </button>
  {/if}
{/snippet}

<header>
  <h1>vmpire</h1>
  <div class="controls">
    {#if authenticatedUser}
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
      <span class="user-badge mono">{authenticatedUser}</span>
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
  {:else}
    <div class="meta">
      <span>
        {#if error}
          Error: {error}
        {:else if loading}
          Loading VMs...
        {:else}
          {filteredVMs.length} VM{filteredVMs.length === 1 ? '' : 's'} shown ({allVMs.length} total)
        {/if}
      </span>
      <span>{updatedAt}</span>
    </div>

    {#if viewMode === 'table'}
      <table>
        <thead>
          <tr>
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
            <tr><td colspan="8" class="empty">Loading...</td></tr>
          {:else if filteredVMs.length === 0}
            <tr><td colspan="8" class="empty">No virtual machines found</td></tr>
          {:else}
            {#each filteredVMs as vm (`${vm.namespace}/${vm.name}`)}
              {@const busy = pendingActions[vmKey(vm)]}
              <tr>
                <td><strong>{vm.name}</strong></td>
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
          <div class="vm-card">
            <div class="vm-card-head">
              <div>
                <div class="vm-name">{vm.name}</div>
                <div class="vm-ns mono">{vm.namespace}</div>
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
  {/if}
</main>

<svelte:window
  onkeydown={(e) => {
    if (e.key === 'Escape' && confirmTarget) {
      confirmTarget = null;
    }
  }}
/>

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
          class={confirmTarget.action === 'stop' ? 'btn-danger' : 'btn-primary'}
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
  .controls {
    display: flex;
    gap: 10px;
    align-items: center;
  }
  .user-badge {
    color: var(--muted);
    padding: 0 4px;
  }
  #theme-toggle,
  #refresh-btn {
    padding: 6px 8px;
  }
  #theme-toggle svg,
  #refresh-btn svg,
  .view-toggle svg {
    width: 16px;
    height: 16px;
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
    padding: 6px 8px;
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
    color: var(--muted);
    margin-bottom: 12px;
    font-size: 12px;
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
  }
  .vm-card-head {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 10px;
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
    padding: 5px;
    line-height: 1;
  }
  .icon-btn svg {
    width: 14px;
    height: 14px;
    display: block;
  }
  .copy-btn {
    padding: 3px;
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
</style>
