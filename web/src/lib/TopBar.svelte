<script lang="ts">
  import type { Theme } from './theme';

  interface Props {
    username: string;
    sseConnected: boolean;
    updatedAt: string;
    loading: boolean;
    inDetailView: boolean;
    theme: Theme;
    onGoHome: () => void;
    onNewVM: () => void;
    onRefresh: () => void;
    onToggleTheme: () => void;
    onLogout: () => void;
  }

  let {
    username,
    sseConnected,
    updatedAt,
    loading,
    inDetailView,
    theme,
    onGoHome,
    onNewVM,
    onRefresh,
    onToggleTheme,
    onLogout,
  }: Props = $props();
</script>

<header class="topbar">
  <div class="topbar-inner">
    <div class="topbar-left">
      <button
        type="button"
        class="brand-btn"
        onclick={onGoHome}
        title={inDetailView ? 'Return to VM fleet' : 'vmpire dashboard'}
      >
        <svg class="brand-logo" viewBox="0 0 64 64" aria-hidden="true">
          <rect width="64" height="64" rx="14" fill="#0f1117" />
          <path d="M16 18l16 28 16-28" fill="none" stroke="#3b82f6" stroke-width="7" stroke-linecap="round" stroke-linejoin="round" />
          <path d="M25 22l3 8 4-8 4 8 3-8" fill="none" stroke="#ef4444" stroke-width="3" stroke-linecap="round" stroke-linejoin="round" />
        </svg>
        <span class="brand-name">vmpire</span>
      </button>

      <div
        class="telemetry-pill"
        class:live={sseConnected}
        title={sseConnected ? 'Real-time event stream connected' : 'Polling fallback active'}
      >
        <span class="pulse-dot"></span>
        <span class="telemetry-text">{updatedAt || (sseConnected ? 'Live' : 'Connecting...')}</span>
      </div>
    </div>

    <div class="topbar-right">
      <button
        type="button"
        class="btn-primary deploy-btn"
        onclick={onNewVM}
        title="Provision a new virtual machine"
      >
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
          <line x1="12" y1="5" x2="12" y2="19" />
          <line x1="5" y1="12" x2="19" y2="12" />
        </svg>
        <span>New VM</span>
      </button>

      <button
        type="button"
        class="icon-btn"
        class:spinning={loading}
        onclick={onRefresh}
        aria-label="Refresh virtual machines"
        title="Refresh"
      >
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M21 12a9 9 0 1 1-2.64-6.36" />
          <polyline points="21 3 21 9 15 9" />
        </svg>
      </button>

      <button
        type="button"
        class="icon-btn"
        onclick={onToggleTheme}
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

      <div class="divider" aria-hidden="true"></div>

      <div class="session-pill">
        <span class="session-user mono" title={`Signed in as ${username}`}>{username}</span>
        <button
          type="button"
          class="icon-btn sm subtle"
          onclick={onLogout}
          aria-label="Sign out"
          title="Sign out"
        >
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4" />
            <polyline points="16 17 21 12 16 7" />
            <line x1="21" y1="12" x2="9" y2="12" />
          </svg>
        </button>
      </div>
    </div>
  </div>
</header>

<style>
  .topbar {
    position: sticky;
    top: 0;
    z-index: 40;
    background: var(--surface-glass);
    backdrop-filter: blur(12px);
    border-bottom: 1px solid var(--border);
  }

  .topbar-inner {
    max-width: 1360px;
    margin: 0 auto;
    padding: 11px 24px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 14px;
    flex-wrap: wrap;
  }

  .topbar-left,
  .topbar-right {
    display: flex;
    align-items: center;
    gap: 10px;
  }

  .brand-btn {
    background: transparent;
    border-color: transparent;
    padding: 3px 6px 3px 3px;
    gap: 9px;
    border-radius: var(--radius-sm);
  }

  .brand-btn:hover {
    background: var(--btn-bg);
    border-color: var(--border);
  }

  .brand-logo {
    width: 26px;
    height: 26px;
    border-radius: 7px;
    border: 1px solid var(--border);
    flex-shrink: 0;
  }

  .brand-name {
    font-size: 16px;
    font-weight: 700;
    letter-spacing: -0.02em;
    color: var(--text);
  }

  .telemetry-pill {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    padding: 3px 10px;
    border-radius: var(--radius-pill);
    background: var(--surface-subtle);
    border: 1px solid var(--border);
    font-size: 11.5px;
    color: var(--muted);
  }

  .pulse-dot {
    width: 6.5px;
    height: 6.5px;
    border-radius: 50%;
    background: var(--muted);
    flex-shrink: 0;
  }

  .telemetry-pill.live .pulse-dot {
    background: var(--green);
    box-shadow: 0 0 6px var(--green);
  }

  .divider {
    width: 1px;
    height: 20px;
    background: var(--border);
    margin: 0 2px;
  }

  .session-pill {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 2px 3px 2px 9px;
    background: var(--surface-subtle);
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
  }

  .session-user {
    color: var(--muted);
    max-width: 120px;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  @media (max-width: 640px) {
    .topbar-inner {
      padding: 10px 14px;
    }

    .telemetry-pill {
      display: none;
    }
  }
</style>
