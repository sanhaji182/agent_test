// GoTest Agent Lite - Embedded Playwright Worker (100% deterministic, 0 false-green)
'use strict';

const fs = require('fs');
const path = require('path');
const crypto = require('crypto');
const readline = require('readline');

const EVIDENCE_ACTIONS = new Set([
  'goto', 'click', 'click_if_visible', 'dblclick',
  'fill', 'type', 'select', 'check', 'uncheck',
  'press', 'upload', 'wait_for_selector', 'wait_for_url',
]);

function hashBuffer(buf) {
  return crypto.createHash('md5').update(buf).digest('hex');
}

const jobPath = process.argv[2];
if (!jobPath) {
  process.stderr.write('missing job config path\n');
  process.exit(2);
}

const job = JSON.parse(fs.readFileSync(jobPath, 'utf8'));
const pw = require(job.playwright_core);

const rl = readline.createInterface({ input: process.stdin, crlfDelay: Infinity });
const promptQueue = [];
rl.on('line', (line) => {
  if (promptQueue.length > 0) {
    const resolve = promptQueue.shift();
    resolve(line);
  }
});

function emit(obj) {
  process.stdout.write(JSON.stringify(obj) + '\n');
}

async function waitPrompt(info) {
  emit(Object.assign({ type: 'prompt_wait' }, info));
  return new Promise((resolve) => {
    promptQueue.push((line) => {
      try {
        resolve(JSON.parse(line));
      } catch (_) {
        resolve({ action: 'continue' });
      }
    });
  });
}

function formatDate(d, layout) {
  const pad = (n) => String(n).padStart(2, '0');
  const Y = String(d.getFullYear());
  const M = pad(d.getMonth() + 1);
  const D = pad(d.getDate());
  const H = pad(d.getHours());
  const I = pad(d.getMinutes());
  const S = pad(d.getSeconds());
  if (!layout || layout === '2006-01-02') return `${Y}-${M}-${D}`;
  return layout
    .replace('2006', Y)
    .replace('01', M)
    .replace('02', D)
    .replace('15', H)
    .replace('04', I)
    .replace('05', S);
}

function interpolate(str, vars) {
  if (!str || typeof str !== 'string') return str || '';
  const now = new Date();
  let out = str.replace(/\$\{([A-Za-z_][A-Za-z0-9_]*)(?::-([^}]*))?\}/g, (_, k, defVal) => {
    if (Object.prototype.hasOwnProperty.call(process.env, k)) return process.env[k];
    if (vars && Object.prototype.hasOwnProperty.call(vars, k)) return vars[k];
    return defVal !== undefined ? defVal : '';
  });
  out = out.replace(/\{\{([A-Za-z0-9_.:-]+)\}\}/g, (full, key) => {
    const k = key.trim();
    if (k === 'timestamp') return String(Math.floor(now.getTime() / 1000));
    if (k === 'timestamp_ms') return String(now.getTime());
    if (k.startsWith('date:')) return formatDate(now, k.slice(5));
    if (vars && Object.prototype.hasOwnProperty.call(vars, k)) return vars[k];
    return full;
  });
  return out;
}

function matchHostPattern(host, pattern) {
  let p = String(pattern || '').trim().toLowerCase();
  if (!p) return false;
  if (p.includes(':') && !p.startsWith('[')) {
    p = p.split(':')[0];
  }
  if (p.startsWith('*.')) {
    const suffix = p.slice(1);
    return host.endsWith(suffix) && host.length > suffix.length;
  }
  return host === p;
}

function validateTargetURL(rawURL, safety) {
  const trimmed = String(rawURL || '').trim();
  if (!trimmed || trimmed.startsWith('/') || trimmed.startsWith('#') || trimmed.startsWith('?') || trimmed.toLowerCase() === 'about:blank') {
    return;
  }
  const u = new URL(trimmed);
  const host = u.hostname.toLowerCase();
  if (!host) throw new Error(`Target URL ${rawURL} has empty host`);
  for (const deny of (safety.deny_hosts || [])) {
    if (matchHostPattern(host, deny)) {
      throw new Error(`safety block: target host "${host}" is in deny_hosts ("${deny}")`);
    }
  }
  const allowed = safety.allowed_hosts || [];
  if (allowed.length > 0) {
    const ok = allowed.some((a) => matchHostPattern(host, a));
    if (!ok) {
      throw new Error(`safety block: target host "${host}" is not in allowed_hosts [${allowed.join(', ')}]`);
    }
  }
}

function resolveURL(baseURL, target, safety) {
  let t = String(target || '').trim();
  if (!t) t = '/';
  if (t.toLowerCase() === 'about:blank') return 'about:blank';
  let resolved;
  if (t.startsWith('http://') || t.startsWith('https://')) {
    resolved = t;
  } else {
    const base = String(baseURL || '').trim().replace(/\/+$/, '');
    if (!base) throw new Error(`cannot resolve relative URL "${t}" without base_url`);
    if (!t.startsWith('/') && !t.startsWith('?') && !t.startsWith('#')) t = '/' + t;
    resolved = base + t;
  }
  validateTargetURL(resolved, safety || {});
  return resolved;
}

function matchesAnyPattern(target, patterns) {
  const low = String(target || '').toLowerCase();
  return (patterns || []).some((p) => p && low.includes(String(p).toLowerCase()));
}

function stripQuotes(s) {
  if ((s.startsWith('"') && s.endsWith('"')) || (s.startsWith("'") && s.endsWith("'"))) {
    return s.slice(1, -1);
  }
  return s;
}

