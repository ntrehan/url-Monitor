import type { AlertRule, AlertType } from './types';

export const ALERT_TYPE_LABELS: Record<AlertType, string> = {
  latency_above_ms: 'Latency above (ms)',
  consecutive_failures: 'Consecutive failures',
};

// "Latency 620ms (threshold 500ms)" / "3 consecutive failures (threshold 2)"
export function formatAlertDetail(rule: AlertRule): string {
  if (rule.last_value == null) {
    return `${ALERT_TYPE_LABELS[rule.type]} — threshold ${rule.threshold}`;
  }
  switch (rule.type) {
    case 'latency_above_ms':
      return `Latency ${rule.last_value}ms (threshold ${rule.threshold}ms)`;
    case 'consecutive_failures':
      return `${rule.last_value} consecutive failure${rule.last_value === 1 ? '' : 's'} (threshold ${rule.threshold})`;
  }
}
