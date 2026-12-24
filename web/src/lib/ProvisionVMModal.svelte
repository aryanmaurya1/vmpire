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
  import { generateDefaultVMName } from './format';
  import Modal from './Modal.svelte';
  import { createBlankCustomTemplate, type NewSavedTemplateInput } from './templates';

  interface Props {
    template: VMTemplate;
    allTemplates?: VMTemplate[];
    defaultNamespace: string;
    onClose: () => void;
    onProvisioned: (vm: VM) => void;
    onSaveTemplate?: (input: NewSavedTemplateInput) => void;
    onUnauthorized: () => void;
  }

  let {
    template,
    allTemplates = [],
    defaultNamespace,
    onClose,
    onProvisioned,
    onSaveTemplate,
    onUnauthorized,
  }: Props = $props();

  let activeTemplate = $state<VMTemplate>(createBlankCustomTemplate());
  let name = $state('');
  let nameTouched = $state(false);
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

  let presetChoices = $derived.by(() => {
    const list = [...allTemplates];
    if (!list.some((t) => t.id === activeTemplate.id) && activeTemplate.id !== 'custom') {
      list.push(activeTemplate);
    }
    return list;
  });

  function applyTemplateFields(tpl: VMTemplate, forceNewName = false) {
    activeTemplate = tpl;
    if (forceNewName || !nameTouched || !name.trim()) {
      name = generateDefaultVMName(tpl.id);
      nameTouched = false;
    }
    imageUrl = tpl.imageUrl;
    cpu = String(tpl.cpu);
    memory = tpl.memory;
    disk = tpl.disk;

    if (tpl.custom && tpl.id !== 'custom') {
      savedTemplateName = tpl.name;
      savedTemplateOS = tpl.os;
      savedTemplateDesc = tpl.description;
    } else {
      savedTemplateName = '';
      savedTemplateOS = '';
      savedTemplateDesc = '';
      saveAsTemplate = false;
    }
  }

  function handlePresetSelect(id: string) {
    error = '';
    templateSavedNotice = '';
    if (id === 'custom') {
      applyTemplateFields(createBlankCustomTemplate());
      return;
    }
    const found = presetChoices.find((t) => t.id === id);
    if (found) {
      applyTemplateFields(found);
    }
  }

  function rollVMName() {
    name = generateDefaultVMName(activeTemplate.id);
    nameTouched = false;
  }

  onMount(() => {
    namespace = defaultNamespace || 'default';
    applyTemplateFields(template, true);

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
  let isImageModified = $derived(
    Boolean(activeTemplate.imageUrl) && imageUrl.trim() !== activeTemplate.imageUrl
  );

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
      error = 'Template name is required to save a preset.';
      return;
    }

    onSaveTemplate?.({
      id: activeTemplate.custom && activeTemplate.id !== 'custom' ? activeTemplate.id : undefined,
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
      error = 'Enter a template name or uncheck "Save to Image Catalog".';
      return;
    }

    if (saveAsTemplate && onSaveTemplate) {
      onSaveTemplate({
        id: activeTemplate.custom && activeTemplate.id !== 'custom' ? activeTemplate.id : undefined,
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
        templateId: activeTemplate.id,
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

<Modal
  title={`Deploy ${activeTemplate.name}`}
  subtitle={activeTemplate.description}
  titleId="provision-vm-title"
  size="lg"
  busy={provisioning}
  {onClose}
>
  <form id="provision-vm-form" class="prov-form" onsubmit={handleSubmit}>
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

    {#if templateSavedNotice}
      <div class="alert-banner success">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
          <polyline points="20 6 9 17 4 12" />
        </svg>
        <span>{templateSavedNotice}</span>
      </div>
    {/if}

    {#if presetChoices.length > 0}
      <label class="field">
        <span class="field-label">Template Preset</span>
        <select
          value={activeTemplate.id}
          onchange={(e) => handlePresetSelect((e.currentTarget as HTMLSelectElement).value)}
          disabled={provisioning}
        >
          {#each presetChoices as choice (choice.id)}
            <option value={choice.id}>
              {choice.name} ({choice.custom ? 'saved' : choice.size} — {choice.cpu} vCPU / {choice.memory} / {choice.disk})
            </option>
          {/each}
          <option value="custom">Custom Cloud Image URL...</option>
        </select>
      </label>
    {/if}

    <div class="section-box">
      <div class="field-label">
        <label for="prov-image-url">Disk Image URL (QCOW2 / Raw)</label>
        {#if isImageModified}
          <button
            type="button"
            class="btn-sm btn-ghost reset-btn"
            disabled={provisioning}
            onclick={() => (imageUrl = activeTemplate.imageUrl)}
          >
            Reset URL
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
      <div class="field">
        <label for="prov-vm-name" class="field-label">VM Name</label>
        <div class="name-input-wrap">
          <input
            id="prov-vm-name"
            bind:value={name}
            oninput={() => (nameTouched = true)}
            type="text"
            class="mono"
            required
            disabled={provisioning}
          />
          <button
            type="button"
            class="icon-btn sm subtle roll-btn"
            onclick={rollVMName}
            disabled={provisioning}
            aria-label="Generate random VM name"
            title="Generate random name"
          >
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M21 12a9 9 0 1 1-2.64-6.36" />
              <polyline points="21 3 21 9 15 9" />
            </svg>
          </button>
        </div>
      </div>

      <label class="field">
        <span class="field-label">Namespace</span>
        <input
          bind:value={namespace}
          type="text"
          class="mono"
          required
          disabled={provisioning}
        />
      </label>

      <label class="field">
        <span class="field-label">vCPUs</span>
        <input
          bind:value={cpu}
          type="number"
          min="1"
          max="256"
          required
          disabled={provisioning}
        />
      </label>

      <label class="field">
        <span class="field-label">Memory</span>
        <input
          bind:value={memory}
          type="text"
          class="mono"
          placeholder="e.g. 2Gi, 512Mi"
          required
          disabled={provisioning}
        />
      </label>

      <label class="field">
        <span class="field-label">Boot Disk Size</span>
        <input
          bind:value={disk}
          type="text"
          class="mono"
          placeholder="e.g. 10Gi, 20Gi"
          required
          disabled={provisioning}
        />
      </label>

      <label class="field">
        <span class="field-label">StorageClass</span>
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

      <label class="field">
        <span class="field-label">Network Mode</span>
        <select bind:value={networkType} disabled={provisioning}>
          <option value="masquerade">Pod Network (Masquerade)</option>
          <option value="bridge">Pod Network (Bridge)</option>
          <option value="multus">Multus Network</option>
        </select>
      </label>

      {#if networkType === 'multus'}
        <label class="field">
          <span class="field-label">Multus Attachment</span>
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
              placeholder="e.g. virt/macvlan-dhcp"
              required
              disabled={provisioning}
            />
          {/if}
        </label>
      {/if}
    </div>

    <div class="section-box">
      <label class="toggle-line">
        <input
          bind:checked={enableRootSSH}
          type="checkbox"
          class="vm-checkbox"
          disabled={provisioning}
        />
        <span>Enable root SSH password authentication via cloud-init</span>
      </label>

      {#if enableRootSSH}
        <label class="field">
          <span class="field-label">Root Password</span>
          <input
            bind:value={rootPassword}
            type="password"
            autocomplete="new-password"
            placeholder="Leave blank for default (vmpire)"
            disabled={provisioning}
          />
          <span class="field-hint">
            SSH credentials: <span class="mono">root</span> / <span class="mono">{rootPassword.trim() || 'vmpire'}</span>
          </span>
        </label>
      {/if}
    </div>

    {#if onSaveTemplate}
      <div class="section-box">
        <label class="toggle-line">
          <input
            bind:checked={saveAsTemplate}
            type="checkbox"
            class="vm-checkbox"
            disabled={provisioning}
          />
          <span>
            {activeTemplate.custom && activeTemplate.id !== 'custom'
              ? 'Update saved catalog template'
              : 'Save preset to Image & Template Catalog'}
          </span>
        </label>

        {#if saveAsTemplate}
          <div class="field-grid">
            <label class="field">
              <span class="field-label">Template Name</span>
              <input
                bind:value={savedTemplateName}
                type="text"
                placeholder="e.g. Fedora 41 Cloud"
                disabled={provisioning}
              />
            </label>
            <label class="field">
              <span class="field-label">OS Label</span>
              <input
                bind:value={savedTemplateOS}
                type="text"
                placeholder="e.g. Fedora 41"
                disabled={provisioning}
              />
            </label>
          </div>
          <label class="field">
            <span class="field-label">Description</span>
            <input
              bind:value={savedTemplateDesc}
              type="text"
              placeholder="Optional note for this saved preset"
              disabled={provisioning}
            />
          </label>
          <div class="save-preset-row">
            <button
              type="button"
              class="btn-sm"
              onclick={handleSaveTemplateOnly}
              disabled={provisioning}
            >
              Save Preset Now
            </button>
          </div>
        {/if}
      </div>
    {/if}

    <div class="blueprint-box">
      <div class="blueprint-head">
        <span>Deployment Blueprint</span>
        <span class="mono">Auto-start enabled</span>
      </div>
      <div class="blueprint-rows">
        <div class="bp-row">
          <span class="bp-kind">Instance</span>
          <span class="mono bp-target">{effectiveNamespace}/{effectiveName}</span>
          <div class="bp-tags">
            <span class="bp-tag mono">{cpu || activeTemplate.cpu} vCPU</span>
            <span class="bp-tag mono">{memory || activeTemplate.memory} RAM</span>
            <span class="bp-tag">{networkSummary}</span>
          </div>
        </div>
        <div class="bp-row">
          <span class="bp-kind">Boot Volume</span>
          <span class="mono bp-target">{effectiveNamespace}/{effectiveName}-rootdisk</span>
          <div class="bp-tags">
            <span class="bp-tag mono">{disk || activeTemplate.disk}</span>
            <span class="bp-tag mono">{storageClassSummary}</span>
            <span class="bp-tag">HTTP Image Import</span>
          </div>
        </div>
      </div>
    </div>
  </form>

  {#snippet footer()}
    <button type="button" onclick={onClose} disabled={provisioning}>Cancel</button>
    <button type="submit" form="provision-vm-form" class="btn-primary" disabled={provisioning}>
      {provisioning ? 'Provisioning...' : 'Provision VM'}
    </button>
  {/snippet}
</Modal>

<style>
  .prov-form {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .section-box {
    background: var(--surface-subtle);
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    padding: 11px 13px;
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .reset-btn {
    padding: 1px 7px;
    color: var(--blue);
  }

  .name-input-wrap {
    position: relative;
    display: flex;
    align-items: center;
  }

  .name-input-wrap input {
    padding-right: 34px;
  }

  .roll-btn {
    position: absolute;
    right: 5px;
  }

  .toggle-line {
    display: flex;
    align-items: center;
    gap: 9px;
    font-size: 13px;
    color: var(--text);
    cursor: pointer;
    user-select: none;
  }

  .save-preset-row {
    display: flex;
    justify-content: flex-end;
  }

  .blueprint-box {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    padding: 12px;
    display: flex;
    flex-direction: column;
    gap: 9px;
  }

  .blueprint-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    font-size: 11px;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.05em;
    color: var(--muted);
  }

  .blueprint-rows {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .bp-row {
    background: var(--surface);
    border: 1px solid var(--border);
    border-left: 3px solid var(--blue);
    border-radius: var(--radius-sm);
    padding: 8px 10px;
    display: flex;
    flex-direction: column;
    gap: 5px;
  }

  .bp-kind {
    font-size: 11.5px;
    font-weight: 600;
    color: var(--blue);
  }

  .bp-target {
    color: var(--text);
    word-break: break-all;
  }

  .bp-tags {
    display: flex;
    flex-wrap: wrap;
    gap: 5px;
  }

  .bp-tag {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--radius-pill);
    padding: 1px 8px;
    font-size: 11px;
    color: var(--muted);
  }
</style>
