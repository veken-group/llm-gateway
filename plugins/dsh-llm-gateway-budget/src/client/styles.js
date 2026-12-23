export const css = `
.cb{--line:var(--dsw-alias-border-l2,#8884);--muted:var(--dsw-alias-label-secondary,#878b95);--accent:var(--dsw-alias-state-business-primary,#487bee);--tone:#199978;--cb-primary:#10b981;--cb-success:#16a34a;--cb-warning:#f59e0b;--cb-error:#e11d48;color:var(--dsw-alias-label-primary,CanvasText);font:inherit;font-size:13px;line-height:1.5;font-variant-numeric:tabular-nums;min-width:0;overflow-wrap:anywhere}
.cb[data-level=warn]{--tone:#cc8819}.cb[data-level=critical]{--tone:var(--dsw-alias-state-error-primary,#d54c4c)}.cb[data-level=off]{--tone:var(--muted)}
.cb button,.cb input,.cb select,button.cb{box-sizing:border-box;font-family:inherit;color:inherit;background:transparent;border:1px solid var(--line);border-radius:9px;padding:6px 10px;max-width:100%;min-width:0}
.cb option{background:var(--dsw-alias-bg-base,Canvas)}.cb button,button.cb{cursor:pointer}.cb button:disabled{opacity:.5;cursor:default}
.cb button:hover,button.cb:hover{background:var(--dsw-alias-interactive-bg-hover,#8881)}
.cb .primary{color:var(--accent);font-weight:600;border-color:currentColor}
.cb .row{display:flex;align-items:center;justify-content:space-between;gap:7px;flex-wrap:wrap}
.cb .row>span,.cb small{color:var(--muted);font-size:12px}.cb .stack,.cb.stack{display:grid;gap:10px;grid-template-columns:minmax(0,1fr)}
.cb .grid{display:grid;gap:10px;grid-template-columns:repeat(auto-fit,minmax(min(195px,100%),1fr))}
.cb .panel{padding:14px;border:1px solid var(--line);border-radius:14px}.cb .hero{font-size:29px;letter-spacing:-.03em;line-height:1.25}
.cb .track{display:block;height:4px;background:var(--line);border-radius:8px;overflow:hidden}.cb .track i{display:block;height:100%;background:var(--tone)}.cb .track.ghost{background:transparent}
.cb .quota{display:grid;gap:10px;grid-template-columns:minmax(0,1fr);align-content:start}.cb .quota .row{flex-wrap:nowrap;line-height:1.4}.cb .quota-title,.cb .quota-foot{white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.cb .dot{display:inline-block;flex:none;background:var(--tone);width:7px;height:7px;border-radius:50%}
.cb .badge{font-size:12px;color:var(--accent);background:color-mix(in srgb,currentColor 9%,transparent);padding:2px 7px;border-radius:6px}
.cb .error{color:var(--dsw-alias-state-error-primary,#d54c4c)}
.cb .seg{display:inline-flex;padding:2px;gap:2px;border:1px solid var(--line);border-radius:9px;background:color-mix(in srgb,var(--line) 22%,transparent);background-clip:padding-box}
.cb .seg button{border:none;border-radius:7px;padding:3px 9px;font-size:11px;line-height:1.4;color:var(--muted)}
.cb .seg button[aria-pressed=true]{background:var(--dsw-alias-bg-base,Canvas);color:var(--dsw-alias-label-primary,CanvasText);font-weight:600;box-shadow:0 1px 2px #0002}
.cb .kpi-wrap{container-type:inline-size;min-width:0;border:1px solid var(--line);border-radius:14px;overflow:hidden}
.cb .kpi-strip{display:grid;grid-template-columns:minmax(0,1fr)}
.cb .kpi-card{padding:14px;display:flex;align-items:flex-end;justify-content:space-between;gap:10px;min-width:0}
.cb .kpi-card+.kpi-card{border-top:1px solid var(--line)}
.cb .kpi-meta{min-width:0;flex:1;display:grid;gap:5px}
.cb .kpi-head{display:flex;align-items:center;gap:5px;color:var(--muted);font-size:12px;font-weight:500;min-width:0}
.cb .kpi-head span{white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.cb .kpi-head svg{flex:none;opacity:.72}
.cb .kpi-num{display:flex;align-items:baseline;gap:7px;flex-wrap:wrap}
.cb .kpi-val{font-size:21px;font-weight:700;letter-spacing:-.025em;line-height:1.15;color:var(--dsw-alias-label-primary,CanvasText)}
.cb .kpi-pill{display:inline-block;font-size:11px;font-weight:500;line-height:1.35;padding:1px 6px;border-radius:6px;border:1px solid color-mix(in srgb,currentColor 22%,transparent);background:color-mix(in srgb,currentColor 10%,transparent);color:var(--muted);white-space:nowrap}
.cb .kpi-pill[data-tone=success]{color:var(--cb-success)}.cb .kpi-pill[data-tone=error]{color:var(--cb-error)}
.cb .kpi-hint{font-size:11px;color:var(--muted);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.cb .kpi-spark{flex:none;overflow:visible;display:block;cursor:crosshair}
@container (min-width:440px){.cb .kpi-strip{grid-template-columns:repeat(2,minmax(0,1fr))}.cb .kpi-card:nth-child(2){border-top:none}.cb .kpi-card:nth-child(even){border-left:1px solid var(--line)}}
@container (min-width:860px){.cb .kpi-strip{grid-template-columns:repeat(4,minmax(0,1fr))}.cb .kpi-card+.kpi-card{border-top:none;border-left:1px solid var(--line)}}
button.cb.wide{display:grid;grid-template-columns:minmax(0,1fr);gap:6px;width:100%;text-align:left;font-size:12px}.cb.wide .row{flex-wrap:nowrap}.cb.wide small,.cb.wide strong{white-space:nowrap;overflow:hidden;text-overflow:ellipsis}.cb.wide .foot{gap:8px}.cb.wide .foot small{min-width:0;flex:1}
button.cb.rail{position:relative;width:36px;height:36px;padding:7px;display:grid;place-items:center;border:none}.cb.rail .dot{position:absolute;top:4px;right:4px}
dialog.cb{margin:auto;padding:20px;width:min(680px,92vw);max-height:86vh;overflow:auto;box-sizing:border-box;border:1px solid var(--line);border-radius:20px;background:var(--dsw-alias-bg-base,Canvas);box-shadow:0 18px 72px #0003}
dialog.cb::backdrop{background:#10152455}.cb label{display:grid;gap:5px;color:var(--muted)}.cb label input{color:var(--dsw-alias-label-primary,CanvasText)}
.cb .spin{display:inline-block;animation:cbspin 1s linear infinite}@keyframes cbspin{to{transform:rotate(360deg)}}
`
