// GoTest Agent Lite - Embedded Playwright Worker (100% deterministic, 0 false-green)
'use strict';

const dns = require('dns');
const net = require('net');
const os = require('os');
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

function hashText(str) {
  return crypto.createHash('md5').update(String(str || ''), 'utf8').digest('hex');
}

const SENSITIVE_KEY_RE = /^(pass|passwd|password|secret|token|csrf|api_key|apikey|authorization|cookie|access_token|refresh_token)$/i;
function isSensitiveKey(k) {
  const lk = String(k || '').toLowerCase();
  if (SENSITIVE_KEY_RE.test(lk)) return true;
  return lk.includes('password') || lk.includes('passwd') || lk.includes('secret') || lk.includes('token') || lk.includes('csrf') || lk.includes('api_key');
}

function redactObj(val) {
  if (Array.isArray(val)) return val.map(redactObj);
  if (val && typeof val === 'object') {
    const out = {};
    for (const [k, v] of Object.entries(val)) {
      out[k] = isSensitiveKey(k) ? '[REDACTED]' : redactObj(v);
    }
    return out;
  }
  return val;
}

function redactPayload(raw, maxLen = 4096) {
  if (!raw || typeof raw !== 'string') return '';
  let text = raw.trim();
  if (!text) return '';
  if (text.startsWith('{') || text.startsWith('[')) {
    try {
      text = JSON.stringify(redactObj(JSON.parse(text)));
    } catch (_) {}
  } else if (text.includes('=') && !text.includes('<')) {
    text = text.replace(/([A-Za-z0-9_.\-\[\]]+)=([^&\s]*)/g, (m, k, v) => {
      return isSensitiveKey(k) ? `${k}=[REDACTED]` : m;
    });
  }
  if (text.length > maxLen) {
    return text.slice(0, maxLen) + '...(truncated)';
  }
  return text;
}

async function getDomSig(page) {
  if (!page || page.isClosed()) return '';
  try {
    const sig = await page.evaluate(() => {
      const body = document.body;
      const txt = body ? (body.innerText || '') : '';
      const inputs = Array.from(document.querySelectorAll('input, textarea, select'))
        .slice(0, 60)
        .map((el) => (el.type === 'checkbox' || el.type === 'radio') ? (el.checked ? '1' : '0') : (el.type === 'password' ? String((el.value || '').length) : String(el.value || '').slice(0, 40)))
        .join('|');
      return `${document.title || ''}|${txt.length}|${txt.slice(0, 500)}|${txt.slice(-300)}|${inputs}`;
    });
    return hashText(sig);
  } catch (_) {
    return '';
  }
}

