export const money = (n,symbol) => n==null ? '—' : symbol+n.toLocaleString(undefined,{minimumFractionDigits:2,maximumFractionDigits:2})
export const costMoney = (n,symbol) => !Number.isFinite(n) ? '—' : n>0 && n<0.0001 ? '<'+symbol+'0.0001' : symbol+n.toFixed(4)
export const tokens = n => n?.toLocaleString() ?? '—'
export const compactTokens = n => {
  if (!Number.isFinite(n)) return '—'
  if (n>=1e9) return (n/1e9).toFixed(2)+'B'
  if (n>=1e6) return (n/1e6).toFixed(2)+'M'
  if (n>=1e3) return (n/1e3).toFixed(1)+'K'
  return Math.round(n).toLocaleString()
}
export const latency = ms => !Number.isFinite(ms) ? '—' : ms>=1000 ? (ms/1000).toFixed(2)+'s' : Math.round(ms)+'ms'
export const percent = n => n==null ? '—' : +(100*n).toFixed(1)+'%'
export const dateText = s => Date.parse(s) ? new Date(s).toLocaleString() : '—'
export function teamLeafName(fullName) {
  const segs = typeof fullName === 'string' ? fullName.trim().split(/\s*\/\s*/).filter(Boolean) : []
  if (!segs.length) return ''
  const last = segs[segs.length - 1]
  return last.replace(/[（(]直属[）)]$/, '').trim() || last
}
export function bucketTime(s,interval) {
  const ts = Date.parse(s)
  if (!Number.isFinite(ts)) return '—'
  const d = new Date(ts)
  return interval?.endsWith('d')
    ? d.toLocaleDateString([],{month:'numeric',day:'numeric'})
    : d.toLocaleTimeString([],{hour:'2-digit',minute:'2-digit'})
}
export function countdown(s,t) {
  const m = Math.ceil((Date.parse(s)-Date.now())/60000)
  if (!Number.isFinite(m)) return '—'
  return m<=0 ? t('due') : Math.ceil(m/(m>=1440?1440:m>=60?60:1))+t(m>=1440?'days':m>=60?'hours':'minutes')
}
export function level(b,c) {
  if (!b) return 'off'
  const crit=c?.criticalThresholdPct ?? 90, warn=c?.warnThresholdPct ?? 75
  const pct=typeof b.utilization==='number' ? b.utilization*100 : -1
  if (b.exceeded || pct>=crit) return 'critical'
  if (b.source==='unavailable') return 'off'
  return pct>=warn ? 'warn':'normal'
}
export function sparklineGeometry(data, width = 84, height = 32) {
  const vals = Array.isArray(data) ? data.filter(Number.isFinite) : []
  const pad = 3, w = Math.max(24, width), h = Math.max(16, height)
  if (!vals.length) return { line: '', area: '', pts: [], last: null, w, h, pad }
  const min = Math.min(...vals), max = Math.max(...vals), span = max - min
  const pts = vals.map((val, idx) => {
    const x = vals.length === 1 ? w / 2 : pad + (idx / (vals.length - 1)) * (w - pad * 2)
    const y = span === 0 ? (max === 0 ? h - pad : h / 2) : h - pad - ((val - min) / span) * (h - pad * 2)
    return { x: Math.round(x * 10) / 10, y: Math.round(y * 10) / 10 }
  })
  if (pts.length === 1) {
    const p = pts[0]
    return { line: `M ${pad} ${p.y} L ${w - pad} ${p.y}`, area: '', pts, last: p, w, h, pad }
  }
  let line = `M ${pts[0].x} ${pts[0].y}`
  for (let i = 1; i < pts.length; i++) {
    const prev = pts[i - 1], curr = pts[i]
    const mx = Math.round(((prev.x + curr.x) / 2) * 10) / 10
    line += ` C ${mx} ${prev.y}, ${mx} ${curr.y}, ${curr.x} ${curr.y}`
  }
  const first = pts[0], last = pts[pts.length - 1]
  return { line, area: `${line} L ${last.x} ${h - pad} L ${first.x} ${h - pad} Z`, pts, last, w, h, pad }
}
