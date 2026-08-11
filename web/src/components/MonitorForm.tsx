import { useState, type FormEvent } from 'react';
import { api } from '../api';

export function MonitorForm({ onCreated }: { onCreated: () => void }) {
  const [url, setUrl] = useState('');
  const [interval, setIntervalSeconds] = useState(30);
  const [error, setError] = useState('');

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError('');
    try {
      await api.createMonitor(url.trim(), interval);
      setUrl('');
      setIntervalSeconds(30);
      onCreated();
    } catch (e) {
      setError((e as Error).message);
    }
  }

  return (
    <form className="monitor-form" onSubmit={submit}>
      <input
        type="text"
        placeholder="https://example.com"
        value={url}
        onChange={(e) => setUrl(e.target.value)}
        required
      />
      <input
        type="number"
        min={1}
        value={interval}
        onChange={(e) => setIntervalSeconds(parseInt(e.target.value, 10) || 30)}
        title="check interval (seconds)"
      />
      <button type="submit">Add Monitor</button>
      {error && <span className="error">{error}</span>}
    </form>
  );
}
