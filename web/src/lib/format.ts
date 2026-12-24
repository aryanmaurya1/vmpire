import type { VM } from './api';

export type StatusTone = 'running' | 'stopped' | 'provisioning' | 'error' | 'neutral';

export function vmKey(vm: Pick<VM, 'namespace' | 'name'>): string {
  return `${vm.namespace}/${vm.name}`;
}

export function statusTone(status: string): StatusTone {
  const s = (status || '').toLowerCase();
  if (s === 'running') return 'running';
  if (s === 'stopped' || s === 'halted') return 'stopped';
  if (
    s.includes('error') ||
    s.includes('crash') ||
    s.includes('fail') ||
    s.includes('err')
  ) {
    return 'error';
  }
  if (
    s.includes('provision') ||
    s.includes('start') ||
    s.includes('schedul') ||
    s.includes('migr') ||
    s.includes('import') ||
    s.includes('pend') ||
    s.includes('terminat') ||
    s.includes('stop')
  ) {
    return 'provisioning';
  }
  return 'neutral';
}

export function isStoppedStatus(status: string): boolean {
  const s = (status || '').toLowerCase();
  return s === 'stopped' || s === 'halted';
}

export function extractIPv4s(ips?: string[]): string[] {
  return (ips ?? []).filter((ip) => Boolean(ip) && !ip.includes(':'));
}

export function formatResources(vm: Pick<VM, 'cpu' | 'memory' | 'disk'>): string {
  return [vm.cpu, vm.memory, vm.disk].filter(Boolean).join(' · ') || '—';
}

export function formatDate(iso?: string): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString();
}

export function formatRelativeAge(iso?: string): string {
  if (!iso) return '—';
  const ts = new Date(iso).getTime();
  if (Number.isNaN(ts)) return '—';
  const diffSec = Math.max(0, Math.floor((Date.now() - ts) / 1000));
  if (diffSec < 60) return `${diffSec}s`;
  const mins = Math.floor(diffSec / 60);
  if (mins < 60) return `${mins}m`;
  const hrs = Math.floor(mins / 60);
  if (hrs < 24) return `${hrs}h`;
  const days = Math.floor(hrs / 24);
  if (days < 30) return `${days}d`;
  const months = Math.floor(days / 30);
  return `${months}mo`;
}

/**
 * Parses CPU string like "2 vCPU", "4", "500m" into vCPU count.
 */
export function parseCPUCores(raw?: string): number {
  if (!raw) return 0;
  const trimmed = raw.trim();
  const mMatch = /^(\d+(?:\.\d+)?)m$/i.exec(trimmed);
  if (mMatch) return Number(mMatch[1]) / 1000;
  const numMatch = /^(\d+(?:\.\d+)?)/.exec(trimmed);
  return numMatch ? Number(numMatch[1]) : 0;
}

/**
 * Parses Kubernetes memory/storage quantities ("512Mi", "4Gi", "1Ti", "10G") into GiB.
 */
export function parseQuantityGiB(raw?: string): number {
  if (!raw) return 0;
  const match = /^(\d+(?:\.\d+)?)\s*([KMGTPE]i?)?B?$/i.exec(raw.trim());
  if (!match) return 0;
  const val = Number(match[1]);
  if (!Number.isFinite(val)) return 0;
  const unit = (match[2] || '').toLowerCase();
  switch (unit) {
    case 'ki':
    case 'k':
      return val / (1024 * 1024);
    case 'mi':
    case 'm':
      return val / 1024;
    case 'gi':
    case 'g':
      return val;
    case 'ti':
    case 't':
      return val * 1024;
    case 'pi':
    case 'p':
      return val * 1024 * 1024;
    default:
      return val / (1024 * 1024 * 1024);
  }
}

export function formatGiB(gib: number): string {
  if (gib <= 0) return '0 GiB';
  if (gib >= 1024) {
    const tib = gib / 1024;
    return `${tib % 1 === 0 ? tib.toFixed(0) : tib.toFixed(1)} TiB`;
  }
  if (gib < 1) {
    return `${Math.round(gib * 1024)} MiB`;
  }
  return `${gib % 1 === 0 ? gib.toFixed(0) : gib.toFixed(1)} GiB`;
}

export interface FleetTotals {
  total: number;
  running: number;
  stopped: number;
  attention: number;
  protectedCount: number;
  namespacesCount: number;
  totalCPU: number;
  totalMemoryGiB: number;
  totalDiskGiB: number;
}

export function computeFleetTotals(vms: VM[]): FleetTotals {
  let running = 0;
  let stopped = 0;
  let attention = 0;
  let protectedCount = 0;
  let totalCPU = 0;
  let totalMemoryGiB = 0;
  let totalDiskGiB = 0;
  const nsSet = new Set<string>();

  for (const vm of vms) {
    nsSet.add(vm.namespace);
    if (vm.protected) protectedCount++;
    const tone = statusTone(vm.status);
    if (tone === 'running') running++;
    else if (tone === 'stopped') stopped++;
    else attention++;

    totalCPU += parseCPUCores(vm.cpu);
    totalMemoryGiB += parseQuantityGiB(vm.memory);
    totalDiskGiB += parseQuantityGiB(vm.disk);
  }

  return {
    total: vms.length,
    running,
    stopped,
    attention,
    protectedCount,
    namespacesCount: nsSet.size,
    totalCPU: Math.round(totalCPU * 10) / 10,
    totalMemoryGiB,
    totalDiskGiB,
  };
}

export function generateDefaultVMName(templateId: string): string {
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
