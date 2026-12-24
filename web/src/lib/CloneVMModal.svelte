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
  import { isStoppedStatus } from './format';
  import Modal from './Modal.svelte';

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
    runStrategy = isStoppedStatus(vm.status) ? 'Halted' : 'Always';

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

<Modal
  title="Clone Virtual Machine"
  subtitle={`Source: ${vm.namespace}/${vm.name}`}
  titleId="clone-vm-title"
  size="md"
  busy={cloning}
  {onClose}
>
  <form id="clone-vm-form" class="clone-form" onsubmit={handleSubmit}>
    {#if error}
      <div class="alert-banner error" role="alert">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <circle cx="12" cy="12" r="10" />
          <line x1="12" y1="8" x2="12" y2="12" />
          <line x1="12" y1="16" x2="12.01" y2="16" />
        </svg>
        <span>{error}</span>
      </div>
    {/if}

    {#if vm.status.toLowerCase() === 'running'}
      <div class="alert-banner warn">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <circle cx="12" cy="12" r="10" />
          <line x1="12" y1="8" x2="12" y2="12" />
          <line x1="12" y1="16" x2="12.01" y2="16" />
        </svg>
        <span>
          Source VM is currently running. Shutting down the source instance first is recommended for filesystem-consistent disk clones.
        </span>
      </div>
    {/if}

    <div class="field-grid">
      <label class="field">
        <span class="field-label">New VM Name</span>
        <input
          bind:value={name}
          type="text"
          class="mono"
          required
          disabled={cloning}
        />
      </label>

      <label class="field">
        <span class="field-label">Target Namespace</span>
        <input
          bind:value={namespace}
          type="text"
          class="mono"
          required
          disabled={cloning}
        />
      </label>

      <label class="field">
        <span class="field-label">Run Strategy</span>
        <select bind:value={runStrategy} disabled={cloning}>
          <option value="Always">Always (Start immediately)</option>
          <option value="Halted">Halted (Keep stopped)</option>
          <option value="RerunOnFailure">RerunOnFailure</option>
          <option value="Manual">Manual</option>
        </select>
      </label>

      <label class="field">
        <span class="field-label">Target StorageClass</span>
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

    <div class="clone-blueprint">
      <div class="bp-head">
        <span>Cloned Blueprint</span>
        <span class="mono">{1 + sourceDisks.length} object{sourceDisks.length === 0 ? '' : 's'}</span>
      </div>

      <div class="bp-item">
        <div class="bp-top">
          <span class="bp-kind">Cloned Instance</span>
          <span class="mono">{effectiveNamespace}/{effectiveName}</span>
        </div>
        <div class="bp-chips">
          {#if vm.cpu}<span class="bp-chip mono">{vm.cpu}</span>{/if}
          {#if vm.memory}<span class="bp-chip mono">{vm.memory}</span>{/if}
          <span class="bp-chip">RunStrategy: {runStrategy}</span>
          <span class="bp-chip">Fresh MAC &amp; UUID</span>
        </div>
      </div>

      {#if detailLoading}
        <div class="bp-note">Inspecting source disks...</div>
      {:else if sourceDisks.length > 0}
        {#each sourceDisks as d}
          <div class="bp-item">
            <div class="bp-top">
              <span class="bp-kind">Cloned Volume ({d.name})</span>
              <span class="mono">{effectiveNamespace}/{effectiveName}-{d.name}</span>
            </div>
            <div class="bp-chips">
              <span class="bp-chip mono">From {vm.namespace}/{d.claimName}</span>
              {#if d.size}<span class="bp-chip mono">{d.size}</span>{/if}
              <span class="bp-chip mono">{storageClass || d.storageClass || 'default'}</span>
            </div>
          </div>
        {/each}
      {:else}
        <div class="bp-note">No persistent volume claims attached (ephemeral/container disks copied directly).</div>
      {/if}
    </div>
  </form>

  {#snippet footer()}
    <button type="button" onclick={onClose} disabled={cloning}>Cancel</button>
    <button type="submit" form="clone-vm-form" class="btn-primary" disabled={cloning}>
      {cloning ? 'Cloning...' : 'Clone VM'}
    </button>
  {/snippet}
</Modal>

<style>
  .clone-form {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .clone-blueprint {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    padding: 12px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .bp-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    font-size: 11px;
    color: var(--muted);
    text-transform: uppercase;
    letter-spacing: 0.05em;
    font-weight: 700;
  }

  .bp-item {
    background: var(--surface);
    border: 1px solid var(--border);
    border-left: 3px solid var(--blue);
    border-radius: var(--radius-sm);
    padding: 8px 10px;
    display: flex;
    flex-direction: column;
    gap: 5px;
  }

  .bp-top {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }

  .bp-kind {
    color: var(--blue);
    font-weight: 600;
    font-size: 11.5px;
  }

  .bp-chips {
    display: flex;
    flex-wrap: wrap;
    gap: 5px;
  }

  .bp-chip {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--radius-pill);
    padding: 1px 8px;
    font-size: 11px;
    color: var(--muted);
  }

  .bp-note {
    font-size: 12px;
    color: var(--muted);
  }
</style>
