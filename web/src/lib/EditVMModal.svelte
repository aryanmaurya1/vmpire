<script lang="ts">
  import { onMount } from 'svelte';
  import {
    fetchVMDetail,
    UnauthorizedError,
    updateVM,
    type VM,
    type VMDetail,
    type VMUpdate,
  } from './api';
  import Modal from './Modal.svelte';

  interface Props {
    vm: VM;
    initialDetail?: VMDetail | null;
    onClose: () => void;
    onSaved: (updated: VMDetail) => void;
    onUnauthorized: () => void;
  }

  let { vm, initialDetail = null, onClose, onSaved, onUnauthorized }: Props = $props();

  const RUN_STRATEGIES = ['Always', 'RerunOnFailure', 'Manual', 'Halted', 'Once'];

  let loading = $state(false);
  let saving = $state(false);
  let error = $state('');
  let instancetype = $state('');
  let defaultUsername = $state('');
  let defaultPassword = $state('');

  let runStrategy = $state('Always');
  let cpu = $state('');
  let memory = $state('');
  let hostname = $state('');
  let labels = $state<{ key: string; value: string }[]>([]);

  function populateFromDetail(detail: VMDetail) {
    instancetype = detail.instancetype || '';
    defaultUsername = detail.defaultUsername || '';
    defaultPassword = detail.defaultPassword || '';
    runStrategy = detail.runStrategy || 'Always';
    cpu = detail.cpuCores ? String(detail.cpuCores) : '';
    memory = detail.memoryGuest || detail.memory || '';
    hostname = detail.hostname || '';
    labels = Object.entries(detail.labels ?? {})
      .sort(([a], [b]) => a.localeCompare(b))
      .map(([key, value]) => ({ key, value }));
  }

  function addLabel() {
    labels = [...labels, { key: '', value: '' }];
  }

  function removeLabel(index: number) {
    labels = labels.filter((_, i) => i !== index);
  }

  async function handleSubmit(event: SubmitEvent) {
    event.preventDefault();
    error = '';

    const payload: VMUpdate = {
      runStrategy,
      hostname,
      labels: {},
    };

    if (!instancetype) {
      if (cpu.trim() !== '') {
        const parsedCPU = Number(cpu.trim());
        if (!Number.isInteger(parsedCPU) || parsedCPU < 1 || parsedCPU > 256) {
          error = 'vCPUs must be a whole number between 1 and 256.';
          return;
        }
        payload.cpu = parsedCPU;
      }
      if (memory.trim() !== '') {
        payload.memory = memory.trim();
      }
    }

    const labelMap: Record<string, string> = {};
    for (const row of labels) {
      const k = row.key.trim();
      if (!k) continue;
      labelMap[k] = row.value.trim();
    }
    payload.labels = labelMap;

    saving = true;
    try {
      const updated = await updateVM(vm.namespace, vm.name, payload);
      onSaved(updated);
    } catch (err) {
      if (err instanceof UnauthorizedError) {
        onUnauthorized();
        return;
      }
      error = err instanceof Error ? err.message : String(err);
    } finally {
      saving = false;
    }
  }

  onMount(() => {
    if (
      initialDetail &&
      initialDetail.namespace === vm.namespace &&
      initialDetail.name === vm.name
    ) {
      populateFromDetail(initialDetail);
      return;
    }

    loading = true;
    (async () => {
      try {
        const detail = await fetchVMDetail(vm.namespace, vm.name);
        populateFromDetail(detail);
      } catch (err) {
        if (err instanceof UnauthorizedError) {
          onUnauthorized();
          return;
        }
        error = err instanceof Error ? err.message : String(err);
      } finally {
        loading = false;
      }
    })();
  });
</script>

<Modal
  title="Edit Virtual Machine"
  subtitle={`${vm.namespace}/${vm.name}`}
  titleId="edit-vm-title"
  size="md"
  busy={saving}
  {onClose}