function resolveLocator(page, selector) {
  const s = String(selector || '').trim();
  if (s.startsWith('text=')) {
    return page.getByText(stripQuotes(s.slice(5)));
  }
  if (s.startsWith('label=')) {
    return page.getByLabel(stripQuotes(s.slice(6)));
  }
  if (s.startsWith('placeholder=')) {
    return page.getByPlaceholder(stripQuotes(s.slice(12)));
  }
  if (s.startsWith('role=')) {
    const rest = s.slice(5).trim();
    const m = rest.match(/^([a-zA-Z0-9_-]+)(?:\[name=(?:"([^"]*)"|'([^']*)'|([^\]]*))\])?$/);
    if (m) {
      const role = m[1];
      const name = m[2] !== undefined ? m[2] : (m[3] !== undefined ? m[3] : m[4]);
      if (name !== undefined) {
        return page.getByRole(role, { name });
      }
      return page.getByRole(role);
    }
  }
  return page.locator(s);
}

class PageGuard {
  constructor(cfg) {
    this.cfg = cfg;
    this.stepIndex = 0;
    this.stepName = '';
    this.expectedDialog = null;
    this.dialogTriggered = false;
    this.violations = [];
    this.pendingPromises = [];
  }

  setStep(idx, name) {
    this.stepIndex = idx;
    this.stepName = name;
  }

  armExpectedDialog(exp) {
    this.expectedDialog = exp;
    this.dialogTriggered = false;
  }

  async waitPending() {
    if (this.pendingPromises.length > 0) {
      const batch = this.pendingPromises.splice(0, this.pendingPromises.length);
      await Promise.allSettled(batch);
    }
  }

  async consumeExpectedDialog() {
    await this.waitPending();
    if (!this.expectedDialog) return;
    const fired = this.dialogTriggered;
    this.expectedDialog = null;
    this.dialogTriggered = false;
    if (!fired) {
      throw new Error('expected JS dialog did not appear');
    }
  }

  attach(page) {
    page.on('dialog', (dialog) => {
      const p = (async () => {
        const dtype = dialog.type();
        const msg = dialog.message();
        const pageURL = page.url();
        const exp = this.expectedDialog;
        const alreadyTriggered = this.dialogTriggered;

        if (exp && !alreadyTriggered) {
          this.dialogTriggered = true;
          if (exp.message_contains && !msg.toLowerCase().includes(exp.message_contains.toLowerCase())) {
            this.violations.push({
              category: 'unexpected_dialog',
              severity: 'error',
              message: `Dialog message "${msg}" did not contain expected "${exp.message_contains}"`,
              url: pageURL,
              step_index: this.stepIndex,
              step_name: this.stepName,
              timestamp: new Date().toISOString(),
            });
          }
          if (String(exp.action || '').toLowerCase() === 'accept') {
            await dialog.accept(exp.prompt_text || undefined).catch(() => {});
          } else {
            await dialog.dismiss().catch(() => {});
          }
          return;
        }

        // Unexpected dialog: dismiss immediately so Chrome never freezes
        await dialog.dismiss().catch(() => {});
        if (this.cfg.fail_on_dialog) {
          this.violations.push({
            category: 'unexpected_dialog',
            severity: 'critical',
            message: `Unexpected JS ${dtype} dialog: "${msg}"`,
            url: pageURL,
            step_index: this.stepIndex,
            step_name: this.stepName,
            timestamp: new Date().toISOString(),
            details: `type=${dtype} message=${msg}`,
          });
        }
      })();
      this.pendingPromises.push(p);
    });

    page.on('console', (msg) => {
      if (msg.type() !== 'error' || !this.cfg.fail_on_console_error) return;
      const text = msg.text();
      if (matchesAnyPattern(text, this.cfg.ignore_console_patterns)) return;
      if (text.startsWith('Failed to load') && matchesAnyPattern(text, this.cfg.ignore_url_patterns)) return;
      let locURL = page.url();
      const loc = msg.location();
      if (loc && loc.url) {
        if (matchesAnyPattern(loc.url, this.cfg.ignore_url_patterns)) return;
        locURL = `${loc.url}:${(loc.lineNumber || 0) + 1}`;
      }
      this.violations.push({
        category: 'console_error',
        severity: 'error',
        message: `Console error: ${text}`,
        url: locURL,
        step_index: this.stepIndex,
        step_name: this.stepName,
        timestamp: new Date().toISOString(),
      });
    });

    page.on('pageerror', (err) => {
      if (!this.cfg.fail_on_page_error) return;
      const msg = err && err.message ? err.message : String(err);
      if (matchesAnyPattern(msg, this.cfg.ignore_console_patterns)) return;
      if (msg.startsWith('Failed to load') && matchesAnyPattern(msg, this.cfg.ignore_url_patterns)) return;
      this.violations.push({
        category: 'page_error',
        severity: 'critical',
        message: `Uncaught JS exception: ${msg}`,
        url: page.url(),
        step_index: this.stepIndex,
        step_name: this.stepName,
        timestamp: new Date().toISOString(),
      });
    });

    page.on('response', (resp) => {
      if (!this.cfg.fail_on_http_error) return;
      const status = resp.status();
      if (status < (this.cfg.http_error_min_status || 400)) return;
      if ((this.cfg.allow_http_statuses || []).includes(status)) return;
      const respURL = resp.url();
      if (matchesAnyPattern(respURL, this.cfg.ignore_url_patterns)) return;
      const method = resp.request() ? resp.request().method() : '';
      this.violations.push({
        category: 'http_error',
        severity: 'critical',
        message: `HTTP ${status} on ${method} ${respURL}`,
        url: respURL,
        status,
        step_index: this.stepIndex,
        step_name: this.stepName,
        timestamp: new Date().toISOString(),
      });
    });

    page.on('requestfailed', (req) => {
      if (!this.cfg.fail_on_http_error) return;
      const reqURL = req.url();
      if (matchesAnyPattern(reqURL, this.cfg.ignore_url_patterns)) return;
      const failure = req.failure();
      const errText = failure ? failure.errorText || '' : '';
      if (errText.includes('net::ERR_ABORTED')) return;
      this.violations.push({
        category: 'request_failed',
        severity: 'error',
        message: `Network failure on ${req.method()} ${reqURL}: ${errText}`,
        url: reqURL,
        step_index: this.stepIndex,
        step_name: this.stepName,
        timestamp: new Date().toISOString(),
      });
    });
  }

  async checkDOM(page) {
    await this.waitPending();
    if (page.isClosed()) return;
    const curURL = page.url();
    if (!curURL || curURL === 'about:blank') return;
    let info;
    try {
      info = await page.evaluate(() => {
        const body = document.body;
        if (!body) return { text: '', htmlLen: 0 };
        return {
          text: body.innerText || '',
          htmlLen: (body.innerHTML || '').trim().length,
        };
      });
    } catch (_) {
      return;
    }
    if (!info) return;

    if (this.cfg.fail_on_blank_page && info.htmlLen === 0 && !info.text.trim()) {
      const deadline = Date.now() + 1500;
      while (Date.now() < deadline && !page.isClosed()) {
        await page.waitForTimeout(100).catch(() => {});
        try {
          const retry = await page.evaluate(() => {
            const body = document.body;
            if (!body) return { text: '', htmlLen: 0 };
            return {
              text: body.innerText || '',
              htmlLen: (body.innerHTML || '').trim().length,
            };
          });
          if (retry && (retry.htmlLen > 0 || retry.text.trim().length > 0)) {
            info = retry;
            break;
          }
        } catch (_) {
          // Page may be mid-navigation during a PHP redirect; keep waiting until deadline
        }
      }
      const finalURL = page.isClosed() ? curURL : page.url();
      if (info.htmlLen === 0 && !info.text.trim()) {
        this.violations.push({
          category: 'blank_page',
          severity: 'critical',
          message: `Blank page rendered (empty body) at ${finalURL}`,
          url: finalURL,
          step_index: this.stepIndex,
          step_name: this.stepName,
          timestamp: new Date().toISOString(),
        });
        return;
      }
    }

    const lowerText = String(info.text || '').toLowerCase();
    for (const pat of (this.cfg.dom_error_patterns || [])) {
      if (!pat) continue;
      const idx = lowerText.indexOf(String(pat).toLowerCase());
      if (idx >= 0) {
        const start = Math.max(0, idx - 80);
        const end = Math.min(info.text.length, idx + pat.length + 80);
        const excerpt = info.text.slice(start, end).replace(/\s+/g, ' ').trim();
        const dup = this.violations.some((v) => v.category === 'dom_error' && v.url === curURL && v.step_index === this.stepIndex && v.message.includes(pat));
        if (!dup) {
          this.violations.push({
            category: 'dom_error',
            severity: 'critical',
            message: `Server error pattern "${pat}" detected in DOM: ${excerpt}`,
            url: curURL,
            step_index: this.stepIndex,
            step_name: this.stepName,
            timestamp: new Date().toISOString(),
            details: excerpt,
          });
        }
        break;
      }
    }
  }
}

async function captureLiveFrame(page, artifactsDir) {
  if (!artifactsDir || !page || page.isClosed()) return 0;
  try {
    fs.mkdirSync(artifactsDir, { recursive: true });
    const tmpPath = path.join(artifactsDir, '_live.tmp.jpg');
    const finalPath = path.join(artifactsDir, '_live.jpg');
    await page.screenshot({ path: tmpPath, fullPage: false, type: 'jpeg', quality: 55 });
    fs.renameSync(tmpPath, finalPath);
    return Date.now();
  } catch (_) {
    return 0;
  }
}

async function waitLoadingGone(page, selectors, timeoutMs) {
  if (!selectors || selectors.length === 0) return;
  const deadline = Date.now() + Math.max(timeoutMs || 10000, 1000);
  for (const sel of selectors) {
    const remaining = Math.max(200, deadline - Date.now());
    try {
      const loc = page.locator(sel).first();
      const count = await loc.count();
      if (count > 0) {
        await loc.waitFor({ state: 'hidden', timeout: remaining });
      }
    } catch (_) {
      // Ignore if element detached or not found
    }
  }
}

async function showHUD(page, stepIdx, totalSteps, label, selector) {
  try {
    await page.evaluate(({ stepIdx, totalSteps, label, selector }) => {
      let hud = document.getElementById('__gotest_hud');
      if (!hud && document.body) {
        hud = document.createElement('div');
        hud.id = '__gotest_hud';
        hud.style.cssText = 'position:fixed;top:12px;right:12px;z-index:2147483647;background:rgba(17,24,39,0.92);color:#f9fafb;font:600 12px/1.4 system-ui,-apple-system,sans-serif;padding:8px 12px;border-radius:8px;box-shadow:0 8px 24px rgba(0,0,0,0.28);border:1px solid rgba(99,102,241,0.55);pointer-events:none;max-width:340px;';
        document.body.appendChild(hud);
      }
      if (hud) {
        hud.textContent = `[Step ${stepIdx}/${totalSteps}] ${label}`;
      }
    }, { stepIdx, totalSteps, label, selector });
  } catch (_) {}
}

async function highlightLocator(loc) {
  try {
    await loc.first().evaluate((el) => {
      const prevOutline = el.style.outline;
      const prevTransition = el.style.transition;
      el.style.transition = 'outline 120ms ease';
      el.style.outline = '3px solid #6366f1';
      setTimeout(() => {
        el.style.outline = prevOutline;
        el.style.transition = prevTransition;
      }, 450);
    });
  } catch (_) {}
}

function getLogOffset(logCfg) {
  if (!logCfg || !logCfg.enabled || !logCfg.path) return 0;
  try {
    const st = fs.statSync(logCfg.path);
    return st.isFile() ? st.size : 0;
  } catch (_) {
    return 0;
  }
}

function checkLogDelta(logCfg, startOffset) {
  if (!logCfg || !logCfg.enabled || !logCfg.path) return [];
  if (!fs.existsSync(logCfg.path)) return [];
  try {
    const st = fs.statSync(logCfg.path);
    let offset = startOffset || 0;
    if (st.size < offset) offset = 0;
    if (st.size === offset) return [];
    const len = st.size - offset;
    const buf = Buffer.alloc(len);
    const fd = fs.openSync(logCfg.path, 'r');
    try {
      fs.readSync(fd, buf, 0, len, offset);
    } finally {
      fs.closeSync(fd);
    }
    const text = buf.toString('utf8');
    const patterns = (logCfg.fail_patterns && logCfg.fail_patterns.length > 0) ? logCfg.fail_patterns : ['CRITICAL', 'ERROR'];
    const violations = [];
    for (const line of text.split(/\r?\n/)) {
      if (!line.trim()) continue;
      const up = line.toUpperCase();
      for (const pat of patterns) {
        if (pat && up.includes(String(pat).toUpperCase())) {
          const snippet = line.length > 300 ? line.slice(0, 300) + '...' : line;
          violations.push({
            category: 'app_log_error',
            severity: 'critical',
            message: `New "${pat}" entry in app log: ${snippet}`,
            url: logCfg.path,
            timestamp: new Date().toISOString(),
            details: snippet,
          });
          break;
        }
      }
      if (violations.length >= 10) break;
    }
    return violations;
  } catch (err) {
    return [{
      category: 'app_log_error',
      severity: 'error',
      message: `Failed reading app log ${logCfg.path}: ${err.message}`,
      timestamp: new Date().toISOString(),
    }];
  }
}

async function pollUntil(fn, timeoutMs) {
  const deadline = Date.now() + Math.max(timeoutMs || 5000, 300);
  let lastErr = null;
  while (Date.now() <= deadline) {
    try {
      await fn();
      return;
    } catch (err) {
      lastErr = err;
      await new Promise((r) => setTimeout(r, 120));
    }
  }
  throw lastErr || new Error('assertion timeout');
}

function safeFileName(s) {
  return String(s || 'case').replace(/[^a-zA-Z0-9._-]+/g, '_');
}

async function executeStep(page, context, step, vars, guard, cfg, artifactsDir, caseID, stepIdx, totalSteps, shotTracker) {
  const tracker = shotTracker || { lastHash: '' };
  const timeout = step.timeout_ms > 0 ? step.timeout_ms : (cfg.timeout_ms || 10000);
  const action = String(step.action || '').toLowerCase();
  const sel = interpolate(step.selector, vars);
  const val = interpolate(step.value, vars);
  const label = interpolate(step.label, vars);
  const stepTitle = step.name || `${action}${sel ? ' ' + sel : (step.url ? ' ' + step.url : '')}`;

  if (!cfg.headless && (cfg.uat_mode || cfg.visual_highlight)) {
    await showHUD(page, stepIdx, totalSteps, stepTitle, sel);
  }

  // Wait for loading spinners before non-goto/non-wait steps
  if (!['goto', 'wait', 'wait_for_load_state', 'expect_dialog'].includes(action)) {
    await waitLoadingGone(page, cfg.loading_selectors, timeout);
  }

  const getLoc = () => resolveLocator(page, sel);
  const maybeHighlight = async (loc) => {
    if (!cfg.headless && (cfg.uat_mode || cfg.visual_highlight)) {
      await highlightLocator(loc);
    }
  };

  let shotPath = '';
  let didAct = true;

  switch (action) {
    case 'goto': {
      const targetURL = resolveURL(cfg.base_url, interpolate(step.url, vars), cfg.safety);
      await page.goto(targetURL, { timeout, waitUntil: 'domcontentloaded' });
      await page.waitForLoadState('networkidle', { timeout: Math.min(timeout, 5000) }).catch(() => {});
      await waitLoadingGone(page, cfg.loading_selectors, timeout);
      await guard.checkDOM(page);
      break;
    }
    case 'reload': {
      await page.reload({ timeout, waitUntil: 'domcontentloaded' });
      await page.waitForLoadState('networkidle', { timeout: Math.min(timeout, 5000) }).catch(() => {});
      await waitLoadingGone(page, cfg.loading_selectors, timeout);
      await guard.checkDOM(page);
      break;
    }
    case 'go_back': {
      await page.goBack({ timeout, waitUntil: 'domcontentloaded' });
      await waitLoadingGone(page, cfg.loading_selectors, timeout);
      await guard.checkDOM(page);
      break;
    }
    case 'wait_for_url': {
      const targetSub = interpolate(step.url || step.contains || val, vars);
      await page.waitForURL((u) => {
        const s = u.toString();
        if (step.regex) return new RegExp(interpolate(step.regex, vars)).test(s);
        return s.includes(targetSub);
      }, { timeout });
      break;
    }
    case 'wait_for_load_state': {
      const st = step.state || 'networkidle';
      await page.waitForLoadState(st, { timeout });
      break;
    }
    case 'click': {
      const loc = getLoc().first();
      await loc.waitFor({ state: 'visible', timeout });
      await maybeHighlight(loc);
      await loc.click({ timeout });
      await page.waitForLoadState('domcontentloaded', { timeout: Math.min(timeout, 5000) }).catch(() => {});
      await page.waitForLoadState('networkidle', { timeout: Math.min(timeout, 2500) }).catch(() => {});
      await page.waitForTimeout(120);
      await waitLoadingGone(page, cfg.loading_selectors, timeout);
      await guard.checkDOM(page);
      break;
    }
    case 'click_if_visible': {
      const loc = getLoc().first();
      const quickTimeout = step.timeout_ms || 1200;
      const visible = await loc.isVisible().catch(() => false);
      let ready = visible;
      if (!ready) {
        try {
          await loc.waitFor({ state: 'visible', timeout: quickTimeout });
          ready = true;
        } catch (_) {
          ready = false;
        }
      }
      if (ready) {
        await maybeHighlight(loc);
        await loc.click({ timeout });
        await page.waitForTimeout(150);
        await waitLoadingGone(page, cfg.loading_selectors, timeout);
        await guard.checkDOM(page);
      } else {
        didAct = false;
      }
      break;
    }
    case 'dblclick': {
      const loc = getLoc().first();
      await loc.waitFor({ state: 'visible', timeout });
      await maybeHighlight(loc);
      await loc.dblclick({ timeout });
      await page.waitForTimeout(120);
      await guard.checkDOM(page);
      break;
    }
    case 'fill': {
      const loc = getLoc().first();
      await loc.waitFor({ state: 'visible', timeout });
      await maybeHighlight(loc);
      await loc.fill(val, { timeout });
      break;
    }
    case 'type': {
      const loc = getLoc().first();
      await loc.waitFor({ state: 'visible', timeout });
      await maybeHighlight(loc);
      await loc.pressSequentially(val, { timeout });
      break;
    }
    case 'clear': {
      const loc = getLoc().first();
      await loc.waitFor({ state: 'visible', timeout });
      await loc.clear({ timeout });
      break;
    }
    case 'press': {
      const key = interpolate(step.key || val, vars);
      if (sel) {
        const loc = getLoc().first();
        await loc.waitFor({ state: 'visible', timeout });
        await maybeHighlight(loc);
        await loc.press(key, { timeout });
      } else {
        await page.keyboard.press(key);
      }
      await page.waitForTimeout(120);
      await guard.checkDOM(page);
      break;
    }
    case 'select': {
      const loc = getLoc().first();
      await loc.waitFor({ state: 'visible', timeout });
      await maybeHighlight(loc);
      if (label) {
        await loc.selectOption({ label }, { timeout });
      } else if (step.index !== undefined && step.index !== null) {
        await loc.selectOption({ index: step.index }, { timeout });
      } else {
        await loc.selectOption({ value: val }, { timeout });
      }
      break;
    }
    case 'check': {
      const loc = getLoc().first();
      await loc.waitFor({ state: 'visible', timeout });
      await maybeHighlight(loc);
      await loc.check({ timeout });
      break;
    }
    case 'uncheck': {
      const loc = getLoc().first();
      await loc.waitFor({ state: 'visible', timeout });
      await maybeHighlight(loc);
      await loc.uncheck({ timeout });
      break;
    }
    case 'hover': {
      const loc = getLoc().first();
      await loc.waitFor({ state: 'visible', timeout });
      await maybeHighlight(loc);
      await loc.hover({ timeout });
      break;
    }
    case 'upload': {
      const loc = getLoc().first();
      const files = (step.files && step.files.length > 0) ? step.files.map((f) => interpolate(f, vars)) : [val];
      await loc.setInputFiles(files, { timeout });
      break;
    }
    case 'scroll': {
      if (sel) {
        await getLoc().first().scrollIntoViewIfNeeded({ timeout });
      } else {
        await page.evaluate((y) => window.scrollBy(0, y), step.y || 400);
      }
      break;
    }
    case 'wait_for_selector': {
      const st = step.state || 'visible';
      await getLoc().first().waitFor({ state: st, timeout });
      break;
    }
    case 'wait': {
      await page.waitForTimeout(step.ms > 0 ? step.ms : 500);
      break;
    }
    case 'expect_dialog': {
      const exp = step.expect_dialog || { action: step.value || 'accept', message_contains: interpolate(step.contains, vars) };
      if (exp.message_contains) exp.message_contains = interpolate(exp.message_contains, vars);
      if (exp.prompt_text) exp.prompt_text = interpolate(exp.prompt_text, vars);
      guard.armExpectedDialog(exp);
      if (sel) {
        const loc = getLoc().first();
        await loc.waitFor({ state: 'visible', timeout });
        await maybeHighlight(loc);
        await loc.click({ timeout });
        await page.waitForTimeout(200);
        await guard.consumeExpectedDialog();
      }
      return { shotPath, armNextDialog: !sel };
    }
    case 'expect_download': {
      const dlCfg = step.download || {};
      const loc = getLoc().first();
      await loc.waitFor({ state: 'visible', timeout });
      await maybeHighlight(loc);
      const [download] = await Promise.all([
        page.waitForEvent('download', { timeout }),
        loc.click({ timeout }),
      ]);
      const failErr = await download.failure();
      if (failErr) {
        throw new Error(`download failed: ${failErr}`);
      }
      const suggested = download.suggestedFilename();
      if (dlCfg.filename_contains && !suggested.toLowerCase().includes(interpolate(dlCfg.filename_contains, vars).toLowerCase())) {
        throw new Error(`downloaded filename "${suggested}" does not contain "${dlCfg.filename_contains}"`);
      }
      let savedPath = dlCfg.save_path ? interpolate(dlCfg.save_path, vars) : path.join(artifactsDir, `${safeFileName(caseID)}_dl_${stepIdx}_${safeFileName(suggested)}`);
      fs.mkdirSync(path.dirname(savedPath), { recursive: true });
      await download.saveAs(savedPath);
      const st = fs.statSync(savedPath);
      const minBytes = (dlCfg.min_bytes !== undefined && dlCfg.min_bytes > 0) ? dlCfg.min_bytes : 1;
      if (st.size < minBytes) {
        throw new Error(`downloaded file "${suggested}" size ${st.size} bytes < required ${minBytes} bytes`);
      }
      break;
    }
    case 'expect_popup': {
      const loc = getLoc().first();
      await loc.waitFor({ state: 'visible', timeout });
      await maybeHighlight(loc);
      const [popup] = await Promise.all([
        page.waitForEvent('popup', { timeout }),
        loc.click({ timeout }),
      ]);
      guard.attach(popup);
      await popup.waitForLoadState('domcontentloaded', { timeout }).catch(() => {});
      await guard.checkDOM(popup);
      const subSteps = step.popup_steps || [];
      for (let pi = 0; pi < subSteps.length; pi++) {
        await executeStep(popup, context, subSteps[pi], vars, guard, cfg, artifactsDir, `${caseID}_popup`, pi + 1, subSteps.length);
      }
      await popup.close().catch(() => {});
      break;
    }
    case 'assert_visible': {
      const loc = getLoc().first();
      await loc.waitFor({ state: 'visible', timeout });
      await maybeHighlight(loc);
      break;
    }
    case 'assert_hidden': {
      const loc = getLoc().first();
      await loc.waitFor({ state: 'hidden', timeout });
      break;
    }
    case 'assert_text': {
      const targetSel = sel || 'body';
      const expExact = step.exact ? interpolate(val, vars) : '';
      const expContains = interpolate(step.contains || (!step.exact && !step.not_contains ? val : ''), vars);
      const expNotContains = interpolate(step.not_contains, vars);
      await pollUntil(async () => {
        const loc = resolveLocator(page, targetSel).first();
        await loc.waitFor({ state: 'attached', timeout: Math.min(timeout, 2000) });
        const actual = (await loc.innerText()).trim();
        if (step.exact && actual !== expExact) {
          throw new Error(`expected exact text "${expExact}", got "${actual}"`);
        }
        if (expContains && !actual.includes(expContains)) {
          throw new Error(`expected text containing "${expContains}", got "${actual.slice(0, 200)}"`);
        }
        if (expNotContains && actual.includes(expNotContains)) {
          throw new Error(`expected text NOT to contain "${expNotContains}", but found it in "${actual.slice(0, 200)}"`);
        }
        if (step.regex) {
          const re = new RegExp(interpolate(step.regex, vars));
          if (!re.test(actual)) {
            throw new Error(`text did not match regex ${step.regex}: "${actual.slice(0, 200)}"`);
          }
        }
      }, timeout);
      break;
    }
    case 'assert_value': {
      const expected = val;
      await pollUntil(async () => {
        const actual = await getLoc().first().inputValue({ timeout: Math.min(timeout, 2000) });
        if (step.contains) {
          if (!actual.includes(interpolate(step.contains, vars))) {
            throw new Error(`expected input value containing "${step.contains}", got "${actual}"`);
          }
        } else if (actual !== expected) {
          throw new Error(`expected input value "${expected}", got "${actual}"`);
        }
      }, timeout);
      break;
    }
    case 'assert_url': {
      const expExact = step.exact ? interpolate(step.url || val, vars) : '';
      const expContains = interpolate(step.contains || (!step.exact && !step.regex ? (step.url || val) : ''), vars);
      await pollUntil(async () => {
        const actual = page.url();
        if (step.exact && actual !== expExact) {
          throw new Error(`expected URL "${expExact}", got "${actual}"`);
        }
        if (expContains && !actual.includes(expContains)) {
          throw new Error(`expected URL containing "${expContains}", got "${actual}"`);
        }
        if (step.regex) {
          const re = new RegExp(interpolate(step.regex, vars));
          if (!re.test(actual)) {
            throw new Error(`URL "${actual}" did not match regex ${step.regex}`);
          }
        }
      }, timeout);
      break;
    }
    case 'assert_title': {
      const expected = interpolate(step.contains || val, vars);
      await pollUntil(async () => {
        const title = await page.title();
        if (step.exact ? title !== val : !title.includes(expected)) {
          throw new Error(`expected title "${expected}", got "${title}"`);
        }
      }, timeout);
      break;
    }
    case 'assert_count': {
      await pollUntil(async () => {
        const cnt = await getLoc().count();
        if (step.count !== undefined && step.count !== null && cnt !== step.count) {
          throw new Error(`expected count ${step.count} for "${sel}", got ${cnt}`);
        }
        if (step.min_count !== undefined && step.min_count !== null && cnt < step.min_count) {
          throw new Error(`expected min_count ${step.min_count} for "${sel}", got ${cnt}`);
        }
        if (step.max_count !== undefined && step.max_count !== null && cnt > step.max_count) {
          throw new Error(`expected max_count ${step.max_count} for "${sel}", got ${cnt}`);
        }
      }, timeout);
      break;
    }
    case 'assert_attribute': {
      const attr = step.attribute;
      if (!attr) throw new Error('assert_attribute requires attribute name');
      const expected = interpolate(step.contains || val, vars);
      await pollUntil(async () => {
        const actual = await getLoc().first().getAttribute(attr, { timeout: Math.min(timeout, 2000) });
        if (actual === null) throw new Error(`attribute "${attr}" missing on "${sel}"`);
        if (step.contains ? !actual.includes(expected) : actual !== val) {
          throw new Error(`expected attr ${attr}="${expected}", got "${actual}"`);
        }
      }, timeout);
      break;
    }
    case 'assert_no_dom_errors': {
      await guard.checkDOM(page);
      break;
    }
    case 'extract_text': {
      if (!step.save_as) throw new Error('extract_text requires save_as');
      const txt = (await getLoc().first().innerText({ timeout })).trim();
      vars[step.save_as] = txt;
      break;
    }
    case 'extract_attr': {
      if (!step.save_as || !step.attribute) throw new Error('extract_attr requires save_as and attribute');
      const attrVal = await getLoc().first().getAttribute(step.attribute, { timeout });
      vars[step.save_as] = attrVal || '';
      break;
    }
    case 'screenshot': {
      const outPath = path.join(artifactsDir, `${safeFileName(caseID)}_step_${stepIdx}.png`);
      fs.mkdirSync(path.dirname(outPath), { recursive: true });
      const buf = await page.screenshot({ path: outPath, fullPage: true });
      shotPath = outPath;
      if (buf && buf.length > 0) tracker.lastHash = hashBuffer(buf);
      break;
    }
    case 'save_auth_state': {
      const statePath = interpolate(val || step.url, vars);
      if (!statePath) throw new Error('save_auth_state requires value path');
      fs.mkdirSync(path.dirname(statePath), { recursive: true });
      await context.storageState({ path: statePath });
      break;
    }
    default:
      throw new Error(`unsupported browser action: "${action}"`);
  }

  const shotMode = String(cfg.screenshot_mode || '').toLowerCase();
  const explicitShot = !!(step.capture || shotMode === 'all_steps');
  const evidenceShot = !explicitShot && (
    (shotMode === 'evidence' && EVIDENCE_ACTIONS.has(action) && didAct) ||
    (cfg.uat_mode && action === 'goto')
  );
  // Capture evidence screenshot if requested, or on UI-mutating actions in evidence mode (deduped by visual hash)
  if ((explicitShot || evidenceShot) && !shotPath && !page.isClosed()) {
    if (action === 'fill' || action === 'type' || action === 'select' || action === 'check' || action === 'uncheck') {
      await page.waitForTimeout(60);
    }
    const buf = await page.screenshot({ fullPage: true }).catch(() => null);
    if (buf && buf.length > 0) {
      const h = hashBuffer(buf);
      if (explicitShot || action === 'goto' || h !== tracker.lastHash) {
        const outPath = path.join(artifactsDir, `${safeFileName(caseID)}_step_${stepIdx}.png`);
        fs.mkdirSync(path.dirname(outPath), { recursive: true });
        fs.writeFileSync(outPath, buf);
        shotPath = outPath;
        tracker.lastHash = h;
      }
    }
  }

  return { shotPath, armNextDialog: false };
}

async function ensureAuthProfile(browser, cfg, profileName, vars) {
  const prof = (cfg.auth_profiles || {})[profileName];
  if (!prof) {
    throw new Error(`auth_profile "${profileName}" not found in project.yaml`);
  }
  const statePath = prof.storage_state;
  const ctxOpts = {
    viewport: cfg.viewport || { width: 1280, height: 720 },
    ignoreHTTPSErrors: !!cfg.ignore_https_errors,
  };

  if (statePath && fs.existsSync(statePath)) {
    if (!prof.check_url && !prof.check_selector) {
      return statePath;
    }
    // Verify cached session is still valid
    const checkCtx = await browser.newContext(Object.assign({}, ctxOpts, { storageState: statePath }));
    try {
      const p = await checkCtx.newPage();
      const target = resolveURL(cfg.base_url, prof.check_url || '/', cfg.safety);
      await p.goto(target, { timeout: cfg.timeout_ms || 10000, waitUntil: 'domcontentloaded' });
      let valid = true;
      if (prof.check_selector) {
        try {
          await resolveLocator(p, prof.check_selector).first().waitFor({ state: 'visible', timeout: 2500 });
        } catch (_) {
          valid = false;
        }
      }
      if (valid) return statePath;
    } finally {
      await checkCtx.close().catch(() => {});
    }
  }

  // Run login steps in isolated context and save storageState
  const loginCtx = await browser.newContext(ctxOpts);
  try {
    const page = await loginCtx.newPage();
    const guard = new PageGuard(cfg.default_guards);
    guard.attach(page);
    const steps = prof.steps || [];
    if (steps.length === 0) {
      throw new Error(`auth_profile "${profileName}" has 0 login steps`);
    }
    for (let i = 0; i < steps.length; i++) {
      guard.setStep(i + 1, steps[i].name || steps[i].action);
      const { armNextDialog } = await executeStep(page, loginCtx, steps[i], vars, guard, cfg, cfg.artifacts_dir, `auth_${profileName}`, i + 1, steps.length);
      if (!armNextDialog) {
        await guard.consumeExpectedDialog();
      }
    }
    await guard.checkDOM(page);
    if (page.url().includes('ganti_password')) {
      throw new Error(`auth_profile "${profileName}" redirected to ganti_password (umur password >= 90 hari; jalankan SQL reset-password-age-uat-lokal.sql pada DB lokal)`);
    }
    if (guard.violations.length > 0) {
      throw new Error(`auth_profile "${profileName}" triggered guard violation: ${guard.violations[0].message}`);
    }
    if (statePath) {
      fs.mkdirSync(path.dirname(statePath), { recursive: true });
      await loginCtx.storageState({ path: statePath });
    }
    return statePath;
  } finally {
    await loginCtx.close().catch(() => {});
  }
}

async function runCase(browser, sharedState, tc, cfg, caseIndex = 1, totalCases = 1) {
  const startMs = Date.now();
  const caseResult = {
    id: tc.id,
    name: tc.name,
    module: tc.module || '',
    type: 'ui',
    expected_result: tc.expected_result || '',
    status: 'failed',
    duration_ms: 0,
    steps: [],
    guard_violations: [],
    screenshots: [],
    video_path: '',
    trace_path: '',
    error: '',
  };

  const steps = tc.steps || [];
  if (steps.length === 0) {
    caseResult.error = 'test case has 0 steps (strict anti-false-green rejection)';
    caseResult.duration_ms = Date.now() - startMs;
    return caseResult;
  }

  const vars = Object.assign({}, cfg.initial_vars || {}, sharedState.vars || {});
  const logStartOffset = tc.guards && tc.guards.disable_log_check ? 0 : getLogOffset(cfg.log_check);
  const guard = new PageGuard(tc.effective_guards);

  let context = null;
  let page = null;
  let reuseCtx = false;
  const videoMode = cfg.video || 'off';
  const traceMode = cfg.trace || 'off';
  const wantVideo = videoMode === 'on' || videoMode === 'on-failure';
  const wantTrace = traceMode === 'on' || traceMode === 'on-failure';
  const videoTmpDir = wantVideo ? path.join(cfg.artifacts_dir, `_vidtmp_${safeFileName(tc.id)}_${Date.now()}`) : '';

  try {
    let storageStatePath = '';
    if (tc.auth_profile) {
      storageStatePath = await ensureAuthProfile(browser, cfg, tc.auth_profile, vars);
    }
    if (cfg.keep_session && !wantVideo && !wantTrace && sharedState.context && sharedState.page && sharedState.authProfile === (tc.auth_profile || '')) {
      context = sharedState.context;
      page = sharedState.page;
      reuseCtx = true;
    } else {
      if (sharedState.context) {
        await sharedState.context.close().catch(() => {});
        sharedState.context = null;
        sharedState.page = null;
      }
      const ctxOpts = {
        viewport: cfg.viewport || { width: 1280, height: 720 },
        ignoreHTTPSErrors: !!cfg.ignore_https_errors,
      };
      if (storageStatePath) ctxOpts.storageState = storageStatePath;
      if (wantVideo) {
        fs.mkdirSync(videoTmpDir, { recursive: true });
        ctxOpts.recordVideo = { dir: videoTmpDir, size: cfg.viewport || { width: 1280, height: 720 } };
      }
      context = await browser.newContext(ctxOpts);
      if (wantTrace) {
        await context.tracing.start({ screenshots: true, snapshots: true, sources: false });
      }
      page = await context.newPage();
      if (cfg.keep_session && !wantVideo && !wantTrace) {
        sharedState.context = context;
        sharedState.page = page;
        sharedState.authProfile = tc.auth_profile || '';
        reuseCtx = true;
      }
    }

    guard.attach(page);

    let armedFromPrev = false;
    let aborted = false;
    const shotTracker = { lastHash: '' };

    for (let i = 0; i < steps.length; i++) {
      const step = steps[i];
      const stepIdx = i + 1;
      const stepLabel = step.name || `${step.action}${step.selector ? ' ' + step.selector : (step.url ? ' ' + step.url : '')}`;
      guard.setStep(stepIdx, stepLabel);

      if (cfg.step_interactive) {
        const resp = await waitPrompt({
          case_id: tc.id,
          step_index: stepIdx,
          total_steps: steps.length,
          label: stepLabel,
          kind: 'step',
        });
        if (resp && resp.action === 'screenshot' && !page.isClosed()) {
          const manualPath = path.join(cfg.artifacts_dir, `${safeFileName(tc.id)}_manual_${stepIdx}.png`);
          fs.mkdirSync(path.dirname(manualPath), { recursive: true });
          await page.screenshot({ path: manualPath, fullPage: true }).catch(() => {});
          if (fs.existsSync(manualPath)) caseResult.screenshots.push(manualPath);
        } else if (resp && resp.action === 'quit') {
          aborted = true;
          caseResult.error = 'aborted by user during interactive step mode';
          break;
        }
      }

      emit({
        type: 'step_event',
        case_id: tc.id,
        case_name: tc.name,
        case_index: caseIndex,
        total_cases: totalCases,
        step_index: stepIdx,
        total_steps: steps.length,
        step_name: stepLabel,
        action: step.action,
        status: 'started',
        url: page.isClosed() ? '' : page.url(),
      });

      const stepStart = Date.now();
      const prevViolationCount = guard.violations.length;
      const sr = {
        index: stepIdx,
        name: stepLabel,
        action: step.action,
        target: interpolate(step.selector || step.url || '', vars),
        status: 'passed',
        duration_ms: 0,
        url: page.url(),
        timestamp: new Date().toISOString(),
      };

      try {
        if (String(step.action || '').toLowerCase() === 'switch_auth') {
          const targetProfile = interpolate(step.profile || step.value || '', vars).trim();
          if (!targetProfile) {
            throw new Error('switch_auth requires profile (or value)');
          }
          sr.target = targetProfile;
          if (!page.isClosed()) {
            await guard.checkDOM(page);
          }
          const nextStatePath = await ensureAuthProfile(browser, cfg, targetProfile, vars);
          if (wantTrace && context) {
            await context.tracing.stop().catch(() => {});
          }
          if (reuseCtx) {
            sharedState.context = null;
            sharedState.page = null;
            sharedState.authProfile = '';
            reuseCtx = false;
          }
          if (page && !page.isClosed()) {
            await page.close().catch(() => {});
          }
          if (context) {
            await context.close().catch(() => {});
          }
          const nextCtxOpts = {
            viewport: cfg.viewport || { width: 1280, height: 720 },
            ignoreHTTPSErrors: !!cfg.ignore_https_errors,
          };
          if (nextStatePath) nextCtxOpts.storageState = nextStatePath;
          if (wantVideo) {
            fs.mkdirSync(videoTmpDir, { recursive: true });
            nextCtxOpts.recordVideo = { dir: videoTmpDir, size: cfg.viewport || { width: 1280, height: 720 } };
          }
          context = await browser.newContext(nextCtxOpts);
          if (wantTrace) {
            await context.tracing.start({ screenshots: true, snapshots: true, sources: false });
          }
          page = await context.newPage();
          shotTracker.lastHash = '';
          guard.attach(page);
          if (armedFromPrev) {
            await guard.consumeExpectedDialog();
            armedFromPrev = false;
          }
          await guard.waitPending();
          const newViolations = guard.violations.slice(prevViolationCount);
          if (newViolations.length > 0) {
            sr.status = 'failed';
            sr.error = newViolations.map((v) => v.message).join('; ');
          }
          sr.url = '';
        } else {
          const { shotPath, armNextDialog } = await executeStep(page, context, step, vars, guard, cfg, cfg.artifacts_dir, tc.id, stepIdx, steps.length, shotTracker);
          if (step.save_as && Object.prototype.hasOwnProperty.call(vars, step.save_as)) {
            sharedState.vars[step.save_as] = vars[step.save_as];
          }
          if (armedFromPrev && !armNextDialog) {
            await guard.consumeExpectedDialog();
          }
          armedFromPrev = armNextDialog;

          await guard.waitPending();
          const newViolations = guard.violations.slice(prevViolationCount);
          if (newViolations.length > 0) {
            sr.status = 'failed';
            sr.error = newViolations.map((v) => v.message).join('; ');
          }
          if (shotPath) {
            sr.screenshot = shotPath;
            caseResult.screenshots.push(shotPath);
          }
          sr.url = page.url();
        }
      } catch (err) {
        sr.status = 'failed';
        sr.error = err && err.message ? err.message : String(err);
        sr.url = page.isClosed() ? '' : page.url();
      }

      sr.duration_ms = Date.now() - stepStart;

      let liveFrameTS = 0;
      if (cfg.live_stream && !page.isClosed()) {
        liveFrameTS = await captureLiveFrame(page, cfg.artifacts_dir);
      }

      if (sr.status === 'failed') {
        if (!page.isClosed()) {
          const failBuf = await page.screenshot({ fullPage: true }).catch(() => null);
          if (failBuf && failBuf.length > 0) {
            if (sr.screenshot) {
              const prevIdx = caseResult.screenshots.lastIndexOf(sr.screenshot);
              if (prevIdx !== -1) caseResult.screenshots.splice(prevIdx, 1);
              try { fs.unlinkSync(sr.screenshot); } catch (_) {}
            }
            const failShot = path.join(cfg.artifacts_dir, `${safeFileName(tc.id)}_fail_step_${stepIdx}.png`);
            fs.mkdirSync(path.dirname(failShot), { recursive: true });
            fs.writeFileSync(failShot, failBuf);
            sr.screenshot = failShot;
            caseResult.screenshots.push(failShot);
            shotTracker.lastHash = hashBuffer(failBuf);
          }
        }
        caseResult.steps.push(sr);
        emit({
          type: 'step_event',
          case_id: tc.id,
          case_name: tc.name,
          case_index: caseIndex,
          total_cases: totalCases,
          step_index: stepIdx,
          total_steps: steps.length,
          step_name: stepLabel,
          action: step.action,
          status: 'failed',
          duration_ms: sr.duration_ms,
          message: sr.error,
          screenshot: sr.screenshot || '',
          url: sr.url || '',
          live_frame_ts: liveFrameTS,
        });
        caseResult.error = sr.error;
        break;
      }

      caseResult.steps.push(sr);
      emit({
        type: 'step_event',
        case_id: tc.id,
        case_name: tc.name,
        case_index: caseIndex,
        total_cases: totalCases,
        step_index: stepIdx,
        total_steps: steps.length,
        step_name: stepLabel,
        action: step.action,
        status: 'passed',
        duration_ms: sr.duration_ms,
        screenshot: sr.screenshot || '',
        url: sr.url || '',
        live_frame_ts: liveFrameTS,
      });
    }

    if (!aborted && !caseResult.error && armedFromPrev) {
      try {
        await guard.consumeExpectedDialog();
      } catch (err) {
        caseResult.error = err.message;
      }
    }

    if (!aborted && !page.isClosed()) {
      await guard.checkDOM(page);
    }

    await guard.waitPending();
    caseResult.guard_violations = guard.violations.slice();

    if (!(tc.guards && tc.guards.disable_log_check)) {
      const logViolations = checkLogDelta(cfg.log_check, logStartOffset);
      if (logViolations.length > 0) {
        caseResult.guard_violations.push(...logViolations);
      }
    }

    if (!caseResult.error && caseResult.guard_violations.length > 0) {
      caseResult.error = caseResult.guard_violations.map((v) => v.message).join('; ');
      if (!page.isClosed()) {
        const failShot = path.join(cfg.artifacts_dir, `${safeFileName(tc.id)}_fail_guard.png`);
        fs.mkdirSync(path.dirname(failShot), { recursive: true });
        await page.screenshot({ path: failShot, fullPage: true }).catch(() => {});
        if (fs.existsSync(failShot)) {
          caseResult.screenshots.push(failShot);
        }
      }
    }

    caseResult.status = caseResult.error === '' && caseResult.guard_violations.length === 0 ? 'passed' : 'failed';

    const shotMode = String(cfg.screenshot_mode || '').toLowerCase();
    if (caseResult.status === 'passed' && (shotMode === 'evidence' || shotMode === 'all_steps') && page && !page.isClosed()) {
      const passBuf = await page.screenshot({ fullPage: true }).catch(() => null);
      if (passBuf && passBuf.length > 0) {
        const passHash = hashBuffer(passBuf);
        if (caseResult.screenshots.length === 0 || passHash !== shotTracker.lastHash) {
          const lastStep = caseResult.steps.length > 0 ? caseResult.steps[caseResult.steps.length - 1] : null;
          const passShot = path.join(cfg.artifacts_dir, `${safeFileName(tc.id)}_pass_final.png`);
          fs.mkdirSync(path.dirname(passShot), { recursive: true });
          fs.writeFileSync(passShot, passBuf);
          shotTracker.lastHash = passHash;
          if (lastStep && !lastStep.screenshot) {
            lastStep.screenshot = passShot;
          }
          caseResult.screenshots.push(passShot);
        }
      }
    }

    if (caseResult.status === 'failed' && cfg.pause_on_fail && !cfg.headless) {
      await waitPrompt({
        case_id: tc.id,
        step_index: caseResult.steps.length,
        total_steps: steps.length,
        label: `FAILED: ${caseResult.error}`,
        kind: 'pause_on_fail',
      });
    }
  } catch (err) {
    caseResult.status = 'failed';
    caseResult.error = err && err.message ? err.message : String(err);
  } finally {
    const failed = caseResult.status !== 'passed';
    if (context && !reuseCtx) {
      if (wantTrace) {
        if (traceMode === 'on' || (traceMode === 'on-failure' && failed)) {
          const traceOut = path.join(cfg.artifacts_dir, `${safeFileName(tc.id)}_trace.zip`);
          fs.mkdirSync(path.dirname(traceOut), { recursive: true });
          await context.tracing.stop({ path: traceOut }).catch(() => {});
          if (fs.existsSync(traceOut)) caseResult.trace_path = traceOut;
        } else {
          await context.tracing.stop().catch(() => {});
        }
      }
      let rawVideoPath = '';
      if (wantVideo && page) {
        const vid = page.video();
        await page.close().catch(() => {});
        await context.close().catch(() => {});
        if (vid) {
          rawVideoPath = await vid.path().catch(() => '');
        }
      } else {
        await context.close().catch(() => {});
      }
      if (rawVideoPath && fs.existsSync(rawVideoPath)) {
        if (videoMode === 'on' || (videoMode === 'on-failure' && failed)) {
          const finalVid = path.join(cfg.artifacts_dir, `${safeFileName(tc.id)}.webm`);
          fs.mkdirSync(path.dirname(finalVid), { recursive: true });
          fs.copyFileSync(rawVideoPath, finalVid);
          caseResult.video_path = finalVid;
        }
      }
      if (videoTmpDir && fs.existsSync(videoTmpDir)) {
        fs.rmSync(videoTmpDir, { recursive: true, force: true });
      }
    }
  }

  caseResult.duration_ms = Date.now() - startMs;
  return caseResult;
}

(async () => {
  const startAll = Date.now();
  const launchOpts = {
    headless: !!job.headless,
  };
  if (job.chrome_path) launchOpts.executablePath = job.chrome_path;
  else if (job.chrome_channel) launchOpts.channel = job.chrome_channel;
  if (job.slow_mo_ms > 0) launchOpts.slowMo = job.slow_mo_ms;

  fs.mkdirSync(job.artifacts_dir, { recursive: true });

  const browser = await pw.chromium.launch(launchOpts);
  const sharedState = { context: null, page: null, authProfile: '', vars: {} };
  try {
    if (job.mode === 'auth_login') {
      const statePath = await ensureAuthProfile(browser, job, job.auth_profile_name, job.initial_vars || {});
      emit({ type: 'result', status: 'passed', storage_state: statePath, duration_ms: Date.now() - startAll });
      return;
    }

    const allCases = job.cases || [];
    const results = [];
    let passedCases = 0;
    let failedCases = 0;
    for (let ci = 0; ci < allCases.length; ci++) {
      const tc = allCases[ci];
      const res = await runCase(browser, sharedState, tc, job, ci + 1, allCases.length);
      results.push(res);
      if (res.status === 'passed') {
        passedCases++;
      } else {
        failedCases++;
      }
      emit({
        type: 'case_completed',
        case_id: tc.id,
        case_name: tc.name,
        case_index: ci + 1,
        total_cases: allCases.length,
        passed_cases: passedCases,
        failed_cases: failedCases,
        status: res.status,
        duration_ms: res.duration_ms,
        message: res.error || '',
      });
      if (job.fail_fast && res.status === 'failed') {
        break;
      }
    }
    emit({ type: 'result', cases: results, duration_ms: Date.now() - startAll });
  } finally {
    if (sharedState.context) {
      await sharedState.context.close().catch(() => {});
    }
    await browser.close().catch(() => {});
    rl.close();
  }
})().catch((err) => {
  emit({ type: 'result', error: err && err.stack ? err.stack : String(err), cases: [] });
  process.exit(1);
});
