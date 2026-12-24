<script lang="ts">
  import { onMount } from 'svelte';
  import RFB from '@novnc/novnc';

  interface Props {
    namespace: string;
    name: string;
    running: boolean;
    canStart?: boolean;
    onRequestStart?: () => void;
  }

  let {
    namespace,
    name,
    running,
    canStart = false,
    onRequestStart,
  }: Props = $props();

  let screenEl = $state<HTMLDivElement | null>(null);
  let containerEl = $state<HTMLDivElement | null>(null);
  let rfb: RFB | null = null;
  let connState = $state<'idle' | 'connecting' | 'connected' | 'disconnected' | 'error'>('idle');
  let statusMessage = $state('');
  let mounted = false;
  let connectedKey = '';

  function buildVNCUrl(ns: string, vmName: string): string {
    const url = new URL(
      `api/vms/${encodeURIComponent(ns)}/${encodeURIComponent(vmName)}/vnc`,
      window.location.href
    );
    url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:';
    return url.toString();
  }

  function cleanupClient() {
    if (rfb) {
      rfb.disconnect();
      rfb = null;
    }
    connectedKey = '';
  }

  function disconnect() {
    cleanupClient();
    connState = 'disconnected';
    statusMessage = 'Console disconnected';
  }

  function connect(force = false) {
    if (!mounted || !screenEl) return;

    const key = `${namespace}/${name}`;
    if (!running) {
      cleanupClient();
      connState = 'idle';
      statusMessage = 'Instance is stopped';
      return;
    }

    if (!force && connectedKey === key && rfb) {
      return;
    }

    cleanupClient();
    connectedKey = key;
    connState = 'connecting';
    statusMessage = 'Negotiating VNC session...';

    let client: RFB;
    try {
      client = new RFB(screenEl, buildVNCUrl(namespace, name));
    } catch (err) {
      connectedKey = '';
      connState = 'error';
      statusMessage = err instanceof Error ? err.message : String(err);
      return;
    }

    client.scaleViewport = true;
    client.resizeSession = false;
    client.background = '#07090e';
    rfb = client;

    client.addEventListener('connect', () => {
      if (rfb !== client) return;
      connState = 'connected';
      statusMessage = 'Connected';
      client.focus();
    });

    client.addEventListener('disconnect', (ev: Event) => {
      const detail = (ev as CustomEvent<{ clean?: boolean }>).detail;
      if (rfb === client) {
        rfb = null;
        connectedKey = '';
      }
      if (detail?.clean) {
        connState = 'disconnected';
        statusMessage = 'Console disconnected';
      } else {
        connState = 'error';
        statusMessage = 'Console connection closed unexpectedly';
      }
    });
  }

  function reconnect() {
    connect(true);
  }

  function sendCtrlAltDel() {
    rfb?.sendCtrlAltDel();
    rfb?.focus();
  }

  async function toggleFullscreen() {
    if (!containerEl) return;
    if (document.fullscreenElement) {
      await document.exitFullscreen();
    } else {
      await containerEl.requestFullscreen();
    }
  }

  onMount(() => {
    mounted = true;
    connect(true);
    return () => {
      mounted = false;
      cleanupClient();
    };
  });

  $effect(() => {
    const key = `${namespace}/${name}`;
    const isRunning = running;
    if (!mounted) return;
    if (!isRunning) {
      if (rfb || connState !== 'idle') {
        connect(false);
      }
    } else if (connectedKey !== key && connState !== 'disconnected' && connState !== 'error') {
      connect(false);
    }
  });
</script>

<div class="console-shell" bind:this={containerEl}>
  <div class="console-bar">
    <div class="console-left">
      <span class={`conn-pill ${connState}`}>
        <span class="conn-dot"></span>
        <span>{statusMessage || 'Disconnected'}</span>
      </span>
      <span class="console-target mono">{namespace}/{name}</span>
    </div>

    <div class="console-controls">
      <button
        type="button"
        class="btn-sm"
        disabled={connState !== 'connected'}
        onclick={sendCtrlAltDel}
        title="Send Ctrl+Alt+Del to guest"
      >
        Ctrl+Alt+Del
      </button>
      <button
        type="button"
        class="btn-sm"
        disabled={!running}
        onclick={reconnect}
        title="Reconnect VNC console"
      >
        Reconnect
      </button>
      {#if connState === 'connected'}
        <button
          type="button"
          class="btn-sm"
          onclick={disconnect}
          title="Disconnect VNC console"
        >
          Disconnect
        </button>
      {/if}
      <button
        type="button"
        class="icon-btn sm"
        onclick={toggleFullscreen}
        aria-label="Toggle fullscreen"
        title="Fullscreen"
      >
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <polyline points="15 3 21 3 21 9" />
          <polyline points="9 21 3 21 3 15" />
          <line x1="21" y1="3" x2="14" y2="10" />
          <line x1="3" y1="21" x2="10" y2="14" />
        </svg>
      </button>
    </div>
  </div>

  <div class="console-viewport" bind:this={screenEl}>
    {#if !running}
      <div class="console-empty">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <rect x="2" y="3" width="20" height="14" rx="2" ry="2" />
          <line x1="8" y1="21" x2="16" y2="21" />
          <line x1="12" y1="17" x2="12" y2="21" />
        </svg>
        <p>Virtual machine is stopped. Start the instance to attach the graphical display.</p>
        {#if canStart && onRequestStart}
          <button type="button" class="btn-primary" onclick={onRequestStart}>
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <polygon points="6 4 20 12 6 20 6 4" />
            </svg>
            <span>Start VM</span>
          </button>
        {/if}
      </div>
    {/if}
  </div>
</div>

<style>
  .console-shell {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    box-shadow: var(--shadow-sm);
    overflow: hidden;
    display: flex;
    flex-direction: column;
  }

  .console-bar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    padding: 9px 14px;
    border-bottom: 1px solid var(--border);
    background: var(--surface-subtle);
    flex-wrap: wrap;
  }

  .console-left {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
  }

  .conn-pill {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 2px 9px;
    border-radius: var(--radius-pill);
    font-size: 12px;
    font-weight: 500;
    background: var(--muted-soft);
    color: var(--muted);
    border: 1px solid var(--border);
  }

  .conn-dot {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: currentColor;
  }

  .conn-pill.connected {
    color: var(--green);
    background: var(--green-soft);
    border-color: var(--green-border);
  }

  .conn-pill.connecting {
    color: var(--amber);
    background: var(--amber-soft);
    border-color: var(--amber-border);
  }

  .conn-pill.error {
    color: var(--red);
    background: var(--red-soft);
    border-color: var(--red-border);
  }

  .console-target {
    color: var(--muted);
    font-size: 11.5px;
  }

  .console-controls {
    display: flex;
    gap: 6px;
    align-items: center;
    flex-wrap: wrap;
  }

  .console-viewport {
    width: 100%;
    min-height: 540px;
    height: 66vh;
    background: var(--terminal-bg);
    position: relative;
    overflow: hidden;
  }

  .console-empty {
    height: 100%;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 12px;
    padding: 24px;
    text-align: center;
    color: var(--muted);
  }

  .console-empty > svg {
    width: 34px;
    height: 34px;
    opacity: 0.65;
  }

  .console-empty p {
    margin: 0;
    max-width: 360px;
    font-size: 13.5px;
  }
</style>
