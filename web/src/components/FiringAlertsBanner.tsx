import { useState } from 'react';
import { formatAlertDetail } from '../alertFormat';
import type { AlertRule } from '../types';

export function FiringAlertsBanner({ alerts }: { alerts: AlertRule[] }) {
  const [open, setOpen] = useState(false);
  const firing = alerts.filter((a) => a.is_firing);

  if (firing.length === 0) return null;

  return (
    <div className="firing-banner">
      <button
        className="firing-banner-toggle"
        onClick={() => setOpen((o) => !o)}
        aria-expanded={open}
      >
        {firing.length} alert{firing.length > 1 ? 's' : ''} firing
        <span className="firing-banner-caret">{open ? '▲' : '▼'}</span>
      </button>

      {open && (
        <ul className="firing-list">
          {firing.map((a) => (
            <li key={a.id}>
              <span className="firing-url">{a.monitor_url ?? `monitor #${a.monitor_id}`}</span>
              <span className="firing-detail">{formatAlertDetail(a)}</span>
              {a.triggered_at && (
                <span className="firing-time muted">
                  since {new Date(a.triggered_at).toLocaleTimeString()}
                </span>
              )}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