>
  {#if loading}
    <div class="edit-loading">Loading instance configuration...</div>
  {:else}
    <form id="edit-vm-form" class="edit-form" onsubmit={handleSubmit}>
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
          <span>Changes to CPU, memory, or hostname take effect after a restart.</span>
        </div>
      {/if}

      {#if instancetype}
        <div class="alert-banner info">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <circle cx="12" cy="12" r="10" />
            <line x1="12" y1="16" x2="12" y2="12" />
            <line x1="12" y1="8" x2="12.01" y2="8" />
          </svg>
          <span>CPU and memory are controlled by instance type <strong class="mono">{instancetype}</strong>.</span>
        </div>
      {/if}

      {#if defaultUsername || defaultPassword}
        <div class="cred-row">
          <span class="cred-label">Default Login</span>
          <span class="mono">{[defaultUsername, defaultPassword].filter(Boolean).join(' / ')}</span>
        </div>
      {/if}

      <div class="field-grid">
        <label class="field">
          <span class="field-label">Run Strategy</span>
          <select bind:value={runStrategy} disabled={saving}>
            {#each RUN_STRATEGIES as strategy}
              <option value={strategy}>{strategy}</option>
            {/each}
          </select>
        </label>

        <label class="field">
          <span class="field-label">Guest Hostname</span>
          <input
            bind:value={hostname}
            type="text"
            class="mono"
            placeholder="Optional guest hostname"
            disabled={saving}
          />
        </label>

        <label class="field">
          <span class="field-label">vCPUs</span>
          <input
            bind:value={cpu}
            type="number"
            min="1"
            max="256"
            placeholder="e.g. 2"
            disabled={saving || Boolean(instancetype)}
          />
        </label>

        <label class="field">
          <span class="field-label">Memory</span>
          <input
            bind:value={memory}
            type="text"
            class="mono"
            placeholder="e.g. 2Gi, 512Mi"
            disabled={saving || Boolean(instancetype)}
          />
        </label>
      </div>

      <div class="labels-box">
        <div class="labels-head">
          <span class="field-label">Metadata Labels</span>
          <button type="button" class="btn-sm" onclick={addLabel} disabled={saving}>
            + Add label
          </button>
        </div>

        {#if labels.length === 0}
          <div class="labels-empty">No labels configured</div>
        {:else}
          <div class="labels-list">
            {#each labels as row, i}
              <div class="label-row">
                <input
                  bind:value={row.key}
                  type="text"
                  placeholder="key"
                  class="mono"
                  disabled={saving}
                />
                <input
                  bind:value={row.value}
                  type="text"
                  placeholder="value"
                  class="mono"
                  disabled={saving}
                />
                <button
                  type="button"
                  class="icon-btn sm danger"
                  onclick={() => removeLabel(i)}
                  disabled={saving}
                  aria-label="Remove label"
                  title="Remove label"
                >
                  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                    <line x1="18" y1="6" x2="6" y2="18" />
                    <line x1="6" y1="6" x2="18" y2="18" />
                  </svg>
                </button>
              </div>
            {/each}
          </div>
        {/if}
      </div>
    </form>
  {/if}

  {#snippet footer()}
    <button type="button" onclick={onClose} disabled={saving}>Cancel</button>
    <button type="submit" form="edit-vm-form" class="btn-primary" disabled={saving || loading}>
      {saving ? 'Saving...' : 'Save Changes'}
    </button>
  {/snippet}
</Modal>

<style>
  .edit-loading {
    color: var(--muted);
    padding: 28px 0;
    text-align: center;
  }

  .edit-form {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .cred-row {
    background: var(--surface-subtle);
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    padding: 8px 11px;
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
    font-size: 12.5px;
  }

  .cred-label {
    color: var(--muted);
  }

  .labels-box {
    display: flex;
    flex-direction: column;
    gap: 9px;
    border-top: 1px solid var(--border);
    padding-top: 12px;
  }

  .labels-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
  }

  .labels-empty {
    color: var(--muted);
    font-size: 12px;
  }

  .labels-list {
    display: flex;
    flex-direction: column;
    gap: 7px;
  }

  .label-row {
    display: grid;
    grid-template-columns: 1fr 1fr auto;
    gap: 8px;
    align-items: center;
  }
</style>
