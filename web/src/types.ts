export interface Monitor {
  id: number;
  url: string;
  interval_seconds: number;
  created_at: string;
}

export interface CheckResult {
  id: number;
  monitor_id: number;
  checked_at: string;
  status_code: number | null;
  latency_ms: number;
  success: boolean;
  error_message: string;
}

export type AlertType = 'latency_above_ms' | 'consecutive_failures';

export interface AlertRule {
  id: number;
  monitor_id: number;
  monitor_url?: string;
  type: AlertType;
  threshold: number;
  is_firing: boolean;
  last_value: number | null;
  triggered_at: string | null;
  last_checked_at: string | null;
  created_at: string;
}
