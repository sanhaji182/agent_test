// GoTest Agent Lite - Katalon-Style Lightweight Browser Recorder
'use strict';

const fs = require('fs');
const readline = require('readline');

const cfgPath = process.argv[2];
if (!cfgPath) {
  process.stderr.write('missing recorder config path\n');
  process.exit(2);
}
const cfg = JSON.parse(fs.readFileSync(cfgPath, 'utf8'));
const pw = require(cfg.playwright_core);

const steps = [];
let stopping = false;

function emit(obj) {
  process.stdout.write(JSON.stringify(obj) + '\n');
}

function addStep(step) {
  // Deduplicate consecutive fill on same selector
  const last = steps[steps.length - 1];
  if (last && step.action === 'fill' && last.action === 'fill' && last.selector === step.selector) {
    last.value = step.value;
    emit({ type: 'step', step: last, count: steps.length });
    return;
  }
  // Avoid redundant goto right after click caused by navigation if same URL already recorded
  if (last && step.action === 'goto' && last.action === 'goto' && last.url === step.url) {
    return;
  }
  steps.push(step);
  emit({ type: 'step', step, count: steps.length });
}

function relativizeURL(u) {
  if (!u || !cfg.base_url) return u;
  const base = String(cfg.base_url).replace(/\/+$/, '');
  if (!base) return u;
  if (u === base || u === base + '/') return '/';
  if (u.startsWith(base + '/')) return u.slice(base.length);
  return u;
}

