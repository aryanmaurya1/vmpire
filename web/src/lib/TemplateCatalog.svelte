<script lang="ts">
  import type { VMTemplate } from './api';
  import DistroIcon from './DistroIcon.svelte';

  type TierFilter = 'all' | 'mini' | 'small' | 'medium' | 'custom';

  interface Props {
    templates: VMTemplate[];
    targetNamespace: string;
    onProvision: (tpl: VMTemplate) => void;
    onCustomImage: () => void;
    onDeleteSaved: (tpl: VMTemplate) => void;
  }

  let {
    templates,
    targetNamespace,
    onProvision,
    onCustomImage,
    onDeleteSaved,
  }: Props = $props();

  let tierFilter = $state<TierFilter>('all');
  let collapsed = $state(false);

  let savedCount = $derived(templates.filter((t) => Boolean(t.custom)).length);

  let visibleTemplates = $derived(
    templates.filter((t) => {
      if (tierFilter === 'all') return true;
      if (tierFilter === 'custom') return Boolean(t.custom);
      return t.size === tierFilter && !t.custom;
    })
  );
</script>

<section class="catalog-section" aria-label="Quick provision VM templates">
  <div class="catalog-header">
    <div class="catalog-title-group">
      <button
        type="button"
        class="collapse-btn"
        onclick={() => (collapsed = !collapsed)}
        aria-expanded={!collapsed}
        aria-label={collapsed ? 'Expand image catalog' : 'Collapse image catalog'}
        title={collapsed ? 'Expand catalog' : 'Collapse catalog'}
      >
        <svg
          class:rotated={collapsed}
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
        >
          <polyline points="6 9 12 15 18 9" />
        </svg>
      </button>
      <div>
        <div class="catalog-heading-row">
          <h2>Image &amp; Template Catalog</h2>
          <span class="catalog-count mono">{templates.length}</span>
        </div>
        <p class="catalog-sub">
          Deploy cloud images into namespace <span class="mono ns-highlight">{targetNamespace}</span>
        </p>
      </div>
    </div>

    <div class="catalog-controls">
      {#if !collapsed}
        <div class="tier-pills" role="group" aria-label="Filter templates by size">
          <button
            type="button"
            class="tier-pill"
            class:active={tierFilter === 'all'}
            onclick={() => (tierFilter = 'all')}
          >
            All
          </button>
          <button
            type="button"
            class="tier-pill"
            class:active={tierFilter === 'mini'}
            onclick={() => (tierFilter = 'mini')}
          >
            Mini
          </button>
          <button
            type="button"
            class="tier-pill"
            class:active={tierFilter === 'small'}
            onclick={() => (tierFilter = 'small')}
          >
            Small
          </button>
          <button
            type="button"
            class="tier-pill"
            class:active={tierFilter === 'medium'}
            onclick={() => (tierFilter = 'medium')}
          >
            Medium
          </button>
          {#if savedCount > 0}
            <button
              type="button"
              class="tier-pill"
              class:active={tierFilter === 'custom'}
              onclick={() => (tierFilter = 'custom')}
            >
              Saved ({savedCount})
            </button>
          {/if}
        </div>
      {/if}

      <button type="button" class="custom-url-btn" onclick={onCustomImage}>
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71" />
          <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71" />
        </svg>
        <span>Custom Image URL</span>
      </button>
    </div>
  </div>

  {#if !collapsed}
    {#if visibleTemplates.length === 0}
      <div class="catalog-empty">
        No templates in this tier.
      </div>
    {:else}
      <div class="template-grid">
        {#each visibleTemplates as tpl (tpl.id)}
          <div class="tpl-card">
            <div class="tpl-top">
              <div class="tpl-identity">
                <DistroIcon os={tpl.os} />
                <div class="tpl-titles">
                  <div class="tpl-name" title={tpl.name}>{tpl.name}</div>
                  <div class="tpl-desc" title={tpl.description}>{tpl.description}</div>
                </div>
              </div>
              <span class={`tier-badge ${tpl.size}`}>{tpl.custom ? 'saved' : tpl.size}</span>
            </div>

            <div class="tpl-bottom">
              <div class="tpl-specs mono">
                <span class="spec-pill">{tpl.cpu} vCPU</span>
                <span class="spec-pill">{tpl.memory}</span>
                <span class="spec-pill">{tpl.disk}</span>
              </div>

              <div class="tpl-actions">
                {#if tpl.custom}
                  <button
                    type="button"
                    class="icon-btn sm danger"
                    onclick={() => onDeleteSaved(tpl)}
                    aria-label={`Delete saved template ${tpl.name}`}
                    title="Delete saved template"
                  >
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                      <polyline points="3 6 5 6 21 6" />
                      <path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6" />
                    </svg>
                  </button>
                {/if}
                <button
                  type="button"
                  class="btn-sm deploy-tpl-btn"
                  onclick={() => onProvision(tpl)}
                  aria-label={`Deploy ${tpl.name} (${tpl.size})`}
                  title={`Configure and deploy ${tpl.name}`}
                >
                  <span>Deploy</span>
                  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
                    <line x1="12" y1="5" x2="12" y2="19" />
                    <line x1="5" y1="12" x2="19" y2="12" />
                  </svg>
                </button>
              </div>
            </div>
          </div>
        {/each}
      </div>
    {/if}
  {/if}
</section>

<style>
  .catalog-section {
    display: flex;
    flex-direction: column;
    gap: 14px;
    padding-top: 8px;
  }

  .catalog-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    padding: 13px 16px;
    box-shadow: var(--shadow-sm);
  }

  .catalog-title-group {
    display: flex;
    align-items: center;
    gap: 10px;
  }

  .collapse-btn {
    width: 28px;
    height: 28px;
    padding: 0;
    background: var(--bg);
    color: var(--muted);
  }

  .collapse-btn svg {
    transition: transform 0.16s ease;
  }

  .collapse-btn svg.rotated {
    transform: rotate(-90deg);
  }

  .catalog-heading-row {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .catalog-heading-row h2 {
    margin: 0;
    font-size: 15px;
    font-weight: 600;
    letter-spacing: -0.01em;
  }

  .catalog-count {
    padding: 1px 7px;
    border-radius: var(--radius-pill);
    background: var(--bg);
    border: 1px solid var(--border);
    color: var(--muted);
    font-size: 11px;
  }

  .catalog-sub {
    margin: 2px 0 0;
    font-size: 12px;
    color: var(--muted);
  }

  .ns-highlight {
    color: var(--text);
    background: var(--bg);
    border: 1px solid var(--border);
    padding: 1px 6px;
    border-radius: 4px;
  }

  .catalog-controls {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
  }

  .tier-pills {
    display: inline-flex;
    align-items: center;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    padding: 2px;
    gap: 2px;
  }

  .tier-pill {
    border: none;
    background: transparent;
    color: var(--muted);
    padding: 4px 9px;
    font-size: 12px;
    border-radius: var(--radius-xs);
  }

  .tier-pill:hover {
    color: var(--text);
    background: var(--btn-bg);
  }

  .tier-pill.active {
    background: var(--surface);
    color: var(--text);
    box-shadow: var(--shadow-sm);
  }

  .custom-url-btn {
    font-weight: 500;
  }

  .template-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(275px, 1fr));
    gap: 12px;
  }

  .tpl-card {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    padding: 14px;
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    gap: 12px;
    box-shadow: var(--shadow-sm);
    transition: border-color 0.14s ease, box-shadow 0.14s ease;
  }

  .tpl-card:hover {
    border-color: var(--blue-border);
    box-shadow: var(--shadow-md);
  }

  .tpl-top {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 10px;
  }

  .tpl-identity {
    display: flex;
    align-items: flex-start;
    gap: 11px;
    min-width: 0;
  }

  .tpl-titles {
    min-width: 0;
  }

  .tpl-name {
    font-weight: 600;
    font-size: 13.5px;
    color: var(--text);
    line-height: 1.3;
  }

  .tpl-desc {
    margin-top: 3px;
    font-size: 12px;
    color: var(--muted);
    line-height: 1.35;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }

  .tier-badge {
    text-transform: uppercase;
    font-size: 10.5px;
    font-weight: 700;
    letter-spacing: 0.04em;
    padding: 2px 7px;
    border-radius: var(--radius-pill);
    background: var(--blue-soft);
    color: var(--blue);
    border: 1px solid var(--blue-border);
    flex-shrink: 0;
  }

  .tier-badge.mini {
    background: var(--green-soft);
    color: var(--green);
    border-color: var(--green-border);
  }

  .tier-badge.medium {
    background: var(--amber-soft);
    color: var(--amber);
    border-color: var(--amber-border);
  }

  .tier-badge.custom {
    background: var(--surface-subtle);
    color: var(--blue);
    border-color: var(--blue-border);
  }

  .tpl-bottom {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding-top: 10px;
    border-top: 1px solid var(--border);
  }

  .tpl-specs {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
  }

  .spec-pill {
    padding: 2px 6px;
    border-radius: 4px;
    background: var(--bg);
    border: 1px solid var(--border);
    color: var(--muted);
    font-size: 11px;
  }

  .tpl-actions {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-shrink: 0;
  }

  .deploy-tpl-btn:hover {
    background: var(--blue);
    border-color: var(--blue);
    color: var(--on-accent);
  }

  .catalog-empty {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    padding: 24px;
    text-align: center;
    color: var(--muted);
  }
</style>
