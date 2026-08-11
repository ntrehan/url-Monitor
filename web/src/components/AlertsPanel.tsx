import { useEffect, useState, type FormEvent } from 'react';
import { api } from '../api';
import { formatAlertDetail } from '../alertFormat';
import type { AlertRule, AlertType } from '../types';

export function AlertsPanel({ monitorId }: { monitorId: number }) {
  const [rules, setRules] = useState<AlertRule[]>([]);
  const [type, setType] = useState<AlertType>('latency_above_ms');
  const [threshold, setThreshold] = useState(500);
  const [error, setError] = useState('');

  async function load() {
    try {
      setRules(await api.listAlerts(monitorId));
      setError('');
    } catch (e) {
      setError((e as Error).message);
    }
  }

  useEffect(() => {
    load();
    const interval = setInterval(load, 10000);
    return () => clearInterval(interval);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [monitorId]);

  async function create(e: FormEvent) {
    e.preventDefault();
    setError('');
    try {
      await api.createAlert(monitorId, type, threshold);
      load();
    } catch (e) {
      setError((e as Error).message);
    }
  }

  async function remove(id: number) {
    try {
      await api.deleteAlert(id);
      load();
    } catch (e) {
      setError((e as Error).message);
    }
  }

  return (
    <div className="alerts-panel">
      <form className="alert-form" onSubmit={create}>
        <select value={type} onChange={(e) => setType(e.target.value as AlertType)}>
          <option value="latency_above_ms">Latency above (ms)</option>
          <option value="consecutive_failures">Consecutive failures</option>
        </select>
        <input
          type="number"
          min={1}
          value={threshold}
          onChange={(e) => setThreshold(parseInt(e.target.value, 10) || 1)}
        />
        <button type="submit">Add Alert Rule</button>
      </form>
      {error && <p className="error">{error}</p>}

      {rules.length === 0 ? (
        <p className="muted">No alert rules for this monitor.</p>
      ) : (
        <ul className="alert-list">
          {rules.map((r) => (
            <li key={r.id} className={r.is_firing ? 'firing' : ''}>
              <span className={`badge ${r.is_firing ? 'badge-firing' : 'badge-ok'}`}>
                {r.is_firing ? 'FIRING' : 'ok'}
              </span>
              <span className="alert-desc">{formatAlertDetail(r)}</span>
              <button className="link-button" onClick={() => remove(r.id)}>
                remove
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
