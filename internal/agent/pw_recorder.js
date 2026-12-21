// GoTest Agent Lite - Precision Interactive Browser Recorder (Cursor + Keyboard + Smart Nav)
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
let isPaused = false;
let lastUserActionAt = 0;
let lastClickMeta = { selector: '', at: 0 };
let lastKnownURL = '';

function emit(obj) {
  process.stdout.write(JSON.stringify(obj) + '\n');
}

function isInteractionAction(act) {
  return ['click', 'dblclick', 'fill', 'press', 'select', 'check', 'uncheck', 'assert_text', 'assert_visible', 'assert_value', 'assert_url', 'screenshot'].includes(act);
}

function addStep(step) {
  const now = Date.now();
  if (step.action === '__undo') {
    if (steps.length > 0) steps.pop();
    emit({ type: 'sync', steps, count: steps.length });
    return;
  }
  if (step.action === '__stop') {
    stopping = true;
    setTimeout(() => finishResolve(), 80);
    return;
  }
  if (step.action === '__set_paused') {
    isPaused = !!step.paused;
    return;
  }
  if (isInteractionAction(step.action)) {
    lastUserActionAt = now;
  }

  // Merge consecutive fill updates on the exact same selector
  const last = steps[steps.length - 1];
  if (last && step.action === 'fill' && last.action === 'fill' && last.selector === step.selector) {
    last.value = step.value;
    last.name = step.name || last.name;
    if (step.fallbacks) last.fallbacks = step.fallbacks;
    if (step.secret) last.secret = true;
    emit({ type: 'step', step: last, count: steps.length, replace_last: 1 });
    return;
  }

  // Coalesce redundant focus click immediately followed by fill on the exact same selector
  if (last && step.action === 'fill' && last.action === 'click' && last.selector === step.selector) {
    steps[steps.length - 1] = step;
    emit({ type: 'step', step, count: steps.length, replace_last: 1 });
    return;
  }

  // Fold double-click into a single dblclick step (pop up to 2 trailing clicks on same selector)
  if (step.action === 'dblclick') {
    let popped = 0;
    while (
      popped < 2 &&
      steps.length > 0 &&
      steps[steps.length - 1].action === 'click' &&
      steps[steps.length - 1].selector === step.selector
    ) {
      steps.pop();
      popped++;
    }
    steps.push(step);
    emit({ type: 'step', step, count: steps.length, replace_last: popped });
    return;
  }

  // Avoid duplicate rapid click noise ONLY if not intentionally double-clicking
  if (step.action === 'click') {
    lastClickMeta = { selector: step.selector, at: now };
  }

  // Collapse chained wait_for_url redirects into the final destination URL
  if (last && step.action === 'wait_for_url' && last.action === 'wait_for_url') {
    if (last.url === step.url) return;
    steps[steps.length - 1] = step;
    emit({ type: 'step', step, count: steps.length, replace_last: 1 });
    return;
  }

  // Avoid consecutive identical goto
  if (last && step.action === 'goto' && last.action === 'goto' && last.url === step.url) {
    return;
  }

  steps.push(step);
  emit({ type: 'step', step, count: steps.length, replace_last: 0 });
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
  const launchOpts = { headless: !!cfg.headless };
  if (cfg.chrome_path) launchOpts.executablePath = cfg.chrome_path;
  else if (cfg.chrome_channel) launchOpts.channel = cfg.chrome_channel;
  if (process.platform === 'linux') {
    const args = ['--disable-dev-shm-usage'];
    if (process.env.GOTEST_CHROME_NO_SANDBOX === 'true' || fs.existsSync('/.dockerenv')) {
      args.push('--no-sandbox', '--disable-setuid-sandbox');
    }
    launchOpts.args = args;
  }

  const browser = await pw.chromium.launch(launchOpts);
  const vpWidth = cfg.viewport_width > 0 ? cfg.viewport_width : 1440;
  const vpHeight = cfg.viewport_height > 0 ? cfg.viewport_height : 900;
  const ctxOpts = { viewport: { width: vpWidth, height: vpHeight }, ignoreHTTPSErrors: true };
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
    if (payload.action === '__stop') {
      stopping = true;
      setTimeout(() => finishResolve(), 80);
      return;
    }
    addStep(payload);
  });

  await context.exposeBinding('__gotestGetState', () => ({
    count: steps.length,
    paused: isPaused,
  }));

  await context.addInitScript((initOpts) => {
    const recordPasswords = !!(initOpts && initOpts.recordPasswords);
    const baseURL = (initOpts && initOpts.baseURL) ? String(initOpts.baseURL).replace(/\/+$/, '') : '';
    const DYNAMIC_CLASSES = new Set([
      'active', 'show', 'open', 'focus', 'focused', 'hover', 'selected',
      'disabled', 'in', 'fade', 'collapsing', 'collapsed', 'is-active', 'is-open',
    ]);
    const INTERACTIVE_SEL = 'button, a, input, select, textarea, label, summary, [role="button"], [role="tab"], [role="menuitem"], [role="link"], [role="option"], [onclick]';
    const LAYOUT_SKIP_TAGS = new Set(['html', 'body', 'main', 'section', 'article', 'header', 'footer', 'nav', 'aside', 'form', 'ul', 'ol', 'table', 'thead', 'tbody', 'tr']);

    function isRecorderUI(el) {
      if (!el) return false;
      const node = el.nodeType === 1 ? el : el.parentElement;
      if (!node) return false;
      if (node.id && node.id.startsWith('__gotest')) return true;
      return !!(node.closest && node.closest('[data-gotest-ui="1"], [id^="__gotest"]'));
    }

    function relativizeInPage(u) {
      if (!u) return '/';
      if (baseURL && (u === baseURL || u === baseURL + '/')) return '/';
      if (baseURL && u.startsWith(baseURL + '/')) return u.slice(baseURL.length);
      try {
        const parsed = new URL(u);
        return (parsed.pathname || '/') + (parsed.search || '');
      } catch (_) {
        return u;
      }
    }

    function escapeAttrVal(v) {
      return String(v || '').replace(/\\/g, '\\\\').replace(/"/g, '\\"').replace(/\s+/g, ' ').trim();
    }

    function isStableID(id) {
      if (!id) return false;
      if (id.startsWith('__gotest')) return false;
      if (/^\d+$/.test(id)) return false;
      if (/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-/i.test(id)) return false;
      if (id.length > 64) return false;
      return true;
    }

    function isUniqueCSS(sel, el) {
      if (!sel || !el) return false;
      try {
        const list = document.querySelectorAll(sel);
        return list.length === 1 && list[0] === el;
      } catch (_) {
        return false;
      }
    }

    function isUniqueText(txt, el) {
      if (!txt || !el || !document.body) return false;
      const low = txt.toLowerCase();
      // Check all interactive or compact text-bearing elements (including hidden ones!)
      const candidates = document.querySelectorAll('button, a, label, summary, [role], span, p, div, li, h1, h2, h3, h4, h5, h6, td, th, strong, b, em');
      let matchCount = 0;
      let includesSelf = false;
      for (const node of candidates) {
        if (isRecorderUI(node)) continue;
        const norm = String(node.textContent || '').replace(/\s+/g, ' ').trim().toLowerCase();
        if (!norm.includes(low)) continue;
        // Skip wrapper containers that have a child also matching the text (Playwright leaf-matching rule)
        let hasMatchingChild = false;
        for (const ch of node.children) {
          const chNorm = String(ch.textContent || '').replace(/\s+/g, ' ').trim().toLowerCase();
          if (chNorm.includes(low)) {
            hasMatchingChild = true;
            break;
          }
        }
        if (hasMatchingChild) continue;
        matchCount++;
        if (node === el || el.contains(node)) {
          includesSelf = true;
        }
        if (matchCount > 1) return false;
      }
      return matchCount === 1 && includesSelf;
    }

    function stableClasses(el) {
      if (!el.classList || el.classList.length === 0) return [];
      const out = [];
      for (const c of el.classList) {
        if (!c || c.startsWith('__gotest')) continue;
        if (DYNAMIC_CLASSES.has(c)) continue;
        if (/^[a-zA-Z_-][a-zA-Z0-9_-]{1,35}$/.test(c)) {
          out.push(c);
          if (out.length >= 2) break;
        }
      }
      return out;
    }

    function nodeSegment(node, includeClasses) {
      const tag = node.tagName.toLowerCase();
      let seg = tag;
      if (includeClasses) {
        const cls = stableClasses(node);
        if (cls.length > 0) {
          seg += '.' + cls.map((c) => CSS.escape(c)).join('.');
        }
      }
      const parent = node.parentElement;
      if (parent) {
        const sameTag = Array.from(parent.children).filter((c) => c.tagName === node.tagName);
        if (sameTag.length > 1) {
          seg += `:nth-of-type(${sameTag.indexOf(node) + 1})`;
        }
      }
      return seg;
    }

    function buildUniqueCSSPath(el, forceNthOnly) {
      const parts = [];
      let cur = el;
      let depth = 0;
      while (cur && cur.nodeType === 1 && depth < 12) {
        if (cur === document.documentElement) break;
        if (!forceNthOnly && isStableID(cur.id)) {
          const idSel = `#${CSS.escape(cur.id)}`;
          if (isUniqueCSS(idSel, cur)) {
            parts.unshift(idSel);
            const full = parts.join(' > ');
            if (isUniqueCSS(full, el)) return full;
            break;
          }
        }
        parts.unshift(nodeSegment(cur, !forceNthOnly));
        const candidate = parts.join(' > ');
        if (isUniqueCSS(candidate, el)) return candidate;
        cur = cur.parentElement;
        depth++;
      }
      return parts.join(' > ');
    }

    function cleanNorm(s) {
      return String(s || '').replace(/\s+/g, ' ').trim();
    }

    function isGoodAnchorText(t) {
      if (!t || t.length < 2 || t.length > 55) return false;
      if (t.includes('"') || t.includes('\\') || t.includes('\n')) return false;
      return /[A-Za-zÀ-ÿ]{2,}/.test(t);
    }

    function buildRelativeCSS(container, el) {
      if (!container || !el || el === container) return '';
      const tag = el.tagName.toLowerCase();
      const cls = stableClasses(el);
      if (cls.length > 0) {
        const clsSel = tag + '.' + cls.map((c) => CSS.escape(c)).join('.');
        try {
          const list = container.querySelectorAll(clsSel);
          if (list.length === 1 && list[0] === el) return clsSel;
        } catch (_) {}
      }
      const parts = [];
      let cur = el;
      let depth = 0;
      while (cur && cur !== container && cur.nodeType === 1 && depth < 6) {
        parts.unshift(nodeSegment(cur, true));
        const rel = parts.join(' > ');
        try {
          const list = container.querySelectorAll(rel);
          if (list.length === 1 && list[0] === el) return rel;
        } catch (_) {}
        cur = cur.parentElement;
        depth++;
      }
      return parts.join(' > ') || tag;
    }

    function buildSemanticRowSelector(el) {
      if (!el || !el.closest) return '';
      const row = el.closest('tr, li, [role="row"], [role="listitem"], .list-group-item');
      if (!row || isRecorderUI(row)) return '';

      const rowTag = row.tagName.toLowerCase();
      const rowCls = stableClasses(row);
      let rowBase = rowTag + (rowCls.length ? '.' + rowCls.map((c) => CSS.escape(c)).join('.') : '');
      const parent = row.parentElement;
      if (parent && !isRecorderUI(parent)) {
        const pTag = parent.tagName.toLowerCase();
        const pCls = stableClasses(parent);
        if ((pTag === 'ul' || pTag === 'ol' || pTag === 'tbody') && pCls.length > 0) {
          rowBase = `${pTag}.${pCls.map((c) => CSS.escape(c)).join('.')} > ${rowBase}`;
        }
      }

      let allRows = [];
      try {
        allRows = Array.from(document.querySelectorAll(rowBase)).filter((r) => !isRecorderUI(r));
      } catch (_) {
        return '';
      }
      const isUniqueRowAnchor = (txt) => {
        if (!isGoodAnchorText(txt)) return false;
        const matches = allRows.filter((r) => cleanNorm(r.textContent).includes(txt));
        return matches.length === 1 && matches[0] === row;
      };

      let anchorText = '';
      const selfTxt = cleanNorm(el.innerText);
      if (isUniqueRowAnchor(selfTxt)) {
        anchorText = selfTxt;
      } else {
        const candidates = row.querySelectorAll('b, strong, a, .nm, td, th, span, p, div');
        for (const node of candidates) {
          if (isRecorderUI(node)) continue;
          const t = cleanNorm(node.innerText);
          if (!isGoodAnchorText(t)) continue;
          let childHasSame = false;
          for (const ch of node.children) {
            if (cleanNorm(ch.innerText).includes(t)) {
              childHasSame = true;
              break;
            }
          }
          if (childHasSame) continue;
          if (isUniqueRowAnchor(t)) {
            anchorText = t;
            break;
          }
        }
      }
      if (!anchorText) return '';

      const anchorEsc = escapeAttrVal(anchorText);
      const rowExpr = `${rowBase}:has-text("${anchorEsc}")`;
      if (el === row) return rowExpr;
      const inner = buildRelativeCSS(row, el);
      if (!inner) return '';
      return `${rowExpr} >> ${inner}`;
    }

    function buildSelectorWithFallbacks(el) {
      if (!el || el.nodeType !== 1 || isRecorderUI(el)) return { selector: '', fallbacks: undefined };
      const struct = buildUniqueCSSPath(el, false);
      const nth = buildUniqueCSSPath(el, true);
      const pushFallback = (primary, candidates) => {
        const fb = [];
        for (const c of candidates) {
          if (c && c !== primary && !fb.includes(c)) fb.push(c);
          if (fb.length >= 2) break;
        }
        return { selector: primary, fallbacks: fb.length > 0 ? fb : undefined };
      };

      // 1. Test ID attributes
      for (const attr of ['data-testid', 'data-test', 'data-cy']) {
        const v = el.getAttribute(attr);
        if (v) {
          const sel = `[${attr}="${escapeAttrVal(v)}"]`;
          if (isUniqueCSS(sel, el)) return pushFallback(sel, [struct]);
        }
      }

      // 2. Clean unique #id
      if (isStableID(el.id)) {
        const idSel = `#${CSS.escape(el.id)}`;
        if (isUniqueCSS(idSel, el)) return pushFallback(idSel, [nth]);
      }

      const tag = el.tagName.toLowerCase();

      // 3. Unique name attribute (include value for radio/checkbox)
      const name = el.getAttribute('name');
      if (name) {
        const escapedName = escapeAttrVal(name);
        if (tag === 'input' && (el.type === 'radio' || el.type === 'checkbox') && el.value) {
          const rSel = `${tag}[name="${escapedName}"][value="${escapeAttrVal(el.value)}"]`;
          if (isUniqueCSS(rSel, el)) return pushFallback(rSel, [struct]);
        }
        const nSel = `${tag}[name="${escapedName}"]`;
        if (isUniqueCSS(nSel, el)) return pushFallback(nSel, [struct]);
      }

      // 4. Unique clean anchor href
      if (tag === 'a') {
        const href = el.getAttribute('href');
        if (href && href !== '#' && !href.startsWith('javascript:') && href.length <= 90) {
          const hSel = `a[href="${escapeAttrVal(href)}"]`;
          if (isUniqueCSS(hSel, el)) {
            const cands = [];
            if (baseURL && href.startsWith(baseURL + '/')) {
              const rel = href.slice(baseURL.length);
              const suffixSel = `a[href$="${escapeAttrVal(rel)}"]`;
              if (isUniqueCSS(suffixSel, el)) cands.push(suffixSel);
            }
            cands.push(struct);
            return pushFallback(hSel, cands);
          }
        }
      }

      // 5. Unique placeholder / aria-label
      if (tag === 'input' || tag === 'textarea') {
        const ph = escapeAttrVal(el.getAttribute('placeholder'));
        if (ph && ph.length <= 45) {
          const pSel = `${tag}[placeholder="${ph}"]`;
          if (isUniqueCSS(pSel, el)) return pushFallback(pSel, [struct]);
        }
      }
      const aria = escapeAttrVal(el.getAttribute('aria-label'));
      if (aria && aria.length <= 45) {
        const aSel = `${tag}[aria-label="${aria}"]`;
        if (isUniqueCSS(aSel, el)) return pushFallback(aSel, [struct]);
      }

      // 6. text="..." ONLY when truly unique across entire DOM (including hidden elements)
      if (['button', 'a', 'label', 'summary'].includes(tag) || ['button', 'tab', 'menuitem', 'link'].includes(el.getAttribute('role'))) {
        const txt = String(el.innerText || '').replace(/\s+/g, ' ').trim();
        if (txt.length > 0 && txt.length <= 42 && !txt.includes('"') && isUniqueText(txt, el)) {
          return pushFallback(`text="${txt}"`, [struct]);
        }
      }

      // 7. Semantic Row/List Anchor (e.g. DataTables row or dashboard legend item)
      const semantic = buildSemanticRowSelector(el);
      if (semantic) {
        return pushFallback(semantic, [struct, nth]);
      }

      // 8. Ancestor-anchored unique CSS path
      if (isUniqueCSS(struct, el)) return pushFallback(struct, [nth]);

      // 9. Guaranteed unique nth-of-type fallback
      return pushFallback(nth, []);
    }

    function buildSelector(el) {
      return buildSelectorWithFallbacks(el).selector;
    }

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

    // Live UI Overlays & Floating Quick-Assert Toolbar
    let lastStatusText = 'Ready';
    let stepCount = 0;
    let recMode = 'record'; // record | assert_text | assert_visible
    let localPaused = false;

    function syncBarStyles(bar) {
      if (!bar) return;
      const modeBtns = bar.querySelectorAll('[data-gt-mode]');
      modeBtns.forEach((b) => {
        const m = b.getAttribute('data-gt-mode');
        const active = !localPaused && recMode === m;
        let activeBg = '#27272a';
        let activeFg = '#fafafa';
        let activeBdr = '#52525b';
        if (m === 'record') { activeBg = '#dc2626'; activeFg = '#fff'; activeBdr = '#ef4444'; }
        if (m === 'assert_text') { activeBg = '#059669'; activeFg = '#fff'; activeBdr = '#10b981'; }
        if (m === 'assert_visible') { activeBg = '#0284c7'; activeFg = '#fff'; activeBdr = '#38bdf8'; }
        b.style.background = active ? activeBg : 'transparent';
        b.style.color = active ? activeFg : '#d4d4d8';
        b.style.borderColor = active ? activeBdr : 'transparent';
      });
      const pauseBtn = bar.querySelector('[data-gt-act="pause"]');
      if (pauseBtn) {
        pauseBtn.textContent = localPaused ? '▶ Resume' : '⏸ Pause';
        pauseBtn.style.background = localPaused ? '#d97706' : 'transparent';
        pauseBtn.style.color = localPaused ? '#fff' : '#d4d4d8';
      }
    }

    function updatePillText(pill) {
      if (!pill) return;
      if (localPaused) {
        pill.textContent = `⏸ Paused (${stepCount})`;
        return;
      }
      if (recMode === 'assert_text') {
        pill.textContent = `✓ Pick Element to Assert Text (${stepCount})`;
        return;
      }
      if (recMode === 'assert_visible') {
        pill.textContent = `👁 Pick Element to Assert Visible (${stepCount})`;
        return;
      }
      pill.textContent = recordPasswords
        ? `● Rec (${stepCount}) · Vault · ${lastStatusText}`
        : `● Rec (${stepCount}) · ${lastStatusText}`;
    }

    function ensureOverlays() {
      if (!document.body) return {};
      let bar = document.getElementById('__gotest_rec_bar');
      if (!bar) {
        bar = document.createElement('div');
        bar.id = '__gotest_rec_bar';
        bar.setAttribute('data-gotest-ui', '1');
        bar.style.cssText = 'position:fixed;bottom:14px;left:50%;transform:translateX(-50%);z-index:2147483647;background:rgba(9,9,11,0.94);color:#fafafa;font:600 11.5px/1.25 system-ui,-apple-system,sans-serif;padding:5px 7px;border-radius:999px;border:1px solid rgba(255,255,255,0.16);box-shadow:0 12px 32px rgba(0,0,0,0.45);display:flex;align-items:center;gap:4px;pointer-events:auto;backdrop-filter:blur(8px);max-width:96vw;overflow-x:auto;';

        const pill = document.createElement('span');
        pill.id = '__gotest_rec_pill';
        pill.setAttribute('data-gotest-ui', '1');
        pill.style.cssText = 'padding:4px 8px;color:#fca5a5;white-space:nowrap;max-width:210px;overflow:hidden;text-overflow:ellipsis;user-select:none;';
        bar.appendChild(pill);

        const mkBtn = (text, attrs, title) => {
          const btn = document.createElement('button');
          btn.type = 'button';
          btn.setAttribute('data-gotest-ui', '1');
          btn.textContent = text;
          btn.title = title || text;
          Object.entries(attrs).forEach(([k, v]) => btn.setAttribute(k, v));
          btn.style.cssText = 'appearance:none;border:1px solid transparent;background:transparent;color:#d4d4d8;font:600 11px/1 system-ui,sans-serif;padding:5px 8px;border-radius:999px;cursor:pointer;white-space:nowrap;';
          return btn;
        };

        bar.appendChild(mkBtn('● Rec', { 'data-gt-mode': 'record' }, 'Record interactions'));
        bar.appendChild(mkBtn('✓ Assert Text', { 'data-gt-mode': 'assert_text' }, 'Click any element to assert its text/value (Alt+T or Alt+Click)'));
        bar.appendChild(mkBtn('👁 Visible', { 'data-gt-mode': 'assert_visible' }, 'Click any element to assert visible (Alt+V)'));
        bar.appendChild(mkBtn('🔗 URL', { 'data-gt-act': 'assert_url' }, 'Assert current URL (Alt+U)'));
        bar.appendChild(mkBtn('📷 Shot', { 'data-gt-act': 'screenshot' }, 'Capture evidence screenshot (Alt+S)'));
        bar.appendChild(mkBtn('⏸ Pause', { 'data-gt-act': 'pause' }, 'Pause/Resume recording'));
        bar.appendChild(mkBtn('↩ Undo', { 'data-gt-act': 'undo' }, 'Undo last captured step'));
        const stopBtn = mkBtn('■ Stop', { 'data-gt-act': 'stop' }, 'Finish recording & save YAML');
        stopBtn.style.background = '#991b1b';
        stopBtn.style.color = '#fff';
        bar.appendChild(stopBtn);

        bar.addEventListener('click', (ev) => {
          ev.preventDefault();
          ev.stopPropagation();
          ev.stopImmediatePropagation();
          const btn = ev.target && ev.target.closest ? ev.target.closest('button') : null;
          if (!btn) return;
          const mode = btn.getAttribute('data-gt-mode');
          const act = btn.getAttribute('data-gt-act');
          if (mode) {
            localPaused = false;
            if (window.__gotestRecord) window.__gotestRecord({ action: '__set_paused', paused: false });
            recMode = (mode !== 'record' && recMode === mode) ? 'record' : mode;
            updatePillText(document.getElementById('__gotest_rec_pill'));
            syncBarStyles(bar);
            return;
          }
          if (act === 'assert_url') {
            const rel = relativizeInPage(window.location.href);
            send({ name: `Assert URL ${rel}`, action: 'assert_url', url: rel, contains: rel });
          } else if (act === 'screenshot') {
            send({ name: `Screenshot ${relativizeInPage(window.location.href)}`, action: 'screenshot' });
          } else if (act === 'pause') {
            localPaused = !localPaused;
            if (window.__gotestRecord) window.__gotestRecord({ action: '__set_paused', paused: localPaused });
            updatePillText(document.getElementById('__gotest_rec_pill'));
            syncBarStyles(bar);
          } else if (act === 'undo') {
            if (stepCount > 0) stepCount--;
            lastStatusText = 'Undone';
            if (window.__gotestRecord) window.__gotestRecord({ action: '__undo' });
            updatePillText(document.getElementById('__gotest_rec_pill'));
          } else if (act === 'stop') {
            if (window.__gotestRecord) window.__gotestRecord({ action: '__stop' });
          }
        }, true);

        document.body.appendChild(bar);
      }

      const pill = document.getElementById('__gotest_rec_pill');
      updatePillText(pill);
      syncBarStyles(bar);

      let hoverBox = document.getElementById('__gotest_rec_hover');
      if (!hoverBox) {
        hoverBox = document.createElement('div');
        hoverBox.id = '__gotest_rec_hover';
        hoverBox.setAttribute('data-gotest-ui', '1');
        hoverBox.style.cssText = 'position:fixed;z-index:2147483645;pointer-events:none;border:2px solid #3b82f6;background:rgba(59,130,246,0.08);border-radius:4px;display:none;transition:all 50ms ease-out;';
        document.body.appendChild(hoverBox);
      }
      let tip = document.getElementById('__gotest_rec_tip');
      if (!tip) {
        tip = document.createElement('div');
        tip.id = '__gotest_rec_tip';
        tip.setAttribute('data-gotest-ui', '1');
        tip.style.cssText = 'position:fixed;z-index:2147483646;pointer-events:none;background:#059669;color:#fff;font:600 10.5px/1.2 system-ui,sans-serif;padding:3px 7px;border-radius:4px;display:none;max-width:260px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;box-shadow:0 4px 12px rgba(0,0,0,0.28);';
        document.body.appendChild(tip);
      }
      return { pill, hoverBox, tip, bar };
    }

    function flashTarget(el, colorHex) {
      if (!el || !el.getBoundingClientRect) return;
      const { hoverBox } = ensureOverlays();
      if (!hoverBox) return;
      const c = colorHex || '#10b981';
      const r = el.getBoundingClientRect();
      hoverBox.style.left = `${r.left}px`;
      hoverBox.style.top = `${r.top}px`;
      hoverBox.style.width = `${r.width}px`;
      hoverBox.style.height = `${r.height}px`;
      hoverBox.style.borderColor = c;
      hoverBox.style.background = 'rgba(16,185,129,0.18)';
      hoverBox.style.display = 'block';
      setTimeout(() => {
        if (hoverBox) {
          hoverBox.style.borderColor = recMode === 'record' ? '#3b82f6' : '#10b981';
          hoverBox.style.background = recMode === 'record' ? 'rgba(59,130,246,0.08)' : 'rgba(16,185,129,0.12)';
        }
      }, 260);
    }

    function send(payload) {
      stepCount++;
      lastStatusText = cleanText(payload.name || payload.action, 26);
      ensureOverlays();
      if (window.__gotestRecord) window.__gotestRecord(payload);
    }

    window.addEventListener('DOMContentLoaded', async () => {
      try {
        if (window.__gotestGetState) {
          const st = await window.__gotestGetState();
          if (st) {
            if (typeof st.count === 'number') stepCount = st.count;
            localPaused = !!st.paused;
          }
        }
      } catch (_) {}
      ensureOverlays();
    });

    function resolveTargetElement(rawTarget, forAssert) {
      if (!rawTarget || rawTarget.nodeType !== 1) return null;
      if (isRecorderUI(rawTarget)) return null;
      if (forAssert) {
        const tag = rawTarget.tagName.toLowerCase();
        if (tag === 'html' || tag === 'body') return null;
        return rawTarget;
      }
      const interactive = rawTarget.closest ? rawTarget.closest(INTERACTIVE_SEL) : null;
      const target = interactive || rawTarget;
      if (!target || target.nodeType !== 1 || isRecorderUI(target)) return null;
      const tag = target.tagName.toLowerCase();
      if (!interactive) {
        if (LAYOUT_SKIP_TAGS.has(tag)) return null;
        const isContainer = (target.children && target.children.length > 0);
        const rawTxt = cleanText(target.innerText || '', 80);
        const cursor = window.getComputedStyle ? window.getComputedStyle(target).cursor : '';
        if (cursor !== 'pointer' && (isContainer || rawTxt.length === 0 || String(target.innerText || '').trim().length > 60)) {
          return null;
        }
      }
      return target;
    }

    // Hover highlight tracking exact target under cursor
    let hoverRaf = 0;
    document.addEventListener('mousemove', (e) => {
      if (hoverRaf) return;
      hoverRaf = requestAnimationFrame(() => {
        hoverRaf = 0;
        const { hoverBox, tip } = ensureOverlays();
        if (!hoverBox) return;
        const inAssert = (recMode !== 'record' || e.altKey);
        const target = resolveTargetElement(e.target, inAssert);
        if (!target) {
          hoverBox.style.display = 'none';
          if (tip) tip.style.display = 'none';
          return;
        }
        const r = target.getBoundingClientRect();
        if (r.width === 0 || r.height === 0) {
          hoverBox.style.display = 'none';
          if (tip) tip.style.display = 'none';
          return;
        }
        hoverBox.style.left = `${r.left}px`;
        hoverBox.style.top = `${r.top}px`;
        hoverBox.style.width = `${r.width}px`;
        hoverBox.style.height = `${r.height}px`;
        if (inAssert) {
          const isVis = recMode === 'assert_visible';
          hoverBox.style.borderColor = isVis ? '#0284c7' : '#10b981';
          hoverBox.style.background = isVis ? 'rgba(2,132,199,0.12)' : 'rgba(16,185,129,0.12)';
          if (tip) {
            const preview = isTextEditable(target) ? cleanText(target.value, 24) : cleanText(target.innerText || '', 28);
            tip.textContent = isVis ? `Assert Visible: ${target.tagName.toLowerCase()}` : `Assert Text: "${preview}"`;
            tip.style.background = isVis ? '#0284c7' : '#059669';
            tip.style.left = `${Math.max(8, Math.min(window.innerWidth - 220, r.left))}px`;
            tip.style.top = `${Math.max(6, r.top - 22)}px`;
            tip.style.display = 'block';
          }
        } else {
          hoverBox.style.borderColor = '#3b82f6';
          hoverBox.style.background = 'rgba(59,130,246,0.08)';
          if (tip) tip.style.display = 'none';
        }
        hoverBox.style.display = 'block';
      });
    }, { passive: true });

    // Real-time keyboard input buffer so fill is ALWAYS recorded before click/Enter/submit
    let pendingInput = null;
    let lastFlushed = null;
    let lastEnterAt = 0;
    function flushPendingInput() {
      if (!pendingInput) return;
      const item = pendingInput;
      pendingInput = null;
      lastFlushed = { el: item.el, value: item.value, at: Date.now() };
      send({ name: item.name, action: 'fill', selector: item.sel, value: item.value });
    }

    function isTextEditable(el) {
      if (!el || el.nodeType !== 1) return false;
      const tag = el.tagName.toLowerCase();
      if (tag === 'textarea') return true;
      if (tag === 'input') {
        const t = (el.type || 'text').toLowerCase();
        return !['checkbox', 'radio', 'file', 'submit', 'button', 'reset', 'image', 'hidden'].includes(t);
      }
      return false;
    }

    document.addEventListener('input', (e) => {
      const el = e.target;
      if (localPaused || !isTextEditable(el) || isRecorderUI(el)) return;
      if (pendingInput && pendingInput.el !== el) {
        flushPendingInput();
      }
      const { selector: sel, fallbacks } = buildSelectorWithFallbacks(el);
      if (!sel) return;
      const fLbl = fieldLabel(el);
      const isPw = (el.type || '').toLowerCase() === 'password';
      const val = (isPw && !recordPasswords) ? '${PASSWORD}' : el.value;
      if (lastFlushed && lastFlushed.el === el && lastFlushed.value !== val) {
        lastFlushed = null;
      }
      pendingInput = {
        el,
        sel,
        fallbacks,
        secret: isPw && recordPasswords,
        name: fLbl ? `Fill "${fLbl}"` : `Fill ${sel}`,
        value: val,
      };
    }, true);

    // Patch flushPendingInput to forward fallbacks + secret
    flushPendingInput = function () {
      if (!pendingInput) return;
      const item = pendingInput;
      pendingInput = null;
      lastFlushed = { el: item.el, value: item.value, at: Date.now() };
      const payload = { name: item.name, action: 'fill', selector: item.sel, value: item.value };
      if (item.fallbacks) payload.fallbacks = item.fallbacks;
      if (item.secret) payload.secret = true;
      send(payload);
    };

    document.addEventListener('click', (e) => {
      if (isRecorderUI(e.target)) return;
      if (localPaused) return;
      // Ignore synthetic implicit-submit click (detail === 0) triggered by Enter inside a form
      if (e.detail === 0 && (Date.now() - lastEnterAt) < 500) {
        return;
      }
      const effectiveAssert = (recMode === 'assert_text' || recMode === 'assert_visible')
        ? recMode
        : (e.altKey ? 'assert_text' : '');
      if (effectiveAssert) {
        e.preventDefault();
        e.stopPropagation();
        e.stopImmediatePropagation();
        flushPendingInput();
        const aTarget = resolveTargetElement(e.target, true);
        if (!aTarget) return;
        const { selector: sel, fallbacks } = buildSelectorWithFallbacks(aTarget);
        if (!sel) return;
        flashTarget(aTarget, effectiveAssert === 'assert_visible' ? '#0284c7' : '#10b981');
        if (effectiveAssert === 'assert_text') {
          if (isTextEditable(aTarget)) {
            const val = aTarget.value || '';
            const payload = { name: `Assert value "${cleanText(val, 24)}"`, action: 'assert_value', selector: sel, value: val };
            if (fallbacks) payload.fallbacks = fallbacks;
            send(payload);
          } else {
            const rawTxt = cleanNorm(aTarget.innerText || aTarget.textContent || '').slice(0, 140);
            if (!rawTxt) {
              const payload = { name: `Assert visible ${sel}`, action: 'assert_visible', selector: sel };
              if (fallbacks) payload.fallbacks = fallbacks;
              send(payload);
            } else {
              const payload = { name: `Assert text "${cleanText(rawTxt, 32)}"`, action: 'assert_text', selector: sel, contains: rawTxt };
              if (fallbacks) payload.fallbacks = fallbacks;
              send(payload);
            }
          }
        } else {
          const payload = { name: `Assert visible ${sel}`, action: 'assert_visible', selector: sel };
          if (fallbacks) payload.fallbacks = fallbacks;
          send(payload);
        }
        if (!e.shiftKey) {
          recMode = 'record';
          ensureOverlays();
        }
        return;
      }

      const target = resolveTargetElement(e.target, false);
      if (!target) {
        flushPendingInput();
        return;
      }
      if (pendingInput && pendingInput.el !== target) {
        flushPendingInput();
      }
      const tag = target.tagName.toLowerCase();
      if (tag === 'select') return;
      if (tag === 'input' && (target.type === 'checkbox' || target.type === 'radio')) return;
      const { selector: sel, fallbacks } = buildSelectorWithFallbacks(target);
      if (!sel) return;
      flashTarget(target);
      const lbl = cleanText(target.innerText || target.value || target.getAttribute('aria-label') || target.getAttribute('title') || '');
      const payload = { name: lbl ? `Click "${lbl}"` : `Click ${sel}`, action: 'click', selector: sel };
      if (fallbacks) payload.fallbacks = fallbacks;
      send(payload);
    }, true);

    document.addEventListener('dblclick', (e) => {
      if (localPaused || isRecorderUI(e.target) || recMode !== 'record') return;
      flushPendingInput();
      const target = resolveTargetElement(e.target, false);
      if (!target) return;
      const tag = target.tagName.toLowerCase();
      if (tag === 'select' || tag === 'input') return;
      const { selector: sel, fallbacks } = buildSelectorWithFallbacks(target);
      if (!sel) return;
      flashTarget(target);
      const lbl = cleanText(target.innerText || target.getAttribute('aria-label') || '');
      const payload = { name: lbl ? `Double Click "${lbl}"` : `Double Click ${sel}`, action: 'dblclick', selector: sel };
      if (fallbacks) payload.fallbacks = fallbacks;
      send(payload);
    }, true);

    document.addEventListener('change', (e) => {
      const el = e.target;
      if (localPaused || !el || isRecorderUI(el)) return;
      const tag = el.tagName.toLowerCase();
      const { selector: sel, fallbacks } = buildSelectorWithFallbacks(el);
      if (!sel) return;
      const fLbl = fieldLabel(el);

      if (tag === 'select') {
        flushPendingInput();
        const opt = el.options && el.selectedIndex >= 0 ? el.options[el.selectedIndex] : null;
        const optText = opt ? cleanText(opt.textContent) : '';
        flashTarget(el);
        const payload = {
          name: optText ? `Select "${optText}"` : (fLbl ? `Select ${fLbl}` : `Select ${sel}`),
          action: 'select',
          selector: sel,
          label: optText || undefined,
          value: el.value,
        };
        if (fallbacks) payload.fallbacks = fallbacks;
        send(payload);
      } else if (tag === 'input' && (el.type === 'checkbox' || el.type === 'radio')) {
        flushPendingInput();
        const stateLbl = el.checked ? 'Check' : 'Uncheck';
        flashTarget(el);
        const payload = { name: fLbl ? `${stateLbl} "${fLbl}"` : `${stateLbl} ${sel}`, action: el.checked ? 'check' : 'uncheck', selector: sel };
        if (fallbacks) payload.fallbacks = fallbacks;
        send(payload);
      } else if (isTextEditable(el)) {
        const isPw = (el.type || '').toLowerCase() === 'password';
        const val = (isPw && !recordPasswords) ? '${PASSWORD}' : el.value;
        if (pendingInput && pendingInput.el === el) {
          pendingInput.value = val;
          pendingInput.secret = isPw && recordPasswords;
          if (fallbacks) pendingInput.fallbacks = fallbacks;
          flushPendingInput();
        } else {
          if (!pendingInput && lastFlushed && lastFlushed.el === el && lastFlushed.value === val) {
            return;
          }
          flushPendingInput();
          lastFlushed = { el, value: val, at: Date.now() };
          const payload = { name: fLbl ? `Fill "${fLbl}"` : `Fill ${sel}`, action: 'fill', selector: sel, value: val };
          if (fallbacks) payload.fallbacks = fallbacks;
          if (isPw && recordPasswords) payload.secret = true;
          send(payload);
        }
      }
    }, true);

    document.addEventListener('blur', (e) => {
      if (pendingInput && e.target === pendingInput.el) {
        flushPendingInput();
      }
    }, true);

    document.addEventListener('keydown', (e) => {
      if (isRecorderUI(e.target)) return;
      if (e.altKey && !e.ctrlKey && !e.metaKey) {
        const k = String(e.key || '').toLowerCase();
        if (k === 't') {
          e.preventDefault(); e.stopPropagation();
          recMode = recMode === 'assert_text' ? 'record' : 'assert_text';
          ensureOverlays();
          return;
        }
        if (k === 'v') {
          e.preventDefault(); e.stopPropagation();
          recMode = recMode === 'assert_visible' ? 'record' : 'assert_visible';
          ensureOverlays();
          return;
        }
        if (k === 'u') {
          e.preventDefault(); e.stopPropagation();
          const rel = relativizeInPage(window.location.href);
          send({ name: `Assert URL ${rel}`, action: 'assert_url', url: rel, contains: rel });
          return;
        }
        if (k === 's') {
          e.preventDefault(); e.stopPropagation();
          send({ name: `Screenshot ${relativizeInPage(window.location.href)}`, action: 'screenshot' });
          return;
        }
      }
      if (e.key === 'Escape' && recMode !== 'record') {
        e.preventDefault();
        e.stopPropagation();
        recMode = 'record';
        ensureOverlays();
        return;
      }
      if (localPaused) return;
      if (!['Enter', 'Escape', 'ArrowDown', 'ArrowUp'].includes(e.key)) return;
      if (e.key === 'Enter') lastEnterAt = Date.now();
      flushPendingInput();
      const raw = e.target && e.target.nodeType === 1 ? e.target : null;
      const target = (raw && isRecorderUI(raw)) ? null : raw;
      const selInfo = target && !['html', 'body'].includes(target.tagName.toLowerCase()) ? buildSelectorWithFallbacks(target) : { selector: '', fallbacks: undefined };
      const payload = { name: `Press ${e.key}`, action: 'press', selector: selInfo.selector || undefined, key: e.key };
      if (selInfo.fallbacks) payload.fallbacks = selInfo.fallbacks;
      send(payload);
    }, true);

    window.addEventListener('beforeunload', () => flushPendingInput());
    window.addEventListener('pagehide', () => flushPendingInput());
  }, { recordPasswords: !!cfg.record_passwords, baseURL: cfg.base_url || '' });

  const page = await context.newPage();
  let skipFirstNav = !!cfg.skip_initial_goto;
  page.on('framenavigated', async (frame) => {
    if (frame !== page.mainFrame()) return;
    const u = frame.url();
    if (!u || u === 'about:blank') return;

    // Allow in-flight capture-phase exposeBinding RPC from click/keydown to settle first
    await new Promise((r) => setTimeout(r, 45));

    const relURL = relativizeURL(u);
    if (skipFirstNav) {
      skipFirstNav = false;
      lastKnownURL = relURL;
      return;
    }

    if (steps.length === 0) {
      lastKnownURL = relURL;
      addStep({ name: `Open ${relURL}`, action: 'goto', url: relURL });
      return;
    }

    if (relURL === lastKnownURL) {
      return;
    }

    const sinceAction = Date.now() - lastUserActionAt;
    lastKnownURL = relURL;
    if (lastUserActionAt > 0 && sinceAction <= 3500) {
      addStep({ name: `Wait for URL ${relURL}`, action: 'wait_for_url', url: relURL });
    } else {
      addStep({ name: `Open ${relURL}`, action: 'goto', url: relURL });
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
