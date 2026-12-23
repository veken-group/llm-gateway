export const css = `
.cb{--line:var(--dsw-alias-border-l2,#8884);--muted:var(--dsw-alias-label-secondary,#878b95);--accent:var(--dsw-alias-state-business-primary,#487bee);--tone:#199978;color:var(--dsw-alias-label-primary,CanvasText);font:inherit;font-size:13px;line-height:1.5;font-variant-numeric:tabular-nums;min-width:0;overflow-wrap:anywhere}
.cb[data-level=warn]{--tone:#cc8819}.cb[data-level=critical]{--tone:var(--dsw-alias-state-error-primary,#d54c4c)}.cb[data-level=off]{--tone:var(--muted)}
.cb button,.cb input,.cb select,button.cb{box-sizing:border-box;font-family:inherit;color:inherit;background:transparent;border:1px solid var(--line);border-radius:9px;padding:6px 10px;max-width:100%;min-width:0}
.cb option{background:var(--dsw-alias-bg-base,Canvas)}.cb button,button.cb{cursor:pointer}.cb button:disabled{opacity:.5;cursor:default}
.cb button:hover,button.cb:hover{background:var(--dsw-alias-interactive-bg-hover,#8881)}
.cb .primary{color:var(--accent);font-weight:600;border-color:currentColor}
.cb .row{display:flex;align-items:center;justify-content:space-between;gap:7px;flex-wrap:wrap}
.cb .row>span,.cb small{color:var(--muted);font-size:12px}.cb .stack,.cb.stack{display:grid;gap:10px;grid-template-columns:minmax(0,1fr)}
.cb .grid{display:grid;gap:10px;grid-template-columns:repeat(auto-fit,minmax(min(195px,100%),1fr))}
.cb .panel{padding:14px;border:1px solid var(--line);border-radius:14px}.cb .hero{font-size:29px;letter-spacing:-.03em;line-height:1.25}
.cb .track{display:block;height:4px;background:var(--line);border-radius:8px;overflow:hidden}.cb .track i{display:block;height:100%;background:var(--tone)}
.cb .dot{display:inline-block;flex:none;background:var(--tone);width:7px;height:7px;border-radius:50%}
.cb .badge{font-size:12px;color:var(--accent);background:color-mix(in srgb,currentColor 9%,transparent);padding:2px 7px;border-radius:6px}
.cb .error{color:var(--dsw-alias-state-error-primary,#d54c4c)}
button.cb.wide{display:grid;grid-template-columns:minmax(0,1fr);gap:6px;width:100%;text-align:left;font-size:12px}.cb.wide .row{flex-wrap:nowrap}.cb.wide small,.cb.wide strong{white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
button.cb.rail{position:relative;width:36px;height:36px;padding:7px;display:grid;place-items:center;border:none}.cb.rail .dot{position:absolute;top:4px;right:4px}
dialog.cb{margin:auto;padding:20px;width:min(560px,92vw);max-height:86vh;overflow:auto;box-sizing:border-box;border:1px solid var(--line);border-radius:20px;background:var(--dsw-alias-bg-base,Canvas);box-shadow:0 18px 72px #0003}
dialog.cb::backdrop{background:#10152455}.cb label{display:grid;gap:5px;color:var(--muted)}.cb label input{color:var(--dsw-alias-label-primary,CanvasText)}
.cb .spin{display:inline-block;animation:cbspin 1s linear infinite}@keyframes cbspin{to{transform:rotate(360deg)}}
`
