<script lang="ts">
  import { onMount, tick } from 'svelte';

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

  const MAX_LINES = 2000;

  let containerEl = $state<HTMLDivElement | null>(null);
  let terminalEl = $state<HTMLDivElement | null>(null);
  let ws: WebSocket | null = null;
  let connState = $state<'idle' | 'connecting' | 'connected' | 'disconnected' | 'error'>('idle');
  let statusMessage = $state('');
  let copied = $state(false);
  let mounted = false;
  let connectedKey = '';

  let lines = $state<string[]>(['']);
  let cursorRow = $state(0);
  let cursorCol = $state(0);
  let pendingEscape = '';
  let decoder = new TextDecoder('utf-8', { fatal: false });
  const encoder = new TextEncoder();

  function buildConsoleUrl(ns: string, vmName: string): string {
    const url = new URL(
      `api/vms/${encodeURIComponent(ns)}/${encodeURIComponent(vmName)}/console`,
      window.location.href
    );
    url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:';
    return url.toString();
  }

  function resetBuffer() {
    lines = [''];
    cursorRow = 0;
    cursorCol = 0;
    pendingEscape = '';
    decoder = new TextDecoder('utf-8', { fatal: false });
  }

  function clearTerminal() {
    resetBuffer();
    terminalEl?.focus();
  }

  function ensureRow(buf: string[], row: number) {
    while (buf.length <= row) {
      buf.push('');
    }
  }

  function writeCharAt(line: string, col: number, ch: string): string {
    if (col > line.length) {
      return line + ' '.repeat(col - line.length) + ch;
    }
    return line.slice(0, col) + ch + line.slice(col + 1);
  }

  function processChunk(chunk: string) {
    const data = pendingEscape + chunk;
    pendingEscape = '';

    const buf = [...lines];
    let row = cursorRow;
    let col = cursorCol;
    ensureRow(buf, row);

    let i = 0;
    while (i < data.length) {
      const ch = data[i];

      if (ch === '\x1b') {
        if (i + 1 >= data.length) {
          pendingEscape = data.slice(i);
          break;
        }
        const next = data[i + 1];

        if (next === '[') {
          let j = i + 2;
          while (j < data.length && data.charCodeAt(j) >= 0x20 && data.charCodeAt(j) <= 0x3f) {
            j++;
          }
          if (j >= data.length) {
            pendingEscape = data.slice(i);
            break;
          }
          const paramsRaw = data.slice(i + 2, j).replace(/^\?/, '');
          const cmd = data[j];
          const params = paramsRaw ? paramsRaw.split(';').map((n) => parseInt(n, 10) || 0) : [];

          switch (cmd) {
            case 'K': {
              const mode = params[0] || 0;
              const cur = buf[row] ?? '';
              if (mode === 0) {
                buf[row] = cur.slice(0, col);
              } else if (mode === 1) {
                buf[row] = ' '.repeat(Math.min(col + 1, cur.length)) + cur.slice(col + 1);
              } else if (mode === 2) {
                buf[row] = '';
              }
              break;
            }
            case 'J': {
              const mode = params[0] || 0;
              if (mode === 2 || mode === 3) {
                buf.length = 0;
                buf.push('');
                row = 0;
                col = 0;
              } else if (mode === 0) {
                buf[row] = (buf[row] ?? '').slice(0, col);
                buf.length = row + 1;
              }
              break;
            }
            case 'H':
            case 'f': {
              const viewportTop = Math.max(0, buf.length - 24);
              const targetRow = Math.max(1, params[0] || 1) - 1;
              const targetCol = Math.max(1, params[1] || 1) - 1;
              row = viewportTop + targetRow;
              col = targetCol;
              ensureRow(buf, row);
              break;
            }
            case 'A':
              row = Math.max(0, row - Math.max(1, params[0] || 1));
              ensureRow(buf, row);
              break;
            case 'B':
              row = row + Math.max(1, params[0] || 1);
              ensureRow(buf, row);
              break;
            case 'C':
              col = col + Math.max(1, params[0] || 1);
              break;
            case 'D':
              col = Math.max(0, col - Math.max(1, params[0] || 1));
              break;
            case 'G':
              col = Math.max(0, (params[0] || 1) - 1);
              break;
            default:
              break;
          }
          i = j + 1;
          continue;
        }

        if (next === ']') {
          let j = i + 2;
          let closed = false;
          while (j < data.length) {
            if (data[j] === '\x07') {
              j += 1;
              closed = true;
              break;
            }
            if (data[j] === '\x1b' && j + 1 < data.length && data[j + 1] === '\\') {
              j += 2;
              closed = true;
              break;
            }
            j++;
          }
          if (!closed) {
            pendingEscape = data.slice(i);
            break;
          }
          i = j;
          continue;
        }

        if (next === '(' || next === ')' || next === '*' || next === '+') {
          if (i + 2 >= data.length) {
            pendingEscape = data.slice(i);
            break;
          }
          i += 3;
          continue;
        }

        if (next === 'c') {
          buf.length = 0;
          buf.push('');
          row = 0;
          col = 0;
        }
        i += 2;
        continue;
      }

      if (ch === '\r') {
        col = 0;
      } else if (ch === '\n') {
        row += 1;
        ensureRow(buf, row);
      } else if (ch === '\b' || ch === '\x08') {
        col = Math.max(0, col - 1);
      } else if (ch === '\t') {
        const nextStop = (Math.floor(col / 8) + 1) * 8;
        while (col < nextStop) {
          buf[row] = writeCharAt(buf[row] ?? '', col, ' ');
          col++;
        }
      } else if (data.charCodeAt(i) >= 0x20 && ch !== '\x7f') {
        buf[row] = writeCharAt(buf[row] ?? '', col, ch);
        col++;
      }

      i++;
    }

    if (buf.length > MAX_LINES) {
      const overflow = buf.length - MAX_LINES;
      buf.splice(0, overflow);
      row = Math.max(0, row - overflow);
    }

    const el = terminalEl;
    const stickToBottom = !el || el.scrollHeight - el.scrollTop - el.clientHeight < 48;

    lines = buf;
    cursorRow = row;
    cursorCol = col;

    if (stickToBottom) {
      void tick().then(() => {
        if (terminalEl) {
          terminalEl.scrollTop = terminalEl.scrollHeight;
        }
      });
    }
  }

  function sendRaw(text: string) {
    if (!ws || ws.readyState !== WebSocket.OPEN) return;
    ws.send(encoder.encode(text));
  }

  function cleanupSocket() {
    if (ws) {
      ws.onopen = null;
      ws.onmessage = null;
      ws.onerror = null;
      ws.onclose = null;
      try {
        ws.close();
      } catch {
        // Ignore close errors.
      }
      ws = null;
    }
    connectedKey = '';
  }

  function disconnect() {
    cleanupSocket();
    connState = 'disconnected';
    statusMessage = 'Serial console disconnected';
  }

  function connect(force = false) {
    if (!mounted) return;

    const key = `${namespace}/${name}`;
    if (!running) {
      cleanupSocket();
      connState = 'idle';
      statusMessage = 'Instance is stopped';
      return;
    }

    if (!force && connectedKey === key && ws) {
      return;
    }

    cleanupSocket();
    if (force) {
      pendingEscape = '';
    }
    connectedKey = key;
    connState = 'connecting';
    statusMessage = 'Attaching to ttyS0...';

    let socket: WebSocket;
    try {
      socket = new WebSocket(buildConsoleUrl(namespace, name));
      socket.binaryType = 'arraybuffer';
    } catch (err) {
      connectedKey = '';
      connState = 'error';
      statusMessage = err instanceof Error ? err.message : String(err);
      return;
    }

    ws = socket;

    socket.onopen = () => {
      if (ws !== socket) return;
      connState = 'connected';
      statusMessage = 'Attached to ttyS0';
      terminalEl?.focus();
    };

    socket.onmessage = (ev: MessageEvent) => {
      if (ws !== socket) return;
      if (ev.data instanceof ArrayBuffer) {
        const text = decoder.decode(ev.data, { stream: true });
        if (text) processChunk(text);
      } else if (typeof ev.data === 'string') {
        processChunk(ev.data);
      }
    };

    socket.onerror = () => {
      if (ws !== socket) return;
      connState = 'error';
      statusMessage = 'Serial console connection error';
    };

    socket.onclose = (ev: CloseEvent) => {
      if (ws === socket) {
        ws = null;
        connectedKey = '';
      }
      if (ev.wasClean && connState !== 'error') {
        connState = 'disconnected';
        statusMessage = 'Serial console disconnected';
      } else {
        connState = 'error';
        statusMessage = 'Serial console connection closed';
      }
    };
  }

  function handleKeydown(e: KeyboardEvent) {
    if (connState !== 'connected') return;

    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'c') {
      const sel = window.getSelection();
      if (sel && sel.toString().length > 0) {
        return;
      }
    }
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'v') {
      return;
    }
    if (e.metaKey || e.altKey) {
      return;
    }

    if (e.ctrlKey) {
      const upper = e.key.toUpperCase();
      if (upper.length === 1 && upper >= 'A' && upper <= 'Z') {
        e.preventDefault();
        sendRaw(String.fromCharCode(upper.charCodeAt(0) - 64));
        return;
      }
      if (e.key === '[' || e.key === ']') {
        e.preventDefault();
        sendRaw(e.key === '[' ? '\x1b' : '\x1d');
        return;
      }
      return;
    }

    switch (e.key) {
      case 'Enter':
        e.preventDefault();
        sendRaw('\r');
        return;
      case 'Backspace':
        e.preventDefault();
        sendRaw('\x7f');
        return;
      case 'Tab':
        e.preventDefault();
        sendRaw('\t');
        return;
      case 'Escape':
        e.preventDefault();
        sendRaw('\x1b');
        return;
      case 'ArrowUp':
        e.preventDefault();
        sendRaw('\x1b[A');
        return;
      case 'ArrowDown':
        e.preventDefault();
        sendRaw('\x1b[B');
        return;
      case 'ArrowRight':
        e.preventDefault();
        sendRaw('\x1b[C');
        return;
      case 'ArrowLeft':
        e.preventDefault();
        sendRaw('\x1b[D');
        return;
      case 'Home':
        e.preventDefault();
        sendRaw('\x1b[H');
        return;
      case 'End':
        e.preventDefault();
        sendRaw('\x1b[F');
        return;
      case 'Delete':
        e.preventDefault();
        sendRaw('\x1b[3~');
        return;
      case 'PageUp':
        e.preventDefault();
        sendRaw('\x1b[5~');
        return;
      case 'PageDown':
        e.preventDefault();
        sendRaw('\x1b[6~');
        return;
      default:
        if (e.key.length === 1) {
          e.preventDefault();
          sendRaw(e.key);
        }
    }
  }

  function handlePaste(e: ClipboardEvent) {
    if (connState !== 'connected') return;
    const pasted = e.clipboardData?.getData('text');
    if (pasted) {
      e.preventDefault();
      sendRaw(pasted.replace(/\r?\n/g, '\r'));
    }
  }

  async function copyTranscript() {
    try {
      const text = lines.join('\n');
      if (navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(text);
      }
      copied = true;
      setTimeout(() => {
        copied = false;
      }, 1500);
    } catch {
      // Ignore clipboard error.
    }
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
      cleanupSocket();
    };
  });

  $effect(() => {
    const key = `${namespace}/${name}`;
    const isRunning = running;
    if (!mounted) return;
    if (!isRunning) {
      if (ws || connState !== 'idle') {
        connect(false);
      }
    } else if (connectedKey !== key && connState !== 'disconnected' && connState !== 'error') {
      resetBuffer();
      connect(false);
    }
  });

  let hasOutput = $derived(lines.length > 1 || (lines[0]?.length ?? 0) > 0);
