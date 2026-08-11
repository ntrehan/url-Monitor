import { useCallback, useEffect, useState } from 'react';
import { MonitorForm } from './components/MonitorForm';
import { MonitorList } from './components/MonitorList';
import { Dashboard } from './components/Dashboard';
import { AlertsPanel } from './components/AlertsPanel';
import { FiringAlertsBanner } from './components/FiringAlertsBanner';
import { api } from './api';
import type { Monitor, AlertRule } from './types';

export default function App() {
  const [monitors, setMonitors] = useState<Monitor[]>([]);
  const [selectedId, setSelectedId] = useState<number | null>(null);
  const [allAlerts, setAllAlerts] = useState<AlertRule[]>([]);
  const [error, setError] = useState('');

  const loadMonitors = useCallback(async () => {
    try {
      const data = await api.listMonitors();
      setMonitors(data);
      setError('');
      setSelectedId((current) => current ?? (data.length > 0 ? data[0].id : null));
    } catch (e) {
      setError((e as Error).message);
    }
  }, []);

  const loadAlerts = useCallback(async () => {
    try {
      setAllAlerts(await api.listAllAlerts());
    } catch {
      // surfaced via the per-monitor alerts panel instead
    }
  }, []);

  useEffect(() => {
    loadMonitors();
    loadAlerts();
    const interval = setInterval(() => {
      loadMonitors();
      loadAlerts();
    }, 10000);
    return () => clearInterval(interval);
  }, [loadMonitors, loadAlerts]);

  const selected = monitors.find((m) => m.id === selectedId) ?? null;

  return (
    <div className="app">
      <header>
        <h1>URL Monitor</h1>
      </header>

      <FiringAlertsBanner alerts={allAlerts} />
      {error && <div className="banner banner-error">{error}</div>}

      <MonitorForm onCreated={loadMonitors} />

      <div className="layout">
        <aside>
          <h2>Monitors</h2>
          <MonitorList monitors={monitors} selectedId={selectedId} onSelect={setSelectedId} />
        </aside>

        <main>
          {selected ? (
            <>
              <h2 className="monitor-title">{selected.url}</h2>
              <Dashboard monitor={selected} />
              <h2>Alerts</h2>
              <AlertsPanel monitorId={selected.id} />
            </>
          ) : (
            <p className="muted">Select or add a monitor to see its dashboard.</p>
          )}
        </main>
      </div>
    </div>
  );
}
