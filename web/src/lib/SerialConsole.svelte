<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { copyToClipboard } from './clipboard';

  interface Props {
    namespace: string;
    name: string;
    running: boolean;
  }

  let { namespace, name, running }: Props = $props();

  const MAX_LINES = 2000;

  let containerEl = $state<HTMLDivElement | null>(null);
  let terminalEl = $state<HTMLDivElement | null>(null);
  let ws: WebSocket | null = null;
  let connState = $state<'idle' | 'connecting' | 'connected' | 'disconnected' | 'error'>('idle');
  let statusMessage = $state('');
  let copied = $state(false);
  let copyTimer: ReturnType<typeof setTimeout> | null = null;
  let mounted = false;
  let connectedKey = '';

  // Terminal line & cursor model supporting carriage returns, backspaces, and common ANSI CSI sequences.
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

        // CSI sequence: ESC [ ... finalByte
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
              // Erase in line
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
              // Erase in display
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
              // Cursor position (1-based relative to visible viewport bottom)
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
              // Ignore SGR ('m'), mode toggles ('h'/'l'), etc.
              break;
          }
          i = j + 1;
          continue;
        }

        // OSC sequence: ESC ] ... (BEL or ESC \)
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

        // Charset designation: ESC ( X or ESC ) X
        if (next === '(' || next === ')' || next === '*' || next === '+') {
          if (i + 2 >= data.length) {
            pendingEscape = data.slice(i);
            break;
          }
          i += 3;
          continue;
        }

        if (next === 'c') {
          // Full terminal reset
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
    const stickToBottom =
      !el || el.scrollHeight - el.scrollTop - el.clientHeight < 48;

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
      statusMessage = 'VM is not running. Start the VM to connect to the serial console.';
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
    statusMessage = 'Connecting to serial console...';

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
      statusMessage = 'Connected (press Enter to wake login prompt)';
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

    // Allow browser copy shortcut when text is selected.
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'c') {
      const sel = window.getSelection();
      if (sel && sel.toString().length > 0) {
        return;
      }
    }
    // Allow browser paste shortcut to trigger onpaste handler.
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
    const text = lines.join('\n');
    if (await copyToClipboard(text)) {
      copied = true;
      if (copyTimer) clearTimeout(copyTimer);
      copyTimer = setTimeout(() => {
        copied = false;
        copyTimer = null;
      }, 1500);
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
      if (copyTimer) {
        clearTimeout(copyTimer);
        copyTimer = null;
      }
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

<div class="serial-wrap" bind:this={containerEl}>
  <div class="serial-toolbar">
    <div class="serial-status">
      <span class={`status-dot ${connState}`}></span>
      <span>{statusMessage || 'Disconnected'}</span>
    </div>
    <div class="serial-controls">
      <button
        type="button"
        disabled={connState !== 'connected'}
        onclick={() => {
          sendRaw('\r');
          terminalEl?.focus();
        }}
        title="Send Enter key to wake serial prompt"
      >
        Send Enter
      </button>
      <button
        type="button"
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
        disabled={!hasOutput}
        onclick={copyTranscript}
        title="Copy console output"
      >
        {copied ? 'Copied!' : 'Copy'}
      </button>
      <button
        type="button"
        onclick={clearTerminal}
        title="Clear terminal output"
      >
        Clear
      </button>
      <button
        type="button"
        disabled={!running}
        onclick={() => connect(true)}
        title="Reconnect serial console"
      >
        Reconnect
      </button>
      {#if connState === 'connected'}
        <button
          type="button"
          onclick={disconnect}
          title="Disconnect serial console"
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
      <div class="serial-placeholder">VM is stopped. Start the VM to open the serial console.</div>
    {:else}
      <pre class="serial-output">{#each lines as line, idx}{#if idx === cursorRow}{line.slice(0, cursorCol)}<span class="cursor-block">{line[cursorCol] || ' '}</span>{line.slice(cursorCol + 1)}{:else}{line}{/if}{'\n'}{/each}</pre>
      {#if connState === 'connected' && !hasOutput}
        <div class="serial-hint">Connected to ttyS0 — press Enter or click "Send Enter" if the prompt is idle.</div>
      {/if}
    {/if}
  </div>
</div>

<style>
  .serial-wrap {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 8px;
    overflow: hidden;
    display: flex;
    flex-direction: column;
  }
  .serial-toolbar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    padding: 10px 14px;
    border-bottom: 1px solid var(--border);
    flex-wrap: wrap;
  }
  .serial-status {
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
  .serial-controls {
    display: flex;
    gap: 8px;
    align-items: center;
    flex-wrap: wrap;
  }
  .serial-controls button:disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }
  .serial-controls svg {
    width: 14px;
    height: 14px;
    display: block;
  }
  .serial-screen {
    width: 100%;
    min-height: 540px;
    height: 65vh;
    background: #000;
    color: #e6e8ef;
    padding: 14px 16px;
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
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: 13px;
    line-height: 1.45;
    white-space: pre-wrap;
    word-break: break-all;
  }
  .cursor-block {
    background: var(--green);
    color: #000;
  }
  .serial-placeholder {
    color: var(--muted);
    font-size: 14px;
    padding: 24px;
    text-align: center;
    height: 100%;
    display: flex;
    align-items: center;
    justify-content: center;
  }
  .serial-hint {
    color: var(--muted);
    font-size: 12px;
    margin-top: 8px;
  }
</style>
