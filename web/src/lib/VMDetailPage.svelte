<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { VM, VMAction, VMDetail } from './api';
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
    onCopyIP: (key: string, ip: string) => void;
    statusClass: (status: string) => string;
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
    statusClass,
    actionButtons,
  }: Props = $props();

  let current = $derived(detail ?? vm);
  let activeTab = $state<'info' | 'console' | 'serial'>('info');
  let prevVMKey = '';

  $effect(() => {
    const key = `${vm.namespace}/${vm.name}`;
    if (key !== prevVMKey) {
      prevVMKey = key;
      activeTab = 'info';
    }
  });

  function formatDate(iso?: string): string {
    if (!iso) return '—';
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return iso;
    return d.toLocaleString();
  }

  function vmKey(target: VM): string {
    return `${target.namespace}/${target.name}`;
  }

  let labelEntries = $derived(
    detail?.labels ? Object.entries(detail.labels).sort(([a], [b]) => a.localeCompare(b)) : []
  );
</script>

<div class="detail-page">
  <div class="detail-topbar">
    <button type="button" class="back-btn" onclick={onBack}>
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
        <line x1="19" y1="12" x2="5" y2="12" />
        <polyline points="12 19 5 12 12 5" />
      </svg>
      <span>Back to VMs</span>
    </button>

    <div class="detail-actions">
      {@render actionButtons(current, busy)}
    </div>
  </div>

  {#if error}
    <div class="detail-error">Error: {error}</div>
  {/if}

  <section class="hero-card">
    <div class="hero-main">
      <div>
        <h2>{current.name}</h2>
        <div class="hero-sub mono">{current.namespace}</div>
      </div>
      <div class="hero-badges">
        <span class={`badge ${statusClass(current.status)}`}>{current.status}</span>
        <span class="badge">{current.ready ? 'Ready' : 'Not Ready'}</span>
      </div>
    </div>
    <div class="hero-meta">
      <span>Created: <strong class="mono">{formatDate(current.createdAt)}</strong></span>
      {#if current.node}
        <span>Node: <strong class="mono">{current.node}</strong></span>
      {/if}
      {#if detail?.guestOS}
        <span>OS: <strong>{detail.guestOS}</strong></span>
      {/if}
    </div>
  </section>

  <div class="tab-bar" role="tablist" aria-label="VM sections">
    <button
      type="button"
      role="tab"
      aria-selected={activeTab === 'info'}
      class:active={activeTab === 'info'}
      onclick={() => (activeTab = 'info')}
    >
      Information
    </button>
    <button
      type="button"
      role="tab"
      aria-selected={activeTab === 'console'}
      class:active={activeTab === 'console'}
      onclick={() => (activeTab = 'console')}
    >
      VNC Console
    </button>
    <button
      type="button"
      role="tab"
      aria-selected={activeTab === 'serial'}
      class:active={activeTab === 'serial'}
      onclick={() => (activeTab = 'serial')}
    >
      Serial Console
    </button>
  </div>

  {#if activeTab === 'console'}
    <VncConsole
      namespace={current.namespace}
      name={current.name}
      running={current.status.toLowerCase() === 'running'}
    />
  {:else if activeTab === 'serial'}
    <SerialConsole
      namespace={current.namespace}
      name={current.name}
      running={current.status.toLowerCase() === 'running'}
    />
  {:else}
  <div class="info-grid">
    <section class="info-card">
      <h3>Overview</h3>
      <dl class="kv-list">
        <div class="kv-row">
          <dt>Namespace</dt>
          <dd class="mono">{current.namespace}</dd>
        </div>
        <div class="kv-row">
          <dt>Node</dt>
          <dd class="mono">{current.node || '—'}</dd>
        </div>
        <div class="kv-row">
          <dt>Hostname</dt>
          <dd class="mono">{detail?.hostname || '—'}</dd>
        </div>
        <div class="kv-row">
          <dt>Run Strategy</dt>
          <dd class="mono">{detail?.runStrategy || '—'}</dd>
        </div>
        <div class="kv-row">
          <dt>Machine Type</dt>
          <dd class="mono">{detail?.machineType || '—'}</dd>
        </div>
        <div class="kv-row">
          <dt>Guest OS</dt>
          <dd>{detail?.guestOS || '—'}</dd>
        </div>
        {#if detail?.defaultUsername || detail?.defaultPassword}
          <div class="kv-row">
            <dt>Default Login</dt>
            <dd class="mono">
              {[detail.defaultUsername, detail.defaultPassword].filter(Boolean).join(' / ')}
            </dd>
          </div>
        {/if}
      </dl>
    </section>

    <section class="info-card">
      <h3>Compute &amp; Sizing</h3>
      <dl class="kv-list">
        <div class="kv-row">
          <dt>CPU</dt>
          <dd class="mono">{current.cpu || '—'}</dd>
        </div>
        <div class="kv-row">
          <dt>Memory</dt>
          <dd class="mono">{current.memory || '—'}</dd>
        </div>
        <div class="kv-row">
          <dt>Boot Disk</dt>
          <dd class="mono">{current.disk || '—'}</dd>
        </div>
        <div class="kv-row">
          <dt>Instance Type</dt>
          <dd class="mono">{detail?.instancetype || '—'}</dd>
        </div>
        <div class="kv-row">
          <dt>Preference</dt>
          <dd class="mono">{detail?.preference || '—'}</dd>
        </div>
      </dl>
    </section>
  </div>

  <section class="info-card">
    <h3>Network Interfaces</h3>
    {#if loading && !detail}
      <div class="section-empty">Loading interfaces...</div>
    {:else if detail?.interfaces?.length}
      <div class="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Name</th>
              <th>Network</th>
              <th>Type / Model</th>
              <th>MAC Address</th>
              <th>IP Addresses</th>
              <th>Guest Interface</th>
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
                        <span class="ip-item mono">
                          <span>{ip}</span>
                          <button
                            type="button"
                            class="icon-btn copy-btn"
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
                    <span class="mono">—</span>
                  {/if}
                </td>
                <td class="mono">{iface.interfaceName || '—'}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {:else}
      <div class="section-empty">No network interfaces reported</div>
    {/if}
  </section>

  <section class="info-card">
    <h3>Storage &amp; Disks</h3>
    {#if loading && !detail}
      <div class="section-empty">Loading disks...</div>
    {:else if detail?.disks?.length}
      <div class="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Name</th>
              <th>Type / Bus</th>
              <th>Boot Order</th>
              <th>Source</th>
              <th>Size</th>
              <th>Storage Class</th>
              <th>Volume Status</th>
            </tr>
          </thead>
          <tbody>
            {#each detail.disks as disk}
              <tr>
                <td><strong>{disk.name}</strong></td>
                <td class="mono">{[disk.type, disk.bus].filter(Boolean).join(' / ') || '—'}</td>
                <td class="mono">{disk.bootOrder ?? '—'}</td>
                <td class="mono">
                  {#if disk.volumeType && disk.claimName}
                    {disk.volumeType}: {disk.claimName}
                  {:else}
                    {disk.volumeType || '—'}
                  {/if}
                </td>
                <td class="mono">{disk.size || '—'}</td>
                <td class="mono">{disk.storageClass || '—'}</td>
                <td class="mono">{disk.pvcStatus || '—'}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {:else}
      <div class="section-empty">No disks configured</div>
    {/if}
  </section>

  {#if detail?.conditions?.length}
    <section class="info-card">
      <h3>Conditions</h3>
      <div class="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Type</th>
              <th>Status</th>
              <th>Reason</th>
              <th>Message</th>
              <th>Updated</th>
            </tr>
          </thead>
          <tbody>
            {#each detail.conditions as cond}
              <tr>
                <td><strong>{cond.type}</strong></td>
                <td class="mono">{cond.status}</td>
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
    <section class="info-card">
      <h3>Labels</h3>
      <div class="labels-wrap">
        {#each labelEntries as [k, v]}
          <span class="label-pill mono">{k}={v}</span>
        {/each}
      </div>
    </section>
  {/if}
  {/if}
</div>

<style>
  .detail-page {
    display: flex;
    flex-direction: column;
    gap: 16px;
  }
  .tab-bar {
    display: inline-flex;
    align-self: flex-start;
    border: 1px solid var(--border);
    border-radius: 6px;
    overflow: hidden;
    background: var(--surface);
  }
  .tab-bar button {
    border: none;
    border-radius: 0;
    padding: 8px 16px;
    font-weight: 500;
    background: transparent;
  }
  .tab-bar button + button {
    border-left: 1px solid var(--border);
  }
  .tab-bar button.active {
    background: var(--blue);
    color: #fff;
  }
  .detail-topbar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
  }
  .back-btn {
    gap: 6px;
    font-weight: 500;
  }
  .back-btn svg {
    width: 15px;
    height: 15px;
  }
  .detail-actions {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .detail-error {
    color: var(--red);
    background: rgba(239, 68, 68, 0.12);
    border: 1px solid rgba(239, 68, 68, 0.3);
    border-radius: 6px;
    padding: 10px 12px;
    font-size: 13px;
  }
  .hero-card,
  .info-card {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 16px;
  }
  .hero-main {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 12px;
    flex-wrap: wrap;
  }
  .hero-main h2 {
    margin: 0;
    font-size: 18px;
    font-weight: 600;
  }
  .hero-sub {
    color: var(--muted);
    margin-top: 4px;
  }
  .hero-badges {
    display: flex;
    gap: 8px;
    align-items: center;
  }
  .hero-meta {
    display: flex;
    flex-wrap: wrap;
    gap: 16px;
    margin-top: 12px;
    padding-top: 12px;
    border-top: 1px solid var(--border);
    color: var(--muted);
    font-size: 13px;
  }
  .hero-meta strong {
    color: var(--text);
    font-weight: 500;
  }
  .info-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
    gap: 16px;
  }
  .info-card h3 {
    margin: 0 0 12px;
    font-size: 13px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.4px;
    color: var(--muted);
  }
  .kv-list {
    margin: 0;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .kv-row {
    display: flex;
    justify-content: space-between;
    gap: 12px;
    font-size: 13px;
    padding-bottom: 8px;
    border-bottom: 1px solid var(--border);
  }
  .kv-row:last-child {
    border-bottom: none;
    padding-bottom: 0;
  }
  .kv-row dt {
    color: var(--muted);
  }
  .kv-row dd {
    margin: 0;
    text-align: right;
    word-break: break-word;
  }
  .table-wrap {
    overflow-x: auto;
  }
  table {
    width: 100%;
    border-collapse: collapse;
  }
  th,
  td {
    text-align: left;
    padding: 10px 12px;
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
  .cond-msg {
    max-width: 360px;
    word-break: break-word;
    color: var(--muted);
    font-size: 12px;
  }
  .section-empty {
    color: var(--muted);
    font-size: 13px;
    padding: 8px 0;
  }
  .labels-wrap {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .label-pill {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 4px 8px;
    color: var(--text);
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
</style>
