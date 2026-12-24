export interface VM {
  name: string;
  namespace: string;
  status: string;
  ready: boolean;
  node?: string;
  ips?: string[];
  cpu?: string;
  memory?: string;
  disk?: string;
  protected?: boolean;
  createdAt: string;
}

export interface VMDisk {
  name: string;
  bootOrder?: number;
  bus?: string;
  type?: string;
  volumeType?: string;
  claimName?: string;
  size?: string;
  storageClass?: string;
  pvcStatus?: string;
}

export interface VMInterface {
  name: string;
  network?: string;
  model?: string;
  type?: string;
  mac?: string;
  ips?: string[];
  interfaceName?: string;
}

export interface VMCondition {
  type: string;
  status: string;
  reason?: string;
  message?: string;
  lastTransitionTime?: string;
}

export interface VMDetail extends VM {
  runStrategy?: string;
  machineType?: string;
  instancetype?: string;
  preference?: string;
  guestOS?: string;
  hostname?: string;
  cpuCores?: number;
  memoryGuest?: string;
  defaultUsername?: string;
  defaultPassword?: string;
  labels?: Record<string, string>;
  disks?: VMDisk[];
  interfaces?: VMInterface[];
  conditions?: VMCondition[];
}

export interface VMListResponse {
  items: VM[];
  count: number;
  error?: string;
}

export interface AuthSession {
  authenticated: boolean;
  username: string;
}

export class UnauthorizedError extends Error {
  constructor(message = 'unauthorized') {
    super(message);
    this.name = 'UnauthorizedError';
  }
}

async function parseJSON<T>(res: Response): Promise<T & { error?: string }> {
  const text = await res.text();
  let data: T & { error?: string };
  try {
    data = JSON.parse(text);
  } catch {
    throw new Error(`HTTP ${res.status}: ${text || res.statusText}`);
  }

  if (res.status === 401) {
    throw new UnauthorizedError(data.error || 'unauthorized');
  }
  if (!res.ok) {
    throw new Error(data.error || `HTTP ${res.status}`);
  }
  return data;
}

export async function checkSession(): Promise<AuthSession | null> {
  const res = await fetch('api/auth/me');
  if (res.status === 401) return null;
  return parseJSON<AuthSession>(res);
}

export async function login(username: string, password: string): Promise<AuthSession> {
  const res = await fetch('api/auth/login', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ username, password }),
  });
  return parseJSON<AuthSession>(res);
}

export async function logout(): Promise<void> {
  await fetch('api/auth/logout', { method: 'POST' });
}

export async function fetchVMs(namespace = ''): Promise<VM[]> {
  const query = namespace ? `?namespace=${encodeURIComponent(namespace)}` : '';
  const res = await fetch(`api/vms${query}`);
  const data = await parseJSON<VMListResponse>(res);
  return data.items ?? [];
}

export async function fetchVMDetail(namespace: string, name: string): Promise<VMDetail> {
  const res = await fetch(`api/vms/${encodeURIComponent(namespace)}/${encodeURIComponent(name)}`);
  return parseJSON<VMDetail>(res);
}

export interface VMUpdate {
  cpu?: number;
  memory?: string;
  runStrategy?: string;
  hostname?: string;
  labels?: Record<string, string>;
}

export async function updateVM(
  namespace: string,
  name: string,
  payload: VMUpdate
): Promise<VMDetail> {
  const res = await fetch(`api/vms/${encodeURIComponent(namespace)}/${encodeURIComponent(name)}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  return parseJSON<VMDetail>(res);
}

export interface VMTemplate {
  id: string;
  name: string;
  os: string;
  size: 'mini' | 'small' | 'medium' | 'custom';
  cpu: number;
  memory: string;
  disk: string;
  imageUrl: string;
  description: string;
  custom?: boolean;
}

export async function fetchTemplates(): Promise<VMTemplate[]> {
  const res = await fetch('api/templates');
  const data = await parseJSON<{ items: VMTemplate[] }>(res);
  return data.items ?? [];
}

export interface StorageClassInfo {
  name: string;
  isDefault?: boolean;
}

export async function fetchNetworks(): Promise<string[]> {
  const res = await fetch('api/networks');
  const data = await parseJSON<{ items: string[] }>(res);
  return data.items ?? [];
}

export async function fetchStorageClasses(): Promise<StorageClassInfo[]> {
  const res = await fetch('api/storageclasses');
  const data = await parseJSON<{ items: StorageClassInfo[] }>(res);
  return data.items ?? [];
}

export interface ProvisionRequest {
  templateId: string;
  imageUrl?: string;
  name?: string;
  namespace?: string;
  cpu?: number;
  memory?: string;
  disk?: string;
  storageClass?: string;
  networkType?: 'masquerade' | 'bridge' | 'multus';
  networkName?: string;
  enableRootSSH?: boolean;
  rootPassword?: string;
}

export async function provisionVM(payload: ProvisionRequest): Promise<VM> {
  const res = await fetch('api/vms', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  return parseJSON<VM>(res);
}

export async function deleteVM(namespace: string, name: string): Promise<void> {
  const res = await fetch(`api/vms/${encodeURIComponent(namespace)}/${encodeURIComponent(name)}`, {
    method: 'DELETE',
  });
  await parseJSON<{ status: string }>(res);
}

export async function setVMProtected(
  namespace: string,
  name: string,
  isProtected: boolean,
  password?: string
): Promise<void> {
  const res = await fetch(
    `api/vms/${encodeURIComponent(namespace)}/${encodeURIComponent(name)}/protect`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ protected: isProtected, password }),
    }
  );
  await parseJSON<{ status: string }>(res);
}

export type VMAction = 'start' | 'stop' | 'restart';

export async function runVMAction(namespace: string, name: string, action: VMAction): Promise<void> {
  const res = await fetch(
    `api/vms/${encodeURIComponent(namespace)}/${encodeURIComponent(name)}/${action}`,
    { method: 'POST' }
  );
  await parseJSON<{ status: string }>(res);
}

export interface CloneRequest {
  name: string;
  namespace?: string;
  runStrategy?: string;
  storageClass?: string;
}

export async function cloneVM(
  namespace: string,
  name: string,
  payload: CloneRequest
): Promise<VM> {
  const res = await fetch(
    `api/vms/${encodeURIComponent(namespace)}/${encodeURIComponent(name)}/clone`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    }
  );
  return parseJSON<VM>(res);
}

export interface VMEventCallbacks {
  onVMs: (vms: VM[]) => void;
  onOpen?: () => void;
  onError?: () => void;
}

export function subscribeVMEvents(callbacks: VMEventCallbacks, namespace = ''): () => void {
  const query = namespace ? `?namespace=${encodeURIComponent(namespace)}` : '';
  const es = new EventSource(`api/vms/events${query}`);

  es.onopen = () => {
    callbacks.onOpen?.();
  };

  es.addEventListener('vms', (ev: MessageEvent) => {
    try {
      const parsed = JSON.parse(ev.data) as VMListResponse;
      callbacks.onVMs(parsed.items ?? []);
    } catch {
      // Ignore malformed frame.
    }
  });

  es.onerror = () => {
    callbacks.onError?.();
  };

  return () => {
    es.close();
  };
}
