<script lang="ts">
  import type { Snippet } from 'svelte';

  interface Props {
    title: string;
    subtitle?: string;
    titleId?: string;
    size?: 'sm' | 'md' | 'lg';
    busy?: boolean;
    onClose: () => void;
    children: Snippet;
    footer?: Snippet;
  }

  let {
    title,
    subtitle = '',
    titleId = `modal-title-${Math.random().toString(36).slice(2, 8)}`,
    size = 'md',
    busy = false,
    onClose,
    children,
    footer,
  }: Props = $props();

  function handleKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape' && !busy) {
      e.stopPropagation();
      onClose();
    }
  }

  function handleBackdropClick(e: MouseEvent) {
    if (e.target === e.currentTarget && !busy) {
      onClose();
    }
  }
</script>

<svelte:window onkeydown={handleKeydown} />

<div class="modal-backdrop" role="presentation" onclick={handleBackdropClick}>
  <div
    class={`modal-dialog size-${size}`}
    role="dialog"
    aria-modal="true"
    aria-labelledby={titleId}
  >
    <div class="modal-header">
      <div class="modal-heading">
        <h2 id={titleId}>{title}</h2>
        {#if subtitle}
          <p class="modal-subtitle">{subtitle}</p>
        {/if}
      </div>
      <button
        type="button"
        class="icon-btn subtle"
        disabled={busy}
        onclick={onClose}
        aria-label="Close dialog"
        title="Close (Esc)"
      >
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <line x1="18" y1="6" x2="6" y2="18" />
          <line x1="6" y1="6" x2="18" y2="18" />
        </svg>
      </button>
    </div>

    <div class="modal-body">
      {@render children()}
    </div>

    {#if footer}
      <div class="modal-footer">
        {@render footer()}
      </div>
    {/if}
  </div>
</div>

<style>
  .modal-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(5, 7, 12, 0.64);
    backdrop-filter: blur(4px);
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 18px;
    z-index: 80;
    animation: fade-in 0.12s ease-out;
  }

  .modal-dialog {
    width: 100%;
    max-height: calc(100vh - 36px);
    display: flex;
    flex-direction: column;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-lg);
    overflow: hidden;
    animation: pop-in 0.14s cubic-bezier(0.16, 1, 0.3, 1);
  }

  .modal-dialog.size-sm {
    max-width: 420px;
  }

  .modal-dialog.size-md {
    max-width: 540px;
  }

  .modal-dialog.size-lg {
    max-width: 640px;
  }

  .modal-header {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
    padding: 16px 20px;
    border-bottom: 1px solid var(--border);
    background: var(--surface-subtle);
  }

  .modal-heading h2 {
    margin: 0;
    font-size: 15.5px;
    font-weight: 600;
    letter-spacing: -0.01em;
    color: var(--text);
  }

  .modal-subtitle {
    margin: 3px 0 0;
    font-size: 12.5px;
    color: var(--muted);
  }

  .modal-body {
    padding: 18px 20px;
    overflow-y: auto;
    overscroll-behavior: contain;
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .modal-footer {
    display: flex;
    justify-content: flex-end;
    align-items: center;
    gap: 8px;
    padding: 14px 20px;
    border-top: 1px solid var(--border);
    background: var(--surface-subtle);
  }

  @keyframes fade-in {
    from {
      opacity: 0;
    }
    to {
      opacity: 1;
    }
  }

  @keyframes pop-in {
    from {
      opacity: 0;
      transform: translateY(6px) scale(0.985);
    }
    to {
      opacity: 1;
      transform: translateY(0) scale(1);
    }
  }
</style>
