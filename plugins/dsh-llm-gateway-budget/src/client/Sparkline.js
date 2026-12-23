import React from 'react'
import { compactTokens, costMoney, latency, percent, tokens, bucketTime, sparklineGeometry } from './format.js'

const el = React.createElement
const sparkColors = {
  primary: 'var(--cb-primary,#10b981)',
  success: 'var(--cb-success,#16a34a)',
  warning: 'var(--cb-warning,#f59e0b)',
  error: 'var(--cb-error,#e11d48)',
  tone: 'var(--tone,#199978)'
}

export function Sparkline({ id, data, color = 'primary', width = 84, height = 32, strokeWidth = 1.75, dotR = 2.25, activeIndex = -1, onHover }) {
  const g = sparklineGeometry(data, width, height)
  if (!g.line) return null
  const stroke = sparkColors[color] || sparkColors.primary
  const focus = activeIndex >= 0 && activeIndex < g.pts.length ? g.pts[activeIndex] : g.last
  const interactive = typeof onHover === 'function' && g.pts.length > 1
  function handleMove(event) {
    const rect = event.currentTarget.getBoundingClientRect?.()
    if (!rect || !rect.width) return
    const ratio = Math.min(1, Math.max(0, (event.clientX - rect.left) / rect.width))
    onHover(Math.round(ratio * (g.pts.length - 1)))
  }
  return el('svg', {
    width: g.w, height: g.h, viewBox: `0 0 ${g.w} ${g.h}`,
    className: 'kpi-spark', 'aria-hidden': true,
    onMouseMove: interactive ? handleMove : undefined,
    onMouseLeave: interactive ? () => onHover(-1) : undefined
  },
    el('defs', null,
      el('linearGradient', { id, x1: '0', y1: '0', x2: '0', y2: '1' },
        el('stop', { offset: '0%', stopColor: stroke, stopOpacity: '0.24' }),
        el('stop', { offset: '100%', stopColor: stroke, stopOpacity: '0' }))),
    g.area && el('path', { d: g.area, fill: `url(#${id})` }),
    activeIndex >= 0 && focus && el('line', {
      x1: focus.x, y1: g.pad, x2: focus.x, y2: g.h - g.pad,
      stroke, strokeWidth: 1, strokeOpacity: 0.35, strokeDasharray: '2 2'
    }),
    el('path', { d: g.line, fill: 'none', stroke, strokeWidth, strokeLinecap: 'round', strokeLinejoin: 'round' }),
    activeIndex >= 0 && focus && el('circle', { cx: focus.x, cy: focus.y, r: dotR + 2.2, fill: stroke, fillOpacity: 0.2 }),
    focus && el('circle', { cx: focus.x, cy: focus.y, r: activeIndex >= 0 ? dotR + 0.5 : dotR, fill: stroke }))
}

