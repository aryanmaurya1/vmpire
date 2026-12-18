<script lang="ts">
  import { onMount } from 'svelte';
  import RFB from '@novnc/novnc';

  interface Props {
    namespace: string;
    name: string;
    running: boolean;
  }

  let { namespace, name, running }: Props = $props();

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
      statusMessage = 'VM is not running. Start the VM to connect to the console.';
      return;
    }

    if (!force && connectedKey === key && rfb) {
      return;
    }

    cleanupClient();
    connectedKey = key;
    connState = 'connecting';
    statusMessage = 'Connecting to console...';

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
    client.background = '#000000';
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

<div class="console-wrap" bind:this={containerEl}>
  <div class="console-toolbar">
    <div class="console-status">
      <span class={`status-dot ${connState}`}></span>
      <span>{statusMessage || 'Disconnected'}</span>
    </div>
    <div class="console-controls">
      <button
        type="button"
        disabled={connState !== 'connected'}
        onclick={sendCtrlAltDel}
        title="Send Ctrl+Alt+Del"
      >
        Ctrl+Alt+Del
      </button>
      <button
        type="button"
        disabled={!running}
        onclick={reconnect}
        title="Reconnect console"
      >
        Reconnect
      </button>
      {#if connState === 'connected'}
        <button
          type="button"
          onclick={disconnect}
          title="Disconnect console"
        >
          Disconnect
        </button>
      {/if}
      <button
        type="button"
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

  <div class="console-screen" bind:this={screenEl}>
    {#if !running}
      <div class="console-placeholder">VM is stopped. Start the VM to open the console.</div>
    {/if}
  </div>
</div>

<style>
  .console-wrap {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 8px;
    overflow: hidden;
    display: flex;
    flex-direction: column;
  }
  .console-toolbar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    padding: 10px 14px;
    border-bottom: 1px solid var(--border);
    flex-wrap: wrap;
  }
  .console-status {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    font-size: 13px;
    color: var(--muted);
  }
  .status-dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--muted);
  }
  .status-dot.connected {
    background: var(--green);
  }
  .status-dot.connecting {
    background: var(--amber);
  }
  .status-dot.error {
    background: var(--red);
  }
  .console-controls {
    display: flex;
    gap: 8px;
    align-items: center;
  }
  .console-controls button:disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }
  .console-controls svg {
    width: 14px;
    height: 14px;
    display: block;
  }
  .console-screen {
    width: 100%;
    min-height: 540px;
    height: 65vh;
    background: #000;
    position: relative;
    overflow: hidden;
  }
  .console-placeholder {
    color: var(--muted);
    font-size: 14px;
    padding: 24px;
    text-align: center;
    height: 100%;
    display: flex;
    align-items: center;
    justify-content: center;
  }
</style>
