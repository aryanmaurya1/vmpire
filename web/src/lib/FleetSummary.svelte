<script lang="ts">
  import { formatGiB, type FleetTotals } from './format';

  export type StatusFilter = 'all' | 'running' | 'stopped' | 'attention' | 'protected';

  interface Props {
    totals: FleetTotals;
    statusFilter: StatusFilter;
    onSelectFilter: (next: StatusFilter) => void;
  }

  let { totals, statusFilter, onSelectFilter }: Props = $props();

  let runningPct = $derived(
    totals.total > 0 ? Math.round((totals.running / totals.total) * 100) : 0
  );
</script>

<section class="fleet-summary" aria-label="Fleet telemetry">
  <button
    type="button"
    class="metric-card interactive"
    class:active={statusFilter === 'all'}
    onclick={() => onSelectFilter('all')}
    title="Show all virtual machines"
  >
    <div class="metric-top">
      <span class="metric-label">Total Fleet</span>
      <span class="metric-icon blue" aria-hidden="true">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <rect x="2" y="3" width="20" height="7" rx="2" />
          <rect x="2" y="14" width="20" height="7" rx="2" />
          <line x1="6" y1="6.5" x2="6.01" y2="6.5" />
          <line x1="6" y1="17.5" x2="6.01" y2="17.5" />
        </svg>
      </span>
    </div>
    <div class="metric-value tabular">{totals.total}</div>
    <div class="metric-sub">
      <span>{totals.namespacesCount} namespace{totals.namespacesCount === 1 ? '' : 's'}</span>
      {#if totals.protectedCount > 0}
        <span class="dot">•</span>
        <span class="amber-text">{totals.protectedCount} protected</span>
      {/if}
    </div>
  </button>

  <button
    type="button"
    class="metric-card interactive"
    class:active={statusFilter === 'running'}
    onclick={() => onSelectFilter(statusFilter === 'running' ? 'all' : 'running')}
    title="Filter running virtual machines"
  >
    <div class="metric-top">
      <span class="metric-label">Running</span>
      <span class="metric-icon green" aria-hidden="true">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <polyline points="22 12 18 12 15 21 9 3 6 12 2 12" />
        </svg>
      </span>
    </div>
    <div class="metric-value-row">
      <span class="metric-value tabular">{totals.running}</span>
      <span class="metric-pct mono">{runningPct}%</span>
    </div>
    <div class="progress-track" aria-hidden="true">
      <div class="progress-fill" style={`width: ${runningPct}%`}></div>
    </div>
  </button>

  <button
    type="button"
    class="metric-card interactive"
    class:active={statusFilter === 'stopped'}
    onclick={() => onSelectFilter(statusFilter === 'stopped' ? 'all' : 'stopped')}
    title="Filter stopped virtual machines"
  >
    <div class="metric-top">
      <span class="metric-label">Stopped</span>
      <span class="metric-icon muted" aria-hidden="true">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <circle cx="12" cy="12" r="9" />
          <rect x="9" y="9" width="6" height="6" rx="1" />
        </svg>
      </span>
    </div>
    <div class="metric-value tabular">{totals.stopped}</div>
    <div class="metric-sub">
      {#if totals.attention > 0}
        <span class="amber-text">{totals.attention} transitioning / alert</span>
      {:else}
        <span>Halted instances</span>
      {/if}
    </div>
  </button>

  <div class="metric-card capacity-card">
    <div class="metric-top">
      <span class="metric-label">Allocated Capacity</span>
      <span class="metric-icon blue" aria-hidden="true">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <rect x="4" y="4" width="16" height="16" rx="2" />
          <rect x="9" y="9" width="6" height="6" />
          <path d="M9 1v3M15 1v3M9 20v3M15 20v3M20 9h3M20 14h3M1 9h3M1 14h3" />
        </svg>
      </span>
    </div>
    <div class="capacity-pills">
      <div class="cap-item">
        <span class="cap-val mono">{totals.totalCPU}</span>
        <span class="cap-unit">vCPU</span>
      </div>
      <div class="cap-sep" aria-hidden="true"></div>
      <div class="cap-item">
        <span class="cap-val mono">{formatGiB(totals.totalMemoryGiB)}</span>
        <span class="cap-unit">RAM</span>
      </div>
      <div class="cap-sep" aria-hidden="true"></div>
      <div class="cap-item">
        <span class="cap-val mono">{formatGiB(totals.totalDiskGiB)}</span>
        <span class="cap-unit">Disk</span>
      </div>
    </div>
  </div>
</section>

<style>
  .fleet-summary {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 12px;
  }

  .metric-card {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    padding: 14px 16px;
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    gap: 8px;
    text-align: left;
    box-shadow: var(--shadow-sm);
    min-height: 98px;
  }

  button.metric-card.interactive {
    align-items: stretch;
    white-space: normal;
    font-weight: 400;
  }

  button.metric-card.interactive:hover {
    background: var(--surface-hover);
    border-color: var(--border-strong);
  }

  button.metric-card.interactive.active {
    border-color: var(--blue);
    box-shadow: 0 0 0 1px var(--blue), var(--shadow-sm);
    background: color-mix(in srgb, var(--blue) 5%, var(--surface));
  }

  .metric-top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    width: 100%;
  }

  .metric-label {
    font-size: 11.5px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--muted);
  }

  .metric-icon {
    width: 26px;
    height: 26px;
    border-radius: var(--radius-sm);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
  }

  .metric-icon svg {
    width: 14px;
    height: 14px;
  }

  .metric-icon.blue {
    color: var(--blue);
    background: var(--blue-soft);
  }

  .metric-icon.green {
    color: var(--green);
    background: var(--green-soft);
  }

  .metric-icon.muted {
    color: var(--muted);
    background: var(--muted-soft);
  }

  .metric-value-row {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 8px;
  }

  .metric-value {
    font-size: 24px;
    font-weight: 700;
    letter-spacing: -0.02em;
    line-height: 1.1;
    color: var(--text);
  }

  .metric-pct {
    color: var(--green);
    font-weight: 600;
  }

  .metric-sub {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 12px;
    color: var(--muted);
    flex-wrap: wrap;
  }

  .amber-text {
    color: var(--amber);
    font-weight: 500;
  }

  .dot {
    opacity: 0.5;
  }

  .progress-track {
    width: 100%;
    height: 5px;
    border-radius: var(--radius-pill);
    background: var(--bg);
    border: 1px solid var(--border);
    overflow: hidden;
  }

  .progress-fill {
    height: 100%;
    background: var(--green);
    border-radius: var(--radius-pill);
    transition: width 0.25s ease;
  }

  .capacity-pills {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    margin-top: auto;
    padding-top: 4px;
  }

  .cap-item {
    display: flex;
    flex-direction: column;
    gap: 1px;
    min-width: 0;
  }

  .cap-val {
    font-size: 14px;
    font-weight: 700;
    color: var(--text);
    white-space: nowrap;
  }

  .cap-unit {
    font-size: 11px;
    color: var(--muted);
  }

  .cap-sep {
    width: 1px;
    height: 24px;
    background: var(--border);
    flex-shrink: 0;
  }

  @media (max-width: 1024px) {
    .fleet-summary {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }

  @media (max-width: 540px) {
    .fleet-summary {
      grid-template-columns: 1fr;
    }
  }
</style>
