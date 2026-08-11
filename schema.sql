CREATE TABLE IF NOT EXISTS monitors (
    id               BIGSERIAL PRIMARY KEY,
    url              TEXT NOT NULL,
    interval_seconds INT NOT NULL DEFAULT 30,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS check_results (
    id            BIGSERIAL PRIMARY KEY,
    monitor_id    BIGINT NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    checked_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    status_code   INT,
    latency_ms    INT NOT NULL,
    success       BOOLEAN NOT NULL,
    error_message TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_check_results_monitor_id ON check_results(monitor_id);
CREATE INDEX IF NOT EXISTS idx_check_results_checked_at ON check_results(checked_at DESC);

CREATE TABLE IF NOT EXISTS alert_rules (
    id              BIGSERIAL PRIMARY KEY,
    monitor_id      BIGINT NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    type            TEXT NOT NULL CHECK (type IN ('latency_above_ms', 'consecutive_failures')),
    threshold       INT NOT NULL CHECK (threshold > 0),
    is_firing       BOOLEAN NOT NULL DEFAULT false,
    last_value      INT,
    triggered_at    TIMESTAMPTZ,
    last_checked_at TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_alert_rules_monitor_id ON alert_rules(monitor_id);
