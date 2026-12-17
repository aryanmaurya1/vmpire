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
  createdAt: string;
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

export type VMAction = 'start' | 'stop' | 'restart';

export async function runVMAction(namespace: string, name: string, action: VMAction): Promise<void> {
  const res = await fetch(
    `api/vms/${encodeURIComponent(namespace)}/${encodeURIComponent(name)}/${action}`,
    { method: 'POST' }
  );
  await parseJSON<{ status: string }>(res);
}
