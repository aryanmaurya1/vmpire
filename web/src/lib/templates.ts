import type { VMTemplate } from './api';

const STORAGE_KEY = 'vmpire-saved-templates';

export function createBlankCustomTemplate(): VMTemplate {
  return {
    id: 'custom',
    name: 'Custom Cloud Image',
    os: 'Custom Linux',
    size: 'custom',
    cpu: 2,
    memory: '2Gi',
    disk: '10Gi',
    imageUrl: '',
    description: 'Provision from any HTTP or HTTPS QCOW2 / raw disk image URL',
    custom: true,
  };
}

export function loadSavedTemplates(): VMTemplate[] {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw);
    if (!Array.isArray(parsed)) return [];
    return parsed
      .filter(
        (item): item is VMTemplate =>
          Boolean(item) &&
          typeof item.id === 'string' &&
          typeof item.name === 'string' &&
          typeof item.imageUrl === 'string'
      )
      .map((item) => ({
        id: item.id,
        name: item.name,
        os: typeof item.os === 'string' && item.os ? item.os : item.name,
        size: 'custom',
        cpu: Number(item.cpu) >= 1 ? Number(item.cpu) : 2,
        memory: typeof item.memory === 'string' && item.memory ? item.memory : '2Gi',
        disk: typeof item.disk === 'string' && item.disk ? item.disk : '10Gi',
        imageUrl: item.imageUrl,
        description:
          typeof item.description === 'string' && item.description
            ? item.description
            : 'Saved custom cloud image template',
        custom: true,
      }));
  } catch {
    return [];
  }
}

function persistSavedTemplates(items: VMTemplate[]) {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(items));
  } catch {
    // Ignore storage quota failures.
  }
}

function slugify(value: string): string {
  return (
    value
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-+|-+$/g, '')
      .slice(0, 40) || 'custom'
  );
}

export interface NewSavedTemplateInput {
  id?: string;
  name: string;
  os?: string;
  cpu: number;
  memory: string;
  disk: string;
  imageUrl: string;
  description?: string;
}

export function saveCustomTemplate(input: NewSavedTemplateInput): VMTemplate[] {
  const existing = loadSavedTemplates();
  const id =
    input.id && input.id !== 'custom' && existing.some((t) => t.id === input.id)
      ? input.id
      : `custom-${slugify(input.name)}-${Date.now().toString(36).slice(-4)}`;

  const entry: VMTemplate = {
    id,
    name: input.name.trim(),
    os: (input.os || input.name).trim(),
    size: 'custom',
    cpu: input.cpu,
    memory: input.memory.trim(),
    disk: input.disk.trim(),
    imageUrl: input.imageUrl.trim(),
    description: (input.description || 'Saved custom QCOW2/IMG cloud template').trim(),
    custom: true,
  };

  const idx = existing.findIndex((t) => t.id === id);
  const next =
    idx >= 0
      ? existing.map((t, i) => (i === idx ? entry : t))
      : [...existing, entry];

  persistSavedTemplates(next);
  return next;
}

export function deleteSavedTemplate(id: string): VMTemplate[] {
  const next = loadSavedTemplates().filter((t) => t.id !== id);
  persistSavedTemplates(next);
  return next;
}