async function withTempHighlight(page, loc, isAssert, fn) {
  let restoreHandle = null;
  if (page && !page.isClosed() && loc) {
    try {
      const target = loc.first();
      const vis = await target.isVisible().catch(() => false);
      if (vis) {
        const color = isAssert ? '#10b981' : '#e11d48';
        restoreHandle = await target.evaluateHandle((el, c) => {
          const prevOutline = el.style.outline;
          const prevOffset = el.style.outlineOffset;
          el.style.outline = `3px solid ${c}`;
          el.style.outlineOffset = '2px';
          return { el, prevOutline, prevOffset };
        }, color).catch(() => null);
      }
    } catch (_) {
      restoreHandle = null;
    }
  }
  try {
    return await fn();
  } finally {
    if (restoreHandle) {
      await restoreHandle.evaluate((info) => {
        if (info && info.el) {
          info.el.style.outline = info.prevOutline || '';
          info.el.style.outlineOffset = info.prevOffset || '';
        }
      }).catch(() => {});
      await restoreHandle.dispose().catch(() => {});
    }
  }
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

function normalizeHost(raw) {
  let h = String(raw || '').trim().toLowerCase();
  if (h.startsWith('[') && h.endsWith(']')) h = h.slice(1, -1);
  if (h.endsWith('.')) h = h.slice(0, -1);
  return h;
}

function ipv4ToInt(ip) {
  const parts = String(ip || '').split('.');
  if (parts.length !== 4) return null;
  let num = 0;
  for (const p of parts) {
    if (!/^\d+$/.test(p)) return null;
    const n = Number(p);
    if (n < 0 || n > 255) return null;
    num = ((num << 8) >>> 0) + n;
  }
  return num >>> 0;
}

function matchIPv4CIDR(hostIP, cidr) {
  const idx = cidr.indexOf('/');
  if (idx === -1) return false;
  const baseStr = cidr.slice(0, idx);
  const bits = Number(cidr.slice(idx + 1));
  if (!Number.isInteger(bits) || bits < 0 || bits > 32) return false;
  const hostNum = ipv4ToInt(hostIP);
  const baseNum = ipv4ToInt(baseStr);
  if (hostNum === null || baseNum === null) return false;
  if (bits === 0) return true;
  const mask = (0xffffffff << (32 - bits)) >>> 0;
  return ((hostNum & mask) >>> 0) === ((baseNum & mask) >>> 0);
}

function isBlockedMetadataOrLinkLocal(host) {
  const h = normalizeHost(host);
  if (!h) return false;
  if (h === 'metadata.google.internal' || h === 'metadata.goog' || h === '169.254.169.254' || h === '169.254.170.2' || h === '100.100.100.200' || h === 'fd00:ec2::254') {
    return true;
  }
  if (h === '0.0.0.0' || h === '::' || h === '0:0:0:0:0:0:0:0') return true;
  if (h.startsWith('169.254.')) return true;
  if (h.startsWith('::ffff:')) {
    const mapped = h.slice(7);
    if (isBlockedMetadataOrLinkLocal(mapped)) return true;
  }
  if (h.startsWith('fe80:') || h.startsWith('fe9') || h.startsWith('fea') || h.startsWith('feb') || h.startsWith('ff02:') || h.startsWith('ff12:')) {
    return true;
  }
  return false;
}

function isLoopbackIP(ipStr) {
  const h = normalizeHost(ipStr);
  if (!h) return false;
  if (h === '::1' || h === '0:0:0:0:0:0:0:1') return true;
  if (h.startsWith('::ffff:')) {
    return isLoopbackIP(h.slice(7));
  }
  if (net.isIP(h) === 4) {
    return h.startsWith('127.');
  }
  return false;
}

const dnsValidationCache = new Map();

function checkResolvedIPAgainstSafety(ipStr, origHost, safety) {
  let cleanIP = normalizeHost(ipStr);
  if (cleanIP.startsWith('::ffff:') && net.isIP(cleanIP.slice(7)) === 4) {
    cleanIP = cleanIP.slice(7);
  }
  if (isBlockedMetadataOrLinkLocal(cleanIP)) {
    throw new Error(`safety block: host "${origHost}" resolved to blocked metadata/link-local IP ${cleanIP}`);
  }
  const normOrig = normalizeHost(origHost);
  if (isLoopbackIP(cleanIP) && net.isIP(normOrig) === 0 && normOrig !== 'localhost') {
    throw new Error(`safety block: host "${origHost}" resolved to loopback IP ${cleanIP} (DNS rebinding blocked)`);
  }
  const sf = safety || {};
  for (const deny of (sf.deny_hosts || [])) {
    if (matchHostPattern(cleanIP, deny)) {
      throw new Error(`safety block: host "${origHost}" resolved to ${cleanIP} in deny_hosts ("${deny}")`);
    }
  }
  for (const deny of (sf.enforced_deny_hosts || [])) {
    if (matchHostPattern(cleanIP, deny)) {
      throw new Error(`safety block: host "${origHost}" resolved to ${cleanIP} in GOTEST_DENY_HOSTS ("${deny}")`);
    }
  }
}

async function validateHostDNS(rawURL, safety) {
  let u;
  try {
    u = new URL(String(rawURL || '').trim());
  } catch (_) {
    return;
  }
  const scheme = String(u.protocol || '').toLowerCase();
  if (scheme !== 'http:' && scheme !== 'https:') return;
  const host = normalizeHost(u.hostname);
  if (!host) return;
  if (net.isIP(host) !== 0) {
    checkResolvedIPAgainstSafety(host, host, safety);
    return;
  }
  const now = Date.now();
  let ips;
  const cached = dnsValidationCache.get(host);
  if (cached && cached.exp > now) {
    ips = cached.ips;
  } else {
    let timer;
    try {
      const res = await Promise.race([
        dns.promises.lookup(host, { all: true }),
        new Promise((_, reject) => {
          timer = setTimeout(() => reject(new Error('DNS lookup timeout')), 3000);
        }),
      ]);
      ips = (res || []).map((r) => r && r.address).filter(Boolean);
    } catch (err) {
      throw new Error(`safety block: DNS lookup failed for "${host}": ${err && err.message ? err.message : err}`);
    } finally {
      if (timer) clearTimeout(timer);
    }
    if (!ips || ips.length === 0) {
      throw new Error(`safety block: host "${host}" resolved to no IP addresses`);
    }
    if (dnsValidationCache.size > 512) dnsValidationCache.clear();
    dnsValidationCache.set(host, { ips, exp: now + 30000 });
  }
  for (const ip of ips) {
    checkResolvedIPAgainstSafety(ip, host, safety);
  }
}

function matchHostPattern(host, pattern) {
  const h = normalizeHost(host);
  let p = String(pattern || '').trim().toLowerCase();
  if (!p || !h) return false;
  if (p === '*') return true;
  if (p.includes('/')) {
    return matchIPv4CIDR(h, p);
  }
  if (p.startsWith('[')) {
    const end = p.indexOf(']');
    if (end > 1) p = p.slice(1, end);
  } else if (net.isIP(p) === 0 && p.includes(':') && p.indexOf(':') === p.lastIndexOf(':')) {
    p = p.split(':')[0];
  }
  p = normalizeHost(p);
  if (net.isIP(p) === 6 && net.isIP(h) === 6) {
    return h === p || ((h === '::1' || h === '0:0:0:0:0:0:0:1') && (p === '::1' || p === '0:0:0:0:0:0:0:1'));
  }
  if (p.startsWith('*.')) {
    const suffix = p.slice(1);
    return h.endsWith(suffix) && h.length > suffix.length;
  }
  return h === p;
}

function validateTargetURL(rawURL, safety, opts = {}) {
  const trimmed = String(rawURL || '').trim();
  if (!trimmed || trimmed.startsWith('#') || trimmed.startsWith('?') || trimmed.toLowerCase() === 'about:blank') {
    return;
  }
  if (trimmed.startsWith('//')) {
    throw new Error(`safety block: protocol-relative URL "${rawURL}" is not allowed`);
  }
  if (trimmed.startsWith('/')) {
    return;
  }
  let u;
  try {
    u = new URL(trimmed);
  } catch (err) {
    throw new Error(`invalid target URL "${rawURL}": ${err.message}`);
  }
  const scheme = String(u.protocol || '').toLowerCase();
  if (scheme && scheme !== 'http:' && scheme !== 'https:') {
    throw new Error(`safety block: disallowed URL scheme "${scheme}" in "${rawURL}"`);
  }
  const host = normalizeHost(u.hostname);
  if (!host) throw new Error(`Target URL ${rawURL} has empty host`);
  if (isBlockedMetadataOrLinkLocal(host)) {
    throw new Error(`safety block: target host "${host}" is blocked metadata/link-local address`);
  }
  const sf = safety || {};
  for (const deny of (sf.deny_hosts || [])) {
    if (matchHostPattern(host, deny)) {
      throw new Error(`safety block: target host "${host}" is in deny_hosts ("${deny}")`);
    }
  }
  for (const deny of (sf.enforced_deny_hosts || [])) {
    if (matchHostPattern(host, deny)) {
      throw new Error(`safety block: target host "${host}" is in server GOTEST_DENY_HOSTS ("${deny}")`);
    }
  }
  if (!opts.denyOnly) {
    const enforcedAllowed = sf.enforced_allowed_hosts || [];
    if (enforcedAllowed.length > 0 && !enforcedAllowed.some((a) => matchHostPattern(host, a))) {
      throw new Error(`safety block: target host "${host}" is not in server GOTEST_ALLOWED_HOSTS [${enforcedAllowed.join(', ')}]`);
    }
    const allowed = sf.allowed_hosts || [];
    if (allowed.length > 0 && !allowed.some((a) => matchHostPattern(host, a))) {
      throw new Error(`safety block: target host "${host}" is not in allowed_hosts [${allowed.join(', ')}]`);
    }
  }
}

function hasExplicitScheme(str) {
  const idx = str.indexOf(':');
  if (idx <= 0) return false;
  const slash = str.indexOf('/');
  if (slash !== -1 && slash < idx) return false;
  const q = str.indexOf('?');
  if (q !== -1 && q < idx) return false;
  return /^[A-Za-z][A-Za-z0-9+.-]*$/.test(str.slice(0, idx));
}

function resolveURL(baseURL, target, safety) {
  let t = String(target || '').trim();
  if (!t) t = '/';
  if (t.toLowerCase() === 'about:blank') return 'about:blank';
  if (t.startsWith('//')) {
    validateTargetURL(t, safety || {});
  }
  let resolved;
  if (hasExplicitScheme(t)) {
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

function resolveExistingRealpath(target) {
  const cleaned = path.resolve(target);
  try {
    return fs.realpathSync(cleaned);
  } catch (err) {
    if (!err || err.code !== 'ENOENT') throw err;
  }
  const tail = [];
  let cur = cleaned;
  while (true) {
    const parent = path.dirname(cur);
    if (parent === cur) return cleaned;
    tail.unshift(path.basename(cur));
    try {
      const rp = fs.realpathSync(parent);
      return path.join(rp, ...tail);
    } catch (err) {
      if (!err || err.code !== 'ENOENT') throw err;
    }
    cur = parent;
  }
}

function resolveSandboxedPath(rawPath, rootDir, opts = {}) {
  const trimmed = String(rawPath || '').trim();
  if (!trimmed || trimmed.includes('\0')) {
    throw new Error('safety block: invalid or empty file path');
  }
  if (!rootDir) {
    throw new Error('safety block: sandbox root directory is not configured');
  }
  const absRoot = path.resolve(rootDir);
  if (opts.mkdirRoot) {
    fs.mkdirSync(absRoot, { recursive: true });
  }
  const realRoot = resolveExistingRealpath(absRoot);
  const resolveFrom = opts.resolveFrom ? path.resolve(opts.resolveFrom) : absRoot;
  const candidate = path.isAbsolute(trimmed) ? path.resolve(trimmed) : path.resolve(resolveFrom, trimmed);

  const lexRel = path.relative(absRoot, candidate);
  if (!lexRel || lexRel === '.' || lexRel === '..' || lexRel.startsWith('..' + path.sep) || path.isAbsolute(lexRel)) {
    throw new Error(`safety block: path "${rawPath}" escapes sandbox directory`);
  }
  const realTarget = resolveExistingRealpath(candidate);
  const realRel = path.relative(realRoot, realTarget);
  if (!realRel || realRel === '.' || realRel === '..' || realRel.startsWith('..' + path.sep) || path.isAbsolute(realRel)) {
    throw new Error(`safety block: symlink path "${rawPath}" escapes sandbox directory`);
  }
  if (opts.denyDotfiles) {
    for (const rel of [lexRel, realRel]) {
      for (const seg of rel.split(path.sep)) {
        if (seg.startsWith('.')) {
          throw new Error(`safety block: hidden path segment "${seg}" is not allowed`);
        }
      }
    }
  }
  if (opts.allowedExts && opts.allowedExts.length > 0) {
    const absExt = path.extname(candidate).toLowerCase();
    const realExt = path.extname(realTarget).toLowerCase();
    const okAbs = opts.allowedExts.some((e) => e.toLowerCase() === absExt);
    const okReal = opts.allowedExts.some((e) => e.toLowerCase() === realExt);
    if (!okAbs || !okReal) {
      throw new Error(`safety block: extension "${absExt}" is not allowed (allowed: ${opts.allowedExts.join(', ')})`);
    }
  }
  return candidate;
}

async function attachSafetyRoute(context, safety) {
  await context.route('**/*', async (route) => {
    const req = route.request();
    const rawURL = req.url();
    const low = String(rawURL || '').toLowerCase();
    const isNav = req.isNavigationRequest();
    if (low === 'about:blank') {
      await route.continue();
      return;
    }
    if (!isNav && (low.startsWith('data:') || low.startsWith('blob:'))) {
      await route.continue();
      return;
    }
    try {
      const rtype = req.resourceType();
      const strictAllow = isNav || rtype === 'fetch' || rtype === 'xhr' || rtype === 'websocket' || rtype === 'eventsource';
      validateTargetURL(rawURL, safety || {}, { denyOnly: !strictAllow });
      await validateHostDNS(rawURL, safety || {});
      await route.continue();
    } catch (_) {
      await route.abort('blockedbyclient').catch(() => {});
    }
  });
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

function resolveLocator(page, selector, exact) {
  const s = String(selector || '').trim();
  const useExact = !!exact;
  if (s.startsWith('exact_text=')) {
    return page.getByText(stripQuotes(s.slice(11)), { exact: true });
  }
  if (s.startsWith('text=')) {
    return page.getByText(stripQuotes(s.slice(5)), useExact ? { exact: true } : undefined);
  }
  if (s.startsWith('label=')) {
    return page.getByLabel(stripQuotes(s.slice(6)), useExact ? { exact: true } : undefined);
  }
  if (s.startsWith('placeholder=')) {
    return page.getByPlaceholder(stripQuotes(s.slice(12)), useExact ? { exact: true } : undefined);
  }
  if (s.startsWith('role=')) {
    const rest = s.slice(5).trim();
    const m = rest.match(/^([a-zA-Z0-9_-]+)(?:\[name=(?:"([^"]*)"|'([^']*)'|([^\]]*))\])?$/);
    if (m) {
      const role = m[1];
      const name = m[2] !== undefined ? m[2] : (m[3] !== undefined ? m[3] : m[4]);
      if (name !== undefined) {
        return page.getByRole(role, useExact ? { name, exact: true } : { name });
      }
      return page.getByRole(role);
    }
  }
  return page.locator(s);
}

class PageGuard {
  constructor(cfg, safety) {
    this.cfg = cfg;
    this.safety = safety || {};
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
      const status = resp.status();
      const respURL = resp.url();
      if (status >= 300 && status < 400) {
        const hdrs = typeof resp.headers === 'function' ? (resp.headers() || {}) : {};
        const loc = hdrs.location || hdrs.Location || '';
        if (loc) {
          try {
            const resolvedLoc = new URL(loc, respURL).toString();
            validateTargetURL(resolvedLoc, this.safety || {});
          } catch (secErr) {
            this.violations.push({
              category: 'safety_block',
              severity: 'critical',
              message: secErr && secErr.message ? secErr.message : String(secErr),
              url: loc,
              step_index: this.stepIndex,
              step_name: this.stepName,
              timestamp: new Date().toISOString(),
            });
          }
        }
      }
      if (!this.cfg.fail_on_http_error) return;
      if (status < (this.cfg.http_error_min_status || 400)) return;
      if ((this.cfg.allow_http_statuses || []).includes(status)) return;
      if (matchesAnyPattern(respURL, this.cfg.ignore_url_patterns)) return;
      const req = resp.request ? resp.request() : null;
      const method = req ? req.method() : '';
      const violation = {
        category: 'http_error',
        severity: 'critical',
        message: `HTTP ${status} on ${method} ${respURL}`,
        url: respURL,
        method,
        status,
        step_index: this.stepIndex,
        step_name: this.stepName,
        timestamp: new Date().toISOString(),
      };
      this.violations.push(violation);

      const capPromise = (async () => {
        try {
          if (req && typeof req.postData === 'function') {
            const postData = req.postData();
            if (postData) violation.request_body = redactPayload(postData, 4096);
          }
          const headers = typeof resp.headers === 'function' ? (resp.headers() || {}) : {};
          const ct = headers['content-type'] || headers['Content-Type'] || '';
          if (ct) violation.content_type = ct;
          if (ct === '' || /json|text|xml|html|javascript|form/i.test(ct)) {
            const rawBody = await Promise.race([
              resp.text(),
              new Promise((_, rej) => setTimeout(() => rej(new Error('body timeout')), 1500)),
            ]).catch(() => '');
            if (rawBody) {
              const redacted = redactPayload(rawBody, 4096);
              if (redacted) {
                violation.response_body = redacted;
                violation.details = redacted.slice(0, 600);
              }
            }
          }
        } catch (_) {}
      })();
      this.pendingPromises.push(capPromise);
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
  const tracker = shotTracker || { lastHash: '', lastDomSig: '', lastURL: '' };
  const timeout = step.timeout_ms > 0 ? step.timeout_ms : (cfg.timeout_ms || 10000);
  const action = String(step.action || '').toLowerCase();
  const sel = interpolate(step.selector, vars);
  const val = interpolate(step.value, vars);
  const label = interpolate(step.label, vars);
  const stepTitle = step.name || `${action}${sel ? ' ' + sel : (step.url ? ' ' + step.url : '')}`;
  const preURL = page && !page.isClosed() ? page.url() : '';

  if (!cfg.headless && (cfg.uat_mode || cfg.visual_highlight)) {
    await showHUD(page, stepIdx, totalSteps, stepTitle, sel);
  }

  // Wait for loading spinners before non-goto/non-wait steps
  if (!['goto', 'wait', 'wait_for_load_state', 'expect_dialog'].includes(action)) {
    await waitLoadingGone(page, cfg.loading_selectors, timeout);
  }

  const getLoc = () => resolveLocator(page, sel, !!step.exact);
  const getVisibleLoc = () => getLoc().filter({ visible: true }).first();
  const resolveStepLocator = async (requireVisible) => {
    const fbs = Array.isArray(step.fallbacks) ? step.fallbacks.map((f) => interpolate(f, vars)).filter(Boolean) : [];
    const primary = requireVisible ? getVisibleLoc() : getLoc().first();
    if (fbs.length === 0) {
      return { loc: primary, usedFallback: '' };
    }
    const waitState = requireVisible ? 'visible' : 'attached';
    try {
      await primary.waitFor({ state: waitState, timeout: Math.min(timeout, 2500) });
      return { loc: primary, usedFallback: '' };
    } catch (primaryErr) {
      for (const fb of fbs) {
        try {
          const base = resolveLocator(page, fb, !!step.exact);
          const cand = requireVisible ? base.filter({ visible: true }).first() : base.first();
          await cand.waitFor({ state: waitState, timeout: Math.min(timeout, 1500) });
          return { loc: cand, usedFallback: fb };
        } catch (_) {}
      }
      throw primaryErr;
    }
  };
  const maybeHighlight = async (loc) => {
    if (!cfg.headless && (cfg.uat_mode || cfg.visual_highlight)) {
      await highlightLocator(loc);
    }
  };

  let shotPath = '';
  let didAct = true;
  let activeLoc = null;
  let usedFallback = '';

  switch (action) {
    case 'goto': {
      const targetURL = resolveURL(cfg.base_url, interpolate(step.url, vars), cfg.safety);
      await page.goto(targetURL, { timeout, waitUntil: 'domcontentloaded' });
      validateTargetURL(page.url(), cfg.safety);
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
      validateTargetURL(page.url(), cfg.safety);
      break;
    }
    case 'wait_for_load_state': {
      const st = step.state || 'networkidle';
      await page.waitForLoadState(st, { timeout });
      break;
    }
    case 'click': {
      const resolved = await resolveStepLocator(true);
      const loc = resolved.loc;
      usedFallback = resolved.usedFallback;
      activeLoc = loc;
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
      const resolved = await resolveStepLocator(true).catch(() => ({ loc: getVisibleLoc(), usedFallback: '' }));
      const loc = resolved.loc;
      usedFallback = resolved.usedFallback;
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
        activeLoc = loc;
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
      const resolved = await resolveStepLocator(true);
      const loc = resolved.loc;
      usedFallback = resolved.usedFallback;
      activeLoc = loc;
      await loc.waitFor({ state: 'visible', timeout });
      await maybeHighlight(loc);
      await loc.dblclick({ timeout });
      await page.waitForTimeout(120);
      await guard.checkDOM(page);
      break;
    }
    case 'fill': {
      const resolved = await resolveStepLocator(true);
      const loc = resolved.loc;
      usedFallback = resolved.usedFallback;
      activeLoc = loc;
      await loc.waitFor({ state: 'visible', timeout });
      await maybeHighlight(loc);
      await loc.fill(val, { timeout });
      break;
    }
    case 'type': {
      const resolved = await resolveStepLocator(true);
      const loc = resolved.loc;
      usedFallback = resolved.usedFallback;
      activeLoc = loc;
      await loc.waitFor({ state: 'visible', timeout });
      await maybeHighlight(loc);
      await loc.pressSequentially(val, { timeout });
      break;
    }
    case 'clear': {
      const resolved = await resolveStepLocator(true);
      const loc = resolved.loc;
      usedFallback = resolved.usedFallback;
      activeLoc = loc;
      await loc.waitFor({ state: 'visible', timeout });
      await loc.clear({ timeout });
      break;
    }
    case 'press': {
      const key = interpolate(step.key || val, vars);
      if (sel) {
        const resolved = await resolveStepLocator(true);
        const loc = resolved.loc;
        usedFallback = resolved.usedFallback;
        activeLoc = loc;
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
      const resolved = await resolveStepLocator(true);
      const loc = resolved.loc;
      usedFallback = resolved.usedFallback;
      activeLoc = loc;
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
      const resolved = await resolveStepLocator(true);
      const loc = resolved.loc;
      usedFallback = resolved.usedFallback;
      activeLoc = loc;
      await loc.waitFor({ state: 'visible', timeout });
      await maybeHighlight(loc);
      await loc.check({ timeout });
      break;
    }
    case 'uncheck': {
      const resolved = await resolveStepLocator(true);
      const loc = resolved.loc;
      usedFallback = resolved.usedFallback;
      activeLoc = loc;
      await loc.waitFor({ state: 'visible', timeout });
      await maybeHighlight(loc);
      await loc.uncheck({ timeout });
      break;
    }
    case 'hover': {
      const resolved = await resolveStepLocator(true);
      const loc = resolved.loc;
      usedFallback = resolved.usedFallback;
      activeLoc = loc;
      await loc.waitFor({ state: 'visible', timeout });
      await maybeHighlight(loc);
      await loc.hover({ timeout });
      break;
    }
    case 'upload': {
      const loc = getLoc().first();
      const rawFiles = (step.files && step.files.length > 0) ? step.files.map((f) => interpolate(f, vars)) : [val];
      const files = cfg.sandbox_files
        ? rawFiles.map((f) => resolveSandboxedPath(f, cfg.sandbox_project_dir, { denyDotfiles: true, resolveFrom: cfg.sandbox_project_dir }))
        : rawFiles;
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
      const loc = st === 'visible' ? getVisibleLoc() : getLoc().first();
      await loc.waitFor({ state: st, timeout });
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
        const loc = getVisibleLoc();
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
      const loc = getVisibleLoc();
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
      let savedPath;
      if (dlCfg.save_path) {
        const rawSavePath = interpolate(dlCfg.save_path, vars);
        savedPath = cfg.sandbox_files
          ? resolveSandboxedPath(rawSavePath, artifactsDir, { denyDotfiles: true, resolveFrom: artifactsDir })
          : rawSavePath;
      } else {
        savedPath = path.join(artifactsDir, `${safeFileName(caseID)}_dl_${stepIdx}_${safeFileName(suggested)}`);
      }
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
      const loc = getVisibleLoc();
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
      const resolved = await resolveStepLocator(true);
      const loc = resolved.loc;
      usedFallback = resolved.usedFallback;
      activeLoc = loc;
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
      const fbs = Array.isArray(step.fallbacks) ? step.fallbacks.map((f) => interpolate(f, vars)).filter(Boolean) : [];
      await pollUntil(async () => {
        let loc = resolveLocator(page, targetSel, !!step.exact).first();
        try {
          await loc.waitFor({ state: 'attached', timeout: Math.min(timeout, 2000) });
        } catch (err) {
          let found = false;
          for (const fb of fbs) {
            const cand = resolveLocator(page, fb, !!step.exact).first();
            try {
              await cand.waitFor({ state: 'attached', timeout: 800 });
              loc = cand;
              usedFallback = fb;
              found = true;
              break;
            } catch (_) {}
          }
          if (!found) throw err;
        }
        activeLoc = loc;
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
      const outPath = path.join(artifactsDir, `${safeFileName(caseID)}_step_${stepIdx}.jpg`);
      fs.mkdirSync(path.dirname(outPath), { recursive: true });
      const buf = await page.screenshot({ path: outPath, fullPage: true, type: 'jpeg', quality: 82 });
      shotPath = outPath;
      if (buf && buf.length > 0) tracker.lastHash = hashBuffer(buf);
      tracker.lastDomSig = await getDomSig(page);
      tracker.lastURL = page.url();
      break;
    }
    case 'save_auth_state': {
      const rawStatePath = interpolate(val || step.url, vars);
      if (!rawStatePath) throw new Error('save_auth_state requires value path');
      let statePath = rawStatePath;
      if (cfg.sandbox_files) {
        const authRoot = path.join(cfg.sandbox_project_dir || '', '.auth');
        statePath = resolveSandboxedPath(rawStatePath, authRoot, {
          denyDotfiles: true,
          allowedExts: ['.json'],
          resolveFrom: cfg.sandbox_project_dir || authRoot,
          mkdirRoot: true,
        });
      }
      fs.mkdirSync(path.dirname(statePath), { recursive: true });
      await context.storageState({ path: statePath });
      try { fs.chmodSync(statePath, 0o600); } catch (_) {}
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
  // Capture compressed evidence screenshot if requested, or on UI-mutating actions in evidence mode (deduped)
  if ((explicitShot || evidenceShot) && !shotPath && !page.isClosed()) {
    if (action === 'fill' || action === 'type' || action === 'select' || action === 'check' || action === 'uncheck') {
      await page.waitForTimeout(60);
    }
    const postURL = page.url();
    const samePage = preURL !== '' && postURL === preURL && action !== 'goto';
    const isAssert = action.startsWith('assert_') || action.startsWith('expect_');
    const hlLoc = samePage ? activeLoc : null;
    const buf = await withTempHighlight(page, hlLoc, isAssert, () =>
      page.screenshot({ fullPage: false, type: 'jpeg', quality: 78 }).catch(() => null)
    );
    if (buf && buf.length > 0) {
      const h = hashBuffer(buf);
      const domSig = await getDomSig(page);
      const changed = explicitShot || action === 'goto' || postURL !== tracker.lastURL || (domSig !== '' && domSig !== tracker.lastDomSig) || h !== tracker.lastHash;
      if (changed) {
        const outPath = path.join(artifactsDir, `${safeFileName(caseID)}_step_${stepIdx}.jpg`);
        fs.mkdirSync(path.dirname(outPath), { recursive: true });
        fs.writeFileSync(outPath, buf);
        shotPath = outPath;
        tracker.lastHash = h;
        tracker.lastDomSig = domSig;
        tracker.lastURL = postURL;
      }
    }
  }

  return { shotPath, armNextDialog: false, usedFallback };
}

async function ensureAuthProfile(browser, cfg, profileName, vars) {
  const prof = (cfg.auth_profiles || {})[profileName];
  if (!prof) {
    throw new Error(`auth_profile "${profileName}" not found in project.yaml`);
  }
  let statePath = prof.storage_state;
  if (cfg.sandbox_files && statePath) {
    const authRoot = path.join(cfg.sandbox_project_dir || '', '.auth');
    statePath = resolveSandboxedPath(statePath, authRoot, {
      denyDotfiles: true,
      allowedExts: ['.json'],
      resolveFrom: cfg.sandbox_project_dir || authRoot,
      mkdirRoot: true,
    });
  }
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
    await attachSafetyRoute(checkCtx, cfg.safety);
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
  await attachSafetyRoute(loginCtx, cfg.safety);
  try {
    const page = await loginCtx.newPage();
    const guard = new PageGuard(cfg.default_guards, cfg.safety);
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
      try { fs.chmodSync(statePath, 0o600); } catch (_) {}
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
    requirement_id: tc.requirement_id || '',
    acceptance_criteria: tc.acceptance_criteria || '',
    auth_profile: tc.auth_profile || '',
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

  const vars = Object.assign({}, cfg.initial_vars || {}, sharedState.vars || {}, tc.initial_vars || {});
  const logStartOffset = tc.guards && tc.guards.disable_log_check ? 0 : getLogOffset(cfg.log_check);
  const guard = new PageGuard(tc.effective_guards, cfg.safety);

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
      await attachSafetyRoute(context, cfg.safety);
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
    const shotTracker = { lastHash: '', lastDomSig: '', lastURL: '' };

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
          const manualPath = path.join(cfg.artifacts_dir, `${safeFileName(tc.id)}_manual_${stepIdx}.jpg`);
          fs.mkdirSync(path.dirname(manualPath), { recursive: true });
          await page.screenshot({ path: manualPath, fullPage: true, type: 'jpeg', quality: 82 }).catch(() => {});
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
          await attachSafetyRoute(context, cfg.safety);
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
          const { shotPath, armNextDialog, usedFallback } = await executeStep(page, context, step, vars, guard, cfg, cfg.artifacts_dir, tc.id, stepIdx, steps.length, shotTracker);
          if (usedFallback) {
            sr.used_fallback = usedFallback;
          }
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
          const failBuf = await page.screenshot({ fullPage: true, type: 'jpeg', quality: 82 }).catch(() => null);
          if (failBuf && failBuf.length > 0) {
            if (sr.screenshot) {
              const prevIdx = caseResult.screenshots.lastIndexOf(sr.screenshot);
              if (prevIdx !== -1) caseResult.screenshots.splice(prevIdx, 1);
              try { fs.unlinkSync(sr.screenshot); } catch (_) {}
            }
            const failShot = path.join(cfg.artifacts_dir, `${safeFileName(tc.id)}_fail_step_${stepIdx}.jpg`);
            fs.mkdirSync(path.dirname(failShot), { recursive: true });
            fs.writeFileSync(failShot, failBuf);
            sr.screenshot = failShot;
            caseResult.screenshots.push(failShot);
            shotTracker.lastHash = hashBuffer(failBuf);
            shotTracker.lastDomSig = await getDomSig(page);
            shotTracker.lastURL = page.url();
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
        const failShot = path.join(cfg.artifacts_dir, `${safeFileName(tc.id)}_fail_guard.jpg`);
        fs.mkdirSync(path.dirname(failShot), { recursive: true });
        await page.screenshot({ path: failShot, fullPage: true, type: 'jpeg', quality: 82 }).catch(() => {});
        if (fs.existsSync(failShot)) {
          caseResult.screenshots.push(failShot);
        }
      }
    }

    caseResult.status = caseResult.error === '' && caseResult.guard_violations.length === 0 ? 'passed' : 'failed';

    const shotMode = String(cfg.screenshot_mode || '').toLowerCase();
    if (caseResult.status === 'passed' && (shotMode === 'evidence' || shotMode === 'all_steps') && page && !page.isClosed()) {
      const domSig = await getDomSig(page);
      const curURL = page.url();
      const needsFinal = caseResult.screenshots.length === 0 || curURL !== shotTracker.lastURL || (domSig !== '' && domSig !== shotTracker.lastDomSig);
      if (needsFinal) {
        const passBuf = await page.screenshot({ fullPage: false, type: 'jpeg', quality: 78 }).catch(() => null);
        if (passBuf && passBuf.length > 0) {
          const passHash = hashBuffer(passBuf);
          const lastStep = caseResult.steps.length > 0 ? caseResult.steps[caseResult.steps.length - 1] : null;
          const passShot = path.join(cfg.artifacts_dir, `${safeFileName(tc.id)}_pass_final.jpg`);
          fs.mkdirSync(path.dirname(passShot), { recursive: true });
          fs.writeFileSync(passShot, passBuf);
          shotTracker.lastHash = passHash;
          shotTracker.lastDomSig = domSig;
          shotTracker.lastURL = curURL;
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
  if (process.platform === 'linux') {
    const args = ['--disable-dev-shm-usage'];
    if (process.env.GOTEST_CHROME_NO_SANDBOX === 'true' || fs.existsSync('/.dockerenv')) {
      args.push('--no-sandbox', '--disable-setuid-sandbox');
    }
    launchOpts.args = args;
  }

  fs.mkdirSync(job.artifacts_dir, { recursive: true });

  const browser = await pw.chromium.launch(launchOpts);
  const sharedState = { context: null, page: null, authProfile: '', vars: Object.assign({}, job.initial_vars || {}) };
  try {
    if (job.mode === 'auth_login') {
      const statePath = await ensureAuthProfile(browser, job, job.auth_profile_name, sharedState.vars);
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
    emit({ type: 'result', cases: results, exported_vars: sharedState.vars, duration_ms: Date.now() - startAll });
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
