import type { Monitor } from '../types';

export function MonitorList({
  monitors,
  selectedId,
  onSelect,
}: {
  monitors: Monitor[];
  selectedId: number | null;
  onSelect: (id: number) => void;
}) {
  if (monitors.length === 0) {
    return <p className="muted">No monitors yet — add one above.</p>;
  }

  return (
    <table className="monitor-list">
      <thead>
        <tr>
          <th>URL</th>
          <th>Interval</th>
        </tr>
      </thead>
      <tbody>
        {monitors.map((m) => (
          <tr key={m.id} className={m.id === selectedId ? 'selected' : ''} onClick={() => onSelect(m.id)}>
            <td className="url-cell">{m.url}</td>
            <td>{m.interval_seconds}s</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