(async () => {
  const launchOpts = { headless: false };
  if (cfg.chrome_path) launchOpts.executablePath = cfg.chrome_path;
  else if (cfg.chrome_channel) launchOpts.channel = cfg.chrome_channel;

  const browser = await pw.chromium.launch(launchOpts);
  const ctxOpts = { viewport: { width: 1280, height: 720 }, ignoreHTTPSErrors: true };
  if (cfg.storage_state && fs.existsSync(cfg.storage_state)) {
    ctxOpts.storageState = cfg.storage_state;
  }
  const context = await browser.newContext(ctxOpts);

  let finishResolve;
  const finishPromise = new Promise((r) => { finishResolve = r; });

  const rl = readline.createInterface({ input: process.stdin, crlfDelay: Infinity });
  rl.on('line', (line) => {
    try {
      const msg = JSON.parse(line);
      if (msg && msg.action === 'stop') {
        stopping = true;
        finishResolve();
      }
    } catch (_) {}
  });

  await context.exposeBinding('__gotestRecord', (_src, payload) => {
    if (!payload || !payload.action) return;
    addStep(payload);
  });

  await context.addInitScript(() => {
    function escapeAttrVal(v) {
      return String(v || '').replace(/\\/g, '\\\\').replace(/"/g, '\\"').replace(/\s+/g, ' ').trim();
    }

    function buildSelector(el) {
      if (!el || el.nodeType !== 1) return '';
      const testId = el.getAttribute('data-testid');
      if (testId) return `[data-testid="${escapeAttrVal(testId)}"]`;
      if (el.id) return `#${CSS.escape(el.id)}`;
      const tag = el.tagName.toLowerCase();
      const name = el.getAttribute('name');
      if (name) return `${tag}[name="${escapeAttrVal(name)}"]`;
      if (tag === 'input' || tag === 'textarea') {
        const ph = escapeAttrVal(el.getAttribute('placeholder'));
        if (ph && ph.length <= 45) return `${tag}[placeholder="${ph}"]`;
      }
      const aria = escapeAttrVal(el.getAttribute('aria-label'));
      if (aria && aria.length <= 45) return `[aria-label="${aria}"]`;
      if (['button', 'a', 'label', 'summary'].includes(tag) || ['button', 'tab', 'menuitem'].includes(el.getAttribute('role'))) {
        const txt = String(el.innerText || '').replace(/\s+/g, ' ').trim();
        if (txt.length > 0 && txt.length <= 42 && !txt.includes('"')) {
          return `text="${txt}"`;
        }
      }
      const parts = [];
      let cur = el;
      while (cur && cur.nodeType === 1 && parts.length < 4) {
        let part = cur.tagName.toLowerCase();
        if (cur.id) {
          parts.unshift(`#${CSS.escape(cur.id)}`);
          break;
        }
        const parent = cur.parentElement;
        if (parent) {
          const siblings = Array.from(parent.children).filter((c) => c.tagName === cur.tagName);
          if (siblings.length > 1) {
            part += `:nth-of-type(${siblings.indexOf(cur) + 1})`;
          }
        }
        parts.unshift(part);
        cur = parent;
      }
      return parts.join(' > ');
    }

    function updatePill(count) {
      let pill = document.getElementById('__gotest_rec_pill');
      if (!pill && document.body) {
        pill = document.createElement('div');
        pill.id = '__gotest_rec_pill';
        pill.style.cssText = 'position:fixed;bottom:14px;right:14px;z-index:2147483647;background:#111827;color:#fff;font:600 12px/1.3 system-ui,sans-serif;padding:8px 12px;border-radius:999px;border:1px solid #ef4444;box-shadow:0 8px 24px rgba(0,0,0,0.3);pointer-events:none;';
        document.body.appendChild(pill);
      }
      if (pill) pill.textContent = `● Recording (${count} steps)`;
    }

    let stepCount = 0;
    function send(payload) {
      stepCount++;
      updatePill(stepCount);
      if (window.__gotestRecord) window.__gotestRecord(payload);
    }

    window.addEventListener('DOMContentLoaded', () => updatePill(stepCount));

    function cleanText(s, maxLen = 35) {
      return String(s || '').replace(/\s+/g, ' ').trim().slice(0, maxLen);
    }

    function fieldLabel(el) {
      if (!el) return '';
      if (el.id) {
        const lbl = document.querySelector(`label[for="${CSS.escape(el.id)}"]`);
        if (lbl && lbl.innerText) return cleanText(lbl.innerText);
      }
      const wrapLbl = el.closest && el.closest('label');
      if (wrapLbl && wrapLbl.innerText) return cleanText(wrapLbl.innerText);
      return cleanText(el.getAttribute('aria-label') || el.getAttribute('placeholder') || el.getAttribute('title') || el.getAttribute('name') || '');
    }

    const interactiveSel = 'button, a, input, select, textarea, label, summary, [role="button"], [role="tab"], [role="menuitem"], [role="link"], [role="option"], [onclick]';
    const layoutSkipTags = new Set(['html', 'body', 'main', 'section', 'article', 'header', 'footer', 'nav', 'aside', 'form', 'ul', 'ol', 'table', 'thead', 'tbody', 'tr']);
    document.addEventListener('click', (e) => {
      const interactive = e.target && e.target.closest ? e.target.closest(interactiveSel) : null;
      const target = interactive || e.target;
      if (!target || target.nodeType !== 1 || (target.id && target.id.startsWith('__gotest'))) return;
      const tag = target.tagName.toLowerCase();
      if (!interactive) {
        if (layoutSkipTags.has(tag)) return;
        const isContainer = (target.children && target.children.length > 0);
        const rawTxt = cleanText(target.innerText || '', 80);
        const cursor = window.getComputedStyle ? window.getComputedStyle(target).cursor : '';
        if (cursor !== 'pointer' && (isContainer || rawTxt.length === 0 || String(target.innerText || '').trim().length > 60)) {
          return;
        }
      }
      if (tag === 'select') return;
      if (tag === 'input' && (target.type === 'checkbox' || target.type === 'radio')) return;
      const sel = buildSelector(target);
      if (!sel) return;
      const lbl = cleanText(target.innerText || target.value || target.getAttribute('aria-label') || target.getAttribute('title') || '');
      send({ name: lbl ? `Click "${lbl}"` : `Click ${sel}`, action: 'click', selector: sel });
    }, true);

    document.addEventListener('change', (e) => {
      const el = e.target;
      if (!el || (el.id && el.id.startsWith('__gotest'))) return;
      const sel = buildSelector(el);
      if (!sel) return;
      const tag = el.tagName.toLowerCase();
      const fLbl = fieldLabel(el);
      if (tag === 'select') {
        const opt = el.options && el.selectedIndex >= 0 ? el.options[el.selectedIndex] : null;
        const optText = opt ? cleanText(opt.textContent) : '';
        send({
          name: optText ? `Select "${optText}"` : (fLbl ? `Select ${fLbl}` : `Select ${sel}`),
          action: 'select',
          selector: sel,
          label: optText || undefined,
          value: el.value,
        });
      } else if (tag === 'input' && (el.type === 'checkbox' || el.type === 'radio')) {
        const stateLbl = el.checked ? 'Check' : 'Uncheck';
        send({ name: fLbl ? `${stateLbl} "${fLbl}"` : `${stateLbl} ${sel}`, action: el.checked ? 'check' : 'uncheck', selector: sel });
      } else if (tag === 'input' || tag === 'textarea') {
        const val = el.type === 'password' ? '${PASSWORD}' : el.value;
        send({ name: fLbl ? `Fill "${fLbl}"` : `Fill ${sel}`, action: 'fill', selector: sel, value: val });
      }
    }, true);

    document.addEventListener('keydown', (e) => {
      if (e.key === 'Enter' && e.target) {
        const sel = buildSelector(e.target);
        send({ name: 'Press Enter', action: 'press', selector: sel, key: 'Enter' });
      }
    }, true);
  });

  const page = await context.newPage();
  let skipFirstNav = !!cfg.skip_initial_goto;
  page.on('framenavigated', (frame) => {
    if (frame === page.mainFrame()) {
      const u = frame.url();
      if (u && u !== 'about:blank') {
        if (skipFirstNav) {
          skipFirstNav = false;
          return;
        }
        const relURL = relativizeURL(u);
        addStep({ name: `Open ${relURL}`, action: 'goto', url: relURL });
      }
    }
  });
  page.on('close', () => {
    if (!stopping) finishResolve();
  });
  browser.on('disconnected', () => {
    if (!stopping) finishResolve();
  });

  await page.goto(cfg.url, { waitUntil: 'domcontentloaded' }).catch(() => {});
  emit({ type: 'ready', url: cfg.url });

  await finishPromise;
  await browser.close().catch(() => {});
  rl.close();
  emit({ type: 'done', steps });
})().catch((err) => {
  emit({ type: 'error', error: err && err.message ? err.message : String(err), steps });
  process.exit(1);
});
