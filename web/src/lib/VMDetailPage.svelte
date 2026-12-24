<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { VM, VMAction, VMDetail } from './api';
  import {
    extractIPv4s,
    formatDate,
    formatRelativeAge,
    isStoppedStatus,
    statusTone,
    vmKey,
  } from './format';
  import SerialConsole from './SerialConsole.svelte';
  import VncConsole from './VncConsole.svelte';

  interface Props {
    vm: VM;
    detail: VMDetail | null;
    loading: boolean;
    error: string;
    busy?: VMAction | 'delete';
    copiedKey: string;
    onBack: () => void;
    onCopyIP: (key: string, text: string) => void;
    onRequestStart: (vm: VM) => void;
    protectButton: Snippet<[VM]>;
    actionButtons: Snippet<[VM, (VMAction | 'delete')?]>;
  }

  let {
    vm,
    detail,
    loading,
    error,
    busy,
    copiedKey,
    onBack,
    onCopyIP,
    onRequestStart,
    protectButton,
    actionButtons,
  }: Props = $props();

  let current = $derived(detail ?? vm);
  let activeTab = $state<'info' | 'console' | 'serial'>('info');
  let showDefaultPassword = $state(false);
  let prevVMKey = '';

  $effect(() => {
    const key = `${vm.namespace}/${vm.name}`;
    if (key !== prevVMKey) {
      prevVMKey = key;
      activeTab = 'info';
      showDefaultPassword = false;
    }
  });

  let primaryIPv4 = $derived(extractIPv4s(current.ips)[0] ?? '');
  let sshUser = $derived(detail?.defaultUsername || 'root');
  let sshCommand = $derived(primaryIPv4 ? `ssh ${sshUser}@${primaryIPv4}` : '');
  let isRunning = $derived(current.status.toLowerCase() === 'running');
  let isStopped = $derived(isStoppedStatus(current.status));

  let labelEntries = $derived(
    detail?.labels ? Object.entries(detail.labels).sort(([a], [b]) => a.localeCompare(b)) : []
  );
</script>

