<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { VM, VMAction } from './api';
  import type { StatusFilter } from './FleetSummary.svelte';
  import { formatRelativeAge, statusTone, vmKey } from './format';

  export type ConfirmAction = VMAction | 'delete';
  export type SortBy = 'protected' | 'name' | 'status' | 'newest' | 'resources';

  interface Props {
    totalCount: number;
    filteredVMs: VM[];
    namespaces: string[];
    loading: boolean;
    error: string;
    search: string;
    selectedNamespace: string;
    statusFilter: StatusFilter;
    sortBy: SortBy;
    viewMode: 'table' | 'grid';
    selectedKeys: Record<string, boolean>;
    pendingActions: Record<string, ConfirmAction>;
    bulkRunning: boolean;
    selectedCount: number;
    allFilteredSelected: boolean;
    someFilteredSelected: boolean;
    bulkEligibleStartCount: number;
    bulkEligibleRestartCount: number;
    bulkEligibleStopCount: number;
    bulkEligibleDeleteCount: number;
    onSearchChange: (val: string) => void;
    onNamespaceChange: (ns: string) => void;
    onStatusFilterChange: (f: StatusFilter) => void;
    onSortChange: (s: SortBy) => void;
    onViewModeChange: (mode: 'table' | 'grid') => void;
    onToggleSelectVM: (vm: VM) => void;
    onToggleSelectAllFiltered: () => void;
    onClearSelection: () => void;
    onRequestBulkAction: (action: ConfirmAction) => void;
    onOpenVM: (vm: VM) => void;
    onNewVM: () => void;
    ipList: Snippet<[VM]>;
    protectButton: Snippet<[VM]>;
    actionButtons: Snippet<[VM, ConfirmAction?]>;
  }

  let {
    totalCount,
    filteredVMs,
    namespaces,
    loading,
    error,
    search,
    selectedNamespace,
    statusFilter,
    sortBy,
    viewMode,
    selectedKeys,
    pendingActions,
    bulkRunning,
    selectedCount,
    allFilteredSelected,
    someFilteredSelected,
    bulkEligibleStartCount,
    bulkEligibleRestartCount,
    bulkEligibleStopCount,
    bulkEligibleDeleteCount,
    onSearchChange,
    onNamespaceChange,
    onStatusFilterChange,
    onSortChange,
    onViewModeChange,
    onToggleSelectVM,
    onToggleSelectAllFiltered,
    onClearSelection,
    onRequestBulkAction,
    onOpenVM,
    onNewVM,
    ipList,
    protectButton,
    actionButtons,
  }: Props = $props();

  let searchInputEl = $state<HTMLInputElement | null>(null);

  function setIndeterminate(node: HTMLInputElement, value: boolean) {
    node.indeterminate = value;
    return {
      update(next: boolean) {
        node.indeterminate = next;
      },
    };
  }

  function handleRowKeydown(event: KeyboardEvent, vm: VM) {
    if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault();
      onOpenVM(vm);
    }
  }

  function handleGlobalShortcut(e: KeyboardEvent) {
    if (e.key !== '/' || e.ctrlKey || e.metaKey || e.altKey) return;
    const tag = (e.target as HTMLElement | null)?.tagName;
    if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
    if (document.querySelector('.modal-backdrop')) return;
    e.preventDefault();
    searchInputEl?.focus();
  }

  let hasActiveFilters = $derived(
    Boolean(search.trim()) || Boolean(selectedNamespace) || statusFilter !== 'all'
  );

  function resetFilters() {
    onSearchChange('');
    onNamespaceChange('');
    onStatusFilterChange('all');
  }
</script>

<svelte:window onkeydown={handleGlobalShortcut} />

