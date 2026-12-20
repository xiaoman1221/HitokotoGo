import { useEffect } from "react";

import { useStatsStore } from "../stores/stats";

function formatNumber(value: unknown): string {
  const number = Number(value);
  return Number.isFinite(number) ? number.toLocaleString() : "-";
}

function clockLabel(timestamp: number): string {
  return new Date(timestamp * 1000).toLocaleTimeString("zh-CN", { hour: "2-digit", minute: "2-digit", hour12: false });
}

export function StatsPage() {
  const data = useStatsStore((state) => state.data);
  const error = useStatsStore((state) => state.error);
  const load = useStatsStore((state) => state.load);

  useEffect(() => {
    void load();
    const timer = window.setInterval(() => void load(), 60000);
    return () => window.clearInterval(timer);
  }, [load]);

  const series = data?.request_series ?? [];
  const maxRequests = Math.max(0, ...series.map((point) => point.requests));
  const scaleMax = Math.max(4, Math.ceil(maxRequests / 4) * 4);
  const recentTotal = series.reduce((sum, point) => sum + point.requests, 0);
  const peak = series.reduce((best, point) => (point.requests > best.requests ? point : best), { timestamp: 0, requests: 0 });

  const chartLeft = 42;
  const chartRight = 704;
  const chartTop = 14;
  const chartBottom = 146;
  const chartWidth = chartRight - chartLeft;
  const chartHeight = chartBottom - chartTop;
  const points = series.map((point, index) => ({
    ...point,
    x: series.length > 1 ? chartLeft + (index / (series.length - 1)) * chartWidth : chartLeft,
    y: chartBottom - (point.requests / scaleMax) * chartHeight,
  }));
  const linePath = points.map((point, index) => `${index === 0 ? "M" : "L"} ${point.x.toFixed(1)} ${point.y.toFixed(1)}`).join(" ");
  const areaPath = points.length > 0 ? `${linePath} L ${points.at(-1)!.x.toFixed(1)} ${chartBottom} L ${points[0]!.x.toFixed(1)} ${chartBottom} Z` : "";
  const labelIndexes = series.length > 0 ? [...new Set([0, Math.floor((series.length - 1) / 3), Math.floor(((series.length - 1) * 2) / 3), series.length - 1])] : [];
  const maxCategory = Math.max(1, ...(data?.categories.map((category) => category.count) ?? []));

  return (
    <>
      <header className="site-header">
        <a className="wordmark" href="/">Hitokoto<strong>Go</strong></a>
        <nav className="nav">
          <a href="/"><span>← 返回</span></a>
        </nav>
      </header>

      <main className="stats">
        <header className="stats-hero">
          <p className="kicker mono">Stats&nbsp;//&nbsp;数据概览</p>
          <h1 className="stats-title">统计</h1>
          <p className="stats-subtitle mono">句子包 v<span id="bundle-version">{data?.bundle_version || "-"}</span>&nbsp;·&nbsp;©2026 Powered By 小满1221&nbsp;·&nbsp;<a href="https://github.com/xiaoman1221/HitokotoGo" target="_blank" rel="noopener noreferrer">开放源代码 ↗</a></p>
        </header>

        <section className="stats-overview">
          <div className="panel panel-total">
            <p className="panel-label mono">句子总数 / Total</p>
            <p className="total-number" id="total-number">{data ? formatNumber(data.total) : "—"}</p>
            <p className="panel-note">按 12 个分类实时统计，数据来自 hitokoto.cn</p>
          </div>
          <div className="panel panel-status">
            <div className="status-row">
              <span className="mono">累计查询</span>
              <span className="status-value mono" id="total-queries">{data ? formatNumber(data.total_queries) : "-"}</span>
            </div>
            <div className="status-row">
              <span className="mono">实时请求 / 分</span>
              <span className="status-value mono" id="rpm">{data ? formatNumber(Math.round(data.load_1)) : "-"}</span>
            </div>
            <div className="status-row">
              <span className="mono">负载 load&nbsp;<span className="dim">1 / 5 / 15</span></span>
              <span className="status-value mono" id="load">{data ? `${data.load_1 != null ? data.load_1.toFixed(2) : "-"} / ${data.load_5 != null ? data.load_5.toFixed(2) : "-"} / ${data.load_15 != null ? data.load_15.toFixed(2) : "-"}` : "-"}</span>
            </div>
            <div className="status-row">
              <span className="mono">内存占用</span>
              <span className="status-value mono" id="memory">{data ? `${data.memory_mb != null ? data.memory_mb.toFixed(1) : "-"} MB` : "-"}</span>
            </div>
          </div>
        </section>

        <section className="trend-section">
          <p className="kicker mono">Traffic&nbsp;//&nbsp;近 15 分钟</p>
          <div className="trend-panel">
            <div className="trend-header">
              <div>
                <h2 className="trend-title">每分钟请求趋势</h2>
                <p className="trend-note">按自然分钟统计 /v2 与 /api/v1/quote 请求数</p>
              </div>
              <dl className="trend-summary">
                <div><dt>当前分钟</dt><dd>{series.at(-1)?.requests ?? 0}</dd></div>
                <div><dt>峰值 / 分</dt><dd>{peak.requests}</dd></div>
                <div><dt>近 15 分钟</dt><dd>{recentTotal}</dd></div>
              </dl>
            </div>
            <svg className="trend-chart" viewBox="0 0 720 180" role="img" aria-label="近 15 分钟每分钟请求趋势折线图" preserveAspectRatio="none">
              {[0, 0.5, 1].map((ratio) => {
                const y = chartBottom - ratio * chartHeight;
                return (
                  <g key={ratio}>
                    <line className="trend-grid" x1={chartLeft} x2={chartRight} y1={y} y2={y} />
                    <text className="trend-axis" x={chartLeft - 9} y={y + 3} textAnchor="end">{Math.round(scaleMax * ratio)}</text>
                  </g>
                );
              })}
              {areaPath && <path className="trend-area" d={areaPath} />}
              {linePath && <path className="trend-line" d={linePath} />}
              {points.map((point) => (
                <circle className="trend-dot" key={point.timestamp} cx={point.x} cy={point.y} r="3.1">
                  <title>{clockLabel(point.timestamp)} · {point.requests} 次请求</title>
                </circle>
              ))}
              {labelIndexes.map((index) => {
                const point = points[index];
                if (!point) return null;
                return <text className="trend-axis" key={point.timestamp} x={point.x} y="168" textAnchor={index === 0 ? "start" : index === series.length - 1 ? "end" : "middle"}>{clockLabel(point.timestamp)}</text>;
              })}
            </svg>
          </div>
        </section>

        <section className="category-section">
          <p className="kicker mono">Categories&nbsp;//&nbsp;<span id="category-count">{data ? data.categories.length : "-"}</span>&nbsp;个分类</p>
          <div id="category-list" className="category-list">
            {!data && !error && <p className="loading">正在加载统计数据…</p>}
            {error && <p className="error-msg">加载失败: {error}</p>}
            {data?.categories.map((category) => (
              <div className="category-row" key={category.key}>
                <span className="category-key">{category.key}</span>
                <div className="category-main">
                  <span className="category-name">{category.name}</span>
                  <span className="category-desc">{category.desc}</span>
                  <span className="category-meter" aria-hidden="true"><span style={{ width: `${Math.max(2, (category.count / maxCategory) * 100)}%` }} /></span>
                </div>
                <span className="category-count">{formatNumber(category.count)}</span>
              </div>
            ))}
          </div>
        </section>
      </main>
    </>
  );
}