</script>

<div class="serial-shell" bind:this={containerEl}>
  <div class="serial-bar">
    <div class="serial-left">
      <span class={`conn-pill ${connState}`}>
        <span class="conn-dot"></span>
        <span>{statusMessage || 'Disconnected'}</span>
      </span>
      <span class="serial-target mono">{namespace}/{name} · ttyS0</span>
    </div>

    <div class="serial-controls">
      <button
        type="button"
        class="btn-sm"
        disabled={connState !== 'connected'}
        onclick={() => {
          sendRaw('\r');
          terminalEl?.focus();
        }}
        title="Send Enter key to wake serial login prompt"
      >
        Wake (Enter)
      </button>
      <button
        type="button"
        class="btn-sm"
        disabled={connState !== 'connected'}
        onclick={() => {
          sendRaw('\x03');
          terminalEl?.focus();
        }}
        title="Send Ctrl+C interrupt"
      >
        Ctrl+C
      </button>
      <button
        type="button"
        class="btn-sm"
        disabled={!hasOutput}
        onclick={copyTranscript}
        title="Copy console output"
      >
        {copied ? 'Copied!' : 'Copy Log'}
      </button>
      <button
        type="button"
        class="btn-sm"
        onclick={clearTerminal}
        title="Clear terminal buffer"
      >
        Clear
      </button>
      <button
        type="button"
        class="btn-sm"
        disabled={!running}
        onclick={() => connect(true)}
        title="Reconnect serial console"
      >
        Reconnect
      </button>
      {#if connState === 'connected'}
        <button
          type="button"
          class="btn-sm"
          onclick={disconnect}
          title="Disconnect serial console"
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

  <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
  <div
    class="serial-screen mono"
    bind:this={terminalEl}
    tabindex="0"
    role="application"
    aria-label={`Serial console for ${namespace}/${name}`}
    onkeydown={handleKeydown}
    onpaste={handlePaste}
  >
    {#if !running}
      <div class="serial-empty">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <polyline points="4 17 10 11 4 5" />
          <line x1="12" y1="19" x2="20" y2="19" />
        </svg>
        <p>Virtual machine is stopped. Start the instance to connect to serial port ttyS0.</p>
        {#if canStart && onRequestStart}
          <button type="button" class="btn-primary" onclick={onRequestStart}>
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <polygon points="6 4 20 12 6 20 6 4" />
            </svg>
            <span>Start VM</span>
          </button>
        {/if}
      </div>
    {:else}
      <pre class="serial-output">{#each lines as line, idx}{#if idx === cursorRow}{line.slice(0, cursorCol)}<span class="cursor-block">{line[cursorCol] || ' '}</span>{line.slice(cursorCol + 1)}{:else}{line}{/if}{'\n'}{/each}</pre>
      {#if connState === 'connected' && !hasOutput}
        <div class="serial-hint">Connected to ttyS0 — press Enter or click "Wake (Enter)" if the login prompt is idle.</div>
      {/if}
    {/if}
  </div>
</div>

<style>
  .serial-shell {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    box-shadow: var(--shadow-sm);
    overflow: hidden;
    display: flex;
    flex-direction: column;
  }

  .serial-bar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    padding: 9px 14px;
    border-bottom: 1px solid var(--border);
    background: var(--surface-subtle);
    flex-wrap: wrap;
  }

  .serial-left {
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

  .serial-target {
    color: var(--muted);
    font-size: 11.5px;
  }

  .serial-controls {
    display: flex;
    gap: 6px;
    align-items: center;
    flex-wrap: wrap;
  }

  .serial-screen {
    width: 100%;
    min-height: 540px;
    height: 66vh;
    background: var(--terminal-bg);
    color: var(--terminal-fg);
    padding: 16px 18px;
    overflow-y: auto;
    overflow-x: auto;
    position: relative;
    outline: none;
    cursor: text;
  }

  .serial-screen:focus-visible {
    box-shadow: inset 0 0 0 2px var(--blue);
  }

  .serial-output {
    margin: 0;
    font-family: inherit;
    font-size: 13px;
    line-height: 1.48;
    white-space: pre-wrap;
    word-break: break-all;
  }

  .cursor-block {
    background: var(--green);
    color: var(--terminal-bg);
  }

  .serial-empty {
    height: 100%;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 12px;
    padding: 24px;
    text-align: center;
    color: var(--muted);
    font-family: Inter, -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif;
  }

  .serial-empty > svg {
    width: 34px;
    height: 34px;
    opacity: 0.65;
  }

  .serial-empty p {
    margin: 0;
    max-width: 380px;
    font-size: 13.5px;
  }

  .serial-hint {
    color: var(--muted);
    font-size: 12px;
    margin-top: 8px;
  }
</style>