{#snippet selectCheckbox(vm: VM)}
  <input
    type="checkbox"
    class="vm-checkbox"
    checked={Boolean(selectedKeys[vmKey(vm)])}
    aria-label={`Select ${vm.namespace}/${vm.name}`}
    onclick={(e) => e.stopPropagation()}
    onkeydown={(e) => e.stopPropagation()}
    onchange={() => onToggleSelectVM(vm)}
  />
{/snippet}

{#snippet statusPill(vm: VM)}
  <div class="status-cell">
    <span class={`status-badge ${statusTone(vm.status)}`}>{vm.status}</span>
    {#if vm.status.toLowerCase() === 'running' && !vm.ready}
      <span class="not-ready-tag" title="Guest / readiness probe not yet ready">Booting</span>
    {/if}
  </div>
{/snippet}

{#snippet resourceChips(vm: VM)}
  {#if vm.cpu || vm.memory || vm.disk}
    <div class="res-chips">
      {#if vm.cpu}<span class="res-chip mono">{vm.cpu}</span>{/if}
      {#if vm.memory}<span class="res-chip mono">{vm.memory}</span>{/if}
      {#if vm.disk}<span class="res-chip mono">{vm.disk}</span>{/if}
    </div>
  {:else}
    <span class="mono muted-dash">—</span>
  {/if}
{/snippet}

<section class="inventory-section" aria-label="Virtual machine inventory">
  <div class="toolbar">
    <div class="toolbar-primary">
      <div class="search-box">
        <svg class="search-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <circle cx="11" cy="11" r="8" />
          <line x1="21" y1="21" x2="16.65" y2="16.65" />
        </svg>
        <input
          bind:this={searchInputEl}
          value={search}
          oninput={(e) => onSearchChange((e.currentTarget as HTMLInputElement).value)}
          type="search"
          placeholder="Search name, IP, node, namespace..."
          aria-label="Filter virtual machines"
        />
        {#if search}
          <button
            type="button"
            class="icon-btn sm subtle clear-search"
            onclick={() => onSearchChange('')}
            aria-label="Clear search"
            title="Clear search"
          >
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <line x1="18" y1="6" x2="6" y2="18" />
              <line x1="6" y1="6" x2="18" y2="18" />
            </svg>
          </button>
        {:else}
          <kbd class="shortcut-hint mono" aria-hidden="true">/</kbd>
        {/if}
      </div>

      <div class="filter-pills" role="group" aria-label="Status filter">
        <button
          type="button"
          class="pill-btn"
          class:active={statusFilter === 'all'}
          onclick={() => onStatusFilterChange('all')}
        >
          All
        </button>
        <button
          type="button"
          class="pill-btn"
          class:active={statusFilter === 'running'}
          onclick={() => onStatusFilterChange('running')}
        >
          Running
        </button>
        <button
          type="button"
          class="pill-btn"
          class:active={statusFilter === 'stopped'}
          onclick={() => onStatusFilterChange('stopped')}
        >
          Stopped
        </button>
        <button
          type="button"
          class="pill-btn"
          class:active={statusFilter === 'protected'}
          onclick={() => onStatusFilterChange('protected')}
        >
          Protected
        </button>
      </div>
    </div>

    <div class="toolbar-secondary">
      <select
        class="compact-select"
        value={selectedNamespace}
        onchange={(e) => onNamespaceChange((e.currentTarget as HTMLSelectElement).value)}
        aria-label="Filter by namespace"
      >
        <option value="">All namespaces</option>
        {#each namespaces as ns}
          <option value={ns}>{ns}</option>
        {/each}
      </select>

      <select
        class="compact-select"
        value={sortBy}
        onchange={(e) => onSortChange((e.currentTarget as HTMLSelectElement).value as SortBy)}
        aria-label="Sort virtual machines"
      >
        <option value="protected">Sort: Protected first</option>
        <option value="name">Sort: Name (A–Z)</option>
        <option value="status">Sort: Status</option>
        <option value="newest">Sort: Newest</option>
        <option value="resources">Sort: Compute size</option>
      </select>

      <div class="view-switcher" role="group" aria-label="View mode">
        <button
          type="button"
          class:active={viewMode === 'table'}
          onclick={() => onViewModeChange('table')}
          aria-label="Table view"
          title="Table view"
        >
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <line x1="3" y1="6" x2="21" y2="6" />
            <line x1="3" y1="12" x2="21" y2="12" />
            <line x1="3" y1="18" x2="21" y2="18" />
          </svg>
        </button>
        <button
          type="button"
          class:active={viewMode === 'grid'}
          onclick={() => onViewModeChange('grid')}
          aria-label="Grid view"
          title="Grid view"
        >
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <rect x="3" y="3" width="7" height="7" rx="1.5" />
            <rect x="14" y="3" width="7" height="7" rx="1.5" />
            <rect x="3" y="14" width="7" height="7" rx="1.5" />
            <rect x="14" y="14" width="7" height="7" rx="1.5" />
          </svg>
        </button>
      </div>
    </div>
  </div>

  {#if error}
    <div class="alert-banner error" role="alert">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
        <circle cx="12" cy="12" r="10" />
        <line x1="12" y1="8" x2="12" y2="12" />
        <line x1="12" y1="16" x2="12.01" y2="16" />
      </svg>
      <span>{error}</span>
    </div>
  {/if}

  <div class="inventory-subbar">
    <div class="subbar-left">
      {#if viewMode === 'grid' && filteredVMs.length > 0 && !loading}
        <label class="select-all-label">
          <input
            type="checkbox"
            class="vm-checkbox"
            checked={allFilteredSelected}
            use:setIndeterminate={someFilteredSelected}
            onchange={onToggleSelectAllFiltered}
            aria-label="Select all shown VMs"
          />
          <span>Select all</span>
        </label>
        <span class="sub-sep">•</span>
      {/if}
      <span class="count-summary">
        {#if loading}
          Syncing virtual machines...
        {:else}
          Showing <strong class="tabular">{filteredVMs.length}</strong> of <strong class="tabular">{totalCount}</strong> VM{totalCount === 1 ? '' : 's'}
        {/if}
      </span>
      {#if hasActiveFilters}
        <button type="button" class="btn-ghost btn-sm reset-link" onclick={resetFilters}>
          Reset filters
        </button>
      {/if}
    </div>
  </div>

  {#if selectedCount > 0}
    <div class="bulk-command-bar" role="region" aria-label="Bulk VM actions">
      <div class="bulk-info">
        <span class="bulk-badge tabular">{selectedCount}</span>
        <span>VM{selectedCount === 1 ? '' : 's'} selected</span>
      </div>
      <div class="bulk-btns">
        <button
          type="button"
          class="btn-sm"
          disabled={bulkRunning || bulkEligibleStartCount === 0}
          onclick={() => onRequestBulkAction('start')}
          title="Start selected stopped VMs"
        >
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <polygon points="6 4 20 12 6 20 6 4" />
          </svg>
          <span>Start ({bulkEligibleStartCount})</span>
        </button>
        <button
          type="button"
          class="btn-sm"
          disabled={bulkRunning || bulkEligibleRestartCount === 0}
          onclick={() => onRequestBulkAction('restart')}
          title="Restart selected running VMs"
        >
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M21 12a9 9 0 1 1-2.64-6.36" />
            <polyline points="21 3 21 9 15 9" />
          </svg>
          <span>Restart ({bulkEligibleRestartCount})</span>
        </button>
        <button
          type="button"
          class="btn-sm btn-danger-outline"
          disabled={bulkRunning || bulkEligibleStopCount === 0}
          onclick={() => onRequestBulkAction('stop')}
          title="Shutdown selected running VMs"
        >
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M18.36 6.64a9 9 0 1 1-12.73 0" />
            <line x1="12" y1="2" x2="12" y2="12" />
          </svg>
          <span>Shutdown ({bulkEligibleStopCount})</span>
        </button>
        <button
          type="button"
          class="btn-sm btn-danger-outline"
          disabled={bulkRunning || bulkEligibleDeleteCount === 0}
          onclick={() => onRequestBulkAction('delete')}
          title="Delete selected unprotected VMs"
        >
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <polyline points="3 6 5 6 21 6" />
            <path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6" />
            <path d="M10 11v6M14 11v6" />
            <path d="M9 6V4a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2" />
          </svg>
          <span>Delete ({bulkEligibleDeleteCount})</span>
        </button>
        <button
          type="button"
          class="btn-sm btn-ghost"
          onclick={onClearSelection}
          disabled={bulkRunning}
        >
          Clear
        </button>
      </div>
    </div>
  {/if}

  {#if loading}
    <div class="empty-panel">
      <div class="skeleton-stack" aria-hidden="true">
        <div class="skeleton-line"></div>
        <div class="skeleton-line"></div>
        <div class="skeleton-line"></div>
      </div>
      <span>Loading virtual machine fleet...</span>
    </div>
  {:else if filteredVMs.length === 0}
    <div class="empty-panel">
      <div class="empty-icon" aria-hidden="true">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
          <rect x="2" y="3" width="20" height="7" rx="2" />
          <rect x="2" y="14" width="20" height="7" rx="2" />
          <line x1="6" y1="6.5" x2="6.01" y2="6.5" />
          <line x1="6" y1="17.5" x2="6.01" y2="17.5" />
        </svg>
      </div>
      {#if totalCount === 0}
        <h3>No virtual machines deployed</h3>
        <p>Launch a cloud image template below or deploy from any custom QCOW2 / raw disk URL.</p>
        <button type="button" class="btn-primary" onclick={onNewVM}>
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
            <line x1="12" y1="5" x2="12" y2="19" />
            <line x1="5" y1="12" x2="19" y2="12" />
          </svg>
          <span>Provision First VM</span>
        </button>
      {:else}
        <h3>No matching virtual machines</h3>
        <p>Try broadening your search query, namespace, or status filter.</p>
        <button type="button" onclick={resetFilters}>Reset Filters</button>
      {/if}
    </div>
  {:else if viewMode === 'table'}
    <div class="table-shell">
      <div class="table-scroll">
        <table class="data-table vm-table">
          <thead>
            <tr>
              <th class="col-select">
                <input
                  type="checkbox"
                  class="vm-checkbox"
                  checked={allFilteredSelected}
                  use:setIndeterminate={someFilteredSelected}
                  onchange={onToggleSelectAllFiltered}
                  aria-label="Select all shown VMs"
                />
              </th>
              <th>Instance</th>
              <th>Namespace</th>
              <th>State</th>
              <th>Compute &amp; Storage</th>
              <th>Node</th>
              <th>IPv4</th>
              <th class="col-age">Age</th>
              <th class="col-actions">Actions</th>
            </tr>
          </thead>
          <tbody>
            {#each filteredVMs as vm (vmKey(vm))}
              {@const key = vmKey(vm)}
              {@const busy = pendingActions[key]}
              {@const isSelected = Boolean(selectedKeys[key])}
              <tr
                class="vm-row"
                class:selected={isSelected}
                tabindex="0"
                onclick={() => onOpenVM(vm)}
                onkeydown={(e) => handleRowKeydown(e, vm)}
              >
                <td class="col-select" onclick={(e) => e.stopPropagation()}>
                  {@render selectCheckbox(vm)}
                </td>
                <td>
                  <div class="instance-cell">
                    {@render protectButton(vm)}
                    <div class="instance-names">
                      <span class="vm-title">{vm.name}</span>
                    </div>
                  </div>
                </td>
                <td>
                  <span class="ns-pill mono">{vm.namespace}</span>
                </td>
                <td>
                  {@render statusPill(vm)}
                </td>
                <td>
                  {@render resourceChips(vm)}
                </td>
                <td class="mono node-cell">{vm.node || '—'}</td>
                <td>
                  {@render ipList(vm)}
                </td>
                <td class="mono muted-cell col-age">{formatRelativeAge(vm.createdAt)}</td>
                <td class="col-actions">
                  <div class="row-actions">
                    {@render actionButtons(vm, busy)}
                  </div>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>
  {:else}
    <div class="vm-grid">
      {#each filteredVMs as vm (vmKey(vm))}
        {@const key = vmKey(vm)}
        {@const busy = pendingActions[key]}
        {@const isSelected = Boolean(selectedKeys[key])}
        {@const tone = statusTone(vm.status)}
        <div
          class={`vm-card tone-${tone}`}
          class:selected={isSelected}
          role="button"
          tabindex="0"
          onclick={() => onOpenVM(vm)}
          onkeydown={(e) => handleRowKeydown(e, vm)}
        >
          <div class="card-head">
            <div class="card-title-group">
              {@render selectCheckbox(vm)}
              {@render protectButton(vm)}
              <div class="card-titles">
                <div class="card-vm-name" title={vm.name}>{vm.name}</div>
                <div class="card-sub-meta">
                  <span class="ns-pill mono">{vm.namespace}</span>
                  <span class="mono muted-cell">{formatRelativeAge(vm.createdAt)}</span>
                </div>
              </div>
            </div>
            {@render statusPill(vm)}
          </div>

          <div class="card-body">
            <div class="card-spec-row">
              <span class="spec-label">Specs</span>
              {@render resourceChips(vm)}
            </div>
            <div class="card-spec-row">
              <span class="spec-label">Node</span>
              <span class="mono">{vm.node || '—'}</span>
            </div>
            <div class="card-spec-row">
              <span class="spec-label">Ready</span>
              <span class="mono">{vm.ready ? 'True' : 'False'}</span>
            </div>
            <div class="card-spec-row">
              <span class="spec-label">IPv4</span>
              {@render ipList(vm)}
            </div>
          </div>

          <div class="card-foot">
            {@render actionButtons(vm, busy)}
          </div>
        </div>
      {/each}
    </div>
  {/if}
</section>

<style>
  .inventory-section {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .toolbar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    flex-wrap: wrap;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    padding: 10px 12px;
    box-shadow: var(--shadow-sm);
  }

  .toolbar-primary,
  .toolbar-secondary {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }

  .toolbar-primary {
    flex: 1 1 420px;
  }

  .search-box {
    position: relative;
    display: flex;
    align-items: center;
    flex: 1 1 240px;
    max-width: 360px;
  }

  .search-box input {
    padding-left: 33px;
    padding-right: 32px;
    height: 34px;
  }

  .search-icon {
    position: absolute;
    left: 10px;
    width: 15px;
    height: 15px;
    color: var(--muted);
    pointer-events: none;
  }

  .clear-search {
    position: absolute;
    right: 5px;
  }

  .shortcut-hint {
    position: absolute;
    right: 8px;
    padding: 1px 6px;
    font-size: 11px;
    color: var(--muted);
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 4px;
    pointer-events: none;
  }

  .filter-pills {
    display: inline-flex;
    align-items: center;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    padding: 2px;
    gap: 2px;
  }

  .pill-btn {
    border: none;
    background: transparent;
    color: var(--muted);
    padding: 5px 10px;
    font-size: 12px;
    font-weight: 500;
    border-radius: var(--radius-xs);
  }

  .pill-btn:hover {
    background: var(--btn-bg);
    color: var(--text);
  }

  .pill-btn.active {
    background: var(--surface);
    color: var(--text);
    box-shadow: var(--shadow-sm);
  }

  .compact-select {
    width: auto;
    min-width: 148px;
    height: 34px;
    padding-top: 6px;
    padding-bottom: 6px;
  }

  .view-switcher {
    display: inline-flex;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    padding: 2px;
    gap: 2px;
  }

  .view-switcher button {
    width: 30px;
    height: 28px;
    padding: 0;
    border: none;
    background: transparent;
    color: var(--muted);
    border-radius: var(--radius-xs);
  }

  .view-switcher button:hover {
    color: var(--text);
    background: var(--btn-bg);
  }

  .view-switcher button.active {
    background: var(--blue);
    color: var(--on-accent);
  }

  .inventory-subbar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    padding: 0 2px;
    font-size: 12px;
    color: var(--muted);
  }

  .subbar-left {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }

  .select-all-label {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    color: var(--text);
    cursor: pointer;
    user-select: none;
    font-weight: 500;
  }

  .sub-sep {
    opacity: 0.5;
  }

  .count-summary strong {
    color: var(--text);
    font-weight: 600;
  }

  .reset-link {
    color: var(--blue);
    padding: 2px 7px;
  }

  /* Bulk Command Bar */
  .bulk-command-bar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
    padding: 10px 14px;
    background: color-mix(in srgb, var(--blue) 8%, var(--surface));
    border: 1px solid var(--blue-border);
    border-radius: var(--radius-md);
    box-shadow: var(--shadow-sm);
  }

  .bulk-info {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 13px;
    font-weight: 500;
  }

  .bulk-badge {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-width: 22px;
    height: 22px;
    padding: 0 7px;
    border-radius: var(--radius-pill);
    background: var(--blue);
    color: var(--on-accent);
    font-size: 12px;
    font-weight: 700;
  }

  .bulk-btns {
    display: flex;
    align-items: center;
    gap: 7px;
    flex-wrap: wrap;
  }

  /* Table Styles */
  .col-select {
    width: 38px;
    padding-right: 4px !important;
  }

  .col-age {
    white-space: nowrap;
  }

  .col-actions {
    text-align: right !important;
    width: 1%;
    white-space: nowrap;
  }

  .vm-row {
    cursor: pointer;
    transition: background-color 0.12s ease;
  }

  .vm-row:hover {
    background: var(--surface-hover);
  }

  .vm-row.selected {
    background: color-mix(in srgb, var(--blue) 8%, var(--surface));
  }

  .vm-row:focus-visible,
  .vm-card:focus-visible {
    outline: 2px solid var(--blue);
    outline-offset: -2px;
  }

  .instance-cell {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .vm-title {
    font-weight: 600;
    color: var(--text);
    font-size: 13.5px;
  }

  .ns-pill {
    display: inline-block;
    padding: 2px 7px;
    border-radius: var(--radius-xs);
    background: var(--bg);
    border: 1px solid var(--border);
    color: var(--muted);
    font-size: 11.5px;
  }

  .status-cell {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }

  .not-ready-tag {
    font-size: 11px;
    font-weight: 500;
    color: var(--amber);
    background: var(--amber-soft);
    border: 1px solid var(--amber-border);
    border-radius: var(--radius-pill);
    padding: 1px 7px;
  }

  .res-chips {
    display: inline-flex;
    flex-wrap: wrap;
    gap: 4px;
    align-items: center;
  }

  .res-chip {
    background: var(--surface-subtle);
    border: 1px solid var(--border);
    border-radius: var(--radius-xs);
    padding: 2px 6px;
    font-size: 11.5px;
    color: var(--text);
    white-space: nowrap;
  }

  .node-cell,
  .muted-cell,
  .muted-dash {
    color: var(--muted);
  }

  .row-actions {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    justify-content: flex-end;
  }

  /* Grid View Cards */
  .vm-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(310px, 1fr));
    gap: 14px;
  }

  .vm-card {
    background: var(--surface);
    border: 1px solid var(--border);
    border-top-width: 2px;
    border-radius: var(--radius-md);
    padding: 15px;
    display: flex;
    flex-direction: column;
    gap: 12px;
    cursor: pointer;
    box-shadow: var(--shadow-sm);
    transition: border-color 0.14s ease, transform 0.12s ease, box-shadow 0.14s ease;
  }

  .vm-card.tone-running {
    border-top-color: var(--green);
  }

  .vm-card.tone-provisioning {
    border-top-color: var(--amber);
  }

  .vm-card.tone-error {
    border-top-color: var(--red);
  }

  .vm-card:hover {
    border-color: var(--blue-border);
    box-shadow: var(--shadow-md);
  }

  .vm-card.selected {
    border-color: var(--blue);
    background: color-mix(in srgb, var(--blue) 6%, var(--surface));
  }

  .card-head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 10px;
  }

  .card-title-group {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
  }

  .card-titles {
    min-width: 0;
  }

  .card-vm-name {
    font-weight: 600;
    font-size: 14.5px;
    color: var(--text);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .card-sub-meta {
    display: flex;
    align-items: center;
    gap: 7px;
    margin-top: 3px;
  }

  .card-body {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding-top: 10px;
    border-top: 1px solid var(--border);
    flex: 1;
  }

  .card-spec-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    font-size: 12.5px;
  }

  .spec-label {
    color: var(--muted);
    flex-shrink: 0;
  }

  .card-foot {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 5px;
    padding-top: 10px;
    border-top: 1px solid var(--border);
  }

  /* Empty & Loading States */
  .empty-panel {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    padding: 42px 24px;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    text-align: center;
    gap: 10px;
    color: var(--muted);
  }

  .empty-icon {
    width: 44px;
    height: 44px;
    border-radius: var(--radius-md);
    background: var(--surface-subtle);
    border: 1px solid var(--border);
    display: flex;
    align-items: center;
    justify-content: center;
    color: var(--muted);
    margin-bottom: 4px;
  }

  .empty-icon svg {
    width: 22px;
    height: 22px;
  }

  .empty-panel h3 {
    margin: 0;
    font-size: 15px;
    font-weight: 600;
    color: var(--text);
  }

  .empty-panel p {
    margin: 0 0 6px;
    max-width: 420px;
    font-size: 13px;
    color: var(--muted);
  }

  .skeleton-stack {
    width: 100%;
    max-width: 360px;
    display: flex;
    flex-direction: column;
    gap: 8px;
    margin-bottom: 6px;
  }

  .skeleton-line {
    height: 10px;
    border-radius: var(--radius-pill);
    background: linear-gradient(90deg, var(--border) 25%, var(--btn-bg) 50%, var(--border) 75%);
    background-size: 200% 100%;
    animation: pulse-slide 1.4s ease infinite;
  }

  .skeleton-line:nth-child(2) {
    width: 82%;
    align-self: center;
  }

  .skeleton-line:nth-child(3) {
    width: 64%;
    align-self: center;
  }

  @keyframes pulse-slide {
    0% {
      background-position: 200% 0;
    }
    100% {
      background-position: -200% 0;
    }
  }
</style>