<div class="detail-workspace">
  <div class="detail-nav">
    <nav class="breadcrumbs" aria-label="Breadcrumb">
      <button type="button" class="crumb-back" onclick={onBack}>
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <line x1="19" y1="12" x2="5" y2="12" />
          <polyline points="12 19 5 12 12 5" />
        </svg>
        <span>Fleet</span>
      </button>
      <span class="crumb-sep" aria-hidden="true">/</span>
      <span class="crumb-ns mono">{current.namespace}</span>
      <span class="crumb-sep" aria-hidden="true">/</span>
      <span class="crumb-current">{current.name}</span>
    </nav>

    <div class="detail-actions">
      {@render protectButton(current)}
      {@render actionButtons(current, busy)}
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

  <section class="hero-panel">
    <div class="hero-top">
      <div class="hero-identity">
        <div class="hero-title-row">
          <h2>{current.name}</h2>
          <span class={`status-badge ${statusTone(current.status)}`}>{current.status}</span>
          <span class={`ready-pill ${current.ready ? 'ok' : 'pending'}`}>
            {current.ready ? 'Ready' : 'Not Ready'}
          </span>
          {#if current.protected}
            <span class="protected-pill" title="Protected against accidental edits and deletion">
              Protected
            </span>
          {/if}
        </div>
        <div class="hero-facts">
          <span>Namespace: <strong class="mono">{current.namespace}</strong></span>
          <span class="fact-dot">•</span>
          <span>Node: <strong class="mono">{current.node || 'Unscheduled'}</strong></span>
          <span class="fact-dot">•</span>
          <span title={formatDate(current.createdAt)}>
            Age: <strong class="mono">{formatRelativeAge(current.createdAt)}</strong>
          </span>
          {#if detail?.guestOS}
            <span class="fact-dot">•</span>
            <span>OS: <strong>{detail.guestOS}</strong></span>
          {/if}
        </div>
      </div>

      {#if sshCommand}
        {@const sshKey = `${vmKey(current)}:ssh`}
        <div class="ssh-quick-box">
          <span class="ssh-label">Quick SSH</span>
          <div class="ip-chip mono">
            <span>{sshCommand}</span>
            <button
              type="button"
              class="copy-btn"
              class:copied={copiedKey === sshKey}
              onclick={() => onCopyIP(sshKey, sshCommand)}
              aria-label={`Copy ${sshCommand}`}
              title={copiedKey === sshKey ? 'Copied!' : 'Copy SSH command'}
            >
              {#if copiedKey === sshKey}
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
          </div>
        </div>
      {/if}
    </div>

    <div class="tab-strip" role="tablist" aria-label="VM inspector sections">
      <button
        type="button"
        role="tab"
        aria-selected={activeTab === 'info'}
        class="tab-btn"
        class:active={activeTab === 'info'}
        onclick={() => (activeTab = 'info')}
      >
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <rect x="3" y="3" width="7" height="7" rx="1" />
          <rect x="14" y="3" width="7" height="7" rx="1" />
          <rect x="14" y="14" width="7" height="7" rx="1" />
          <rect x="3" y="14" width="7" height="7" rx="1" />
        </svg>
        <span>Overview &amp; Specs</span>
      </button>

      <button
        type="button"
        role="tab"
        aria-selected={activeTab === 'console'}
        class="tab-btn"
        class:active={activeTab === 'console'}
        onclick={() => (activeTab = 'console')}
      >
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <rect x="2" y="3" width="20" height="14" rx="2" ry="2" />
          <line x1="8" y1="21" x2="16" y2="21" />
          <line x1="12" y1="17" x2="12" y2="21" />
        </svg>
        <span>Graphical Console (VNC)</span>
        {#if isRunning}
          <span class="tab-live-dot" aria-hidden="true"></span>
        {/if}
      </button>

      <button
        type="button"
        role="tab"
        aria-selected={activeTab === 'serial'}
        class="tab-btn"
        class:active={activeTab === 'serial'}
        onclick={() => (activeTab = 'serial')}
      >
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <polyline points="4 17 10 11 4 5" />
          <line x1="12" y1="19" x2="20" y2="19" />
        </svg>
        <span>Serial Console (ttyS0)</span>
        {#if isRunning}
          <span class="tab-live-dot" aria-hidden="true"></span>
        {/if}
      </button>
    </div>
  </section>

  {#if activeTab === 'console'}
    <VncConsole
      namespace={current.namespace}
      name={current.name}
      running={isRunning}
      canStart={isStopped && !busy}
      onRequestStart={() => onRequestStart(current)}
    />
  {:else if activeTab === 'serial'}
    <SerialConsole
      namespace={current.namespace}
      name={current.name}
      running={isRunning}
      canStart={isStopped && !busy}
      onRequestStart={() => onRequestStart(current)}
    />
  {:else}
    <div class="resource-banner">
      <div class="res-stat">
        <span class="res-stat-label">Virtual CPU</span>
        <span class="res-stat-val mono">{current.cpu || '—'}</span>
      </div>
      <div class="res-stat">
        <span class="res-stat-label">Guest Memory</span>
        <span class="res-stat-val mono">{current.memory || '—'}</span>
      </div>
      <div class="res-stat">
        <span class="res-stat-label">Boot Volume</span>
        <span class="res-stat-val mono">{current.disk || '—'}</span>
      </div>
      <div class="res-stat">
        <span class="res-stat-label">Run Strategy</span>
        <span class="res-stat-val mono">{detail?.runStrategy || '—'}</span>
      </div>
    </div>

    {#if detail?.defaultUsername || detail?.defaultPassword}
      {@const pwKey = `${vmKey(current)}:default-pw`}
      <section class="cred-banner">
        <div class="cred-info">
          <span class="cred-badge">Default Credentials</span>
          <span class="cred-desc">Cloud-init provisioning login configured on this instance</span>
        </div>
        <div class="cred-values">
          {#if detail.defaultUsername}
            <div class="cred-pair">
              <span class="cred-k">User</span>
              <span class="mono cred-v">{detail.defaultUsername}</span>
            </div>
          {/if}
          {#if detail.defaultPassword}
            <div class="cred-pair">
              <span class="cred-k">Password</span>
              <span class="mono cred-v">
                {showDefaultPassword ? detail.defaultPassword : '••••••••'}
              </span>
              <button
                type="button"
                class="icon-btn sm subtle"
                onclick={() => (showDefaultPassword = !showDefaultPassword)}
                aria-label={showDefaultPassword ? 'Hide default password' : 'Reveal default password'}
                title={showDefaultPassword ? 'Hide password' : 'Reveal password'}
              >
                {#if showDefaultPassword}
                  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                    <path d="M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94" />
                    <path d="M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19" />
                    <line x1="1" y1="1" x2="23" y2="23" />
                  </svg>
                {:else}
                  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                    <path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z" />
                    <circle cx="12" cy="12" r="3" />
                  </svg>
                {/if}
              </button>
              <button
                type="button"
                class="icon-btn sm subtle"
                class:copied={copiedKey === pwKey}
                onclick={() => onCopyIP(pwKey, detail.defaultPassword!)}
                aria-label="Copy default password"
                title={copiedKey === pwKey ? 'Copied!' : 'Copy password'}
              >
                {#if copiedKey === pwKey}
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
            </div>
          {/if}
        </div>
      </section>
    {/if}

    <div class="spec-grid">
      <section class="panel-card">
        <h3>Instance Metadata</h3>
        <dl class="kv-list">
          <div class="kv-row">
            <dt>Namespace</dt>
            <dd class="mono">{current.namespace}</dd>
          </div>
          <div class="kv-row">
            <dt>Host Node</dt>
            <dd class="mono">{current.node || '—'}</dd>
          </div>
          <div class="kv-row">
            <dt>Guest Hostname</dt>
            <dd class="mono">{detail?.hostname || '—'}</dd>
          </div>
          <div class="kv-row">
            <dt>Guest OS</dt>
            <dd>{detail?.guestOS || '—'}</dd>
          </div>
          <div class="kv-row">
            <dt>Created At</dt>
            <dd class="mono">{formatDate(current.createdAt)}</dd>
          </div>
        </dl>
      </section>

      <section class="panel-card">
        <h3>Hardware &amp; Lifecycle Profile</h3>
        <dl class="kv-list">
          <div class="kv-row">
            <dt>Run Strategy</dt>
            <dd class="mono">{detail?.runStrategy || '—'}</dd>
          </div>
          <div class="kv-row">
            <dt>Machine Type</dt>
            <dd class="mono">{detail?.machineType || '—'}</dd>
          </div>
          <div class="kv-row">
            <dt>Instance Type</dt>
            <dd class="mono">{detail?.instancetype || '—'}</dd>
          </div>
          <div class="kv-row">
            <dt>Preference</dt>
            <dd class="mono">{detail?.preference || '—'}</dd>
          </div>
          <div class="kv-row">
            <dt>Protection</dt>
            <dd>{current.protected ? 'Enabled (edit/delete locked)' : 'Disabled'}</dd>
          </div>
        </dl>
      </section>
    </div>

    <section class="panel-card table-panel">
      <div class="panel-head">
        <h3>Network Interfaces</h3>
        {#if detail?.interfaces?.length}
          <span class="count-pill mono">{detail.interfaces.length}</span>
        {/if}
      </div>
      {#if loading && !detail}
        <div class="panel-empty">Inspecting network interfaces...</div>
      {:else if detail?.interfaces?.length}
        <div class="table-scroll">
          <table class="data-table">
            <thead>
              <tr>
                <th>Interface</th>
                <th>Network</th>
                <th>Binding / Model</th>
                <th>MAC Address</th>
                <th>IP Addresses (IPv4 &amp; IPv6)</th>
                <th>Guest Dev</th>
              </tr>
            </thead>
            <tbody>
              {#each detail.interfaces as iface}
                <tr>
                  <td><strong>{iface.name}</strong></td>
                  <td class="mono">{iface.network || '—'}</td>
                  <td class="mono">{[iface.type, iface.model].filter(Boolean).join(' / ') || '—'}</td>
                  <td class="mono">{iface.mac || '—'}</td>
                  <td>
                    {#if iface.ips?.length}
                      <div class="ip-list">
                        {#each iface.ips as ip}
                          {@const key = `${vmKey(current)}:detail:${iface.name}:${ip}`}
                          <span class="ip-chip mono">
                            <span>{ip}</span>
                            <button
                              type="button"
                              class="copy-btn"
                              class:copied={copiedKey === key}
                              onclick={() => onCopyIP(key, ip)}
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
                      <span class="mono muted-dash">—</span>
                    {/if}
                  </td>
                  <td class="mono">{iface.interfaceName || '—'}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {:else}
        <div class="panel-empty">No network interfaces reported</div>
      {/if}
    </section>

    <section class="panel-card table-panel">
      <div class="panel-head">
        <h3>Storage &amp; Disks</h3>
        {#if detail?.disks?.length}
          <span class="count-pill mono">{detail.disks.length}</span>
        {/if}
      </div>
      {#if loading && !detail}
        <div class="panel-empty">Inspecting storage volumes...</div>
      {:else if detail?.disks?.length}
        <div class="table-scroll">
          <table class="data-table">
            <thead>
              <tr>
                <th>Disk</th>
                <th>Device / Bus</th>
                <th>Backing Source</th>
                <th>Capacity</th>
                <th>StorageClass</th>
                <th>Claim State</th>
              </tr>
            </thead>
            <tbody>
              {#each detail.disks as disk}
                <tr>
                  <td>
                    <div class="disk-name-cell">
                      <strong>{disk.name}</strong>
                      {#if disk.bootOrder}
                        <span class="boot-tag mono">Boot #{disk.bootOrder}</span>
                      {/if}
                    </div>
                  </td>
                  <td class="mono">{[disk.type, disk.bus].filter(Boolean).join(' / ') || '—'}</td>
                  <td class="mono">
                    {#if disk.volumeType && disk.claimName}
                      {disk.volumeType}: {disk.claimName}
                    {:else}
                      {disk.volumeType || '—'}
                    {/if}
                  </td>
                  <td class="mono">{disk.size || '—'}</td>
                  <td class="mono">{disk.storageClass || '—'}</td>
                  <td>
                    {#if disk.pvcStatus}
                      <span class={`claim-pill mono ${disk.pvcStatus.toLowerCase() === 'bound' ? 'bound' : ''}`}>
                        {disk.pvcStatus}
                      </span>
                    {:else}
                      <span class="mono muted-dash">—</span>
                    {/if}
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {:else}
        <div class="panel-empty">No storage volumes configured</div>
      {/if}
    </section>

    {#if detail?.conditions?.length}
      <section class="panel-card table-panel">
        <div class="panel-head">
          <h3>Status Conditions</h3>
          <span class="count-pill mono">{detail.conditions.length}</span>
        </div>
        <div class="table-scroll">
          <table class="data-table">
            <thead>
              <tr>
                <th>Condition</th>
                <th>Status</th>
                <th>Reason</th>
                <th>Message</th>
                <th>Last Transition</th>
              </tr>
            </thead>
            <tbody>
              {#each detail.conditions as cond}
                <tr>
                  <td><strong>{cond.type}</strong></td>
                  <td>
                    <span class={`cond-status mono ${cond.status === 'True' ? 'true' : 'false'}`}>
                      {cond.status}
                    </span>
                  </td>
                  <td class="mono">{cond.reason || '—'}</td>
                  <td class="cond-msg">{cond.message || '—'}</td>
                  <td class="mono">{formatDate(cond.lastTransitionTime)}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </section>
    {/if}

    {#if labelEntries.length}
      <section class="panel-card">
        <div class="panel-head">
          <h3>Labels</h3>
          <span class="count-pill mono">{labelEntries.length}</span>
        </div>
        <div class="labels-cloud">
          {#each labelEntries as [k, v]}
            <span class="label-chip mono">
              <span class="lk">{k}</span><span class="leq">=</span><span class="lv">{v}</span>
            </span>
          {/each}
        </div>
      </section>
    {/if}
  {/if}
</div>

<style>
  .detail-workspace {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .detail-nav {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
  }

  .breadcrumbs {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
    min-width: 0;
  }

  .crumb-back {
    padding: 5px 10px;
    font-size: 12.5px;
  }

  .crumb-sep {
    color: var(--muted);
    opacity: 0.6;
  }

  .crumb-ns {
    color: var(--muted);
    background: var(--surface);
    border: 1px solid var(--border);
    padding: 2px 7px;
    border-radius: var(--radius-xs);
  }

  .crumb-current {
    font-weight: 600;
    color: var(--text);
  }

  .detail-actions {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  /* Hero Panel */
  .hero-panel {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    box-shadow: var(--shadow-sm);
    overflow: hidden;
  }

  .hero-top {
    padding: 18px 20px;
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 16px;
    flex-wrap: wrap;
  }

  .hero-title-row {
    display: flex;
    align-items: center;
    gap: 9px;
    flex-wrap: wrap;
  }

  .hero-title-row h2 {
    margin: 0;
    font-size: 20px;
    font-weight: 700;
    letter-spacing: -0.02em;
  }

  .ready-pill,
  .protected-pill {
    font-size: 11.5px;
    font-weight: 600;
    padding: 2px 8px;
    border-radius: var(--radius-pill);
    border: 1px solid var(--border);
  }

  .ready-pill.ok {
    color: var(--green);
    background: var(--green-soft);
    border-color: var(--green-border);
  }

  .ready-pill.pending {
    color: var(--muted);
    background: var(--muted-soft);
  }

  .protected-pill {
    color: var(--amber);
    background: var(--amber-soft);
    border-color: var(--amber-border);
  }

  .hero-facts {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
    margin-top: 8px;
    font-size: 12.5px;
    color: var(--muted);
  }

  .hero-facts strong {
    color: var(--text);
    font-weight: 500;
  }

  .fact-dot {
    opacity: 0.45;
  }

  .ssh-quick-box {
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    gap: 4px;
  }

  .ssh-label {
    font-size: 10.5px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.05em;
    color: var(--muted);
  }

  .tab-strip {
    display: flex;
    align-items: center;
    gap: 4px;
    padding: 0 16px;
    border-top: 1px solid var(--border);
    background: var(--surface-subtle);
    overflow-x: auto;
  }

  .tab-btn {
    border: none;
    border-bottom: 2px solid transparent;
    border-radius: 0;
    background: transparent;
    color: var(--muted);
    padding: 11px 14px;
    font-size: 13px;
    font-weight: 500;
  }

  .tab-btn:hover {
    background: transparent;
    color: var(--text);
  }

  .tab-btn.active {
    color: var(--blue);
    border-bottom-color: var(--blue);
    font-weight: 600;
  }

  .tab-live-dot {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--green);
    box-shadow: 0 0 5px var(--green);
  }

  /* Resource Strip */
  .resource-banner {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 12px;
  }

  .res-stat {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    padding: 12px 15px;
    display: flex;
    flex-direction: column;
    gap: 4px;
    box-shadow: var(--shadow-sm);
  }

  .res-stat-label {
    font-size: 11px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--muted);
  }

  .res-stat-val {
    font-size: 15px;
    font-weight: 700;
    color: var(--text);
  }

  /* Default Credentials Banner */
  .cred-banner {
    background: color-mix(in srgb, var(--blue) 6%, var(--surface));
    border: 1px solid var(--blue-border);
    border-radius: var(--radius-md);
    padding: 12px 16px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 14px;
    flex-wrap: wrap;
  }

  .cred-info {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
  }

  .cred-badge {
    font-size: 11px;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    padding: 2px 8px;
    border-radius: var(--radius-pill);
    background: var(--blue-soft);
    color: var(--blue);
    border: 1px solid var(--blue-border);
  }

  .cred-desc {
    font-size: 12.5px;
    color: var(--muted);
  }

  .cred-values {
    display: flex;
    align-items: center;
    gap: 12px;
    flex-wrap: wrap;
  }

  .cred-pair {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    padding: 3px 8px;
  }

  .cred-k {
    font-size: 11.5px;
    color: var(--muted);
  }

  .cred-v {
    font-weight: 600;
    color: var(--text);
  }

  /* Spec & Table Panels */
  .spec-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(300px, 1fr));
    gap: 14px;
  }

  .panel-card {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    padding: 16px 18px;
    box-shadow: var(--shadow-sm);
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .panel-card.table-panel {
    padding: 0;
    overflow: hidden;
    gap: 0;
  }

  .panel-card.table-panel .panel-head {
    padding: 13px 16px;
    border-bottom: 1px solid var(--border);
  }

  .panel-card.table-panel .panel-empty {
    padding: 20px 16px;
  }

  .panel-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }

  .panel-card h3 {
    margin: 0;
    font-size: 12px;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.05em;
    color: var(--muted);
  }

  .count-pill {
    padding: 1px 7px;
    border-radius: var(--radius-pill);
    background: var(--bg);
    border: 1px solid var(--border);
    color: var(--muted);
    font-size: 11px;
  }

  .kv-list {
    margin: 0;
    display: flex;
    flex-direction: column;
    gap: 9px;
  }

  .kv-row {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    gap: 12px;
    font-size: 13px;
    padding-bottom: 9px;
    border-bottom: 1px solid var(--border);
  }

  .kv-row:last-child {
    border-bottom: none;
    padding-bottom: 0;
  }

  .kv-row dt {
    color: var(--muted);
    flex-shrink: 0;
  }

  .kv-row dd {
    margin: 0;
    text-align: right;
    word-break: break-word;
    color: var(--text);
  }

  .disk-name-cell {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    flex-wrap: wrap;
  }

  .boot-tag {
    font-size: 10.5px;
    padding: 1px 6px;
    border-radius: var(--radius-pill);
    background: var(--blue-soft);
    color: var(--blue);
    border: 1px solid var(--blue-border);
  }

  .claim-pill,
  .cond-status {
    display: inline-block;
    padding: 2px 7px;
    border-radius: var(--radius-pill);
    font-size: 11px;
    background: var(--muted-soft);
    color: var(--muted);
    border: 1px solid var(--border);
  }

  .claim-pill.bound,
  .cond-status.true {
    background: var(--green-soft);
    color: var(--green);
    border-color: var(--green-border);
  }

  .cond-msg {
    max-width: 380px;
    word-break: break-word;
    color: var(--muted);
    font-size: 12px;
  }

  .panel-empty {
    color: var(--muted);
    font-size: 13px;
  }

  .muted-dash {
    color: var(--muted);
  }

  .labels-cloud {
    display: flex;
    flex-wrap: wrap;
    gap: 7px;
  }

  .label-chip {
    display: inline-flex;
    align-items: center;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--radius-xs);
    padding: 3px 8px;
    font-size: 11.5px;
  }

  .label-chip .lk {
    color: var(--text);
    font-weight: 500;
  }

  .label-chip .leq {
    color: var(--muted);
    margin: 0 3px;
  }

  .label-chip .lv {
    color: var(--blue);
  }

  @media (max-width: 768px) {
    .resource-banner {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }

    .ssh-quick-box {
      align-items: flex-start;
    }
  }
</style>
