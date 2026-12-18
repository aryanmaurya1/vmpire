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

<svelte:window
  onkeydown={(e) => {
    if (e.key === 'Escape' && !saving) {
      onClose();
    }
  }}
/>

<div
  class="modal-backdrop"
  role="presentation"
  onclick={(e) => {
    if (e.target === e.currentTarget && !saving) onClose();
  }}
>
  <div class="modal edit-modal" role="dialog" aria-modal="true" aria-labelledby="edit-vm-title">
    <div class="edit-header">
      <div>
        <h2 id="edit-vm-title">Edit VM</h2>
        <div class="edit-sub mono">{vm.namespace}/{vm.name}</div>
      </div>
      <button
        type="button"
        class="icon-btn"
        disabled={saving}
        onclick={onClose}
        aria-label="Close edit dialog"
        title="Close"
      >
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <line x1="18" y1="6" x2="6" y2="18" />
          <line x1="6" y1="6" x2="18" y2="18" />
        </svg>
      </button>
    </div>

    {#if loading}
      <div class="edit-loading">Loading VM configuration...</div>
    {:else}
      <form class="edit-form" onsubmit={handleSubmit}>
        {#if error}
          <div class="edit-error">{error}</div>
        {/if}

        {#if vm.status.toLowerCase() === 'running'}
          <div class="edit-note">
            Changes to CPU, memory, or hostname take effect after a restart.
          </div>
        {/if}

        {#if instancetype}
          <div class="edit-note">
            CPU and memory are managed by instance type <strong class="mono">{instancetype}</strong>.
          </div>
        {/if}

        {#if defaultUsername || defaultPassword}
          <div class="cred-box">
            <span class="cred-label">Default Login</span>
            <span class="mono">{[defaultUsername, defaultPassword].filter(Boolean).join(' / ')}</span>
          </div>
        {/if}

        <div class="field-grid">
          <label>
            <span>Run Strategy</span>
            <select bind:value={runStrategy} disabled={saving}>
              {#each RUN_STRATEGIES as strategy}
                <option value={strategy}>{strategy}</option>
              {/each}
            </select>
          </label>

          <label>
            <span>Hostname</span>
            <input
              bind:value={hostname}
              type="text"
              placeholder="Optional guest hostname"
              disabled={saving}
            />
          </label>

          <label>
            <span>vCPUs</span>
            <input
              bind:value={cpu}
              type="number"
              min="1"
              max="256"
              placeholder="e.g. 2"
              disabled={saving || Boolean(instancetype)}
            />
          </label>

          <label>
            <span>Memory</span>
            <input
              bind:value={memory}
              type="text"
              placeholder="e.g. 2Gi, 512Mi"
              disabled={saving || Boolean(instancetype)}
            />
          </label>
        </div>

        <div class="labels-section">
          <div class="labels-head">
            <span>Labels</span>
            <button type="button" class="small-btn" onclick={addLabel} disabled={saving}>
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
                    placeholder="Key"
                    class="mono"
                    disabled={saving}
                  />
                  <input
                    bind:value={row.value}
                    type="text"
                    placeholder="Value"
                    class="mono"
                    disabled={saving}
                  />
                  <button
                    type="button"
                    class="icon-btn danger"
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

        <div class="modal-actions">
          <button type="button" onclick={onClose} disabled={saving}>Cancel</button>
          <button type="submit" class="btn-primary" disabled={saving}>
            {saving ? 'Saving...' : 'Save changes'}
          </button>
        </div>
      </form>
    {/if}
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
  .edit-modal {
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
  .edit-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 12px;
  }
  .edit-header h2 {
    margin: 0;
    font-size: 16px;
    font-weight: 600;
  }
  .edit-sub {
    color: var(--muted);
    margin-top: 2px;
  }
  .edit-loading {
    color: var(--muted);
    padding: 20px 0;
    text-align: center;
  }
  .edit-form {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .edit-error {
    color: var(--red);
    background: rgba(239, 68, 68, 0.12);
    border: 1px solid rgba(239, 68, 68, 0.3);
    border-radius: 6px;
    padding: 8px 10px;
    font-size: 12px;
  }
  .edit-note {
    color: var(--amber);
    background: rgba(245, 158, 11, 0.12);
    border: 1px solid rgba(245, 158, 11, 0.3);
    border-radius: 6px;
    padding: 8px 10px;
    font-size: 12px;
  }
  .cred-box {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 8px 10px;
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
    font-size: 12px;
  }
  .cred-label {
    color: var(--muted);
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
  .field-grid input:disabled,
  .field-grid select:disabled {
    opacity: 0.6;
    cursor: not-allowed;
  }
  .labels-section {
    display: flex;
    flex-direction: column;
    gap: 8px;
    border-top: 1px solid var(--border);
    padding-top: 12px;
  }
  .labels-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    font-size: 12px;
    color: var(--muted);
  }
  .small-btn {
    padding: 4px 8px;
    font-size: 12px;
  }
  .labels-empty {
    color: var(--muted);
    font-size: 12px;
  }
  .labels-list {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .label-row {
    display: grid;
    grid-template-columns: 1fr 1fr auto;
    gap: 8px;
    align-items: center;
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
  .icon-btn.danger:hover:not(:disabled) {
    border-color: var(--red);
    color: var(--red);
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
