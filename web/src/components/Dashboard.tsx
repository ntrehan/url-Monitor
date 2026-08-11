import { useEffect, useState } from 'react';
import { Line, Bar } from 'react-chartjs-2';
import type { ChartOptions, TooltipItem } from 'chart.js';
import { api } from '../api';
import type { CheckResult, Monitor } from '../types';

const TIMEFRAMES = [
  { value: 'recent', label: 'Last 50 checks' },
  { value: '15m', label: 'Last 15 min' },
  { value: '1h', label: 'Last 1 hour' },
  { value: '6h', label: 'Last 6 hours' },
  { value: '24h', label: 'Last 24 hours' },
] as const;

type Timeframe = (typeof TIMEFRAMES)[number]['value'];

// Nearest-rank percentile over an ascending-sorted array.
function percentile(sortedAsc: number[], p: number): number {
  if (sortedAsc.length === 0) return 0;
  const idx = Math.min(sortedAsc.length - 1, Math.max(0, Math.ceil((p / 100) * sortedAsc.length) - 1));
  return sortedAsc[idx];
}

export function Dashboard({ monitor }: { monitor: Monitor }) {
  const [results, setResults] = useState<CheckResult[]>([]);
  const [timeframe, setTimeframe] = useState<Timeframe>('recent');
  const [error, setError] = useState('');

  useEffect(() => {
    let cancelled = false;

    async function load() {
      try {
        const data =
          timeframe === 'recent'
            ? await api.getResults(monitor.id, { limit: 50 })
            : await api.getResults(monitor.id, { since: timeframe, limit: 2000 });
        if (!cancelled) {
          setResults(data);
          setError('');
        }
      } catch (e) {
        if (!cancelled) setError((e as Error).message);
      }
    }

    load();
    const interval = setInterval(load, 10000);
    return () => {
      cancelled = true;
      clearInterval(interval);
    };
  }, [monitor.id, timeframe]);

  const timeframeSelect = (
    <select value={timeframe} onChange={(e) => setTimeframe(e.target.value as Timeframe)}>
      {TIMEFRAMES.map((tf) => (
        <option key={tf.value} value={tf.value}>
          {tf.label}
        </option>
      ))}
    </select>
  );

  if (error) {
    return (
      <div className="dashboard">
        <div className="dashboard-toolbar">{timeframeSelect}</div>
        <p className="error">{error}</p>
      </div>
    );
  }
  if (results.length === 0) {
    return (
      <div className="dashboard">
        <div className="dashboard-toolbar">{timeframeSelect}</div>
        <p className="muted">No checks recorded in this window.</p>
      </div>
    );
  }

  const chronological = [...results].reverse();
  const labels = chronological.map((r) => new Date(r.checked_at).toLocaleTimeString());
  const successCount = chronological.filter((r) => r.success).length;
  const uptimePct = ((successCount / chronological.length) * 100).toFixed(1);

  const latenciesAsc = chronological.map((r) => r.latency_ms).sort((a, b) => a - b);
  const avgLatency = Math.round(latenciesAsc.reduce((sum, ms) => sum + ms, 0) / latenciesAsc.length);
  const p50 = percentile(latenciesAsc, 50);
  const p95 = percentile(latenciesAsc, 95);
  const p99 = percentile(latenciesAsc, 99);

  const dense = chronological.length > 200;

  const latencyData = {
    labels,
    datasets: [
      {
        label: 'Latency (ms)',
        data: chronological.map((r) => r.latency_ms),
        borderColor: '#4f7cff',
        backgroundColor: 'rgba(79, 124, 255, 0.15)',
        tension: 0.25,
        pointRadius: dense ? 0 : 2,
        fill: true,
      },
    ],
  };

  const lineOptions: ChartOptions<'line'> = {
    responsive: true,
    plugins: { legend: { display: false } },
    scales: { x: { ticks: { maxTicksLimit: 8 } } },
  };

  const healthData = {
    labels,
    datasets: [
      {
        label: 'Status',
        data: chronological.map(() => 1),
        backgroundColor: chronological.map((r) => (r.success ? '#22c55e' : '#ef4444')),
        barPercentage: 1,
        categoryPercentage: 1,
      },
    ],
  };

  const barOptions: ChartOptions<'bar'> = {
    responsive: true,
    plugins: {
      legend: { display: false },
      tooltip: {
        callbacks: {
          label: (ctx: TooltipItem<'bar'>) => (chronological[ctx.dataIndex].success ? 'ok' : 'fail'),
        },
      },
    },
    scales: {
      x: { ticks: { maxTicksLimit: 8 } },
      y: { display: false, max: 1 },
    },
  };

  return (
    <div className="dashboard">
      <div className="dashboard-toolbar">{timeframeSelect}</div>

      <div className="stat-row">
        <div className="stat">
          <span className="stat-value">{uptimePct}%</span>
          <span className="stat-label">Uptime ({chronological.length} checks)</span>
        </div>
        <div className="stat">
          <span className="stat-value">{avgLatency}ms</span>
          <span className="stat-label">Avg Latency</span>
        </div>
        <div className="stat">
          <span className="stat-value">{p50}ms</span>
          <span className="stat-label">p50</span>
        </div>
        <div className="stat">
          <span className="stat-value">{p95}ms</span>
          <span className="stat-label">p95</span>
        </div>
        <div className="stat">
          <span className="stat-value">{p99}ms</span>
          <span className="stat-label">p99</span>
        </div>
      </div>

      <h3>Latency</h3>
      <div className="chart-wrap">
        <Line data={latencyData} options={lineOptions} />
      </div>

      <h3>Health</h3>
      <div className="chart-wrap chart-wrap-short">
        <Bar data={healthData} options={barOptions} />
      </div>
    </div>
  );
}
