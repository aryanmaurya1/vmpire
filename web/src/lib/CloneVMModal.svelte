<script lang="ts">
  import { onMount } from 'svelte';
  import {
    cloneVM,
    fetchStorageClasses,
    fetchVMDetail,
    UnauthorizedError,
    type StorageClassInfo,
    type VM,
    type VMDisk,
  } from './api';

  interface Props {
    vm: VM;
    onClose: () => void;
    onCloned: (created: VM) => void;
    onUnauthorized: () => void;
  }

  let { vm, onClose, onCloned, onUnauthorized }: Props = $props();

  let name = $state('');
  let namespace = $state('');
  let runStrategy = $state('Always');
  let storageClass = $state('');
  let availableStorageClasses = $state<StorageClassInfo[]>([]);
  let storageClassesLoading = $state(false);
  let sourceDisks = $state<VMDisk[]>([]);
  let detailLoading = $state(false);
  let cloning = $state(false);
  let error = $state('');

  onMount(() => {
    name = `${vm.name}-clone`.slice(0, 63).replace(/-+$/, '');
    namespace = vm.namespace;
    runStrategy = vm.status.toLowerCase() === 'stopped' ? 'Halted' : 'Always';

    detailLoading = true;
    (async () => {
      try {
        const detail = await fetchVMDetail(vm.namespace, vm.name);
        sourceDisks = (detail.disks ?? []).filter((d) => Boolean(d.claimName));
        if (detail.runStrategy) {
          runStrategy = detail.runStrategy;
        }
      } catch (err) {
        if (err instanceof UnauthorizedError) {
          onUnauthorized();
        }
      } finally {
        detailLoading = false;
      }
    })();

    storageClassesLoading = true;
    (async () => {
      try {
        availableStorageClasses = await fetchStorageClasses();
      } catch (err) {
        if (err instanceof UnauthorizedError) {
          onUnauthorized();
        }
      } finally {
        storageClassesLoading = false;
      }
    })();
  });

  let effectiveName = $derived(name.trim() || '<clone-name>');
  let effectiveNamespace = $derived(namespace.trim() || vm.namespace);

  async function handleSubmit(event: SubmitEvent) {
    event.preventDefault();
    error = '';

    const trimmedName = name.trim();
    const trimmedNs = namespace.trim() || vm.namespace;
    if (!trimmedName) {
      error = 'Clone VM name is required.';
      return;
    }
    if (!/^[a-z0-9]([a-z0-9-]*[a-z0-9])?$/.test(trimmedName) || trimmedName.length > 63) {
      error = 'VM name must consist of lowercase alphanumeric characters or "-", up to 63 characters.';
      return;
    }
    if (trimmedNs === vm.namespace && trimmedName === vm.name) {
      error = 'Clone VM name must differ from the source VM.';
      return;
    }

    cloning = true;
    try {
      const created = await cloneVM(vm.namespace, vm.name, {
        name: trimmedName,
        namespace: trimmedNs,
        runStrategy,
        storageClass: storageClass.trim() || undefined,
      });
      onCloned(created);
    } catch (err) {
      if (err instanceof UnauthorizedError) {
        onUnauthorized();
        return;
      }
      error = err instanceof Error ? err.message : String(err);
    } finally {
      cloning = false;
    }
  }
</script>

<svelte:window
  onkeydown={(e) => {
    if (e.key === 'Escape' && !cloning) {
      onClose();
    }
  }}
/>

<div
  class="modal-backdrop"
  role="presentation"
  onclick={(e) => {
    if (e.target === e.currentTarget && !cloning) onClose();
  }}
