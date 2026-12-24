<script lang="ts">
  import { onMount } from 'svelte';
  import {
    fetchNetworks,
    fetchStorageClasses,
    provisionVM,
    UnauthorizedError,
    type StorageClassInfo,
    type VM,
    type VMTemplate,
  } from './api';
  import type { NewSavedTemplateInput } from './templates';

  interface Props {
    template: VMTemplate;
    defaultNamespace: string;
    onClose: () => void;
    onProvisioned: (vm: VM) => void;
    onSaveTemplate?: (input: NewSavedTemplateInput) => void;
    onUnauthorized: () => void;
  }

  let {
    template,
    defaultNamespace,
    onClose,
    onProvisioned,
    onSaveTemplate,
    onUnauthorized,
  }: Props = $props();

  function generateDefaultName(templateId: string): string {
    const rawPrefix = (templateId.replace(/^custom-/, '').split('-')[0] || 'vm')
      .toLowerCase()
      .replace(/[^a-z0-9]/g, '');
    const distro = rawPrefix || 'vm';
    const adjectives = [
      'sleepy', 'spicy', 'feral', 'soggy', 'turbo', 'cosmic',
      'chaotic', 'grumpy', 'toasted', 'sneaky', 'dizzy', 'crispy',
      'chonky', 'quantum', 'rogue', 'fluffy', 'glitchy', 'neon',
      'caffeine', 'velvet',
    ];
    const nouns = [
      'capybara', 'noodle', 'potato', 'waffle', 'raccoon', 'bagel',
      'goose', 'penguin', 'muffin', 'narwhal', 'platypus', 'taco',
      'otter', 'pickle', 'alpaca', 'toaster', 'ferret', 'kraken',
      'hamster', 'goblin',
    ];
    const adj = adjectives[Math.floor(Math.random() * adjectives.length)];
    const noun = nouns[Math.floor(Math.random() * nouns.length)];
    const num = String(Math.floor(Math.random() * 100)).padStart(2, '0');
    return `${distro}-${adj}-${noun}-${num}`;
  }

  let name = $state('');
  let namespace = $state('default');
  let imageUrl = $state('');
  let cpu = $state('');
  let memory = $state('');
  let disk = $state('');
  let storageClass = $state('');
  let availableStorageClasses = $state<StorageClassInfo[]>([]);
  let storageClassesLoading = $state(false);
  let networkType = $state<'masquerade' | 'bridge' | 'multus'>('masquerade');
  let networkName = $state('');
  let availableNetworks = $state<string[]>([]);
  let networksLoading = $state(false);
  let enableRootSSH = $state(false);
  let rootPassword = $state('');

  let saveAsTemplate = $state(false);
  let savedTemplateName = $state('');
  let savedTemplateOS = $state('');
  let savedTemplateDesc = $state('');
  let templateSavedNotice = $state('');

  let provisioning = $state(false);
  let error = $state('');

  onMount(() => {
    name = generateDefaultName(template.id);
    namespace = defaultNamespace || 'default';
    imageUrl = template.imageUrl;
    cpu = String(template.cpu);
    memory = template.memory;
    disk = template.disk;

    if (template.custom && template.id !== 'custom') {
      savedTemplateName = template.name;
      savedTemplateOS = template.os;
      savedTemplateDesc = template.description;
    }

    networksLoading = true;
    (async () => {
      try {
        availableNetworks = await fetchNetworks();
        if (availableNetworks.length > 0 && !networkName) {
          networkName = availableNetworks[0];
        }
      } catch (err) {
        if (err instanceof UnauthorizedError) {
          onUnauthorized();
        }
      } finally {
        networksLoading = false;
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

  let effectiveNamespace = $derived(namespace.trim() || 'default');
  let effectiveName = $derived(name.trim() || '<vm-name>');
  let defaultStorageClass = $derived(availableStorageClasses.find((sc) => sc.isDefault));
  let storageClassSummary = $derived(
    storageClass.trim() || (defaultStorageClass ? `${defaultStorageClass.name} (default)` : 'cluster default')
  );
  let networkSummary = $derived(
    networkType === 'multus'
      ? `Multus (${networkName.trim() || 'unspecified'})`
      : networkType === 'bridge'
        ? 'Pod Network (Bridge)'
        : 'Pod Network (Masquerade)'
  );
  let isImageModified = $derived(Boolean(template.imageUrl) && imageUrl.trim() !== template.imageUrl);

  function isValidHttpUrl(raw: string): boolean {
    try {
      const parsed = new URL(raw.trim());
      return (parsed.protocol === 'http:' || parsed.protocol === 'https:') && Boolean(parsed.host);
    } catch {
      return false;
    }
  }

  function validateCommonFields(): number | null {
    if (!isValidHttpUrl(imageUrl)) {
      error = 'A valid HTTP or HTTPS QCOW2/IMG URL is required.';
      return null;
    }
    const parsedCPU = Number(cpu.trim());
    if (!Number.isInteger(parsedCPU) || parsedCPU < 1 || parsedCPU > 256) {
      error = 'vCPUs must be a whole number between 1 and 256.';
      return null;
    }
    if (!memory.trim()) {
      error = 'Memory is required (e.g. 1Gi, 4Gi).';
      return null;
    }
    if (!disk.trim()) {
      error = 'Disk size is required (e.g. 10Gi, 20Gi).';
      return null;
    }
    return parsedCPU;
  }

  function handleSaveTemplateOnly() {
    error = '';
    templateSavedNotice = '';
    const parsedCPU = validateCommonFields();
    if (parsedCPU === null) return;

    if (!savedTemplateName.trim()) {
      error = 'Template name is required to save a template.';
      return;
    }

    onSaveTemplate?.({
      id: template.custom && template.id !== 'custom' ? template.id : undefined,
      name: savedTemplateName.trim(),
      os: savedTemplateOS.trim() || savedTemplateName.trim(),
      cpu: parsedCPU,
      memory: memory.trim(),
      disk: disk.trim(),
      imageUrl: imageUrl.trim(),
      description: savedTemplateDesc.trim() || 'Saved custom cloud image template',
    });
    templateSavedNotice = `Saved template "${savedTemplateName.trim()}"`;
  }

  async function handleSubmit(event: SubmitEvent) {
    event.preventDefault();
    error = '';
    templateSavedNotice = '';

    const parsedCPU = validateCommonFields();
    if (parsedCPU === null) return;

    if (networkType === 'multus' && !networkName.trim()) {
      error = 'Multus network name is required.';
      return;
    }
    if (saveAsTemplate && !savedTemplateName.trim()) {
      error = 'Enter a template name or uncheck "Save to Quick Provision Templates".';
      return;
    }

    if (saveAsTemplate && onSaveTemplate) {
      onSaveTemplate({
        id: template.custom && template.id !== 'custom' ? template.id : undefined,
        name: savedTemplateName.trim(),
        os: savedTemplateOS.trim() || savedTemplateName.trim(),
        cpu: parsedCPU,
        memory: memory.trim(),
        disk: disk.trim(),
        imageUrl: imageUrl.trim(),
        description: savedTemplateDesc.trim() || 'Saved custom cloud image template',
      });
    }

    provisioning = true;
    try {
      const created = await provisionVM({
        templateId: template.id,
        imageUrl: imageUrl.trim(),
        name: name.trim(),
        namespace: namespace.trim() || 'default',
        cpu: parsedCPU,
        memory: memory.trim(),
        disk: disk.trim(),
        storageClass: storageClass.trim() || undefined,
        networkType,
        networkName: networkType === 'multus' ? networkName.trim() : undefined,
        enableRootSSH,
        rootPassword: enableRootSSH && rootPassword.trim() ? rootPassword.trim() : undefined,
      });
      onProvisioned(created);
    } catch (err) {
      if (err instanceof UnauthorizedError) {
        onUnauthorized();
        return;
      }
      error = err instanceof Error ? err.message : String(err);
    } finally {
      provisioning = false;
    }
  }
</script>

<svelte:window
  onkeydown={(e) => {
    if (e.key === 'Escape' && !provisioning) {
      onClose();
    }
  }}
/>

<div
  class="modal-backdrop"
  role="presentation"
  onclick={(e) => {
    if (e.target === e.currentTarget && !provisioning) onClose();
  }}
>
  <div class="modal provision-modal" role="dialog" aria-modal="true" aria-labelledby="provision-vm-title">
    <div class="prov-header">
      <div>
        <h2 id="provision-vm-title">Provision {template.name}</h2>
        <div class="prov-sub">{template.description}</div>
      </div>
      <button
        type="button"
        class="icon-btn"
        disabled={provisioning}
        onclick={onClose}
        aria-label="Close provision dialog"
        title="Close"
      >
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <line x1="18" y1="6" x2="6" y2="18" />
          <line x1="6" y1="6" x2="18" y2="18" />
        </svg>
      </button>
    </div>

    <form class="prov-form" onsubmit={handleSubmit}>
      {#if error}
        <div class="prov-error">{error}</div>
      {/if}
      {#if templateSavedNotice}
        <div class="prov-saved">{templateSavedNotice}</div>
      {/if}

      <div class="image-box">
        <div class="image-label-row">
          <label for="prov-image-url" class="image-label">QCOW2 / Raw Disk Image URL</label>
          {#if isImageModified}
            <button
              type="button"
              class="reset-url-btn"
              disabled={provisioning}
              onclick={() => (imageUrl = template.imageUrl)}
            >
              Reset to default
            </button>
          {/if}
        </div>
        <input
          id="prov-image-url"
          bind:value={imageUrl}
          type="url"
          class="mono"
          placeholder="https://example.com/images/cloud-image.qcow2"
          required
          disabled={provisioning}
        />
      </div>

      <div class="field-grid">
        <label>
          <span>VM Name</span>
          <input
            bind:value={name}
            type="text"
            class="mono"
            required
            disabled={provisioning}
          />
        </label>

        <label>
          <span>Namespace</span>
          <input
            bind:value={namespace}
            type="text"
            class="mono"
            required
            disabled={provisioning}
          />
        </label>

        <label>
          <span>vCPUs</span>
          <input
            bind:value={cpu}
            type="number"
            min="1"
            max="256"
            required
            disabled={provisioning}
          />
        </label>

        <label>
          <span>Memory</span>
          <input
            bind:value={memory}
            type="text"
            placeholder="e.g. 2Gi, 512Mi"
            required
            disabled={provisioning}
          />
        </label>

        <label>
          <span>Disk Size</span>
          <input
            bind:value={disk}
            type="text"
            placeholder="e.g. 10Gi, 20Gi"
            required
            disabled={provisioning}
          />
        </label>

        <label>
          <span>StorageClass</span>
          <select bind:value={storageClass} disabled={provisioning || storageClassesLoading}>
            {#if storageClassesLoading}
              <option value="">Loading storage classes...</option>
            {:else}
              <option value="">
                Cluster default{defaultStorageClass ? ` (${defaultStorageClass.name})` : ''}
              </option>
              {#each availableStorageClasses as sc}
                <option value={sc.name}>{sc.name}{sc.isDefault ? ' (default)' : ''}</option>
              {/each}
            {/if}
          </select>
        </label>

        <label>
          <span>Networking</span>
          <select bind:value={networkType} disabled={provisioning}>
            <option value="masquerade">Pod Network (Masquerade)</option>
            <option value="bridge">Pod Network (Bridge)</option>
            <option value="multus">Multus Network</option>
          </select>
        </label>
      </div>

      {#if networkType === 'multus'}
        <label class="full-field">
          <span>Multus Network</span>
          {#if networksLoading}
            <select disabled>
              <option>Loading networks...</option>
            </select>
          {:else if availableNetworks.length > 0}
            <select bind:value={networkName} required disabled={provisioning}>
              {#each availableNetworks as net}
                <option value={net}>{net}</option>
              {/each}
            </select>
          {:else}
            <input
              bind:value={networkName}
              type="text"
              class="mono"
              placeholder="No Multus networks found (e.g. virt/macvlan-dhcp)"
              required
              disabled={provisioning}
            />
          {/if}
        </label>
      {/if}

      <div class="ssh-box">
        <label class="toggle-row">
          <input
            bind:checked={enableRootSSH}
            type="checkbox"
            disabled={provisioning}
          />
          <span>Enable root SSH with password</span>
        </label>
        {#if enableRootSSH}
          <label class="full-field">
            <span>Root Password</span>
            <input
              bind:value={rootPassword}
              type="password"
              autocomplete="new-password"
              placeholder="Leave blank for default (vmpire)"
              disabled={provisioning}
            />
          </label>
        {/if}
      </div>

      {#if onSaveTemplate}
        <div class="ssh-box">
          <label class="toggle-row">
            <input
              bind:checked={saveAsTemplate}
              type="checkbox"
              disabled={provisioning}
            />
            <span>
              {template.custom && template.id !== 'custom'
                ? 'Update saved template preset'
                : 'Save to Quick Provision Templates'}
            </span>
          </label>
          {#if saveAsTemplate}
            <div class="field-grid">
              <label>
                <span>Template Name</span>
                <input
                  bind:value={savedTemplateName}
                  type="text"
                  placeholder="e.g. Fedora 41 Cloud"
                  disabled={provisioning}
                />
              </label>
              <label>
                <span>OS Label</span>
                <input
                  bind:value={savedTemplateOS}
                  type="text"
                  placeholder="e.g. Fedora 41"
                  disabled={provisioning}
                />
              </label>
            </div>
            <label class="full-field">
              <span>Description</span>
              <input
                bind:value={savedTemplateDesc}
                type="text"
                placeholder="Optional note for this saved template"
                disabled={provisioning}
              />
            </label>
            <div class="save-tpl-actions">
              <button
                type="button"
                class="small-btn"
                onclick={handleSaveTemplateOnly}
                disabled={provisioning}
              >
                Save Template Now
              </button>
            </div>
          {/if}
        </div>
      {/if}

      <div class="cr-summary">
        <div class="cr-header">
          <span class="cr-title">Resources to be created</span>
          <span class="cr-count">4 objects</span>
        </div>
        <div class="cr-grid">
          <div class="cr-item">
            <div class="cr-item-top">
              <span class="cr-kind">VirtualMachine</span>
              <span class="cr-name mono">{effectiveNamespace}/{effectiveName}</span>
            </div>
            <div class="cr-chips">
              <span class="cr-chip mono">{cpu || template.cpu} vCPU</span>
              <span class="cr-chip mono">{memory || template.memory} RAM</span>
              <span class="cr-chip">{networkSummary}</span>
            </div>
          </div>

          <div class="cr-item">
            <div class="cr-item-top">
              <span class="cr-kind">DataVolume</span>
              <span class="cr-name mono">{effectiveNamespace}/{effectiveName}-rootdisk</span>
            </div>
            <div class="cr-chips">
              <span class="cr-chip mono">{disk || template.disk}</span>
              <span class="cr-chip mono">{storageClassSummary}</span>
              <span class="cr-chip">HTTP Image Import</span>
            </div>
          </div>

          <div class="cr-item">
            <div class="cr-item-top">
              <span class="cr-kind">PersistentVolumeClaim</span>
              <span class="cr-name mono">{effectiveNamespace}/{effectiveName}-rootdisk</span>
            </div>
            <div class="cr-chips">
              <span class="cr-chip mono">{disk || template.disk}</span>
              <span class="cr-chip mono">{storageClassSummary}</span>
              <span class="cr-chip mono">ReadWriteOnce</span>
            </div>
          </div>

          <div class="cr-item">
            <div class="cr-item-top">
              <span class="cr-kind">VirtualMachineInstance</span>
              <span class="cr-name mono">{effectiveNamespace}/{effectiveName}</span>
            </div>
            <div class="cr-chips">
              <span class="cr-chip">RunStrategy: Always</span>
              <span class="cr-chip">Auto-started</span>
            </div>
          </div>
        </div>
      </div>

      <div class="prov-note">
        {#if enableRootSSH}
          Root SSH login will be enabled via cloud-init (username: <span class="mono">root</span>, password: <span class="mono">{rootPassword.trim() || 'vmpire'}</span>).
        {:else}
          Root SSH password login is disabled.
        {/if}
      </div>

      <div class="modal-actions">
        <button type="button" onclick={onClose} disabled={provisioning}>Cancel</button>
        <button type="submit" class="btn-primary" disabled={provisioning}>
          {provisioning ? 'Provisioning...' : 'Provision VM'}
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
  .provision-modal {
    width: 100%;
    max-width: 540px;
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
  .prov-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 12px;
  }
  .prov-header h2 {
    margin: 0;
    font-size: 16px;
    font-weight: 600;
  }
  .prov-sub {
    color: var(--muted);
    font-size: 12px;
    margin-top: 2px;
  }
  .prov-form {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .prov-error {
    color: var(--red);
    background: rgba(239, 68, 68, 0.12);
    border: 1px solid rgba(239, 68, 68, 0.3);
    border-radius: 6px;
    padding: 8px 10px;
    font-size: 12px;
  }
  .prov-saved {
    color: var(--green);
    background: rgba(34, 197, 94, 0.12);
    border: 1px solid rgba(34, 197, 94, 0.3);
    border-radius: 6px;
    padding: 8px 10px;
    font-size: 12px;
  }
  .image-box {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 10px 12px;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .image-label-row {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
  }
  .image-label {
    font-size: 11px;
    color: var(--muted);
    text-transform: uppercase;
    letter-spacing: 0.4px;
  }
  .reset-url-btn {
    padding: 2px 8px;
    font-size: 11px;
  }
  .image-box input {
    background: var(--surface);
    width: 100%;
  }
  .field-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(210px, 1fr));
    gap: 12px;
  }
  .field-grid label,
  .full-field {
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: 12px;
    color: var(--muted);
  }
  .prov-note {
    color: var(--muted);
    font-size: 12px;
  }
  .ssh-box {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 10px 12px;
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .save-tpl-actions {
    display: flex;
    justify-content: flex-end;
  }
  .small-btn {
    padding: 5px 10px;
    font-size: 12px;
  }
  .toggle-row {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 13px;
    color: var(--text);
    cursor: pointer;
    user-select: none;
  }
  .toggle-row input[type='checkbox'] {
    width: 15px;
    height: 15px;
    margin: 0;
    accent-color: var(--blue);
    cursor: pointer;
  }
  .cr-summary {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 12px;
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .cr-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
  }
  .cr-title {
    font-size: 11px;
    color: var(--muted);
    text-transform: uppercase;
    letter-spacing: 0.4px;
    font-weight: 600;
  }
  .cr-count {
    font-size: 11px;
    color: var(--muted);
  }
  .cr-grid {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .cr-item {
    background: var(--surface);
    border: 1px solid var(--border);
    border-left: 3px solid var(--blue);
    border-radius: 6px;
    padding: 8px 10px;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .cr-item-top {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .cr-kind {
    color: var(--blue);
    font-weight: 600;
    font-size: 12px;
  }
  .cr-name {
    color: var(--text);
    word-break: break-all;
  }
  .cr-chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .cr-chip {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 999px;
    padding: 2px 8px;
    font-size: 11px;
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