function kpiIcon(kind) {
  const props = { width: 13, height: 13, viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', strokeWidth: 1.8, strokeLinecap: 'round', strokeLinejoin: 'round', 'aria-hidden': true }
  if (kind === 'tokens') return el('svg', props, el('circle', { cx: 8, cy: 8, r: 6 }), el('path', { d: 'M18.09 10.37A6 6 0 1 1 10.34 18' }), el('path', { d: 'M7 6h1v4' }))
  if (kind === 'cache') return el('svg', props, el('path', { d: 'M13 2 3 14h9l-1 8 10-12h-9z' }))
  if (kind === 'requests') return el('svg', props, el('path', { d: 'M22 12h-4l-3 9L9 3l-3 9H2' }))
  return el('svg', props, el('path', { d: 'm12 14 4-4' }), el('path', { d: 'M3.34 19a10 10 0 1 1 17.32 0' }))
}

function KpiCard({ card, id, series, interval }) {
  const [hover, setHover] = React.useState(-1)
  const pt = hover >= 0 && hover < series.length ? series[hover] : null
  const hint = pt ? `${bucketTime(pt.timestamp, interval)} · ${card.pointText(pt)}` : card.hint
  return el('div', { className: 'kpi-card' },
    el('div', { className: 'kpi-meta' },
      el('div', { className: 'kpi-head' }, kpiIcon(card.key), el('span', null, card.label)),
      el('div', { className: 'kpi-num' },
        el('strong', { className: 'kpi-val' }, card.value),
        card.badge && el('span', { className: 'kpi-pill', 'data-tone': card.badgeTone || 'neutral' }, card.badge)),
      el('div', { className: 'kpi-hint', title: hint }, hint)),
    card.spark.length > 0 && el(Sparkline, {
      id, data: card.spark, color: card.color, width: 84, height: 32,
      activeIndex: hover, onHover: setHover
    }))
}

export function KpiStrip({ usage, symbol, t, idPrefix }) {
  const [picked, setPicked] = React.useState(null)
  const active = picked ?? (usage?.last24h?.requests > 0 ? 'last24h' : 'period')
  const u = usage?.[active] || usage?.period || usage?.last24h
  if (!u) return null
  const series = Array.isArray(u.series) ? u.series : []
  const okRate = u.requests > 0 && u.successRequests != null ? percent(u.successRequests / u.requests) : ''
  const cards = [
    {
      key: 'tokens',
      label: t('kpiTokens'),
      value: compactTokens(u.totalTokens),
      hint: `In ${compactTokens(u.inputTokens)} · Cache ${compactTokens(u.cachedTokens)} · Out ${compactTokens(u.outputTokens)}`,
      spark: series.map(p => p.totalTokens),
      color: 'primary',
      pointText: p => `${compactTokens(p.totalTokens)} (Cache ${compactTokens(p.cachedTokens)})`
    },
    {
      key: 'cache',
      label: t('kpiCache'),
      value: percent(u.cacheHitRate),
      badge: u.cachedTokens > 0 ? compactTokens(u.cachedTokens) : '',
      badgeTone: (u.cacheHitRate ?? 0) >= 0.5 ? 'success' : 'neutral',
      hint: t('kpiCacheHint'),
      spark: series.map(p => Math.round((p.cacheHitRate || 0) * 1000) / 10),
      color: 'success',
      pointText: p => `${percent(p.cacheHitRate)} · ${compactTokens(p.cachedTokens)}`
    },
    {
      key: 'requests',
      label: t('kpiRequests'),
      value: tokens(u.requests),
      badge: okRate,
      badgeTone: (u.errorRequests || 0) > 0 ? 'error' : 'success',
      hint: u.successRequests != null
        ? `${t('ok')} ${tokens(u.successRequests)} · 429: ${tokens(u.rateLimited429 ?? 0)} · ${t('err')} ${tokens(u.errorRequests ?? 0)}`
        : `${t('tokens')} ${compactTokens(u.totalTokens)}`,
      spark: series.map(p => p.requests),
      color: 'primary',
      pointText: p => `${tokens(p.requests)} ${t('reqsShort')}`
    },
    {
      key: 'cost',
      label: t('kpiCost'),
      value: costMoney(u.cost, symbol),
      badge: u.p95LatencyMs != null ? `P95 ${latency(u.p95LatencyMs)}` : '',
      badgeTone: 'neutral',
      hint: u.avgLatencyMs != null
        ? `Avg ${latency(u.avgLatencyMs)} · RPM ${(u.avgRpm ?? 0).toFixed(1)} · TPM ${compactTokens(u.avgTpm ?? 0)}`
        : `${t('requests')} ${tokens(u.requests)}`,
      spark: series.map(p => p.cost),
      color: 'warning',
      pointText: p => costMoney(p.cost, symbol)
    }
  ]
  return el('div', { className: 'stack' },
    el('div', { className: 'row' },
      el('strong', null, t('trends'), u.interval ? el('small', { style: { fontWeight: 400, marginLeft: 6 } }, u.interval) : null),
      el('div', { className: 'seg', role: 'group', 'aria-label': t('trends') },
        el('button', { type: 'button', 'aria-pressed': active === 'last24h', onClick: () => setPicked('last24h') }, t('range24h')),
        el('button', { type: 'button', 'aria-pressed': active === 'period', onClick: () => setPicked('period') }, t('rangePeriod')))),
    el('div', { className: 'kpi-wrap' },
      el('div', { className: 'kpi-strip' },
        ...cards.map(card => el(KpiCard, { key: card.key, card, id: `cb-sp-${idPrefix}-${card.key}`, series, interval: u.interval })))))
}