>
  <div class="modal clone-modal" role="dialog" aria-modal="true" aria-labelledby="clone-vm-title">
    <div class="clone-header">
      <div>
        <h2 id="clone-vm-title">Clone Virtual Machine</h2>
        <div class="clone-sub">
          Source: <span class="mono">{vm.namespace}/{vm.name}</span>
        </div>
      </div>
      <button
        type="button"
        class="icon-btn"
        disabled={cloning}
        onclick={onClose}
        aria-label="Close clone dialog"
        title="Close"
      >
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <line x1="18" y1="6" x2="6" y2="18" />
          <line x1="6" y1="6" x2="18" y2="18" />
        </svg>
      </button>
    </div>

    <form class="clone-form" onsubmit={handleSubmit}>
      {#if error}
        <div class="clone-error">{error}</div>
      {/if}

      {#if vm.status.toLowerCase() === 'running'}
        <div class="clone-warn">
          Source VM is currently running. For filesystem-consistent disk clones, shutting down the source VM first is recommended.
        </div>
      {/if}

      <div class="field-grid">
        <label>
          <span>New VM Name</span>
          <input
            bind:value={name}
            type="text"
            class="mono"
            required
            disabled={cloning}
          />
        </label>

        <label>
          <span>Target Namespace</span>
          <input
            bind:value={namespace}
            type="text"
            class="mono"
            required
            disabled={cloning}
          />
        </label>

        <label>
          <span>Run Strategy</span>
          <select bind:value={runStrategy} disabled={cloning}>
            <option value="Always">Always (Start immediately)</option>
            <option value="Halted">Halted (Keep stopped)</option>
            <option value="RerunOnFailure">RerunOnFailure</option>
            <option value="Manual">Manual</option>
          </select>
        </label>

        <label>
          <span>Disk StorageClass</span>
          <select bind:value={storageClass} disabled={cloning || storageClassesLoading}>
            {#if storageClassesLoading}
              <option value="">Loading storage classes...</option>
            {:else}
              <option value="">Same as source disk</option>
              {#each availableStorageClasses as sc}
                <option value={sc.name}>{sc.name}{sc.isDefault ? ' (default)' : ''}</option>
              {/each}
            {/if}
          </select>
        </label>
      </div>

      <div class="clone-summary">
        <div class="summary-head">
          <span>Cloned Resources</span>
          <span>{1 + sourceDisks.length} object{sourceDisks.length === 0 ? '' : 's'}</span>
        </div>

        <div class="summary-item">
          <div class="summary-top">
            <span class="summary-kind">VirtualMachine</span>
            <span class="mono">{effectiveNamespace}/{effectiveName}</span>
          </div>
          <div class="summary-chips">
            {#if vm.cpu}<span class="chip mono">{vm.cpu}</span>{/if}
            {#if vm.memory}<span class="chip mono">{vm.memory}</span>{/if}
            <span class="chip">RunStrategy: {runStrategy}</span>
            <span class="chip">Fresh MAC &amp; UUID</span>
          </div>
        </div>

        {#if detailLoading}
          <div class="summary-note">Inspecting source disks...</div>
        {:else if sourceDisks.length > 0}
          {#each sourceDisks as d}
            <div class="summary-item">
              <div class="summary-top">
                <span class="summary-kind">Cloned Disk ({d.name})</span>
                <span class="mono">{effectiveNamespace}/{effectiveName}-{d.name}</span>
              </div>
              <div class="summary-chips">
                <span class="chip mono">From {vm.namespace}/{d.claimName}</span>
                {#if d.size}<span class="chip mono">{d.size}</span>{/if}
                <span class="chip mono">{storageClass || d.storageClass || 'default'}</span>
              </div>
            </div>
          {/each}
        {:else}
          <div class="summary-note">No persistent volume claims attached (ephemeral/container disks copied directly).</div>
        {/if}
      </div>

      <div class="modal-actions">
        <button type="button" onclick={onClose} disabled={cloning}>Cancel</button>
        <button type="submit" class="btn-primary" disabled={cloning}>
          {cloning ? 'Cloning...' : 'Clone VM'}
        </button>
      </div>
    </form>
  </div>
</div>

<style>
  .modal-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(0, 0, 0, 0.55);
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 16px;
    z-index: 60;
  }
  .clone-modal {
    width: 100%;
    max-width: 520px;
    max-height: 90vh;
    overflow-y: auto;
    overscroll-behavior: contain;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 20px;
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .clone-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 12px;
  }
  .clone-header h2 {
    margin: 0;
    font-size: 16px;
    font-weight: 600;
  }
  .clone-sub {
    color: var(--muted);
    font-size: 12px;
    margin-top: 2px;
  }
  .clone-form {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .clone-error {
    color: var(--red);
    background: rgba(239, 68, 68, 0.12);
    border: 1px solid rgba(239, 68, 68, 0.3);
    border-radius: 6px;
    padding: 8px 10px;
    font-size: 12px;
  }
  .clone-warn {
    color: var(--amber);
    background: rgba(245, 158, 11, 0.12);
    border: 1px solid rgba(245, 158, 11, 0.3);
    border-radius: 6px;
    padding: 8px 10px;
    font-size: 12px;
  }
  .field-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(210px, 1fr));
    gap: 12px;
  }
  .field-grid label {
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: 12px;
    color: var(--muted);
  }
  .clone-summary {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 12px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .summary-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    font-size: 11px;
    color: var(--muted);
    text-transform: uppercase;
    letter-spacing: 0.4px;
    font-weight: 600;
  }
  .summary-item {
    background: var(--surface);
    border: 1px solid var(--border);
    border-left: 3px solid var(--blue);
    border-radius: 6px;
    padding: 8px 10px;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .summary-top {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .summary-kind {
    color: var(--blue);
    font-weight: 600;
    font-size: 12px;
  }
  .summary-chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .chip {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 999px;
    padding: 2px 8px;
    font-size: 11px;
    color: var(--muted);
  }
  .summary-note {
    font-size: 12px;
    color: var(--muted);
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
  .modal-actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 4px;
  }
  .btn-primary {
    background: var(--blue);
    border-color: var(--blue);
    color: #fff;
    font-weight: 500;
  }
  .btn-primary:disabled {
    opacity: 0.6;
    cursor: not-allowed;
  }
</style>
