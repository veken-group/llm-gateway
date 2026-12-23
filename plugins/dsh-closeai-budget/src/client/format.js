export const money = (n,symbol) => n==null ? '—' : symbol+n.toLocaleString(undefined,{minimumFractionDigits:2,maximumFractionDigits:2})
export const tokens = n => n?.toLocaleString() ?? '—'
export const percent = n => n==null ? '—' : +(100*n).toFixed(1)+'%'
export const dateText = s => Date.parse(s) ? new Date(s).toLocaleString() : '—'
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
