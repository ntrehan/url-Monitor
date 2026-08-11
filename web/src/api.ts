import type { Monitor, CheckResult, AlertRule, AlertType } from './types';

// Baked in at build time (see web/.env.development for local `npm run dev`,
// and the VITE_API_KEY build arg in Dockerfile.api for the Docker build).
// Not a runtime secret input — there is no UI for entering it.
const API_KEY = import.meta.env.VITE_API_KEY ?? '';

async function request<T>(path: string, opts: RequestInit = {}): Promise<T> {
  const headers: Record<string, string> = { ...(opts.headers as Record<string, string> | undefined) };
  if (API_KEY) headers['X-API-Key'] = API_KEY;

  const res = await fetch(path, { ...opts, headers });
  if (!res.ok) {
    let message = `${res.status} ${res.statusText}`;
    try {
      const body = await res.json();
      if (body?.error) message = body.error;
    } catch {
      // non-JSON error body, fall back to status text
    }
    throw new Error(message);
  }
  if (res.status === 204) return undefined as T;
  return res.json() as Promise<T>;
}

export const api = {
  listMonitors: () => request<Monitor[]>('/monitors'),

  createMonitor: (url: string, intervalSeconds: number) =>
    request<Monitor>('/monitors', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ url, interval_seconds: intervalSeconds }),
    }),

  getResults: (monitorId: number, opts: { limit?: number; since?: string } = {}) => {
    const params = new URLSearchParams();
    if (opts.limit) params.set('limit', String(opts.limit));
    if (opts.since) params.set('since', opts.since);
    const qs = params.toString();
    return request<CheckResult[]>(`/monitors/${monitorId}/results${qs ? `?${qs}` : ''}`);
  },

  listAlerts: (monitorId: number) => request<AlertRule[]>(`/monitors/${monitorId}/alerts`),

  listAllAlerts: () => request<AlertRule[]>('/alerts'),

  createAlert: (monitorId: number, type: AlertType, threshold: number) =>
    request<AlertRule>(`/monitors/${monitorId}/alerts`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ type, threshold }),
    }),

  deleteAlert: (id: number) => request<void>(`/alerts/${id}`, { method: 'DELETE' }),
};
