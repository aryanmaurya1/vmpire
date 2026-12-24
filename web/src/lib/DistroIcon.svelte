<script lang="ts">
  interface Props {
    os: string;
  }

  let { os }: Props = $props();
  let kind = $derived.by(() => {
    const lower = (os || '').toLowerCase();
    if (lower.includes('alpine')) return 'alpine';
    if (lower.includes('debian')) return 'debian';
    if (lower.includes('ubuntu')) return 'ubuntu';
    if (lower.includes('alma')) return 'alma';
    if (lower.includes('rocky')) return 'rocky';
    if (lower.includes('fedora')) return 'fedora';
    return 'generic';
  });
</script>

<div class="distro-emblem" aria-hidden="true">
  {#if kind === 'alpine'}
    <svg viewBox="0 0 24 24" fill="none">
      <polygon points="12,2.6 21,7.9 21,16.1 12,21.4 3,16.1 3,7.9" fill="#0d597f" />
      <path d="M5.6 15.6l4-5.6 2.4 3.2 2.5-4.3 3.9 6.7H5.6z" fill="#ffffff" />
    </svg>
  {:else if kind === 'debian'}
    <svg viewBox="0 0 24 24" fill="none">
      <circle cx="12" cy="12" r="9.5" fill="#a80030" fill-opacity="0.16" />
      <path
        d="M12.7 14.2c-.8.4-1.8-.2-1.8-1.1 0-1.2 1.2-2 2.4-1.7 1.7.4 2.4 2.4 1.6 4-1.1 2.2-4.1 2.7-6.1 1.3-2.6-1.8-2.9-5.6-.7-8 2.6-2.9 7.5-2.6 9.7.6 1.5 2.2 1.4 5.2-.1 7.3"
        stroke="#d70a53"
        stroke-width="2"
        stroke-linecap="round"
      />
    </svg>
  {:else if kind === 'ubuntu'}
    <svg viewBox="0 0 24 24" fill="none">
      <circle cx="12" cy="12" r="9.5" fill="#e95420" />
      <circle cx="12" cy="12" r="4.2" stroke="#ffffff" stroke-width="1.9" />
      <circle cx="12" cy="5.8" r="1.45" fill="#ffffff" />
      <circle cx="6.7" cy="15.1" r="1.45" fill="#ffffff" />
      <circle cx="17.3" cy="15.1" r="1.45" fill="#ffffff" />
    </svg>
  {:else if kind === 'alma'}
    <svg viewBox="0 0 24 24" fill="none">
      <circle cx="12" cy="12" r="9.5" fill="#0f4266" fill-opacity="0.2" />
      <path d="M12 4.5l2.1 4.4-2.1 2.1-2.1-2.1L12 4.5z" fill="#ee3d4a" />
      <path d="M19.1 9.7l-3.6 3.3-2.8-.9.9-2.8 5.5.4z" fill="#ffcb05" />
      <path d="M16.4 18.1l-4.2-2.4-.2-2.9 2.6-1.4 1.8 6.7z" fill="#00a3e0" />
      <path d="M7.6 18.1l1.8-6.7 2.6 1.4-.2 2.9-4.2 2.4z" fill="#86be43" />
      <path d="M4.9 9.7l5.5-.4.9 2.8-2.8.9-3.6-3.3z" fill="#38bdf8" />
    </svg>
  {:else if kind === 'rocky'}
    <svg viewBox="0 0 24 24" fill="none">
      <circle cx="12" cy="12" r="9.5" fill="#10b981" />
      <path d="M6.8 16l4.3-6.1 3 3.8 2.8-3.3L19.1 16H6.8z" fill="#ffffff" />
    </svg>
  {:else if kind === 'fedora'}
    <svg viewBox="0 0 24 24" fill="none">
      <circle cx="12" cy="12" r="9.5" fill="#3c6eb4" />
      <path d="M10.5 16.5v-5.2a2.6 2.6 0 1 1 2.6 2.6H8.8" stroke="#ffffff" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" />
    </svg>
  {:else}
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
      <path d="M21 16V8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16z" />
      <polyline points="3.27 6.96 12 12.01 20.73 6.96" />
      <line x1="12" y1="22.08" x2="12" y2="12" />
    </svg>
  {/if}
</div>

<style>
  .distro-emblem {
    width: 36px;
    height: 36px;
    flex-shrink: 0;
    border-radius: var(--radius-md);
    background: var(--bg);
    border: 1px solid var(--border);
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 5px;
    color: var(--blue);
  }

  .distro-emblem svg {
    width: 100%;
    height: 100%;
    display: block;
  }
</style>
