(() => {
  'use strict';

  const ICONS = {
    sun: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/></svg>`,
    moon: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/></svg>`,
    chevron: `<svg class="select-chevron" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg>`,
    play: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polygon points="6 3 20 12 6 21 6 3"/></svg>`,
    eye: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="M2 12s3-7 10-7 10 7 10 7-3 7-10 7-10-7-10-7Z"/><circle cx="12" cy="12" r="3"/></svg>`,
    pencil: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="M12 20h9"/><path d="M16.5 3.5a2.12 2.12 0 0 1 3 3L7 19l-4 1 1-4Z"/></svg>`,
    rotate: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 1 1-9-9c2.52 0 4.93 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/></svg>`,
    search: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/></svg>`,
    plus: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h14"/><path d="M12 5v14"/></svg>`,
    shield: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10"/><path d="m9 12 2 2 4-4"/></svg>`,
    layers: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="m12.83 2.18a2 2 0 0 0-1.66 0L2.6 6.08a1 1 0 0 0 0 1.83l8.58 3.91a2 2 0 0 0 1.66 0l8.58-3.9a1 1 0 0 0 0-1.83Z"/><path d="m22 17.65-9.17 4.16a2 2 0 0 1-1.66 0L2 17.65"/><path d="m22 12.65-9.17 4.16a2 2 0 0 1-1.66 0L2 12.65"/></svg>`,
    monitor: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><rect width="20" height="14" x="2" y="3" rx="2"/><path d="M12 17v4"/><path d="M8 21h8"/></svg>`,
    terminal: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><polyline points="4 17 10 11 4 5"/><line x1="12" x2="20" y1="19" y2="19"/></svg>`,
    film: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><rect width="18" height="18" x="3" y="3" rx="2"/><path d="M7 3v18"/><path d="M17 3v18"/><path d="M3 12h18"/></svg>`,
    fileText: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/></svg>`,
    arrowLeft: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m12 19-7-7 7-7"/><path d="M19 12H5"/></svg>`,
    arrowRight: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h14"/><path d="m12 5 7 7-7 7"/></svg>`,
    x: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>`,
    check: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M20 6 9 17l-5-5"/></svg>`,
    loader: `<svg class="spin" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 1 1-6.219-8.56"/></svg>`,
    key: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><circle cx="7.5" cy="15.5" r="5.5"/><path d="m21 2-9.6 9.6"/><path d="m15.5 7.5 3 3L22 7l-3-3"/></svg>`,
    video: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="m16 13 5.223 3.482a.5.5 0 0 0 .777-.416V7.87a.5.5 0 0 0-.752-.432L16 10.5"/><rect x="2" y="6" width="14" height="12" rx="2"/></svg>`,
    alert: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3Z"/><path d="M12 9v4"/><path d="M12 17h.01"/></svg>`,
    flow: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><rect width="6" height="6" x="9" y="2" rx="1.5"/><rect width="6" height="6" x="3" y="16" rx="1.5"/><rect width="6" height="6" x="15" y="16" rx="1.5"/><path d="M12 8v4"/><path d="M6 16v-2a2 2 0 0 1 2-2h8a2 2 0 0 1 2 2v2"/></svg>`,
    lock: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><rect width="18" height="11" x="3" y="11" rx="2" ry="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/></svg>`,
    logOut: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><polyline points="16 17 21 12 16 7"/><line x1="21" x2="9" y1="12" y2="12"/></svg>`,
  };

  const state = {
    route: 'overview',
    runId: null,
    flowCaseId: '',
    suiteId: '',
    runStepView: 'flow',
    doctor: null,
    projects: [],
    currentProject: null,
    cases: [],
    suites: [],
    selectedLibCaseIDs: [],
    runs: [],
    runDetail: null,
    runEvents: [],
    runTab: 'steps',
    selectedCaseIdx: 0,
    selectedStepIdx: 0,
    runCaseFilter: 'all',
    runCaseQuery: '',
    runCaseExpanded: false,
    optCaptureAll: false,
    libTab: 'all',
    libQuery: '',
    libModule: '',
    optUAT: false,
    optVideo: false,
    optPause: false,
    optBaseURL: '',
    runsGroup: 'all',
    runsQuery: '',
    runsSort: 'newest',
    confirmDelRunId: '',
    recSessionId: '',
    recStopping: false,
    recCaseName: '',
    recAuthProfile: '',
    recURL: '',
    recModule: 'uat',
    recRecordPasswords: false,
    recSteps: [],
    recPollTimer: null,
    compareBaseId: '',
    compareData: null,
    compareLoading: false,
    compareError: '',
    cmdkOpen: false,
    cmdkQuery: '',
    cmdkIdx: 0,
    globalES: null,
    runES: null,
    liveTimer: null,
    liveFrameTS: 0,
    liveURL: '',
    liveCase: '',
    liveStep: '',
    liveCaseIndex: 0,
    liveTotalCases: 0,
    livePassedCases: 0,
    liveFailedCases: 0,
    liveDoneCases: 0,
    liveSteps: [],
    authMode: 'password',
    booted: false,
    auth: {
      auth_enabled: false,
      authenticated: true,
      user: null,
      capabilities: {
        recorder_enabled: true,
        read_only: false,
        force_headless: false,
        video_enabled: true,
        email_login: false,
        api_key_login: false,
      },
    },
  };

  const $ = (id) => document.getElementById(id);

  function esc(str) {
    return String(str == null ? '' : str)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  function stopRealtimeConnections() {
    if (state.globalES) {
      state.globalES.close();
      state.globalES = null;
    }
    if (state.runES) {
      state.runES.close();
      state.runES = null;
    }
    if (state.liveTimer) {
      clearInterval(state.liveTimer);
      state.liveTimer = null;
    }
    if (state.recPollTimer) {
      clearInterval(state.recPollTimer);
      state.recPollTimer = null;
    }
  }

  function setAuthMode(mode) {
    state.authMode = mode === 'apikey' ? 'apikey' : 'password';
    const passBox = $('auth-password-fields');
    const keyBox = $('auth-apikey-fields');
    if (passBox) passBox.style.display = state.authMode === 'password' ? '' : 'none';
    if (keyBox) keyBox.style.display = state.authMode === 'apikey' ? '' : 'none';
    document.querySelectorAll('#auth-tabs .auth-tab').forEach((btn) => {
      btn.classList.toggle('active', btn.dataset.authMode === state.authMode);
    });
  }

  function showAuthGate(errMsg) {
    stopRealtimeConnections();
    state.auth.authenticated = false;
    state.booted = false;
    const caps = state.auth.capabilities || {};
    const tabs = $('auth-tabs');
    if (caps.email_login && !caps.api_key_login) {
      setAuthMode('password');
      if (tabs) tabs.style.display = 'none';
    } else if (!caps.email_login && caps.api_key_login) {
      setAuthMode('apikey');
      if (tabs) tabs.style.display = 'none';
    } else {
      if (tabs) tabs.style.display = '';
      setAuthMode(state.authMode);
    }
    const errEl = $('auth-error');
    if (errEl) {
      if (errMsg) {
        errEl.textContent = errMsg;
        errEl.style.display = 'block';
      } else {
        errEl.textContent = '';
        errEl.style.display = 'none';
      }
    }
    if ($('app')) $('app').style.display = 'none';
    if ($('auth-gate')) $('auth-gate').style.display = 'flex';
  }

  function projKey(p) {
    return p ? (p.id || p.name || '') : '';
  }

  function showForcePasswordGate(errMsg) {
    state.booted = false;
    if ($('app')) $('app').style.display = 'none';
    if ($('auth-gate')) $('auth-gate').style.display = 'none';
    const errEl = $('fpw-error');
    if (errEl) {
      if (errMsg) {
        errEl.textContent = errMsg;
        errEl.style.display = 'block';
      } else {
        errEl.textContent = '';
        errEl.style.display = 'none';
      }
    }
    if ($('force-pw-gate')) $('force-pw-gate').style.display = 'flex';
  }

  function hideForcePasswordGate() {
    if ($('fpw-error')) {
      $('fpw-error').textContent = '';
      $('fpw-error').style.display = 'none';
    }
    if ($('force-pw-gate')) $('force-pw-gate').style.display = 'none';
  }

  function hideAuthGate() {
    if ($('auth-error')) {
      $('auth-error').textContent = '';
      $('auth-error').style.display = 'none';
    }
    if ($('auth-gate')) $('auth-gate').style.display = 'none';
    hideForcePasswordGate();
    if ($('app')) $('app').style.display = '';
  }

  function applyCapabilities() {
    const authInfo = state.auth || {};
    const caps = authInfo.capabilities || {};
    const recLink = document.querySelector('a[data-route="recorder"]');
    if (recLink) {
      recLink.style.display = caps.recorder_enabled === false ? 'none' : '';
    }
    const ctaBtn = $('btn-sidebar-cta');
    if (ctaBtn) {
      ctaBtn.style.display = caps.read_only ? 'none' : '';
    }
    const roBadge = $('topbar-readonly-badge');
    if (roBadge) {
      roBadge.style.display = caps.read_only ? '' : 'none';
    }
    const acctNav = $('nav-account');
    if (acctNav) {
      acctNav.style.display = (authInfo.auth_enabled && authInfo.authenticated) ? '' : 'none';
    }
    const adminNav = $('nav-admin');
    if (adminNav) {
      adminNav.style.display = (authInfo.auth_enabled && authInfo.authenticated && authInfo.user && authInfo.user.role === 'admin') ? '' : 'none';
    }
    const logoutBtn = $('btn-logout');
    if (logoutBtn) {
      if (authInfo.auth_enabled && authInfo.authenticated) {
        const userLabel = (authInfo.user && authInfo.user.email) ? ` (${authInfo.user.email})` : '';
        logoutBtn.innerHTML = `${ICONS.logOut}<span>Sign Out</span>`;
        logoutBtn.title = `Sign out${userLabel}`;
        logoutBtn.style.display = '';
      } else {
        logoutBtn.style.display = 'none';
      }
    }
  }

  async function api(url, opts) {
    const res = await fetch(url, opts);
    const txt = await res.text();
    let data = null;
    try { data = txt ? JSON.parse(txt) : null; } catch (_) { data = txt; }
    if (res.status === 401 && url !== '/api/lite/session/login' && url !== '/api/lite/session') {
      if (state.auth && state.auth.auth_enabled) {
        showAuthGate('Session expired. Please sign in again.');
      }
    }
    if (res.status === 403 && data && data.error === 'password_change_required') {
      showForcePasswordGate('');
    }
    if (!res.ok) throw new Error((data && data.error) ? data.error : (txt || res.statusText));
    return data;
  }

  function showToast(msg, type = 'success') {
    const el = $('toast-root');
    el.className = `toast-root ${type}`;
    el.textContent = msg;
    el.style.display = 'block';
    clearTimeout(showToast._t);
    showToast._t = setTimeout(() => { el.style.display = 'none'; }, 3800);
  }

  function formatDuration(ms) {
    const n = Number(ms || 0);
    if (!n || n <= 0) return '—';
    if (n < 1000) return `${Math.round(n)} ms`;
    if (n < 60000) return `${(n / 1000).toFixed(1).replace(/\.0$/, '')}s`;
    const totalSec = Math.round(n / 1000);
    const m = Math.floor(totalSec / 60);
    const s = totalSec % 60;
    return s === 0 ? `${m}m` : `${m}m ${s}s`;
  }

  function caseDisplayName(id) {
    const found = (state.cases || []).find((c) => c.id === id);
    return (found && found.name) ? found.name : id;
  }

  function summarizeRunTarget(run) {
    if (!run) return '';
    const ids = Array.isArray(run.case_ids) ? run.case_ids : [];
    if (run.suite_name) {
      const cnt = ids.length || (run.result && run.result.total) || 0;
      return `Suite: ${run.suite_name} (${cnt} flows)`;
    }
    if (ids.length === 1) return caseDisplayName(ids[0]);
    if (ids.length === 2) return `${caseDisplayName(ids[0])}, ${caseDisplayName(ids[1])}`;
    if (ids.length > 2) {
      if (state.cases && state.cases.length > 0 && ids.length >= state.cases.length) {
        return `Full Suite (${ids.length} scenarios)`;
      }
      return `${ids.length} scenarios (${caseDisplayName(ids[0])} + ${ids.length - 1} more)`;
    }
    if (run.module) return `Module: ${run.module}`;
    return run.project_name || 'Full Suite';
  }

  function timeAgo(iso) {
    if (!iso) return '';
    const diff = Date.now() - new Date(iso).getTime();
    const mins = Math.floor(diff / 60000);
    if (mins < 1) return 'just now';
    if (mins < 60) return `${mins}m ago`;
    const hrs = Math.floor(mins / 60);
    if (hrs < 24) return `${hrs}h ago`;
    return `${Math.floor(hrs / 24)}d ago`;
  }

  function statusBadge(st) {
    const s = String(st || 'idle').toLowerCase();
    let cls = 'badge';
    let label = s.replace('_', ' ');
    if (s === 'done' || s === 'passed') {
      cls += ' badge-done';
      label = 'passed';
    } else if (s === 'failed' || s === 'cancelled') {
      cls += ' badge-failed';
      label = s === 'cancelled' ? 'cancelled' : 'failed';
    } else if (s === 'running' || s === 'queued') {
      cls += ' badge-running';
      label = s === 'queued' ? 'queued' : 'running';
    }
    return `<span class="${cls}"><span class="b-dot"></span>${esc(label)}</span>`;
  }

  function timelineHTML(st) {
    const phases = [
      { label: 'Queue' },
      { label: 'Execute' },
      { label: 'Guards' },
      { label: 'Report' },
    ];
    const failed = st === 'failed';
    const done = st === 'done';
    return `<div class="timeline">${phases.map((p, i) => {
      const isDone = done || (st === 'running' && i === 0) || (failed && i < 2);
      const isActive = (st === 'running' && i === 1) || (failed && i === 2);
      const cls = isDone ? 'done' : isActive && failed ? 'fail' : isActive ? 'active' : '';
      const inner = isDone ? ICONS.check : isActive && failed ? ICONS.x : isActive ? ICONS.loader : '<span style="width:5px;height:5px;border-radius:50%;background:currentColor;"></span>';
      return `<div class="tl-step">
        <div class="tl-node-wrap">
          <div class="tl-circle ${cls}">${inner}</div>
          <span class="tl-label ${isDone || isActive ? 'lit' : ''}">${p.label}</span>
        </div>
        ${i < phases.length - 1 ? `<div class="tl-line ${isDone ? 'done' : ''}"></div>` : ''}
      </div>`;
    }).join('')}</div>`;
  }

  function artifactURL(runID, fullPath) {
    if (!fullPath) return '';
    const parts = String(fullPath).split(/[\\/]/);
    return `/api/lite/artifacts/${encodeURIComponent(runID)}/${encodeURIComponent(parts[parts.length - 1])}`;
  }

  function humanStepSummaryLabel(item) {
    if (!item) return '';
    if (!item.action) return `${item.method || 'REQ'} ${item.url || ''}`;
    switch (String(item.action).toLowerCase()) {
      case 'goto': return `Open ${item.url || '/'}`;
      case 'switch_auth': return `Role: ${item.profile || '-'}`;
      case 'click':
      case 'click_if_visible': return 'Click';
      case 'fill':
      case 'type': return 'Fill Input';
      case 'select': return 'Select Option';
      case 'check':
      case 'uncheck': return 'Toggle Check';
      case 'assert_visible': return 'Check Visible';
      case 'assert_hidden': return 'Check Hidden';
      case 'assert_text': return item.contains ? `Check "${item.contains}"` : 'Check Text';
      case 'assert_url': return 'Check URL';
      case 'assert_no_dom_errors': return 'Check Clean Page';
      case 'screenshot': return 'Screenshot';
      default: return item.action;
    }
  }

  function stepFlowHTML(c) {
    const list = c.steps || c.requests || [];
    if (list.length === 0) return '';
    const shown = list.slice(0, 4);
    const pills = shown.map((item) => {
      const label = humanStepSummaryLabel(item);
      return `<span class="flow-pill">${esc(label.slice(0, 26))}</span>`;
    }).join(`<span class="flow-arrow">→</span>`);
    const extra = list.length > 4 ? `<span class="flow-arrow">+${list.length - 4} more</span>` : '';
    return `<div class="flow-pills">${pills}${extra}</div>`;
  }

  // --- Theme ---
  function initTheme() {
    const syncIcon = () => {
      const dark = document.documentElement.classList.contains('dark');
      $('btn-theme-toggle').innerHTML = dark ? ICONS.sun : ICONS.moon;
    };
    syncIcon();
    $('btn-theme-toggle').onclick = () => {
      const dark = document.documentElement.classList.toggle('dark');
      localStorage.setItem('theme', dark ? 'dark' : 'light');
      syncIcon();
    };
  }

  // --- Command Palette (⌘K) ---
  function buildCmdKItems() {
    const q = state.cmdkQuery.trim().toLowerCase();
    const items = [];
    const navs = [
      { group: 'Navigate', label: 'Overview — QA Overview', hint: 'Home', act: () => navigate('#/overview') },
      { group: 'Navigate', label: 'Test Library — UAT Checklist', hint: 'Scenarios', act: () => navigate('#/tests') },
      { group: 'Navigate', label: 'Flow Builder — Visual Flow Editor', hint: 'Editor', act: () => navigate('#/flow') },
      { group: 'Navigate', label: 'Test Suites — Combined Flows', hint: 'Suites', act: () => navigate('#/suites') },
      { group: 'Navigate', label: 'Test Runs — Execution History', hint: 'History', act: () => navigate('#/runs') },
      { group: 'Navigate', label: 'Projects & Roles — Auth Sessions', hint: 'Config', act: () => navigate('#/projects') },
      { group: 'Navigate', label: 'Recorder — Record in Chrome', hint: 'Record', act: () => navigate('#/recorder') },
      { group: 'Navigate', label: 'System Status — Chrome & Driver', hint: 'Diagnostics', act: () => navigate('#/doctor') },
    ];
    navs.forEach((n) => {
      if (!q || n.label.toLowerCase().includes(q)) items.push(n);
    });

    const actions = [
      { group: 'Quick Actions', label: 'Open Visual Flow Builder', hint: 'Flow', act: () => navigate('#/flow') },
      { group: 'Quick Actions', label: 'Open Test Suites', hint: 'Suites', act: () => navigate('#/suites') },
      { group: 'Quick Actions', label: 'Run Entire Project Suite (Headless)', hint: 'Execute', act: () => startRun({}) },
      { group: 'Quick Actions', label: 'Watch Suite in UAT Mode (Headed Chrome)', hint: 'UAT', act: () => startRun({ uat_mode: true }) },
      { group: 'Quick Actions', label: 'Toggle Light / Dark Theme', hint: 'Theme', act: () => $('btn-theme-toggle').click() },
      { group: 'Quick Actions', label: 'Re-check Chrome Diagnostics', hint: 'Doctor', act: () => loadDoctor() },
    ];
    actions.forEach((a) => {
      if (!q || a.label.toLowerCase().includes(q)) items.push(a);
    });

    (state.suites || []).forEach((s) => {
      const hay = `${s.id} ${s.name}`.toLowerCase();
      if (!q || hay.includes(q)) {
        items.push({
          group: 'Run Test Suite',
          label: `${s.name} (${(s.case_ids || []).length} flows)`,
          hint: 'Suite · Run',
          act: () => startRun({ suite_id: s.id, case_ids: s.case_ids, fail_fast: !!s.fail_fast }),
        });
      }
    });

    state.cases.forEach((c) => {
      const hay = `${c.id} ${c.name} ${c.module || ''}`.toLowerCase();
      if (!q || hay.includes(q)) {
        items.push({
          group: 'Open in Flow Builder',
          label: `Edit Flow: ${c.name} (${c.id})`,
          hint: `${(c.type || 'ui').toUpperCase()} · Flow`,
          act: () => navigate(`#/flow/${encodeURIComponent(c.id)}`),
        });
        items.push({
          group: 'Run Test Case',
          label: `${c.name} (${c.id})`,
          hint: `${(c.type || 'ui').toUpperCase()} · Run`,
          act: () => startRun({ case_id: c.id }),
        });
      }
    });
    return items;
  }

  function renderCmdK() {
    const items = buildCmdKItems();
    if (state.cmdkIdx >= items.length) state.cmdkIdx = Math.max(0, items.length - 1);
    const listEl = $('cmdk-list');
    if (items.length === 0) {
      listEl.innerHTML = `<div style="padding:24px;text-align:center;color:var(--text-muted);font-size:12px;">No matching commands or test cases.</div>`;
      return;
    }
    let lastGroup = '';
    listEl.innerHTML = items.map((it, i) => {
      const hdr = it.group !== lastGroup ? `<div class="cmdk-group">${esc(it.group)}</div>` : '';
      lastGroup = it.group;
      return `${hdr}<div class="cmdk-item ${i === state.cmdkIdx ? 'active' : ''}" data-cmdk-idx="${i}">
        <span>${esc(it.label)}</span>
        <span class="badge">${esc(it.hint)}</span>
      </div>`;
    }).join('');
    listEl.querySelectorAll('[data-cmdk-idx]').forEach((el) => {
      el.onclick = () => {
        const idx = Number(el.dataset.cmdkIdx);
        closeCmdK();
        items[idx].act();
      };
    });
  }

  function openCmdK() {
    state.cmdkOpen = true;
    state.cmdkQuery = '';
    state.cmdkIdx = 0;
    $('cmdk-backdrop').style.display = 'flex';
    $('cmdk-input').value = '';
    renderCmdK();
    setTimeout(() => $('cmdk-input').focus(), 20);
  }

  function closeCmdK() {
    state.cmdkOpen = false;
    $('cmdk-backdrop').style.display = 'none';
  }

  // --- Data Loaders ---
  async function loadDoctor() {
    try {
      const d = await api('/api/lite/doctor');
      state.doctor = d;
      const dot = $('topbar-doctor-dot');
      const sdot = $('sidebar-chrome-dot');
      if (d.driver_ready && d.browser_smoke_ok) {
        dot.className = 'doctor-dot ok';
        sdot.className = 'status-dot ok';
        $('topbar-doctor-text').textContent = `${d.chrome_version || 'Chrome'} · Ready`;
        $('sidebar-chrome-label').textContent = d.chrome_version || 'Local Chrome Ready';
      } else if (d.driver_ready) {
        dot.className = 'doctor-dot ok';
        sdot.className = 'status-dot ok';
        $('topbar-doctor-text').textContent = `PW v${d.playwright_version || ''}`;
      } else {
        dot.className = 'doctor-dot err';
        sdot.className = 'status-dot err';
        $('topbar-doctor-text').textContent = 'Driver missing';
      }
      if (state.route === 'doctor' || state.route === 'overview') render();
    } catch (_) {}
  }

  async function loadProjects() {
    const list = await api('/api/lite/projects');
    state.projects = list || [];
    const sel = $('global-project-select');
    sel.innerHTML = '';
    if (state.projects.length === 0) {
      sel.innerHTML = '<option value="">No projects</option>';
      state.currentProject = null;
      state.cases = [];
      state.suites = [];
      await loadRuns();
      render();
      return;
    }
    let savedKey = '';
    try { savedKey = localStorage.getItem('gotest_active_project') || ''; } catch (_) {}
    const prevKey = projKey(state.currentProject) || savedKey;
    state.projects.forEach((p) => {
      const pk = projKey(p);
      const opt = document.createElement('option');
      opt.value = pk;
      opt.textContent = p.my_role ? `${p.name} (${p.my_role})` : p.name;
      if (pk === prevKey || p.name === prevKey) opt.selected = true;
      sel.appendChild(opt);
    });
    const picked = state.projects.find((p) => projKey(p) === prevKey || p.name === prevKey) || state.projects[0];
    await selectProject(projKey(picked));
  }

  async function selectProject(keyOrName) {
    state.currentProject = state.projects.find((p) => projKey(p) === keyOrName || p.name === keyOrName) || null;
    if (!state.currentProject) return;
    const pk = projKey(state.currentProject);
    $('global-project-select').value = pk;
    try { localStorage.setItem('gotest_active_project', pk); } catch (_) {}
    state.selectedLibCaseIDs = [];
    const [cases, suites, runs] = await Promise.all([
      api(`/api/lite/projects/${encodeURIComponent(pk)}/cases`).catch(() => []),
      api(`/api/lite/projects/${encodeURIComponent(pk)}/suites`).catch(() => []),
      api(`/api/lite/runs?project=${encodeURIComponent(pk)}`).catch(() => []),
    ]);
    state.cases = cases || [];
    state.suites = suites || [];
    state.runs = runs || [];
    render();
  }

  async function loadRuns() {
    const pk = projKey(state.currentProject);
    const q = pk ? `?project=${encodeURIComponent(pk)}` : '';
    state.runs = (await api('/api/lite/runs' + q).catch(() => [])) || [];
  }

  function connectGlobalSSE() {
    if (state.globalES) state.globalES.close();
    const es = new EventSource('/api/lite/stream');
    state.globalES = es;
    es.onopen = () => {
      $('sse-dot').className = 'live-dot on';
      $('sse-label').textContent = 'Live';
    };
    es.addEventListener('update', async (ev) => {
      try {
        const evt = JSON.parse(ev.data);
        if (evt.type === 'run_completed' || evt.type === 'run_failed' || evt.type === 'run_started') {
          await loadRuns();
          if (evt.type === 'run_completed') showToast(`Run passed: ${evt.message || ''}`, 'success');
          if (evt.type === 'run_failed') showToast(`Run failed: ${evt.message || ''}`, 'error');
          if (state.route === 'overview' || state.route === 'runs' || state.route === 'tests') render();
        }
      } catch (_) {}
    });
    es.onerror = () => {
      $('sse-dot').className = 'live-dot';
      $('sse-label').textContent = 'Polling';
    };
  }

  // --- Run Actions ---
  async function startRun(extra) {
    if (!state.currentProject) {
      showToast('Create or select a project first', 'error');
      return;
    }
    try {
      const videoAllowed = !((state.auth && state.auth.capabilities && state.auth.capabilities.video_enabled === false));
      const payload = Object.assign({
        project: projKey(state.currentProject),
        uat_mode: state.optUAT,
        screenshot_mode: state.optCaptureAll ? 'all_steps' : 'evidence',
        video: videoAllowed && state.optVideo,
        pause_on_fail: state.optPause,
        base_url: state.optBaseURL.trim(),
      }, extra || {});
      const res = await api('/api/lite/run', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
      await loadRuns();
      navigate(`#/runs/${res.run_id}`);
    } catch (e) {
      showToast(e.message, 'error');
    }
  }

  async function triggerRerun(runID, failedOnly) {
    try {
      const videoAllowed = !((state.auth && state.auth.capabilities && state.auth.capabilities.video_enabled === false));
      const res = await api(`/api/lite/rerun/${encodeURIComponent(runID)}`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          failed_only: !!failedOnly,
          uat_mode: state.optUAT,
          screenshot_mode: state.optCaptureAll ? 'all_steps' : 'evidence',
          video: videoAllowed && state.optVideo,
          pause_on_fail: state.optPause,
          base_url: state.optBaseURL.trim(),
        }),
      });
      closeDrawer();
      await loadRuns();
      navigate(`#/runs/${res.run_id}`);
    } catch (e) {
      showToast(e.message, 'error');
    }
  }

  async function deleteRun(runID) {
    try {
      await api(`/api/lite/runs/${encodeURIComponent(runID)}`, { method: 'DELETE' });
      state.confirmDelRunId = '';
      showToast('Run history deleted', 'success');
      await loadRuns();
      if (state.route === 'run_detail' && state.runId === runID) {
        navigate('#/runs');
      } else {
        render();
      }
    } catch (e) {
      showToast(e.message, 'error');
    }
  }

  // --- Drawer ---
  function openDrawer(title, bodyHTML, footerHTML) {
    $('drawer-backdrop').style.display = 'block';
    const p = $('drawer-panel');
    p.style.display = 'flex';
    p.innerHTML = `
      <div class="drawer-head">
        <div style="font-size:14px;font-weight:700;">${title}</div>
        <button class="icon-btn" id="drawer-close-btn" aria-label="Close drawer">${ICONS.x}</button>
      </div>
      <div class="drawer-body">${bodyHTML}</div>
      ${footerHTML ? `<div class="drawer-foot">${footerHTML}</div>` : ''}
    `;
    $('drawer-close-btn').onclick = closeDrawer;
  }

  function closeDrawer() {
    $('drawer-backdrop').style.display = 'none';
    $('drawer-panel').style.display = 'none';
  }

  function openRunInspectorDrawer(run) {
    const res = run.result || {};
    const failures = res.failures || [];
    const guards = res.guard_violations || [];
    const body = `
      <div class="stack-5">
        <div style="display:flex;align-items:center;justify-content:space-between;">
          ${statusBadge(run.state)}
          <span class="tabular" style="font-size:12px;color:var(--text-muted);">${new Date(run.created_at).toLocaleString()}</span>
        </div>
        <div style="padding:14px;border-radius:var(--radius-sm);background:var(--bg-subtle);border:1px solid var(--border);">
          ${timelineHTML(run.state)}
        </div>
        <div class="grid-3">
          <div class="card" style="padding:12px;text-align:center;"><div class="tabular" style="font-size:18px;font-weight:700;color:var(--emerald);">${res.passed || 0}</div><div style="font-size:10.5px;color:var(--text-muted);">Passed</div></div>
          <div class="card" style="padding:12px;text-align:center;"><div class="tabular" style="font-size:18px;font-weight:700;color:var(--rose);">${res.failed || 0}</div><div style="font-size:10.5px;color:var(--text-muted);">Failed</div></div>
          <div class="card" style="padding:12px;text-align:center;"><div class="tabular" style="font-size:18px;font-weight:700;color:var(--amber);">${guards.length}</div><div style="font-size:10.5px;color:var(--text-muted);">Guards</div></div>
        </div>
        ${(failures.length > 0 || guards.length > 0) ? `
          <div>
            <p class="stat-label" style="margin-bottom:8px;">Failures &amp; Guard Violations</p>
            <div class="stack-2">
              ${failures.slice(0, 3).map((f) => `
                <div class="alert-card danger">
                  <div style="font-size:12px;font-weight:600;">${esc(f.test)}</div>
                  <div style="font-size:11px;color:var(--rose);margin-top:2px;">${esc(f.message)}</div>
                </div>
              `).join('')}
            </div>
          </div>
        ` : ''}
      </div>
    `;
    const foot = `
      <button class="btn btn-outline" id="drw-rerun">${ICONS.rotate} Rerun</button>
      <a href="#/runs/${encodeURIComponent(run.id)}" class="btn btn-primary" id="drw-open">Open Console ${ICONS.arrowRight}</a>
    `;
    openDrawer(`Run <span class="font-mono">${esc(run.id.slice(0, 8))}</span>`, body, foot);
    $('drw-rerun').onclick = () => triggerRerun(run.id, false);
    $('drw-open').onclick = () => closeDrawer();
  }

  async function openSpecEditorDrawer(filePath, title) {
    try {
      const pidQuery = (state.currentProject && state.currentProject.id)
        ? `&project_id=${encodeURIComponent(state.currentProject.id)}`
        : '';
      const data = await api(`/api/lite/specs/file?path=${encodeURIComponent(filePath)}${pidQuery}`);
      const body = `
        <div class="stack-3">
          <div style="font-size:11px;color:var(--text-muted);word-break:break-all;" class="font-mono">${esc(data.path)}</div>
          <textarea id="drawer-yaml-editor" class="code-area">${esc(data.content)}</textarea>
        </div>
      `;
      const foot = `
        <button class="btn btn-outline" id="drw-yaml-cancel">Cancel</button>
        <button class="btn btn-primary" id="drw-yaml-save">Save YAML</button>
      `;
      openDrawer(`Edit ${esc(title || 'Spec')}`, body, foot);
      $('drw-yaml-cancel').onclick = closeDrawer;
      $('drw-yaml-save').onclick = async () => {
        try {
          await api('/api/lite/specs/file', {
            method: 'PUT',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
              project_id: (state.currentProject && state.currentProject.id) || '',
              path: data.path,
              content: $('drawer-yaml-editor').value,
            }),
          });
          showToast('YAML spec saved', 'success');
          closeDrawer();
          if (state.currentProject) await selectProject(projKey(state.currentProject));
        } catch (err) {
          showToast(err.message, 'error');
        }
      };
    } catch (e) {
      showToast(e.message, 'error');
    }
  }

  function openNewCaseDrawer() {
    if (!state.currentProject) {
      showToast('Select a project first', 'error');
      return;
    }
    const sample = `id: new_uat_case\nname: New UAT Page Check\nmodule: general\ntype: ui\ntags: [uat]\nexpected_result: Page loads cleanly without errors.\nsteps:\n  - { name: "Open page", action: goto, url: "/", capture: true }\n  - { name: "Verify content", action: assert_visible, selector: "body" }\n`;
    const body = `
      <div class="stack-3">
        <div>
          <label class="stat-label" style="display:block;">Filename (inside cases/)</label>
          <input id="new-case-file" class="input" value="10_new_case.yaml" />
        </div>
        <div>
          <label class="stat-label" style="display:block;">YAML Spec</label>
          <textarea id="new-case-yaml" class="code-area">${esc(sample)}</textarea>
        </div>
      </div>
    `;
    const foot = `
      <button class="btn btn-outline" id="nc-cancel">Cancel</button>
      <button class="btn btn-primary" id="nc-create">Create Case</button>
    `;
    openDrawer('New Test Case', body, foot);
    $('nc-cancel').onclick = closeDrawer;
    $('nc-create').onclick = async () => {
      try {
        await api('/api/lite/specs/case', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            project_id: (state.currentProject && state.currentProject.id) || '',
            project: projKey(state.currentProject),
            filename: $('new-case-file').value.trim(),
            content: $('new-case-yaml').value,
          }),
        });
        showToast('Test case created', 'success');
        closeDrawer();
        await selectProject(projKey(state.currentProject));
      } catch (err) {
        showToast(err.message, 'error');
      }
    };
  }

  // --- Router ---
  function parseHash() {
    const h = (window.location.hash || '#/overview').replace(/^#\/?/, '');
    const parts = h.split('/').filter(Boolean);
    if (parts[0] === 'runs' && parts[1]) {
      state.route = 'run_detail';
      state.runId = decodeURIComponent(parts[1]);
    } else if (parts[0] === 'flow') {
      state.route = 'flow';
      state.flowCaseId = parts[1] ? decodeURIComponent(parts[1]) : '';
      state.runId = null;
    } else if (parts[0] === 'suites') {
      state.route = 'suites';
      state.suiteId = parts[1] ? decodeURIComponent(parts[1]) : '';
      state.runId = null;
    } else if (parts[0] === 'admin' && state.auth && state.auth.user && state.auth.user.role === 'admin') {
      state.route = 'admin';
      state.runId = null;
    } else if (['overview', 'tests', 'runs', 'projects', 'recorder', 'doctor', 'account'].includes(parts[0])) {
      state.route = parts[0];
      state.runId = null;
    } else {
      state.route = 'overview';
      state.runId = null;
    }
    document.querySelectorAll('#sidebar-nav .nav-item').forEach((el) => {
      const target = state.route === 'run_detail' ? 'runs' : state.route;
      el.classList.toggle('active', el.dataset.route === target);
    });
  }

  function navigate(hash) {
    if (window.location.hash === hash) {
      parseHash();
      render();
    } else {
      window.location.hash = hash;
    }
  }

  function clearLiveState() {
    if (state.liveTimer) {
      clearInterval(state.liveTimer);
      state.liveTimer = null;
    }
    state.liveFrameTS = 0;
    state.liveURL = '';
    state.liveCase = '';
    state.liveStep = '';
    state.liveCaseIndex = 0;
    state.liveTotalCases = 0;
    state.livePassedCases = 0;
    state.liveFailedCases = 0;
    state.liveDoneCases = 0;
    state.liveSteps = [];
  }

  function applyLiveEvent(evt) {
    if (!evt) return;
    const m = evt.metadata || {};
    if (evt.type === 'step_started' || evt.type === 'step_completed') {
      if (m.case_name || m.case_id) state.liveCase = m.case_name || m.case_id;
      if (m.step) state.liveStep = m.step;
      else if (evt.message) state.liveStep = evt.message;
      if (m.case_index) state.liveCaseIndex = Number(m.case_index) || state.liveCaseIndex;
      if (m.total_cases) state.liveTotalCases = Number(m.total_cases) || state.liveTotalCases;
      if (m.url) state.liveURL = m.url;
      if (m.live_frame_ts) state.liveFrameTS = Number(m.live_frame_ts) || state.liveFrameTS;

      const key = `${m.case_id || ''}:${m.index || ''}`;
      const status = evt.type === 'step_started' ? 'running' : (m.status || 'passed');
      const item = {
        key,
        case_id: m.case_id || '',
        case_name: m.case_name || '',
        index: Number(m.index || 0),
        step: m.step || evt.message,
        action: m.action || '',
        status,
        duration_ms: Number(m.duration_ms || 0),
        message: evt.message || '',
        url: m.url || '',
        screenshot: m.screenshot || '',
      };
      const idx = state.liveSteps.findIndex((s) => s.key === key && key !== ':');
      if (idx >= 0) state.liveSteps[idx] = item;
      else {
        state.liveSteps.push(item);
        if (state.liveSteps.length > 50) state.liveSteps.shift();
      }
    } else if (evt.type === 'case_completed') {
      state.livePassedCases = Number(m.passed_cases || 0);
      state.liveFailedCases = Number(m.failed_cases || 0);
      state.liveDoneCases = state.livePassedCases + state.liveFailedCases;
      if (m.total_cases) state.liveTotalCases = Number(m.total_cases) || state.liveTotalCases;
      if (m.case_name || m.case_id) state.liveCase = m.case_name || m.case_id;
      if (m.live_frame_ts) state.liveFrameTS = Number(m.live_frame_ts) || state.liveFrameTS;
    }
  }

  function startLiveTimer(run) {
    if (state.liveTimer) {
      clearInterval(state.liveTimer);
      state.liveTimer = null;
    }
    if (!run || run.state !== 'running' || !run.created_at) return;
    state.liveTimer = setInterval(() => {
      if (state.route !== 'run_detail' || !state.runDetail || state.runDetail.state !== 'running') {
        clearInterval(state.liveTimer);
        state.liveTimer = null;
        return;
      }
      const sec = Math.max(0, Math.round((Date.now() - new Date(run.created_at).getTime()) / 1000));
      const el = $('rd-elapsed');
      if (el) el.textContent = `${sec}s`;
      const elTop = $('rd-duration-top');
      if (elTop) elTop.textContent = `Running (${sec}s)…`;
    }, 1000);
  }

  function buildFlowContext() {
    return {
      state,
      api,
      esc,
      showToast,
      navigate,
      projKey,
      loadProjects,
      selectProject,
      startRun,
      openSpecEditorDrawer,
      artifactURL,
      statusBadge,
      ICONS,
    };
  }

  function render() {
    if (state.runES && state.route !== 'run_detail') {
      state.runES.close();
      state.runES = null;
    }
    if (state.liveTimer && state.route !== 'run_detail') {
      clearInterval(state.liveTimer);
      state.liveTimer = null;
    }
    if (state.route !== 'flow' && window.GoTestFlow && window.GoTestFlow.cleanup) {
      window.GoTestFlow.cleanup();
    }
    if (state.route !== 'suites' && window.GoTestSuites && window.GoTestSuites.cleanup) {
      window.GoTestSuites.cleanup();
    }
    const root = $('view-root');
    switch (state.route) {
      case 'overview': renderOverview(root); break;
      case 'tests': renderTests(root); break;
      case 'flow':
        if (window.GoTestFlow) window.GoTestFlow.renderFlowBuilder(root, buildFlowContext());
        break;
      case 'suites':
        if (window.GoTestSuites) window.GoTestSuites.renderSuites(root, buildFlowContext());
        break;
      case 'runs': renderRuns(root); break;
      case 'run_detail': renderRunDetail(root); break;
      case 'projects': renderProjects(root); break;
      case 'recorder': renderRecorder(root); break;
      case 'doctor': renderDoctor(root); break;
      case 'account':
        if (window.GoTestAdmin) window.GoTestAdmin.renderAccount(root, buildFlowContext());
        break;
      case 'admin':
        if (window.GoTestAdmin) window.GoTestAdmin.renderAdmin(root, buildFlowContext());
        break;
      default: renderOverview(root);
    }
  }

  function lastResultByCase() {
    const map = {};
    for (let i = state.runs.length - 1; i >= 0; i--) {
      const r = state.runs[i];
      if (!r.result || !r.result.cases) continue;
      for (const c of r.result.cases) map[c.id] = c;
    }
    return map;
  }

  // --- View 1: Bento Command Center (QA Overview) ---
  function renderOverview(root) {
    const proj = state.currentProject;
    const runs = state.runs || [];
    const total = runs.length;
    const passed = runs.filter((r) => r.state === 'done').length;
    const failed = runs.filter((r) => r.state === 'failed').length;
    const active = runs.filter((r) => r.state === 'running');

    // Count violations by category across runs
    const catCount = { dialog: 0, console: 0, http: 0, dom: 0 };
    runs.forEach((r) => {
      ((r.result && r.result.guard_violations) || []).forEach((v) => {
        if (v.category === 'unexpected_dialog') catCount.dialog++;
        else if (v.category === 'console_error' || v.category === 'page_error') catCount.console++;
        else if (v.category === 'http_error' || v.category === 'request_failed') catCount.http++;
        else catCount.dom++;
      });
    });

    const allowHosts = (proj && proj.safety && proj.safety.allowed_hosts) ? proj.safety.allowed_hosts.join(', ') : 'any';
    const avgMs = total > 0 ? Math.round(runs.reduce((s, r) => s + ((r.result && r.result.duration_ms) || 0), 0) / total) : 0;
    const statusMap = lastResultByCase();

    let passedCases = 0;
    let failedCases = 0;
    let untestedCases = 0;
    (state.cases || []).forEach((c) => {
      const last = statusMap[c.id];
      if (!last) untestedCases++;
      else if (last.status === 'passed') passedCases++;
      else failedCases++;
    });
    const testedCases = passedCases + failedCases;
    const passRate = testedCases > 0
      ? Math.round((passedCases / testedCases) * 100)
      : (total > 0 ? Math.round((passed / total) * 100) : 100);
    const circ = 2 * Math.PI * 38;
    const dashOff = circ - (passRate / 100) * circ;

    // Build SVG Sparkline points for Trend Card
    const recentRates = runs.slice(0, 12).reverse().map((r) => r.state === 'done' ? 100 : 20);
    let sparkSVG = '';
    if (recentRates.length >= 2) {
      const w = 320, h = 68;
      const pts = recentRates.map((val, idx) => {
        const x = Math.round((idx / (recentRates.length - 1)) * (w - 12)) + 6;
        const y = Math.round(h - 10 - (val / 100) * (h - 20));
        return `${x},${y}`;
      });
      sparkSVG = `<svg viewBox="0 0 ${w} ${h}" style="width:100%;height:74px;overflow:visible;">
        <defs><linearGradient id="spGrad" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="var(--emerald)" stop-opacity="0.28"/><stop offset="100%" stop-color="var(--emerald)" stop-opacity="0"/></linearGradient></defs>
        <polygon points="6,${h} ${pts.join(' ')} ${w - 6},${h}" fill="url(#spGrad)"/>
        <polyline points="${pts.join(' ')}" fill="none" stroke="var(--emerald)" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/>
      </svg>`;
    }

    const guards = [
      { name: 'Dialog & Alert Guard', desc: 'Blocks unexpected DataTables & JS dialogs', count: catCount.dialog },
      { name: 'Console & JS Guard', desc: 'Captures console.error & uncaught scripts', count: catCount.console },
      { name: 'HTTP >= 400 Guard', desc: 'Checks failed page & AJAX/fetch responses', count: catCount.http },
      { name: 'Page & Server Log Guard', desc: 'Detects application issues & server log spikes', count: catCount.dom },
    ];

    root.innerHTML = `
      <div class="stack-5">
        <!-- Hero Readiness Bar -->
        <div class="hero-bar reveal">
          <div>
            <h1 class="page-title">${esc(proj ? proj.name : 'GoTest Studio')} — QA Overview</h1>
            <div class="hero-pills">
              ${proj && proj.base_url ? `<span class="badge badge-cyan font-mono">${esc(proj.base_url)}</span>` : ''}
              <span class="badge badge-done">${ICONS.shield} Safety: ${esc(allowHosts)}</span>
              <span class="badge">${state.cases.length} Scenarios Ready</span>
            </div>
          </div>
          <div class="header-actions">
            <button id="ov-watch-uat" class="btn btn-outline">${ICONS.eye} Watch UAT</button>
            <button id="ov-run-suite" class="btn btn-primary">${ICONS.play} Run Suite (${state.cases.length})</button>
          </div>
        </div>

        ${!proj ? `
          <div class="card" style="padding:18px;display:flex;justify-content:space-between;align-items:center;gap:12px;flex-wrap:wrap;">
            <div>
              <div style="font-weight:600;">Your workspace is empty</div>
              <div style="font-size:12.5px;color:var(--text-muted);margin-top:2px;">Create your first project or ask a teammate to share an existing project with you.</div>
            </div>
            <a href="#/projects" class="btn btn-primary">Create First Project</a>
          </div>
        ` : ''}

        ${active.length > 0 ? `
          <div class="section-card reveal">
            <div class="section-head"><h2 class="section-title">Live Execution</h2><span class="badge badge-running">${active.length} running</span></div>
            <div class="section-body stack-2">
              ${active.map((r) => `
                <a href="#/runs/${encodeURIComponent(r.id)}" class="alert-card warn">
                  <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:10px;">
                    <div style="display:flex;align-items:center;gap:8px;">${statusBadge(r.state)}<strong>${esc(summarizeRunTarget(r))}</strong></div>
                    <span class="tabular" style="font-size:11px;color:var(--text-muted);">${timeAgo(r.created_at)}</span>
                  </div>
                  ${timelineHTML(r.state)}
                </a>
              `).join('')}
            </div>
          </div>
        ` : ''}

        <!-- Asymmetric Bento Top: Radial Health + 4 Passive Guards Shield Matrix -->
        <div class="bento-top reveal-2">
          <div class="card" style="display:flex;flex-direction:column;justify-content:space-between;gap:16px;">
            <div style="display:flex;justify-content:space-between;align-items:center;">
              <span class="stat-label" style="margin:0;">Scenario Health</span>
              <span class="badge ${failedCases > 0 ? 'badge-failed' : 'badge-done'}">${testedCases === 0 ? 'READY' : (failedCases > 0 ? 'NEEDS REVIEW' : 'HEALTHY')}</span>
            </div>
            <div class="gauge-wrap">
              <div class="gauge-center">
                <svg class="gauge-svg" viewBox="0 0 92 92">
                  <circle class="gauge-bg" cx="46" cy="46" r="38"></circle>
                  <circle class="gauge-fg" cx="46" cy="46" r="38" style="stroke:${passRate < 80 ? 'var(--rose)' : 'var(--emerald)'};stroke-dasharray:${circ};stroke-dashoffset:${dashOff};"></circle>
                </svg>
                <div class="gauge-pct tabular">${testedCases === 0 && total === 0 ? 'READY' : passRate + '%'}</div>
              </div>
              <div class="stack-2" style="flex:1;">
                <div style="display:flex;justify-content:space-between;font-size:12px;"><span style="color:var(--text-muted);">Scenarios Passed</span><strong class="tabular" style="color:var(--emerald);">${passedCases} / ${state.cases.length}</strong></div>
                <div style="display:flex;justify-content:space-between;font-size:12px;"><span style="color:var(--text-muted);">Scenarios Failed</span><strong class="tabular" style="color:${failedCases > 0 ? 'var(--rose)' : 'var(--text-primary)'};">${failedCases}</strong></div>
                <div style="display:flex;justify-content:space-between;font-size:12px;"><span style="color:var(--text-muted);">Clean Sessions</span><strong class="tabular">${passed} / ${total}</strong></div>
                <div style="display:flex;justify-content:space-between;font-size:12px;"><span style="color:var(--text-muted);">Avg Duration</span><strong class="tabular">${formatDuration(avgMs)}</strong></div>
              </div>
            </div>
            ${untestedCases > 0 && testedCases > 0 ? `<div style="font-size:11px;color:var(--text-muted);">${untestedCases} scenarios have not been run yet.</div>` : ''}
            ${sparkSVG ? `<div><div class="stat-label">Recent Run Trend</div>${sparkSVG}</div>` : `<div style="font-size:11.5px;color:var(--text-muted);padding-top:6px;border-top:1px solid var(--border);">Trigger any test below to stream live telemetry &amp; trend curve.</div>`}
          </div>

          <div class="section-card">
            <div class="section-head">
              <h2 class="section-title">4 Passive Safety Guards (Anti-False-Green)</h2>
              <span class="badge badge-done">4 / 4 Active</span>
            </div>
            <div class="section-body">
              <div class="guard-matrix">
                ${guards.map((g) => `
                  <div class="guard-tile ${g.count > 0 ? 'tripped' : ''}">
                    <div>
                      <div class="guard-tile-name">${esc(g.name)}</div>
                      <div class="guard-tile-desc">${esc(g.desc)}</div>
                    </div>
                    <span class="badge ${g.count > 0 ? 'badge-failed' : 'badge-done'} tabular">${g.count > 0 ? g.count + ' caught' : 'Active'}</span>
                  </div>
                `).join('')}
              </div>
            </div>
          </div>
        </div>

        <!-- Bento Bottom: Quick-Run UAT Checklist + Recent Sessions -->
        <div class="bento-bottom reveal-3">
          <div class="section-card">
            <div class="section-head">
              <h2 class="section-title">Quick-Run Scenarios</h2>
              <a href="#/tests" style="font-size:11.5px;font-weight:600;color:var(--text-secondary);">Full Library →</a>
            </div>
            ${state.cases.length === 0 ? `
              <div class="empty-state" style="padding:32px;"><div>No scenarios found. Create a flow or record one in Chrome.</div></div>
            ` : `
              <div>
                ${state.cases.slice(0, 5).map((c) => {
                  const last = statusMap[c.id];
                  const stripe = last ? (last.status === 'passed' ? 'pass' : 'fail') : '';
                  return `<div class="list-row">
                    <span class="stripe-left ${stripe}"></span>
                    <div style="min-width:0;flex:1;">
                      <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;">
                        <span style="font-weight:600;font-size:12.5px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;max-width:240px;">${esc(c.name)}</span>
                        <span class="badge">${esc((c.type || 'ui').toUpperCase())}</span>
                        <span class="tag-pill ${c.auth_profile ? 'role' : ''}">👤 ${esc(c.auth_profile || 'Public')}</span>
                      </div>
                      ${stepFlowHTML(c)}
                    </div>
                    <div style="display:flex;align-items:center;gap:6px;flex-shrink:0;">
                      ${c.type !== 'api' ? `<button class="btn btn-outline btn-xs" data-ov-uat="${esc(c.id)}" title="Watch in Chrome">${ICONS.eye}</button>` : ''}
                      <button class="btn btn-primary btn-xs" data-ov-run="${esc(c.id)}">${ICONS.play} Run</button>
                    </div>
                  </div>`;
                }).join('')}
              </div>
            `}
          </div>

          <div class="section-card">
            <div class="section-head">
              <h2 class="section-title">Recent Sessions</h2>
              <a href="#/runs" style="font-size:11.5px;font-weight:600;color:var(--text-secondary);">All Sessions →</a>
            </div>
            ${runs.length === 0 ? `
              <div class="empty-state" style="padding:32px 18px;">
                <div class="empty-icon">${ICONS.video}</div>
                <div style="font-weight:600;margin-bottom:4px;">Ready for first execution</div>
                <div style="font-size:12px;color:var(--text-muted);margin-bottom:14px;">Click Run on any scenario on the left, or record a new Chrome flow.</div>
                <a href="#/recorder" class="btn btn-outline btn-xs">${ICONS.video} Launch Chrome Recorder</a>
              </div>
            ` : `
              <div>
                ${runs.slice(0, 6).map((r) => {
                  const res = r.result || {};
                  return `<a href="#/runs/${encodeURIComponent(r.id)}" class="list-row">
                    <div style="display:flex;align-items:center;gap:10px;min-width:0;flex:1 1 200px;">
                      ${statusBadge(r.state)}
                      <span class="font-mono" style="font-size:11px;color:var(--text-muted);">${esc(r.id.slice(0, 8))}</span>
                      <span style="font-size:12px;font-weight:500;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;">${esc(summarizeRunTarget(r))}</span>
                    </div>
                    <div style="display:flex;align-items:center;gap:10px;flex-shrink:0;font-size:11px;">
                      ${r.result ? `<span class="tabular" style="color:var(--emerald);font-weight:600;">${res.passed || 0}✓</span><span class="tabular" style="color:var(--rose);font-weight:600;">${res.failed || 0}✗</span>` : ''}
                      ${res.duration_ms ? `<span class="tabular" style="color:var(--text-muted);">${formatDuration(res.duration_ms)}</span>` : ''}
                      <span class="tabular" style="color:var(--text-muted);">${timeAgo(r.created_at)}</span>
                    </div>
                  </a>`;
                }).join('')}
              </div>
            `}
          </div>
        </div>
      </div>
    `;

    $('ov-run-suite').onclick = () => startRun({});
    $('ov-watch-uat').onclick = () => startRun({ uat_mode: true });
    root.querySelectorAll('[data-ov-run]').forEach((b) => { b.onclick = () => startRun({ case_id: b.dataset.ovRun }); });
    root.querySelectorAll('[data-ov-uat]').forEach((b) => { b.onclick = () => startRun({ case_id: b.dataset.ovUat, uat_mode: true }); });
  }

  // --- View 2: Test Library ---
  function renderTests(root) {
    const modules = [...new Set(state.cases.map((c) => c.module || 'general'))].sort();
    const statusMap = lastResultByCase();
    const filtered = state.cases.filter((c) => {
      if (state.libTab !== 'all' && c.type !== state.libTab) return false;
      if (state.libModule && (c.module || 'general') !== state.libModule) return false;
      if (state.libQuery) {
        const hay = `${c.id} ${c.name} ${c.module || ''} ${c.auth_profile || ''} ${(c.tags || []).join(' ')}`.toLowerCase();
        if (!hay.includes(state.libQuery.toLowerCase())) return false;
      }
      return true;
    });

    root.innerHTML = `
      <div class="stack-5 reveal">
        <div class="page-header">
          <div>
            <h1 class="page-title">Test Library</h1>
            <p class="page-sub">Run scenarios individually, bundle them into Test Suites, or edit steps visually in Flow Builder</p>
          </div>
          <div class="header-actions">
            <button id="btn-new-flow" class="btn btn-outline">${ICONS.flow} New Visual Flow</button>
            <button id="btn-new-case" class="btn btn-outline">${ICONS.plus} New Case (YAML)</button>
            <button id="btn-run-filtered" class="btn btn-primary">${ICONS.play} Run Suite (${filtered.length})</button>
          </div>
        </div>

        <div style="display:flex;gap:10px;flex-wrap:wrap;align-items:center;">
          <div class="search-wrap">
            <span class="search-icon">${ICONS.search}</span>
            <input id="lib-search" type="text" class="input search-input" placeholder="Search title, ID, module, or role..." value="${esc(state.libQuery)}" />
          </div>
          <div class="select-shell select-shell-md" style="width:180px;">
            <select id="lib-module" class="select-clean">
              <option value="">All Modules</option>
              ${modules.map((m) => `<option value="${esc(m)}" ${state.libModule === m ? 'selected' : ''}>${esc(m)}</option>`).join('')}
            </select>
            ${ICONS.chevron}
          </div>
          <div class="segmented">
            <button class="seg-btn ${state.libTab === 'all' ? 'active' : ''}" data-ltab="all">${ICONS.layers} All (${state.cases.length})</button>
            <button class="seg-btn ${state.libTab === 'ui' ? 'active' : ''}" data-ltab="ui">${ICONS.monitor} UI (${state.cases.filter((c) => c.type === 'ui').length})</button>
            <button class="seg-btn ${state.libTab === 'api' ? 'active' : ''}" data-ltab="api">${ICONS.terminal} API (${state.cases.filter((c) => c.type === 'api').length})</button>
          </div>
        </div>

        <div class="options-bar">
          <label class="switch-label"><input type="checkbox" class="switch-input" id="sw-uat" ${state.optUAT ? 'checked' : ''} /><span class="switch"></span><span>UAT Mode (Watch Chrome)</span></label>
          <label class="switch-label"><input type="checkbox" class="switch-input" id="sw-capture-all" ${state.optCaptureAll ? 'checked' : ''} /><span class="switch"></span><span>Screenshot All Steps</span></label>
          ${(() => {
            const videoAllowed = !((state.auth && state.auth.capabilities && state.auth.capabilities.video_enabled === false));
            if (!videoAllowed) {
              return `<label class="switch-label" style="opacity:0.55;cursor:not-allowed;" title="Video recording disabled on server (GOTEST_ALLOW_VIDEO=false)"><input type="checkbox" class="switch-input" id="sw-video" disabled /><span class="switch"></span><span>Record Video (Off)</span></label>`;
            }
            return `<label class="switch-label"><input type="checkbox" class="switch-input" id="sw-video" ${state.optVideo ? 'checked' : ''} /><span class="switch"></span><span>Record Video (.webm)</span></label>`;
          })()}
          <label class="switch-label"><input type="checkbox" class="switch-input" id="sw-pause" ${state.optPause ? 'checked' : ''} /><span class="switch"></span><span>Pause on Fail</span></label>
          <div style="margin-left:auto;display:flex;align-items:center;gap:8px;">
            <span style="font-size:11px;color:var(--text-muted);">Target URL:</span>
            <input id="lib-baseurl" class="input" style="width:210px;padding:5px 9px;font-size:12px;" placeholder="${esc((state.currentProject && state.currentProject.base_url) || 'Default project.yaml')}" value="${esc(state.optBaseURL)}" />
          </div>
        </div>

        ${state.selectedLibCaseIDs.length > 0 ? `
          <div class="suite-selection-bar">
            <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;min-width:0;flex:1;">
              <span class="badge badge-done">${state.selectedLibCaseIDs.length} flows selected</span>
              <div class="flow-pills" style="margin-top:0;">
                ${state.selectedLibCaseIDs.map((id, idx) => `<span class="flow-pill">#${idx + 1} ${esc(id)}</span>`).join('')}
              </div>
            </div>
            <div style="display:flex;align-items:center;gap:8px;flex-shrink:0;">
              <button id="lib-sel-clear" class="btn btn-outline btn-xs">Clear</button>
              <button id="lib-sel-save-suite" class="btn btn-outline btn-xs">${ICONS.layers} Save as Suite</button>
              <button id="lib-sel-run" class="btn btn-primary btn-xs">${ICONS.play} Run Selected (${state.selectedLibCaseIDs.length})</button>
            </div>
          </div>
        ` : ''}

        ${filtered.length === 0 ? `
          <div class="list-card">
            <div class="empty-state">
              <div class="empty-icon">${ICONS.monitor}</div>
              <div style="font-weight:600;margin-bottom:4px;">No matching scenarios</div>
              <div style="font-size:12px;color:var(--text-muted);margin-bottom:14px;">Create a new visual flow or record actions directly in Chrome.</div>
              <button class="btn btn-primary" id="empty-new-case">${ICONS.plus} Create Case</button>
            </div>
          </div>
        ` : `
          <div class="list-card">
            ${filtered.map((c) => {
              const last = statusMap[c.id];
              const stripe = last ? (last.status === 'passed' ? 'pass' : 'fail') : '';
              const pickIdx = state.selectedLibCaseIDs.indexOf(c.id);
              const roleSwitches = (c.steps || []).filter((s) => s.action === 'switch_auth' && s.profile).length;
              return `<div class="list-row">
                <span class="stripe-left ${stripe}"></span>
                <label style="display:flex;align-items:center;cursor:pointer;flex-shrink:0;" title="Select to combine into a Test Suite">
                  <input type="checkbox" data-check-case="${esc(c.id)}" ${pickIdx >= 0 ? 'checked' : ''} style="width:15px;height:15px;cursor:pointer;" />
                </label>
                <div class="list-row-main">
                  <div style="display:flex;align-items:center;gap:7px;flex-wrap:wrap;">
                    ${pickIdx >= 0 ? `<span class="badge badge-done" style="font-size:10px;">#${pickIdx + 1}</span>` : ''}
                    <span class="list-row-title">${esc(c.name)}</span>
                    <span class="font-mono" style="font-size:11px;color:var(--text-muted);">${esc(c.id)}</span>
                    <span class="badge">${esc((c.type || 'ui').toUpperCase())}</span>
                    ${c.module ? `<span class="badge">${esc(c.module)}</span>` : ''}
                    ${c.requirement_id ? `<span class="badge" title="Requirement ID">REQ: ${esc(c.requirement_id)}</span>` : ''}
                    ${(c.dataset && c.dataset.length > 0) || c.dataset_file ? `<span class="badge badge-cyan" title="Data-driven test">Dataset</span>` : ''}
                    ${(c.assertion_count || 0) > 0
                      ? `<span class="badge badge-done tabular" title="Explicit business assertions in scenario">✓ ${c.assertion_count} asserts</span>`
                      : `<span class="badge badge-amber" title="0 explicit assertions (relies only on passive guards)">Smoke Only</span>`}
                    ${c.has_literal_secret ? `<span class="badge badge-failed" title="Literal password in YAML: move to .env.local using \${VAR} before git commit">Literal Secret</span>` : ''}
                    <span class="tag-pill ${c.auth_profile ? 'role' : ''}">👤 ${esc(c.auth_profile || 'Public')}</span>
                    ${roleSwitches > 0 ? `<span class="tag-pill">🔀 ${roleSwitches}x Role Switch</span>` : ''}
                  </div>
                  ${stepFlowHTML(c)}
                  ${c.expected_result ? `<div style="font-size:11.5px;color:var(--text-muted);margin-top:4px;">Expected: ${esc(c.expected_result)}</div>` : ''}
                </div>
                <div class="list-row-right">
                  ${last ? `<span class="tabular" style="font-size:11px;color:var(--text-muted);">${formatDuration(last.duration_ms)}</span> ${statusBadge(last.status)}` : '<span class="badge">ready</span>'}
                  <button class="btn btn-primary btn-xs" data-run="${esc(c.id)}">${ICONS.play} Run</button>
                  <button class="btn btn-outline btn-xs" data-flow="${esc(c.id)}" title="Open &amp; Edit in Flow Builder">${ICONS.flow} Flow Builder</button>
                  ${c.type !== 'api' ? `<button class="btn btn-outline btn-xs" data-uat="${esc(c.id)}" title="Watch in Chrome">${ICONS.eye} UAT</button>` : ''}
                  ${c.file_path ? `<button class="btn btn-outline btn-xs" data-edit="${esc(c.file_path)}" data-title="${esc(c.id)}">${ICONS.pencil} YAML</button>` : ''}
                  <button class="btn btn-outline btn-xs" data-del-case="${esc(c.id)}" style="color:var(--rose);border-color:var(--rose-border);" title="Delete Scenario">Delete</button>
                </div>
              </div>`;
            }).join('')}
          </div>
        `}
      </div>
    `;

    $('lib-search').oninput = (e) => { state.libQuery = e.target.value; renderTests(root); $('lib-search').focus(); };
    $('lib-module').onchange = (e) => { state.libModule = e.target.value; renderTests(root); };
    $('sw-uat').onchange = (e) => { state.optUAT = e.target.checked; };
    $('sw-capture-all').onchange = (e) => { state.optCaptureAll = e.target.checked; };
    $('sw-video').onchange = (e) => {
      const videoAllowed = !((state.auth && state.auth.capabilities && state.auth.capabilities.video_enabled === false));
      state.optVideo = videoAllowed && e.target.checked;
    };
    $('sw-pause').onchange = (e) => { state.optPause = e.target.checked; };
    $('lib-baseurl').oninput = (e) => { state.optBaseURL = e.target.value; };
    $('btn-new-flow').onclick = () => {
      if (window.GoTestFlow) window.GoTestFlow.openCreateModal();
      navigate('#/flow');
    };
    $('btn-new-case').onclick = openNewCaseDrawer;
    if ($('empty-new-case')) $('empty-new-case').onclick = openNewCaseDrawer;
    $('btn-run-filtered').onclick = () => startRun({ case_ids: filtered.map((c) => c.id) });

    root.querySelectorAll('[data-ltab]').forEach((b) => { b.onclick = () => { state.libTab = b.dataset.ltab; renderTests(root); }; });
    root.querySelectorAll('[data-run]').forEach((b) => { b.onclick = () => startRun({ case_id: b.dataset.run }); });
    root.querySelectorAll('[data-flow]').forEach((b) => { b.onclick = () => navigate(`#/flow/${encodeURIComponent(b.dataset.flow)}`); });
    root.querySelectorAll('[data-uat]').forEach((b) => { b.onclick = () => startRun({ case_id: b.dataset.uat, uat_mode: true }); });
    root.querySelectorAll('[data-edit]').forEach((b) => { b.onclick = () => openSpecEditorDrawer(b.dataset.edit, b.dataset.title); });
    root.querySelectorAll('[data-check-case]').forEach((chk) => {
      chk.onchange = () => {
        const cid = chk.dataset.checkCase;
        const pos = state.selectedLibCaseIDs.indexOf(cid);
        if (chk.checked && pos < 0) state.selectedLibCaseIDs.push(cid);
        else if (!chk.checked && pos >= 0) state.selectedLibCaseIDs.splice(pos, 1);
        renderTests(root);
      };
    });
    if ($('lib-sel-clear')) {
      $('lib-sel-clear').onclick = () => { state.selectedLibCaseIDs = []; renderTests(root); };
    }
    if ($('lib-sel-run')) {
      $('lib-sel-run').onclick = () => startRun({ case_ids: [...state.selectedLibCaseIDs] });
    }
    if ($('lib-sel-save-suite')) {
      $('lib-sel-save-suite').onclick = () => {
        if (window.GoTestSuites && window.GoTestSuites.openCreateSuiteWithCases) {
          window.GoTestSuites.openCreateSuiteWithCases([...state.selectedLibCaseIDs]);
        }
        navigate('#/suites');
      };
    }
    root.querySelectorAll('[data-del-case]').forEach((b) => {
      b.onclick = () => {
        const found = state.cases.find((c) => c.id === b.dataset.delCase);
        if (found && window.GoTestFlow && window.GoTestFlow.openDeleteCaseModal) {
          window.GoTestFlow.openDeleteCaseModal(found, buildFlowContext());
        }
      };
    });
  }

  // --- View 3: Test Runs ---
  function renderRuns(root) {
    const runs = state.runs || [];
    const q = state.runsQuery.toLowerCase();
    let list = runs.filter((r) => {
      if (state.runsGroup === 'active' && r.state !== 'running' && r.state !== 'queued') return false;
      if (state.runsGroup === 'passed' && r.state !== 'done') return false;
      if (state.runsGroup === 'failed' && r.state !== 'failed') return false;
      if (q) {
        const hay = `${r.id} ${r.state} ${r.project_name} ${r.suite_name || ''} ${(r.case_ids || []).join(' ')}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
    list = [...list].sort((a, b) => {
      const diff = new Date(a.created_at).getTime() - new Date(b.created_at).getTime();
      return state.runsSort === 'newest' ? -diff : diff;
    });

    const counts = {
      all: runs.length,
      active: runs.filter((r) => r.state === 'running').length,
      passed: runs.filter((r) => r.state === 'done').length,
      failed: runs.filter((r) => r.state === 'failed').length,
    };
    const groupLabels = { all: 'All', active: 'Running', passed: 'Passed', failed: 'Failed' };
    const latestFailed = runs.find((r) => r.state === 'failed' && r.failed_case_ids && r.failed_case_ids.length > 0);

    root.innerHTML = `
      <div class="stack-5 reveal">
        <div class="page-header">
          <div>
            <h1 class="page-title">Test Runs</h1>
            <p class="page-sub">Inspect execution history, replay recordings, and rerun failed scenarios</p>
          </div>
          <div class="header-actions">
            ${latestFailed ? `<button id="runs-rerun-failed" class="btn btn-outline">${ICONS.rotate} Rerun Last Failed</button>` : ''}
            <a href="#/tests" class="btn btn-primary">${ICONS.play} New Run</a>
          </div>
        </div>

        <div style="display:flex;gap:10px;flex-wrap:wrap;align-items:center;">
          <div class="search-wrap">
            <span class="search-icon">${ICONS.search}</span>
            <input id="runs-search" type="text" class="input search-input" placeholder="Search run ID, suite, or scenario..." value="${esc(state.runsQuery)}" />
          </div>
          <div class="select-shell select-shell-md" style="width:155px;">
            <select id="runs-sort" class="select-clean">
              <option value="newest" ${state.runsSort === 'newest' ? 'selected' : ''}>Newest first</option>
              <option value="oldest" ${state.runsSort === 'oldest' ? 'selected' : ''}>Oldest first</option>
            </select>
            ${ICONS.chevron}
          </div>
          <div class="segmented">
            ${['all', 'active', 'passed', 'failed'].map((g) => `
              <button class="seg-btn ${state.runsGroup === g ? 'active' : ''}" data-rgroup="${g}">${groupLabels[g]} (${counts[g]})</button>
            `).join('')}
          </div>
        </div>

        ${list.length === 0 ? `
          <div class="list-card">
            <div class="empty-state">
              <div class="empty-icon">${ICONS.play}</div>
              <div style="font-weight:600;margin-bottom:4px;">No runs in this view</div>
              <div style="font-size:12px;color:var(--text-muted);">Run a scenario from Test Library to inspect telemetry here.</div>
            </div>
          </div>
        ` : `
          <div class="list-card">
            ${list.map((r) => {
              const res = r.result || {};
              const guards = (res.guard_violations || []).length;
              const stripe = r.state === 'done' ? 'pass' : (r.state === 'failed' ? 'fail' : '');
              const confirmingDel = state.confirmDelRunId === r.id;
              return `<div class="list-row">
                <span class="stripe-left ${stripe}"></span>
                <button type="button" class="list-row-main clickable" data-inspect="${esc(r.id)}" style="background:transparent;border:none;padding:0;display:flex;align-items:center;gap:12px;text-align:left;cursor:pointer;color:var(--text-primary);">
                  ${statusBadge(r.state)}
                  <span class="font-mono" style="font-size:11.5px;color:var(--text-muted);width:68px;flex-shrink:0;">${esc(r.id.slice(0, 8))}</span>
                  <span style="font-size:13px;color:var(--text-primary);font-weight:600;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${esc(summarizeRunTarget(r))}</span>
                </button>
                <div class="list-row-right" style="font-size:11px;">
                  ${guards > 0 ? `<span class="badge badge-failed tabular">${guards} guards</span>` : ''}
                  ${r.video_enabled ? `<span style="color:var(--text-muted);display:flex;">${ICONS.film}</span>` : ''}
                  ${r.result ? `<span class="tabular" style="color:var(--emerald);font-weight:600;">${res.passed || 0}✓</span><span class="tabular" style="color:var(--rose);font-weight:600;">${res.failed || 0}✗</span>` : ''}
                  ${res.duration_ms ? `<span class="tabular" style="color:var(--text-muted);">${formatDuration(res.duration_ms)}</span>` : ''}
                  <span class="tabular" style="color:var(--text-muted);min-width:96px;text-align:right;">${new Date(r.created_at).toLocaleString(undefined, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })}</span>
                  ${r.state !== 'running' ? (confirmingDel
                    ? `<button type="button" class="btn btn-danger btn-xs" data-confirm-del-run="${esc(r.id)}">Confirm Delete?</button>
                       <button type="button" class="btn btn-outline btn-xs" data-cancel-del-run="${esc(r.id)}">Cancel</button>`
                    : `<button type="button" class="btn btn-outline btn-xs" data-del-run="${esc(r.id)}" style="color:var(--rose);border-color:var(--rose-border);">Delete</button>`
                  ) : ''}
                </div>
              </div>`;
            }).join('')}
          </div>
        `}
      </div>
    `;

    $('runs-search').oninput = (e) => { state.runsQuery = e.target.value; renderRuns(root); $('runs-search').focus(); };
    $('runs-sort').onchange = (e) => { state.runsSort = e.target.value; renderRuns(root); };
    if ($('runs-rerun-failed')) $('runs-rerun-failed').onclick = () => triggerRerun(latestFailed.id, true);
    root.querySelectorAll('[data-rgroup]').forEach((b) => { b.onclick = () => { state.runsGroup = b.dataset.rgroup; renderRuns(root); }; });
    root.querySelectorAll('[data-inspect]').forEach((b) => {
      b.onclick = () => {
        const found = runs.find((x) => x.id === b.dataset.inspect);
        if (found) openRunInspectorDrawer(found);
      };
    });
    root.querySelectorAll('[data-del-run]').forEach((b) => {
      b.onclick = (e) => {
        e.stopPropagation();
        state.confirmDelRunId = b.dataset.delRun;
        renderRuns(root);
      };
    });
    root.querySelectorAll('[data-cancel-del-run]').forEach((b) => {
      b.onclick = (e) => {
        e.stopPropagation();
        state.confirmDelRunId = '';
        renderRuns(root);
      };
    });
    root.querySelectorAll('[data-confirm-del-run]').forEach((b) => {
      b.onclick = (e) => {
        e.stopPropagation();
        deleteRun(b.dataset.confirmDelRun);
      };
    });
  }

  // --- View 4: Forensic Split Run Console ---
  async function renderRunDetail(root) {
    const id = state.runId;
    if (!id) { navigate('#/runs'); return; }
    clearLiveState();
    state.confirmDelRunId = '';
    state.compareBaseId = '';
    state.compareData = null;
    state.compareLoading = false;
    state.compareError = '';
    try {
      const [run, evts] = await Promise.all([
        api(`/api/lite/runs/${encodeURIComponent(id)}`),
        api(`/api/lite/runs/${encodeURIComponent(id)}/events`).catch(() => []),
      ]);
      state.runDetail = run;
      state.runEvents = evts || [];
      state.liveTotalCases = (run.case_ids || []).length;
      state.runEvents.forEach(applyLiveEvent);
      const cases = (run.result && run.result.cases) || [];
      const firstFail = cases.findIndex((c) => c.status !== 'passed');
      state.selectedCaseIdx = firstFail >= 0 ? firstFail : 0;
      state.selectedStepIdx = 0;
      state.runCaseFilter = 'all';
      state.runCaseQuery = '';
      state.runCaseExpanded = false;
      if (run.state === 'running') {
        subscribeRunDetailSSE(id);
        startLiveTimer(run);
      }
    } catch (e) {
      root.innerHTML = `<div class="alert-card danger">Run not found: ${esc(e.message)}</div>`;
      return;
    }
    drawRunDetail(root);
  }

  function subscribeRunDetailSSE(runID) {
    if (state.runES) { state.runES.close(); state.runES = null; }
    const es = new EventSource(`/api/lite/runs/${encodeURIComponent(runID)}/stream`);
    state.runES = es;
    es.onmessage = async (ev) => {
      try {
        const evt = JSON.parse(ev.data);
        state.runEvents.push(evt);
        applyLiveEvent(evt);
        if (evt.type === 'run_completed' || evt.type === 'run_failed') {
          es.close();
          state.runES = null;
          if (state.liveTimer) {
            clearInterval(state.liveTimer);
            state.liveTimer = null;
          }
          state.runDetail = await api(`/api/lite/runs/${encodeURIComponent(runID)}`);
          await loadRuns();
        }
        if (state.route === 'run_detail' && state.runId === runID) drawRunDetail($('view-root'));
      } catch (_) {}
    };
  }

  function drawRunDetail(root) {
    const run = state.runDetail;
    if (!run) return;
    const res = run.result || {};
    const cases = res.cases || [];
    const guards = res.guard_violations || [];
    const shots = res.screenshots || [];
    const apiLogs = res.api_logs || [];
    const vids = [];
    if (res.video_path) vids.push({ label: 'Run Recording', path: res.video_path });
    cases.forEach((c) => { if (c.video_path) vids.push({ label: c.name, path: c.video_path }); });

    const elapsedSec = run.created_at ? Math.max(0, Math.round((Date.now() - new Date(run.created_at).getTime()) / 1000)) : 0;
    const totalCases = state.liveTotalCases || (run.case_ids || []).length || 1;
    const doneCases = state.liveDoneCases;
    const pct = Math.min(100, Math.round((doneCases / Math.max(1, totalCases)) * 100));
    const recentSteps = state.liveSteps.slice(-8).reverse();
    const rawCaseIDs = run.case_ids || [];
    const failedCases = cases.map((c, idx) => ({ c, idx })).filter(({ c }) => c.status !== 'passed');
    const confirmingDel = state.confirmDelRunId === run.id;

    root.innerHTML = `
      <div class="stack-5">
        <a href="#/runs" style="display:inline-flex;align-items:center;gap:6px;font-size:12px;color:var(--text-muted);">${ICONS.arrowLeft} Back to Test Runs</a>

        <div class="card">
          <div style="display:flex;align-items:flex-start;justify-content:space-between;gap:12px;flex-wrap:wrap;margin-bottom:16px;">
            <div style="min-width:240px;flex:1;">
              <div style="display:flex;align-items:center;gap:10px;flex-wrap:wrap;">
                <h1 class="page-title">Run Result <span class="font-mono" style="font-size:18px;color:var(--text-muted);">${esc(run.id.slice(0, 8))}</span></h1>
                ${statusBadge(run.state)}
              </div>
              <p class="page-sub">${esc(run.project_name)} · ${esc(summarizeRunTarget(run))}</p>
              ${rawCaseIDs.length > 2 ? `
                <details style="margin-top:6px;">
                  <summary style="font-size:11.5px;color:var(--text-muted);cursor:pointer;">View technical case IDs (${rawCaseIDs.length} scenarios)</summary>
                  <div class="font-mono" style="font-size:11px;color:var(--text-muted);margin-top:4px;word-break:break-word;">${esc(rawCaseIDs.join(', '))}</div>
                </details>
              ` : ''}
            </div>
            <div class="header-actions">
              ${(run.state === 'running' || run.state === 'queued') ? `<button id="rd-cancel" class="btn btn-danger">${ICONS.x} Stop</button>` : ''}
              <button id="rd-rerun" class="btn btn-primary">${ICONS.rotate} Rerun</button>
              ${(run.failed_case_ids && run.failed_case_ids.length > 0) ? `<button id="rd-rerun-fail" class="btn btn-outline">${ICONS.rotate} Rerun Failed</button>` : ''}
              ${run.report_path ? `<a href="/api/lite/runs/${encodeURIComponent(run.id)}/report" target="_blank" rel="noopener" class="btn btn-outline">${ICONS.fileText} UAT Report / PDF</a>` : ''}
              ${(run.state !== 'running' && run.state !== 'queued') ? `<a href="/api/lite/runs/${encodeURIComponent(run.id)}/junit" class="btn btn-outline">JUnit XML</a>` : ''}
              ${(run.state !== 'running' && run.state !== 'queued') ? `<button id="rd-open-compare" class="btn btn-outline">Compare</button>` : ''}
              ${(run.state !== 'running' && run.state !== 'queued') ? (confirmingDel
                ? `<button id="rd-delete-confirm" class="btn btn-danger">${ICONS.x} Confirm Delete?</button>
                   <button id="rd-delete-cancel" class="btn btn-outline">Cancel</button>`
                : `<button id="rd-delete-run" class="btn btn-outline" style="color:var(--rose);border-color:var(--rose-border);">Delete</button>`
              ) : ''}
            </div>
          </div>

          <div style="padding:14px;border-radius:var(--radius-sm);background:var(--bg-subtle);border:1px solid var(--border);margin-bottom:14px;">
            ${timelineHTML(run.state)}
          </div>

          <div class="grid-4" style="margin-bottom:14px;">
            <div style="padding:10px 12px;border-radius:var(--radius-sm);background:var(--bg-subtle);border:1px solid var(--border);"><p class="stat-label" style="margin:0 0 2px;">Project</p><div style="font-size:12px;font-weight:600;">${esc(run.project_name)}</div></div>
            <div style="padding:10px 12px;border-radius:var(--radius-sm);background:var(--bg-subtle);border:1px solid var(--border);"><p class="stat-label" style="margin:0 0 2px;">Mode</p><div style="font-size:12px;font-weight:600;text-transform:uppercase;">${esc(run.mode || 'headless')}</div></div>
            <div style="padding:10px 12px;border-radius:var(--radius-sm);background:var(--bg-subtle);border:1px solid var(--border);"><p class="stat-label" style="margin:0 0 2px;">Target URL</p><div class="font-mono" style="font-size:11.5px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${esc(run.base_url || '-')}</div></div>
            <div style="padding:10px 12px;border-radius:var(--radius-sm);background:var(--bg-subtle);border:1px solid var(--border);"><p class="stat-label" style="margin:0 0 2px;">Duration</p><div id="rd-duration-top" class="tabular" style="font-size:12px;font-weight:600;">${(run.state === 'running' && !res.duration_ms && run.created_at) ? `Running (${elapsedSec}s)…` : formatDuration(res.duration_ms)}</div></div>
          </div>

          ${run.result ? `
            <div style="display:flex;align-items:center;gap:22px;flex-wrap:wrap;">
              <div class="tabular"><strong style="font-size:18px;color:var(--emerald);">${res.passed || 0}</strong> <span style="font-size:11.5px;color:var(--text-muted);">Passed</span></div>
              <div class="tabular"><strong style="font-size:18px;color:var(--rose);">${res.failed || 0}</strong> <span style="font-size:11.5px;color:var(--text-muted);">Failed</span></div>
              <div class="tabular"><strong style="font-size:18px;">${res.total || 0}</strong> <span style="font-size:11.5px;color:var(--text-muted);">Total Scenarios</span></div>
              <div class="tabular"><strong style="font-size:18px;color:${guards.length > 0 ? 'var(--rose)' : 'var(--emerald)'};">${guards.length}</strong> <span style="font-size:11.5px;color:var(--text-muted);">Safety Guards</span></div>
            </div>
          ` : ''}
        </div>

        ${run.state === 'running' ? `
          <div class="section-card">
            <div class="section-head">
              <div style="display:flex;align-items:center;gap:8px;">
                <span class="live-dot on"></span>
                <h2 class="section-title">Live Monitoring Control Room</h2>
                <span class="badge badge-running tabular">Case ${state.liveCaseIndex || 1}/${totalCases} (${pct}%)</span>
              </div>
              <span class="font-mono" style="font-size:11px;color:var(--text-muted);">${esc(state.liveCase || 'Initializing Chrome…')}</span>
            </div>
            <div class="section-body">
              <div class="live-monitor-grid">
                <div class="live-browser-frame">
                  <div class="live-browser-bar">
                    <span class="live-dot on"></span>
                    <span class="font-mono" style="flex:1;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-size:11px;">${esc(state.liveURL || run.base_url || 'about:blank')}</span>
                    <span class="badge" style="font-size:10px;">${esc(state.liveStep || 'Waiting…')}</span>
                  </div>
                  ${state.liveFrameTS > 0
                    ? `<img id="rd-live-img" src="${artifactURL(run.id, '_live.jpg')}?t=${state.liveFrameTS}" data-zoom="${artifactURL(run.id, '_live.jpg')}?t=${state.liveFrameTS}" alt="Live Chrome Screen" />`
                    : `<div class="live-browser-empty">${ICONS.monitor}<div>Waiting for first Chrome frame…</div></div>`}
                </div>

                <div class="stack-3">
                  <div>
                    <div style="display:flex;justify-content:space-between;font-size:11px;margin-bottom:5px;">
                      <span style="font-weight:600;">Suite Progress</span>
                      <span class="tabular" style="color:var(--text-muted);">${doneCases}/${totalCases} done</span>
                    </div>
                    <div class="live-progress-track"><div class="live-progress-fill" style="width:${pct}%;"></div></div>
                  </div>
                  <div class="live-kpis">
                    <div class="live-kpi-card"><span class="stat-label">Passed</span><strong class="tabular" style="color:var(--emerald);">${state.livePassedCases}</strong></div>
                    <div class="live-kpi-card"><span class="stat-label">Failed</span><strong class="tabular" style="color:var(--rose);">${state.liveFailedCases}</strong></div>
                    <div class="live-kpi-card"><span class="stat-label">Steps</span><strong class="tabular">${state.liveSteps.length}</strong></div>
                    <div class="live-kpi-card"><span class="stat-label">Elapsed</span><strong id="rd-elapsed" class="tabular">${elapsedSec}s</strong></div>
                  </div>
                  <div class="live-feed">
                    ${recentSteps.length === 0
                      ? `<div style="padding:14px;font-size:11.5px;color:var(--text-muted);text-align:center;">Waiting for live step telemetry…</div>`
                      : recentSteps.map((s) => `
                        <div class="live-feed-row">
                          <span class="badge ${s.status === 'passed' ? 'badge-done' : (s.status === 'failed' ? 'badge-failed' : 'badge-running')}" style="font-size:9.5px;">${esc(s.status)}</span>
                          <span style="flex:1;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-size:11.5px;" title="${esc(s.message)}">${esc(s.step || s.message)}</span>
                          <span class="tabular" style="font-size:10.5px;color:var(--text-muted);">${s.duration_ms ? formatDuration(s.duration_ms) : '…'}</span>
                        </div>
                      `).join('')}
                  </div>
                </div>
              </div>
            </div>
          </div>
        ` : ''}

        ${run.error ? `<div class="alert-card danger"><strong>Execution Error</strong><pre style="margin:6px 0 0;font-size:11px;white-space:pre-wrap;">${esc(run.error)}</pre></div>` : ''}

        ${failedCases.length > 0 ? `
          <div class="alert-card danger">
            <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;margin-bottom:8px;">
              <strong>Failed Scenarios (${failedCases.length}) — Click to Inspect</strong>
              <span style="font-size:11.5px;color:var(--text-muted);">First failing scenario is highlighted below</span>
            </div>
            <div class="stack-2">
              ${failedCases.map(({ c, idx }) => `
                <button type="button" class="btn btn-outline btn-xs" data-jump-case-idx="${idx}" style="width:100%;justify-content:space-between;text-align:left;padding:7px 10px;gap:10px;">
                  <span style="min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;"><strong>#${idx + 1} ${esc(c.name || c.id)}</strong>${c.error ? ` — <span style="color:var(--rose);">${esc(String(c.error).slice(0, 100))}</span>` : ''}</span>
                  <span class="badge badge-failed" style="flex-shrink:0;">Inspect →</span>
                </button>
              `).join('')}
            </div>
          </div>
        ` : ''}

        <div class="card">
          <div class="tabs-bar" style="margin-bottom:16px;">
            <button class="tab-btn ${state.runTab === 'steps' ? 'active' : ''}" data-rtab="steps">Steps &amp; Trace <span class="tab-pill">${cases.length || state.liveSteps.length}</span></button>
            <button class="tab-btn ${state.runTab === 'guards' ? 'active' : ''}" data-rtab="guards">Safety Guards <span class="tab-pill">${guards.length}</span></button>
            <button class="tab-btn ${state.runTab === 'video' ? 'active' : ''}" data-rtab="video">Video Replay <span class="tab-pill">${vids.length}</span></button>
            <button class="tab-btn ${state.runTab === 'shots' ? 'active' : ''}" data-rtab="shots">Screenshots <span class="tab-pill">${shots.length}</span></button>
            <button class="tab-btn ${state.runTab === 'api' ? 'active' : ''}" data-rtab="api">API Inspector <span class="tab-pill">${apiLogs.length}</span></button>
            <button class="tab-btn ${state.runTab === 'events' ? 'active' : ''}" data-rtab="events">Event Log <span class="tab-pill">${state.runEvents.length}</span></button>
            ${run.state !== 'running' ? `<button class="tab-btn ${state.runTab === 'compare' ? 'active' : ''}" data-rtab="compare">Compare</button>` : ''}
          </div>
          <div id="rd-tab-content"></div>
        </div>
      </div>
    `;

    if ($('rd-cancel')) {
      $('rd-cancel').onclick = async () => {
        const btn = $('rd-cancel');
        btn.disabled = true;
        btn.textContent = 'Stopping...';
        try {
          await api(`/api/lite/runs/${encodeURIComponent(run.id)}/cancel`, { method: 'POST' });
          showToast('Stopping active run…', 'success');
        } catch (err) {
          showToast(err.message, 'error');
          btn.disabled = false;
          btn.innerHTML = `${ICONS.x} Stop`;
        }
      };
    }
    $('rd-rerun').onclick = () => triggerRerun(run.id, false);
    if ($('rd-rerun-fail')) $('rd-rerun-fail').onclick = () => triggerRerun(run.id, true);
    if ($('rd-delete-run')) $('rd-delete-run').onclick = () => { state.confirmDelRunId = run.id; drawRunDetail(root); };
    if ($('rd-delete-cancel')) $('rd-delete-cancel').onclick = () => { state.confirmDelRunId = ''; drawRunDetail(root); };
    if ($('rd-delete-confirm')) $('rd-delete-confirm').onclick = () => deleteRun(run.id);
    if ($('rd-open-compare')) {
      $('rd-open-compare').onclick = () => {
        state.runTab = 'compare';
        drawRunDetail(root);
      };
    }
    root.querySelectorAll('[data-jump-case-idx]').forEach((b) => {
      b.onclick = () => {
        state.runTab = 'steps';
        state.runCaseFilter = 'all';
        state.runCaseQuery = '';
        state.selectedCaseIdx = Number(b.dataset.jumpCaseIdx);
        state.selectedStepIdx = 0;
        drawRunDetail(root);
        const targetEl = $('rd-tab-content');
        if (targetEl && targetEl.scrollIntoView) targetEl.scrollIntoView({ behavior: 'smooth', block: 'start' });
      };
    });
    root.querySelectorAll('[data-rtab]').forEach((b) => { b.onclick = () => { state.runTab = b.dataset.rtab; drawRunDetail(root); }; });
    root.querySelectorAll('[data-zoom]').forEach((el) => {
      el.onclick = () => { $('lightbox-img').src = el.dataset.zoom; $('lightbox').style.display = 'flex'; };
    });

    const box = $('rd-tab-content');
    if (state.runTab === 'steps') {
      if (cases.length === 0) {
        if (run.state === 'running' && state.liveSteps.length > 0) {
          box.innerHTML = `<div class="list-card">${state.liveSteps.slice().reverse().map((s) => `
            <div class="list-row">
              <span class="stripe-left ${s.status === 'passed' ? 'pass' : (s.status === 'failed' ? 'fail' : '')}"></span>
              <div style="min-width:0;flex:1;">
                <div style="display:flex;align-items:center;gap:7px;">
                  <span class="badge ${s.status === 'passed' ? 'badge-done' : (s.status === 'failed' ? 'badge-failed' : 'badge-running')}">${esc(s.status)}</span>
                  <span style="font-weight:600;font-size:12px;">${esc(s.case_name || s.case_id)}</span>
                </div>
                <div class="font-mono" style="font-size:11px;color:var(--text-muted);margin-top:2px;">#${s.index} ${esc(s.step)}</div>
              </div>
              <span class="tabular" style="font-size:11px;color:var(--text-muted);">${s.duration_ms ? `${s.duration_ms}ms` : 'running…'}</span>
            </div>
          `).join('')}</div>`;
        } else {
          box.innerHTML = `<div class="empty-state"><div class="empty-icon">${ICONS.loader}</div><div>${run.state === 'running' ? 'Executing steps in Chrome...' : 'No step details yet.'}</div></div>`;
        }
      } else {
        const passedCount = cases.filter((c) => c.status === 'passed').length;
        const failedCount = cases.length - passedCount;
        const cq = state.runCaseQuery.trim().toLowerCase();
        const indexedCases = cases.map((c, idx) => ({ c, idx }));
        const filteredCases = indexedCases.filter(({ c }) => {
          if (state.runCaseFilter === 'passed' && c.status !== 'passed') return false;
          if (state.runCaseFilter === 'failed' && c.status === 'passed') return false;
          if (cq) {
            const hay = `${c.id || ''} ${c.name || ''} ${c.error || ''}`.toLowerCase();
            if (!hay.includes(cq)) return false;
          }
          return true;
        });
        if (filteredCases.length > 0 && !filteredCases.some((item) => item.idx === state.selectedCaseIdx)) {
          state.selectedCaseIdx = filteredCases[0].idx;
          state.selectedStepIdx = 0;
        }
        const curPos = filteredCases.findIndex((item) => item.idx === state.selectedCaseIdx);
        const curCase = cases[state.selectedCaseIdx] || cases[0];
        const steps = curCase.steps || [];
        const curStepIdx = Math.max(0, Math.min(state.selectedStepIdx, Math.max(0, steps.length - 1)));
        const curStep = steps[curStepIdx] || null;
        let previewShot = '';
        let previewShotStep = null;
        for (let i = curStepIdx; i >= 0; i--) {
          if (steps[i] && steps[i].screenshot) {
            previewShot = steps[i].screenshot;
            previewShotStep = steps[i].index;
            break;
          }
        }
        if (!previewShot && curCase.screenshots && curCase.screenshots.length > 0) {
          previewShot = curCase.screenshots[curCase.screenshots.length - 1];
        }

        box.innerHTML = `
          ${cases.length > 1 ? `
            <div class="case-switcher">
              <div class="case-switcher-bar">
                <div class="segmented">
                  <button class="seg-btn ${state.runCaseFilter === 'all' ? 'active' : ''}" data-case-filter="all">All (${cases.length})</button>
                  <button class="seg-btn ${state.runCaseFilter === 'passed' ? 'active' : ''}" data-case-filter="passed">Passed (${passedCount})</button>
                  <button class="seg-btn ${state.runCaseFilter === 'failed' ? 'active' : ''}" data-case-filter="failed">Failed (${failedCount})</button>
                </div>
                <div class="case-switcher-search">
                  <span class="search-icon">${ICONS.search}</span>
                  <input id="rd-case-search" type="text" class="input" placeholder="Filter case ID or name..." value="${esc(state.runCaseQuery)}" />
                </div>
                <div class="case-switcher-nav">
                  <div class="select-shell select-shell-md" style="max-width:220px;">
                    <select id="rd-case-select" class="select-clean" ${filteredCases.length === 0 ? 'disabled' : ''}>
                      ${filteredCases.length === 0
                        ? '<option value="">No matching cases</option>'
                        : filteredCases.map(({ c, idx }) => `<option value="${idx}" ${idx === state.selectedCaseIdx ? 'selected' : ''}>${c.status === 'passed' ? '✓' : '✗'} ${esc(c.id)}</option>`).join('')}
                    </select>
                    ${ICONS.chevron}
                  </div>
                  <button id="rd-case-prev" class="btn btn-outline btn-xs" title="Previous case" ${curPos <= 0 ? 'disabled' : ''}>${ICONS.arrowLeft}</button>
                  <span class="tabular" style="font-size:11px;color:var(--text-muted);min-width:36px;text-align:center;">${filteredCases.length ? `${curPos + 1}/${filteredCases.length}` : '0/0'}</span>
                  <button id="rd-case-next" class="btn btn-outline btn-xs" title="Next case" ${curPos < 0 || curPos >= filteredCases.length - 1 ? 'disabled' : ''}>${ICONS.arrowRight}</button>
                  ${filteredCases.length > 8 ? `<button id="rd-case-expand" class="btn btn-outline btn-xs">${state.runCaseExpanded ? 'Compact' : 'Expand'}</button>` : ''}
                </div>
              </div>
              <div class="case-chip-strip ${state.runCaseExpanded ? 'expanded' : ''}">
                ${filteredCases.length === 0
                  ? `<div style="font-size:11.5px;color:var(--text-muted);padding:4px 2px;">No cases match current filter.</div>`
                  : filteredCases.map(({ c, idx }) => {
                    const isPass = c.status === 'passed';
                    return `<button class="case-chip ${idx === state.selectedCaseIdx ? `active ${isPass ? 'is-pass' : 'is-fail'}` : ''}" data-sel-case="${idx}" title="${esc(c.name || c.id)}">
                      <span class="case-chip-dot ${isPass ? 'pass' : 'fail'}"></span>
                      <span class="case-chip-label font-mono">${esc(c.id)}</span>
                    </button>`;
                  }).join('')}
              </div>
            </div>
          ` : ''}
          <div class="case-summary-bar">
            <div style="min-width:0;flex:1;">
              <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;">
                <span style="font-weight:600;font-size:13px;color:var(--text-primary);">${esc(curCase.name || curCase.id)}</span>
                ${curCase.requirement_id ? `<span class="badge">REQ: ${esc(curCase.requirement_id)}</span>` : ''}
                ${(curCase.assertion_count || 0) > 0
                  ? `<span class="badge badge-done tabular">Verified · ${curCase.assertion_count} asserts</span>`
                  : `<span class="badge badge-amber">Smoke Only</span>`}
              </div>
              <div class="font-mono" style="font-size:11px;color:var(--text-muted);">${esc(curCase.id)}</div>
            </div>
            <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;flex-shrink:0;">
              <div class="segmented">
                <button class="seg-btn ${state.runStepView === 'flow' ? 'active' : ''}" data-step-view="flow">${ICONS.flow} Visual Flow</button>
                <button class="seg-btn ${state.runStepView === 'list' ? 'active' : ''}" data-step-view="list">Step List</button>
              </div>
              ${(state.cases || []).some((sc) => sc.id === curCase.id) ? `<button id="rd-edit-flow" class="btn btn-outline btn-xs">${ICONS.pencil} Edit Flow</button>` : ''}
              ${typeof curCase.duration_ms === 'number' ? `<span class="tabular" style="font-size:11px;color:var(--text-muted);">${formatDuration(curCase.duration_ms)}</span>` : ''}
              ${statusBadge(curCase.status)}
            </div>
          </div>
          ${curCase.error ? `<div class="alert-card danger" style="margin-bottom:12px;font-size:12px;word-break:break-word;"><strong>Case Error:</strong> ${esc(curCase.error)}</div>` : ''}
          <div class="split-console">
            ${state.runStepView === 'flow' && window.GoTestFlow ? `
              <div id="rd-flow-root"></div>
            ` : `
              <div class="list-card">
                ${steps.length === 0 ? `<div class="empty-state">No steps recorded.</div>` : steps.map((s, sIdx) => `
                  <button class="list-row clickable ${sIdx === curStepIdx ? 'selected' : ''}" data-sel-step="${sIdx}">
                    <span class="stripe-left ${s.status === 'passed' ? 'pass' : 'fail'}"></span>
                    <div style="min-width:0;flex:1;">
                      <div style="display:flex;align-items:center;gap:7px;">
                        <span class="font-mono" style="font-size:11px;color:var(--text-muted);">#${s.index}</span>
                        <span style="font-weight:600;font-size:12.5px;">${esc(s.name)}</span>
                      </div>
                      <div class="font-mono" style="font-size:11px;color:var(--text-muted);margin-top:2px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${esc(s.action)} ${esc(s.target || '')}</div>
                    </div>
                    <div style="display:flex;align-items:center;gap:6px;flex-shrink:0;">
                      ${s.screenshot ? `<span title="Screenshot captured on this step" style="color:var(--emerald);display:inline-flex;align-items:center;">${ICONS.eye}</span>` : ''}
                      <span class="tabular" style="font-size:11px;color:var(--text-muted);">${formatDuration(s.duration_ms)}</span>
                    </div>
                  </button>
                `).join('')}
              </div>
            `}

            <div class="card" style="background:var(--bg-subtle);">
              ${curStep ? `
                <div class="stack-3">
                  <div style="display:flex;justify-content:space-between;align-items:center;">
                    <span class="stat-label" style="margin:0;">Step #${curStep.index} Inspector</span>
                    ${statusBadge(curStep.status)}
                  </div>
                  <div style="font-weight:600;font-size:13.5px;">${esc(curStep.name)}</div>
                  <div class="font-mono" style="font-size:11.5px;padding:8px 10px;border-radius:var(--radius-sm);background:var(--bg-card);border:1px solid var(--border);word-break:break-all;">
                    action=${esc(curStep.action)}<br/>target=${esc(curStep.target || '-')}${curStep.used_fallback ? `<br/>fallback=${esc(curStep.used_fallback)}` : ''}<br/>url=${esc(curStep.url || '-')}
                  </div>
                  ${curStep.error ? `<div class="alert-card danger" style="font-size:12px;">${esc(curStep.error)}</div>` : ''}
                  ${previewShot ? `
                    <div>
                      <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;margin-bottom:4px;">
                        <p class="stat-label" style="margin:0;">Evidence Snapshot (click to zoom)</p>
                        ${previewShotStep != null && previewShotStep !== curStep.index ? `<span class="badge" style="font-size:10px;">Captured on Step #${previewShotStep}</span>` : ''}
                      </div>
                      <img src="${artifactURL(run.id, previewShot)}" data-zoom="${artifactURL(run.id, previewShot)}" style="width:100%;border-radius:var(--radius-sm);border:1px solid var(--border);cursor:zoom-in;" alt="Step Screenshot" />
                    </div>
                  ` : `<div style="font-size:11.5px;color:var(--text-muted);">No screenshot captured for this step. Enable Screenshot All Steps or capture: true.</div>`}
                </div>
              ` : '<div class="empty-state">Select a step to inspect.</div>'}
            </div>
          </div>
        `;
        box.querySelectorAll('[data-case-filter]').forEach((b) => {
          b.onclick = () => { state.runCaseFilter = b.dataset.caseFilter; state.selectedStepIdx = 0; drawRunDetail(root); };
        });
        if ($('rd-case-search')) {
          $('rd-case-search').oninput = (e) => {
            const pos = e.target.selectionStart != null ? e.target.selectionStart : e.target.value.length;
            state.runCaseQuery = e.target.value;
            state.selectedStepIdx = 0;
            drawRunDetail(root);
            const inp = $('rd-case-search');
            if (inp) {
              inp.focus();
              try { inp.setSelectionRange(pos, pos); } catch (_) {}
            }
          };
        }
        if ($('rd-case-select')) {
          $('rd-case-select').onchange = (e) => {
            state.selectedCaseIdx = Number(e.target.value);
            state.selectedStepIdx = 0;
            drawRunDetail(root);
          };
        }
        if ($('rd-case-prev')) {
          $('rd-case-prev').onclick = () => {
            if (curPos > 0) {
              state.selectedCaseIdx = filteredCases[curPos - 1].idx;
              state.selectedStepIdx = 0;
              drawRunDetail(root);
            }
          };
        }
        if ($('rd-case-next')) {
          $('rd-case-next').onclick = () => {
            if (curPos >= 0 && curPos < filteredCases.length - 1) {
              state.selectedCaseIdx = filteredCases[curPos + 1].idx;
              state.selectedStepIdx = 0;
              drawRunDetail(root);
            }
          };
        }
        if ($('rd-case-expand')) {
          $('rd-case-expand').onclick = () => { state.runCaseExpanded = !state.runCaseExpanded; drawRunDetail(root); };
        }
        box.querySelectorAll('[data-sel-case]').forEach((b) => { b.onclick = () => { state.selectedCaseIdx = Number(b.dataset.selCase); state.selectedStepIdx = 0; drawRunDetail(root); }; });
        box.querySelectorAll('[data-sel-step]').forEach((b) => { b.onclick = () => { state.selectedStepIdx = Number(b.dataset.selStep); drawRunDetail(root); }; });
        box.querySelectorAll('[data-step-view]').forEach((b) => {
          b.onclick = () => { state.runStepView = b.dataset.stepView; drawRunDetail(root); };
        });
        if ($('rd-edit-flow')) {
          $('rd-edit-flow').onclick = () => navigate(`#/flow/${encodeURIComponent(curCase.id)}`);
        }
        if (state.runStepView === 'flow' && window.GoTestFlow && $('rd-flow-root')) {
          const specCase = (state.cases || []).find((sc) => sc.id === curCase.id) || null;
          window.GoTestFlow.renderRunFlowView($('rd-flow-root'), {
            run,
            curCase,
            specCase,
            curStepIdx,
            artifactURL,
            esc,
            onSelectStep: (idx) => { state.selectedStepIdx = idx; drawRunDetail(root); },
          });
        }
      }
    } else if (state.runTab === 'guards') {
      if (guards.length === 0) {
        box.innerHTML = `<div class="empty-state"><div class="empty-icon" style="color:var(--emerald);background:var(--emerald-bg);">${ICONS.shield}</div><div style="font-weight:600;">Zero Passive Guard Violations</div><div style="font-size:12px;color:var(--text-muted);">All 4 guards + app log delta passed cleanly.</div></div>`;
      } else {
        const formatBody = (raw) => {
          const s = String(raw || '').trim();
          if (s.startsWith('{') || s.startsWith('[')) {
            try { return JSON.stringify(JSON.parse(s), null, 2); } catch (_) {}
          }
          return s;
        };
        box.innerHTML = `<div class="stack-2">${guards.map((g) => {
          const hasExtra = !!(g.method || g.request_body || g.response_body || g.details);
          return `<div class="alert-card danger">
            <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">
              <span class="badge badge-failed">${esc(g.category)} ${g.status ? `· HTTP ${g.status}` : ''}</span>
              ${g.step_name ? `<span style="font-size:11px;color:var(--text-muted);">Step ${g.step_index}: ${esc(g.step_name)}</span>` : ''}
            </div>
            <div style="font-size:12.5px;font-weight:500;margin-top:6px;">${esc(g.message)}</div>
            ${g.url ? `<div class="font-mono" style="font-size:11px;color:var(--text-muted);margin-top:4px;word-break:break-all;">${esc(g.url)}</div>` : ''}
            ${hasExtra ? `
              <details ${g.category === 'http_error' ? 'open' : ''} style="margin-top:8px;">
                <summary style="font-size:11.5px;font-weight:600;cursor:pointer;">Inspect Redacted Payload / Details</summary>
                ${g.method ? `<div style="font-size:11px;margin-top:6px;color:var(--text-secondary);"><strong>${esc(g.method)}</strong>${g.content_type ? ` · <code>${esc(g.content_type)}</code>` : ''}</div>` : ''}
                ${g.request_body ? `<div style="margin-top:6px;"><div class="stat-label">Request Payload</div><pre class="guard-payload">${esc(formatBody(g.request_body))}</pre></div>` : ''}
                ${g.response_body ? `<div style="margin-top:6px;"><div class="stat-label">Response Body (Redacted)</div><pre class="guard-payload">${esc(formatBody(g.response_body))}</pre></div>`
                  : (g.details ? `<div style="margin-top:6px;"><div class="stat-label">Details</div><pre class="guard-payload">${esc(g.details)}</pre></div>` : '')}
              </details>
            ` : ''}
          </div>`;
        }).join('')}</div>`;
      }
    } else if (state.runTab === 'video') {
      if (vids.length === 0) {
        box.innerHTML = `<div class="empty-state"><div class="empty-icon">${ICONS.film}</div><div style="font-weight:600;">No Video Recorded</div><div style="font-size:12px;color:var(--text-muted);">Enable <strong>Record Video</strong> in Test Library before running to capture WebM replay.</div></div>`;
      } else {
        box.innerHTML = `<div class="stack-5">${vids.map((v) => `<div><div class="stat-label">${esc(v.label)}</div><video class="video-box" controls src="${artifactURL(run.id, v.path)}"></video></div>`).join('')}</div>`;
      }
    } else if (state.runTab === 'shots') {
      if (shots.length === 0) {
        box.innerHTML = `<div class="empty-state"><div class="empty-icon">${ICONS.eye}</div><div>No screenshots captured in this run.</div></div>`;
      } else {
        box.innerHTML = `<div class="shot-grid">${shots.map((s) => `<div class="shot-card" data-zoom="${artifactURL(run.id, s)}"><img src="${artifactURL(run.id, s)}" alt="Screenshot" /><div class="shot-cap">${esc(s.split(/[\\/]/).pop())}</div></div>`).join('')}</div>`;
      }
    } else if (state.runTab === 'api') {
      if (apiLogs.length === 0) {
        box.innerHTML = `<div class="empty-state"><div class="empty-icon">${ICONS.terminal}</div><div>No API requests recorded in this run.</div></div>`;
      } else {
        box.innerHTML = `<div class="stack-3">${apiLogs.map((l) => {
          let pretty = l.response_body || '';
          try { if (pretty.trim().startsWith('{') || pretty.trim().startsWith('[')) pretty = JSON.stringify(JSON.parse(pretty), null, 2); } catch (_) {}
          return `<div style="padding:14px;border-radius:var(--radius-sm);border:1px solid var(--border);background:var(--bg-subtle);">
            <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">
              <div><span class="badge badge-cyan">${esc(l.method)}</span> <code style="margin-left:6px;">${esc(l.url)}</code></div>
              <div style="display:flex;align-items:center;gap:8px;"><span class="badge ${l.passed ? 'badge-done' : 'badge-failed'} tabular">HTTP ${l.status}</span><span class="tabular" style="font-size:11px;color:var(--text-muted);">${l.duration_ms} ms</span></div>
            </div>
            ${l.assertions && l.assertions.length ? `<div style="margin-top:8px;font-size:11px;color:var(--emerald);">${l.assertions.map((a) => `✓ ${esc(a)}`).join(' · ')}</div>` : ''}
            ${l.error ? `<div style="margin-top:6px;font-size:12px;color:var(--rose);">${esc(l.error)}</div>` : ''}
            ${pretty ? `<pre style="margin:8px 0 0;padding:10px;border-radius:6px;background:var(--bg-card);border:1px solid var(--border);font-size:11px;overflow-x:auto;">${esc(pretty)}</pre>` : ''}
          </div>`;
        }).join('')}</div>`;
      }
    } else if (state.runTab === 'events') {
      if (state.runEvents.length === 0) {
        box.innerHTML = `<div class="empty-state"><div>No live events recorded yet.</div></div>`;
      } else {
        box.innerHTML = `<div class="list-card">${state.runEvents.map((e) => `
          <div class="list-row">
            <div><span class="badge">${esc(e.type)}</span> <span style="margin-left:8px;font-size:12px;">${esc(e.message)}</span></div>
            <span class="tabular" style="font-size:11px;color:var(--text-muted);">${new Date(e.timestamp).toLocaleTimeString()}</span>
          </div>
        `).join('')}</div>`;
      }
    } else if (state.runTab === 'compare') {
      const candidates = (state.runs || []).filter((r) => r.id !== run.id && r.project_name === run.project_name && r.state !== 'running');
      if (candidates.length === 0) {
        box.innerHTML = `<div class="empty-state"><div style="font-weight:600;">No Prior Baseline Run</div><div style="font-size:12px;color:var(--text-muted);">Run another test in ${esc(run.project_name)} to compare regressions and latency deltas.</div></div>`;
      } else {
        if (!state.compareBaseId || !candidates.some((c) => c.id === state.compareBaseId)) {
          state.compareBaseId = candidates[0].id;
          state.compareData = null;
          state.compareError = '';
        }
        if (!state.compareData && !state.compareLoading && !state.compareError) {
          state.compareLoading = true;
          api(`/api/lite/runs/compare?base=${encodeURIComponent(state.compareBaseId)}&target=${encodeURIComponent(run.id)}`)
            .then((data) => {
              state.compareData = data;
              state.compareLoading = false;
              if (state.route === 'run_detail' && state.runId === run.id && state.runTab === 'compare') drawRunDetail(root);
            })
            .catch((err) => {
              state.compareError = err.message || 'Compare failed';
              state.compareLoading = false;
              if (state.route === 'run_detail' && state.runId === run.id && state.runTab === 'compare') drawRunDetail(root);
            });
        }
        const diff = state.compareData ? state.compareData.diff : null;
        box.innerHTML = `
          <div class="stack-3">
            <div style="display:flex;align-items:center;gap:10px;flex-wrap:wrap;justify-content:space-between;">
              <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;">
                <span class="stat-label" style="margin:0;">Baseline Run:</span>
                <select id="rd-compare-base" class="input" style="width:auto;min-width:260px;">
                  ${candidates.map((c) => `<option value="${esc(c.id)}" ${c.id === state.compareBaseId ? 'selected' : ''}>${esc(c.id.slice(0, 8))} · ${esc(c.state)} · ${new Date(c.created_at).toLocaleString()}</option>`).join('')}
                </select>
              </div>
              <button id="rd-compare-refresh" class="btn btn-outline btn-xs">${ICONS.rotate} Refresh Diff</button>
            </div>
            ${state.compareLoading ? `<div class="empty-state"><div>Comparing runs...</div></div>`
              : state.compareError ? `<div class="alert-card danger">${esc(state.compareError)}</div>`
              : diff ? `
                <div class="alert-card ${diff.failed_delta > 0 ? 'danger' : ''}" style="background:var(--bg-subtle);border:1px solid var(--border);">
                  <strong>${esc(diff.summary)}</strong>
                  <div style="display:flex;gap:18px;flex-wrap:wrap;margin-top:8px;font-size:12px;">
                    <span class="tabular">Passed Δ: <strong>${diff.passed_delta >= 0 ? `+${diff.passed_delta}` : diff.passed_delta}</strong></span>
                    <span class="tabular">Failed Δ: <strong>${diff.failed_delta >= 0 ? `+${diff.failed_delta}` : diff.failed_delta}</strong></span>
                    <span class="tabular">Duration Δ: <strong>${diff.duration_delta_ms >= 0 ? `+${diff.duration_delta_ms}` : diff.duration_delta_ms} ms</strong></span>
                  </div>
                </div>
                ${(diff.new_failures && diff.new_failures.length) ? `<div class="alert-card danger"><strong>New Regressions:</strong> ${diff.new_failures.map((n) => `<code>${esc(n)}</code>`).join(', ')}</div>` : ''}
                ${(diff.recovered && diff.recovered.length) ? `<div class="card" style="background:var(--emerald-bg);border-color:var(--emerald-border);"><strong>Recovered:</strong> ${diff.recovered.map((n) => `<code>${esc(n)}</code>`).join(', ')}</div>` : ''}
                ${(diff.case_diffs && diff.case_diffs.length) ? `
                  <table class="diff-table">
                    <thead><tr><th>Case</th><th>Baseline</th><th>Current</th><th>Change</th><th>Duration Δ</th></tr></thead>
                    <tbody>
                      ${diff.case_diffs.map((cd) => `
                        <tr>
                          <td><strong>${esc(cd.name)}</strong><br><code style="font-size:11px;color:var(--text-muted);">${esc(cd.id)}</code></td>
                          <td>${esc(cd.status_a)} (${formatDuration(cd.duration_a_ms)})</td>
                          <td>${esc(cd.status_b)} (${formatDuration(cd.duration_b_ms)})</td>
                          <td>
                            <span class="badge ${cd.change === 'regressed' ? 'badge-failed' : (cd.change === 'recovered' ? 'badge-done' : '')}">${esc(cd.change)}</span>
                            ${cd.slowdown ? `<span class="badge badge-amber" style="margin-left:4px;">Slowdown</span>` : ''}
                          </td>
                          <td class="tabular">${cd.duration_delta_ms >= 0 ? `+${cd.duration_delta_ms}` : cd.duration_delta_ms} ms</td>
                        </tr>
                      `).join('')}
                    </tbody>
                  </table>
                ` : ''}
              ` : ''}
          </div>
        `;
        if ($('rd-compare-base')) {
          $('rd-compare-base').onchange = (e) => {
            state.compareBaseId = e.target.value;
            state.compareData = null;
            state.compareError = '';
            drawRunDetail(root);
          };
        }
        if ($('rd-compare-refresh')) {
          $('rd-compare-refresh').onclick = () => {
            state.compareData = null;
            state.compareError = '';
            drawRunDetail(root);
          };
        }
      }
    }

    box.querySelectorAll('[data-zoom]').forEach((el) => {
      el.onclick = () => { $('lightbox-img').src = el.dataset.zoom; $('lightbox').style.display = 'flex'; };
    });
  }

  // --- View 5: Projects & Roles ---
  function renderProjects(root) {
    const p = state.currentProject;
    const pk = projKey(p);
    const uiCount = state.cases.filter((c) => c.type === 'ui').length;
    const apiCount = state.cases.filter((c) => c.type === 'api').length;
    const authEntries = p && p.auth_profiles ? Object.entries(p.auth_profiles) : [];
    const caps = (state.auth && state.auth.capabilities) || {};
    const canEdit = p ? (!caps.read_only && (p.my_role !== 'viewer')) : !caps.read_only;

    root.innerHTML = `
      <div class="stack-5 reveal">
        <div class="page-header">
          <div>
            <h1 class="page-title">Projects &amp; Roles</h1>
            <p class="page-sub">Manage target URLs, host safety rules, reusable login sessions, and server log checks</p>
          </div>
          <a href="#/tests" class="btn btn-outline">Open Test Library ${ICONS.arrowRight}</a>
        </div>

        <div class="grid-projects">
          <div class="section-card">
            <div class="section-head"><h2 class="section-title">New Project</h2>${ICONS.plus}</div>
            <div class="section-body stack-3">
              <div><label class="stat-label" style="display:block;">Project Name</label><input id="np-name" class="input" placeholder="e-lang-sandbox" /></div>
              <div><label class="stat-label" style="display:block;">Application Base URL</label><input id="np-url" class="input" placeholder="http://127.0.0.1:8082" /></div>
              <div><label class="stat-label" style="display:block;">Allowed Hosts</label><input id="np-allow" class="input" value="${caps.multi_user ? '' : 'localhost, 127.0.0.1'}" placeholder="${caps.multi_user ? 'Leave blank for any public HTTP/HTTPS' : 'localhost, 127.0.0.1'}" /></div>
              <div><label class="stat-label" style="display:block;">Denied Hosts (Safety Block)</label><input id="np-deny" class="input" value="" placeholder="Optional per-project deny hosts" /></div>
              <div><label class="stat-label" style="display:block;">Loading Spinner Selectors</label><input id="np-spin" class="input" value=".dataTables_processing, .spinner-border" /></div>
              <button id="np-submit" class="btn btn-primary btn-full" style="padding:9px;" ${caps.read_only ? 'disabled' : ''}>Create Project &amp; Starter Spec</button>
            </div>
          </div>

          <div class="stack-5">
            <div class="grid-3">
              <div class="card" style="padding:14px;"><p class="stat-label">Projects</p><p class="tabular" style="font-size:22px;font-weight:700;margin:4px 0 0;">${state.projects.length}</p></div>
              <div class="card" style="padding:14px;"><p class="stat-label">UI Cases</p><p class="tabular" style="font-size:22px;font-weight:700;margin:4px 0 0;">${uiCount}</p></div>
              <div class="card" style="padding:14px;"><p class="stat-label">API Cases</p><p class="tabular" style="font-size:22px;font-weight:700;margin:4px 0 0;">${apiCount}</p></div>
            </div>

            <div class="section-card">
              <div class="section-head"><h2 class="section-title">Project Inventory</h2><span class="tabular" style="font-size:11px;color:var(--text-muted);">${state.projects.length} total</span></div>
              <div class="section-body stack-2">
                ${state.projects.length === 0 ? `<div style="font-size:12.5px;color:var(--text-muted);">No projects yet in your workspace. Create your first project using the form on the left.</div>` : state.projects.map((proj) => {
                  const ipk = projKey(proj);
                  return `
                  <button type="button" class="list-row clickable ${pk && pk === ipk ? 'selected' : ''}" data-pick-proj="${esc(ipk)}" style="border:1px solid var(--border);border-radius:var(--radius-sm);">
                    <div class="list-row-main"><div class="list-row-title" style="font-weight:600;">${esc(proj.name)}</div><div class="font-mono" style="font-size:11px;color:var(--text-muted);">${esc(proj.base_url || 'No base_url')}</div></div>
                    <div style="display:flex;gap:6px;align-items:center;">
                      ${proj.my_role ? `<span class="badge badge-cyan">${esc(proj.my_role)}</span>` : ''}
                      <span class="badge">${esc((proj.safety && proj.safety.allowed_hosts ? proj.safety.allowed_hosts : []).join(', ') || 'any public host')}</span>
                    </div>
                  </button>
                `;
                }).join('')}
              </div>
            </div>

            ${p ? `
              <div class="section-card">
                <div class="section-head">
                  <h2 class="section-title">Configuration: ${esc(p.name)}</h2>
                  ${canEdit ? `<button id="proj-edit-yaml" class="btn btn-outline btn-xs">${ICONS.pencil} Edit project.yaml</button>` : `<span class="badge">Viewer Read-Only</span>`}
                </div>
                <div class="section-body stack-3">
                  <div class="grid-2">
                    <div style="padding:12px;border-radius:var(--radius-sm);background:var(--bg-subtle);border:1px solid var(--border);">
                      <p class="stat-label">Safety Guardrails</p>
                      <div style="font-size:12px;">Allowed: <code>${esc((p.safety && p.safety.allowed_hosts ? p.safety.allowed_hosts : []).join(', ') || 'any')}</code></div>
                      <div style="font-size:12px;margin-top:4px;color:var(--rose);">Denied: <code>${esc((p.safety && p.safety.deny_hosts ? p.safety.deny_hosts : []).join(', ') || 'none')}</code></div>
                    </div>
                    <div style="padding:12px;border-radius:var(--radius-sm);background:var(--bg-subtle);border:1px solid var(--border);">
                      <p class="stat-label">Post-Run Server Log Check</p>
                      <div style="font-size:12px;">Status: <strong>${p.log_check && p.log_check.enabled ? 'Enabled' : 'Disabled'}</strong></div>
                      ${p.log_check && p.log_check.path_template ? `<div class="font-mono" style="font-size:11px;color:var(--text-muted);margin-top:4px;word-break:break-all;">${esc(p.log_check.path_template)}</div>` : ''}
                    </div>
                  </div>
                  <div>
                    <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:8px;gap:8px;flex-wrap:wrap;">
                      <p class="stat-label" style="margin:0;">Auth Roles (Reusable Sessions)</p>
                      ${(canEdit && authEntries.length > 0) ? `<button class="btn btn-primary btn-xs" id="proj-auth-login-all">${ICONS.play} Login All (${authEntries.length})</button>` : ''}
                    </div>
                    ${authEntries.length === 0 ? '<p style="font-size:12px;color:var(--text-muted);">No auth_profiles defined in project.yaml.</p>' : `
                      <div class="stack-2">${authEntries.map(([k, prof]) => `
                        <div style="display:flex;justify-content:space-between;align-items:center;flex-wrap:wrap;gap:10px;padding:10px 12px;border-radius:var(--radius-sm);background:var(--bg-subtle);border:1px solid var(--border);">
                          <div style="min-width:180px;flex:1;">
                            <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;">
                              <span style="font-weight:600;">${ICONS.key} ${esc(k)}</span>
                              ${prof.session_ready
                                ? `<span class="badge badge-done">✓ Session Ready</span>`
                                : `<span class="badge badge-running">Not Logged In</span>`}
                              ${prof.session_ready && prof.session_updated_at ? `<span style="font-size:11px;color:var(--text-muted);">saved ${esc(timeAgo(prof.session_updated_at))}</span>` : ''}
                            </div>
                            <div class="font-mono" style="font-size:11px;color:var(--text-muted);margin-top:3px;">${esc(prof.storage_state || '')}${prof.check_url ? ` · default URL: ${esc(prof.check_url)}` : ''}</div>
                          </div>
                          ${canEdit ? `<button class="btn btn-primary btn-xs" data-auth-login="${esc(k)}">${ICONS.play} Login &amp; Save Session</button>` : ''}
                        </div>
                      `).join('')}</div>
                    `}
                  </div>
                </div>
              </div>
              <div id="proj-extras-root" class="stack-5"></div>
            ` : ''}
          </div>
        </div>
      </div>
    `;

    $('np-submit').onclick = async () => {
      try {
        const split = (s) => s.split(',').map((x) => x.trim()).filter(Boolean);
        const created = await api('/api/lite/projects', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            name: $('np-name').value.trim(),
            base_url: $('np-url').value.trim(),
            allowed_hosts: split($('np-allow').value),
            deny_hosts: split($('np-deny').value),
            loading_selectors: split($('np-spin').value),
          }),
        });
        showToast(`Project "${created.name}" created`, 'success');
        await loadProjects();
        await selectProject(projKey(created));
      } catch (e) {
        showToast(e.message, 'error');
      }
    };
    root.querySelectorAll('[data-pick-proj]').forEach((b) => { b.onclick = () => selectProject(b.dataset.pickProj); });
    if ($('proj-edit-yaml') && p) $('proj-edit-yaml').onclick = () => openSpecEditorDrawer(p.dir ? `${p.dir}/project.yaml` : 'project.yaml', 'project.yaml');
    if ($('proj-extras-root') && p && window.GoTestAdmin) {
      window.GoTestAdmin.renderProjectExtras($('proj-extras-root'), buildFlowContext(), p);
    }
    if ($('proj-auth-login-all') && p) {
      const btnAll = $('proj-auth-login-all');
      btnAll.onclick = async () => {
        btnAll.disabled = true;
        btnAll.textContent = 'Logging in all...';
        try {
          const resp = await api('/api/lite/auth/login', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ project: pk, all: true, headed: false }),
          });
          if (resp && resp.failed > 0 && resp.results) {
            const failedNames = Object.entries(resp.results)
              .filter(([, r]) => !r.ok)
              .map(([name]) => name);
            showToast(`Login All: ${resp.total - resp.failed}/${resp.total} OK. Failed: ${failedNames.join(', ')}`, 'error');
          } else {
            showToast(`All ${resp.total || authEntries.length} auth sessions saved`, 'success');
          }
          await loadProjects();
        } catch (err) {
          showToast(err.message, 'error');
        } finally {
          btnAll.disabled = false;
          btnAll.innerHTML = `${ICONS.play} Login All (${authEntries.length})`;
        }
      };
    }
    root.querySelectorAll('[data-auth-login]').forEach((b) => {
      b.onclick = async () => {
        b.disabled = true;
        b.textContent = 'Logging in...';
        try {
          await api('/api/lite/auth/login', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ project: pk, profile: b.dataset.authLogin, headed: true }),
          });
          showToast(`Session saved for "${b.dataset.authLogin}"`, 'success');
          await loadProjects();
        } catch (err) {
          showToast(err.message, 'error');
        } finally {
          b.disabled = false;
          b.innerHTML = `${ICONS.play} Login &amp; Save Session`;
        }
      };
    });
  }

  function slugifyRecID(txt) {
    const s = String(txt || '').toLowerCase().replace(/[^a-z0-9]+/g, '_').replace(/^_+|_+$/g, '');
    return s || 'recorded_uat_flow';
  }

  function resolveRoleRecURL(proj, roleName) {
    const base = String((proj && proj.base_url) || '').replace(/\/+$/, '');
    const prof = (proj && proj.auth_profiles && roleName) ? proj.auth_profiles[roleName] : null;
    if (prof && prof.check_url) {
      if (/^https?:\/\//i.test(prof.check_url)) return prof.check_url;
      return base ? `${base}/${String(prof.check_url).replace(/^\/+/, '')}` : prof.check_url;
    }
    return (proj && proj.base_url) || 'http://127.0.0.1:8080';
  }

  // --- View 6: Record New Flow ---
  function renderRecorder(root) {
    const caps = (state.auth && state.auth.capabilities) || {};
    if (caps.recorder_enabled === false) {
      root.innerHTML = `
        <div class="stack-5 reveal">
          <div class="page-header">
            <div>
              <h1 class="page-title">Browser Recorder Disabled</h1>
              <p class="page-sub">Interactive Chrome recording is disabled on this headless server (<code>GOTEST_DISABLE_RECORDER=true</code>)</p>
            </div>
          </div>
          <div class="section-card">
            <div class="section-body stack-3">
              <div style="font-weight:600;color:var(--text-primary);">${ICONS.lock} Recommended Workflow</div>
              <p style="margin:0;color:var(--text-secondary);">Record user flows on your local workstation using <code>gotest-agent ui</code> or <code>gotest-agent record</code>, review/commit the generated YAML case spec, then execute it deterministically headless from this dashboard or CLI.</p>
            </div>
          </div>
        </div>
      `;
      return;
    }
    const proj = state.currentProject || {};
    const authEntries = proj.auth_profiles ? Object.entries(proj.auth_profiles) : [];
    const activeRole = state.recAuthProfile || '';
    const defURL = state.recURL || resolveRoleRecURL(proj, activeRole);
    const defName = state.recCaseName || 'Recorded UAT Flow';
    const defID = slugifyRecID(defName);
    const defMod = state.recModule || 'uat';
    const recording = !!state.recSessionId;

    root.innerHTML = `
      <div class="stack-5 reveal">
        <div class="page-header">
          <div>
            <h1 class="page-title">Record New Flow</h1>
            <p class="page-sub">Choose an authenticated role session, record natural actions in Chrome, and refine the flowchart in Flow Builder</p>
          </div>
        </div>

        <div class="grid-2">
          <div class="section-card">
            <div class="section-head"><h2 class="section-title">Chrome Recording Setup</h2></div>
            <div class="section-body stack-3">
              <div><label class="stat-label" style="display:block;" for="rec-name">Flow Title</label><input id="rec-name" class="input" value="${esc(defName)}" placeholder="e.g. Create Procurement Package as PPK" ${recording ? 'disabled' : ''} /></div>
              <div>
                <label class="stat-label" style="display:block;" for="rec-auth-profile">Initial Login Role (Auth Session)</label>
                <select id="rec-auth-profile" class="input" ${recording ? 'disabled' : ''}>
                  <option value="">Public (No Login)</option>
                  ${authEntries.map(([k, prof]) => `<option value="${esc(k)}" ${activeRole === k ? 'selected' : ''}>${esc(k)} ${prof.session_ready ? '(✓ Session Ready)' : '(Not Logged In)'}</option>`).join('')}
                </select>
                <div style="font-size:11px;color:var(--text-muted);margin-top:4px;">When selecting a ready role session, Chrome opens already signed in without hitting login walls.</div>
              </div>
              <div><label class="stat-label" style="display:block;" for="rec-url">Start URL</label><input id="rec-url" class="input" value="${esc(defURL)}" ${recording ? 'disabled' : ''} /></div>
              <div><label class="stat-label" style="display:block;" for="rec-mod">Module / Feature</label><input id="rec-mod" class="input" value="${esc(defMod)}" ${recording ? 'disabled' : ''} /></div>
              <div style="padding:10px 12px;border-radius:var(--radius-sm);border:1px solid var(--border);background:var(--bg-subtle);">
                <label class="switch-label" style="justify-content:space-between;width:100%;">
                  <span style="display:flex;align-items:center;gap:8px;font-weight:600;color:var(--text-primary);">${ICONS.key} Record &amp; auto-vault password (.env.local)</span>
                  <span>
                    <input type="checkbox" class="switch-input" id="rec-record-passwords" ${state.recRecordPasswords ? 'checked' : ''} ${recording ? 'disabled' : ''} />
                    <span class="switch"></span>
                  </span>
                </label>
                <div id="rec-pass-warn" class="${state.recRecordPasswords ? '' : 'hidden'}" style="margin-top:8px;padding:7px 9px;border-radius:6px;background:rgba(245,158,11,0.12);border:1px solid rgba(245,158,11,0.35);color:var(--amber);font-size:11px;line-height:1.45;">
                  ${ICONS.alert} Password otomatis disimpan ke <code>.env.local</code> (gitignored) dan YAML hanya menulis placeholder <code>\${REC_PASS_...}</code> sehingga tetap aman di-commit &amp; siap di-run ulang 1 klik.
                </div>
                <div style="margin-top:6px;font-size:11px;color:var(--text-muted);line-height:1.45;">
                  Di dalam Chrome tersedia toolbar melayang &amp; shortcut: <code>Alt+Click</code> (Assert Text), <code>Alt+V</code> (Visible), <code>Alt+U</code> (URL), <code>Alt+S</code> (Screenshot).
                </div>
              </div>
              <details class="flow-details">
                <summary>Advanced YAML File &amp; Case ID</summary>
                <div class="flow-details-body stack-2">
                  <div><label class="stat-label" style="display:block;" for="rec-id">Case ID (unique)</label><input id="rec-id" class="input font-mono" value="${esc(defID)}" ${recording ? 'disabled' : ''} /></div>
                  <div><label class="stat-label" style="display:block;" for="rec-out">YAML Filename (inside cases/)</label><input id="rec-out" class="input font-mono" value="${esc(defID)}.yaml" ${recording ? 'disabled' : ''} /></div>
                </div>
              </details>
              ${!recording ? `
                <button id="rec-start" class="btn btn-primary btn-full" style="padding:9px;">${ICONS.video} Start Chrome Recording</button>
              ` : `
                <button id="rec-stop" class="btn btn-danger btn-full" style="padding:9px;">■ Finish &amp; Open in Flow Builder</button>
              `}
            </div>
          </div>

          <div class="section-card">
            <div class="section-head"><h2 class="section-title">Live Captured Steps</h2><span class="badge ${recording ? 'badge-running' : ''} tabular">${state.recSteps.length} steps</span></div>
            <div class="section-body">
              ${state.recSteps.length === 0 ? `
                <div class="empty-state" style="padding:28px 10px;">
                  <div class="empty-icon">${ICONS.video}</div>
                  <div style="font-size:12px;color:var(--text-muted);">${recording ? 'Chrome is open — interact with your app...' : 'Clicks, inputs, and dropdown selections appear here in real time.'}</div>
                </div>
              ` : `
                <div class="stack-2">${state.recSteps.map((s, idx) => `
                  <div style="padding:8px 10px;border-radius:var(--radius-sm);border:1px solid var(--border);background:var(--bg-subtle);font-size:12px;">
                    <span class="font-mono tabular" style="color:var(--text-muted);">#${idx + 1}</span>
                    <strong style="margin:0 6px;">${esc(s.name || s.action)}</strong>
                    <span class="font-mono" style="font-size:11px;color:var(--text-muted);">${esc(s.selector || s.url || '')}</span>
                  </div>
                `).join('')}</div>
              `}
            </div>
          </div>
        </div>
      </div>
    `;

    if ($('rec-name')) {
      $('rec-name').oninput = (e) => {
        state.recCaseName = e.target.value;
        const slug = slugifyRecID(e.target.value);
        if ($('rec-id') && !$('rec-id').dataset.touched) $('rec-id').value = slug;
        if ($('rec-out') && !$('rec-out').dataset.touched) $('rec-out').value = `${slug}.yaml`;
      };
    }
    if ($('rec-id')) $('rec-id').oninput = () => { $('rec-id').dataset.touched = '1'; };
    if ($('rec-out')) $('rec-out').oninput = () => { $('rec-out').dataset.touched = '1'; };
    if ($('rec-url')) $('rec-url').oninput = (e) => { state.recURL = e.target.value; };
    if ($('rec-mod')) $('rec-mod').oninput = (e) => { state.recModule = e.target.value; };
    if ($('rec-record-passwords')) {
      $('rec-record-passwords').onchange = (e) => {
        state.recRecordPasswords = !!e.target.checked;
        if ($('rec-pass-warn')) $('rec-pass-warn').classList.toggle('hidden', !state.recRecordPasswords);
      };
    }
    if ($('rec-auth-profile')) {
      $('rec-auth-profile').onchange = (e) => {
        state.recAuthProfile = e.target.value;
        const nextURL = resolveRoleRecURL(state.currentProject || {}, e.target.value);
        state.recURL = nextURL;
        if ($('rec-url')) $('rec-url').value = nextURL;
      };
    }

    if ($('rec-start')) {
      $('rec-start').onclick = async () => {
        if (!state.currentProject) { showToast('Select a project first', 'error'); return; }
        const caseName = $('rec-name').value.trim() || 'Recorded UAT Flow';
        const caseID = ($('rec-id') && $('rec-id').value.trim()) || slugifyRecID(caseName);
        const outFile = ($('rec-out') && $('rec-out').value.trim()) || `${caseID}.yaml`;
        const authProf = $('rec-auth-profile') ? $('rec-auth-profile').value : '';
        state.recCaseName = caseName;
        state.recAuthProfile = authProf;
        state.recURL = $('rec-url').value.trim();
        state.recModule = $('rec-mod').value.trim();
        try {
          const res = await api('/api/lite/record/start', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
              project: projKey(state.currentProject),
              url: state.recURL,
              case_id: caseID,
              case_name: caseName,
              auth_profile: authProf,
              module: state.recModule,
              out_file: outFile,
              record_passwords: !!state.recRecordPasswords,
            }),
          });
          state.recSessionId = res.session_id;
          state.recStopping = false;
          state.recSteps = [];
          clearInterval(state.recPollTimer);
          const finishRecording = async () => {
            if (!state.recSessionId || state.recStopping) return;
            state.recStopping = true;
            clearInterval(state.recPollTimer);
            const sid = state.recSessionId;
            try {
              const stopRes = await api('/api/lite/record/stop', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ session_id: sid }),
              });
              state.recSessionId = '';
              state.recStopping = false;
              const vaultNote = (stopRes.vaulted_keys && stopRes.vaulted_keys.length)
                ? ` (${stopRes.vaulted_keys.length} secret vaulted to .env.local)`
                : '';
              showToast(`Saved ${stopRes.steps} steps to ${stopRes.path}${vaultNote}`, 'success');
              if (state.currentProject) await selectProject(projKey(state.currentProject));
              navigate(stopRes.case_id ? `#/flow/${encodeURIComponent(stopRes.case_id)}` : '#/tests');
            } catch (e) {
              state.recStopping = false;
              showToast(e.message, 'error');
            }
          };
          state.recPollTimer = setInterval(async () => {
            if (!state.recSessionId || state.recStopping) return;
            const st = await api(`/api/lite/record/status/${encodeURIComponent(state.recSessionId)}`).catch(() => null);
            if (!st) return;
            if (st.steps) {
              state.recSteps = st.steps;
            }
            if (st.active === false) {
              await finishRecording();
              return;
            }
            if (state.route === 'recorder') renderRecorder($('view-root'));
          }, 900);
          renderRecorder(root);
        } catch (e) {
          showToast(e.message, 'error');
        }
      };
    }

    if ($('rec-stop')) {
      $('rec-stop').onclick = async () => {
        if (!state.recSessionId || state.recStopping) return;
        state.recStopping = true;
        clearInterval(state.recPollTimer);
        try {
          const res = await api('/api/lite/record/stop', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ session_id: state.recSessionId }),
          });
          state.recSessionId = '';
          state.recStopping = false;
          const vaultNote = (res.vaulted_keys && res.vaulted_keys.length)
            ? ` (${res.vaulted_keys.length} secret vaulted to .env.local)`
            : '';
          showToast(`Saved ${res.steps} steps to ${res.path}${vaultNote}`, 'success');
          if (state.currentProject) await selectProject(projKey(state.currentProject));
          navigate(res.case_id ? `#/flow/${encodeURIComponent(res.case_id)}` : '#/tests');
        } catch (e) {
          state.recStopping = false;
          showToast(e.message, 'error');
        }
      };
    }
  }

  // --- View 7: System Status ---
  function renderDoctor(root) {
    const d = state.doctor || {};
    root.innerHTML = `
      <div class="stack-5 reveal">
        <div class="page-header">
          <div>
            <h1 class="page-title">System Status</h1>
            <p class="page-sub">Local Google Chrome &amp; Playwright diagnostics (zero Docker, zero extra browser downloads)</p>
          </div>
          <button id="doc-recheck" class="btn btn-primary">${ICONS.rotate} Re-check Diagnostics</button>
        </div>

        <div class="grid-3">
          <div class="card"><p class="stat-label">Playwright Driver</p><p style="font-size:20px;font-weight:700;margin:6px 0 0;color:${d.driver_ready ? 'var(--emerald)' : 'var(--rose)'};">${d.driver_ready ? 'READY' : 'MISSING'}</p></div>
          <div class="card"><p class="stat-label">Local Chrome Check</p><p style="font-size:20px;font-weight:700;margin:6px 0 0;color:${d.browser_smoke_ok ? 'var(--emerald)' : 'var(--rose)'};">${d.browser_smoke_ok ? 'OK' : 'FAILED'}</p></div>
          <div class="card"><p class="stat-label">Platform</p><p class="font-mono" style="font-size:18px;font-weight:700;margin:6px 0 0;">${esc(d.os_arch || '-')}</p></div>
        </div>

        <div class="section-card">
          <div class="section-head"><h2 class="section-title">Komponen Terdeteksi</h2></div>
          <div class="section-body stack-3">
            <div><p class="stat-label">Go Runtime</p><code>${esc(d.go_version || '-')}</code></div>
            <div><p class="stat-label">Node.js</p><code>${esc(d.node_path || '-')} (${esc(d.node_version || '-')})</code></div>
            <div><p class="stat-label">Playwright Core</p><code>${esc(d.playwright_core || '-')} (v${esc(d.playwright_version || '-')})</code></div>
            <div><p class="stat-label">Google Chrome</p><code>${esc(d.chrome_path || d.chrome_channel || '-')} — ${esc(d.chrome_version || '')}</code></div>
            ${d.driver_error ? `<div class="alert-card danger">${esc(d.driver_error)}</div>` : ''}
            ${d.browser_error ? `<div class="alert-card danger">${esc(d.browser_error)}</div>` : ''}
          </div>
        </div>
      </div>
    `;
    $('doc-recheck').onclick = () => loadDoctor();
  }

  function initAuthEvents() {
    document.querySelectorAll('#auth-tabs .auth-tab').forEach((btn) => {
      btn.onclick = () => setAuthMode(btn.dataset.authMode);
    });
    const form = $('auth-form');
    if (form) {
      form.onsubmit = async (e) => {
        e.preventDefault();
        const submitBtn = $('auth-submit');
        if (submitBtn) submitBtn.disabled = true;
        if ($('auth-error')) $('auth-error').style.display = 'none';
        try {
          const body = state.authMode === 'apikey'
            ? { api_key: ($('auth-apikey') ? $('auth-apikey').value : '').trim() }
            : { email: ($('auth-email') ? $('auth-email').value : '').trim(), password: $('auth-password') ? $('auth-password').value : '' };
          await api('/api/lite/session/login', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(body),
          });
          if ($('auth-password')) $('auth-password').value = '';
          if ($('auth-apikey')) $('auth-apikey').value = '';
          await bootstrap();
        } catch (err) {
          if ($('auth-error')) {
            $('auth-error').textContent = err.message || 'Sign in failed';
            $('auth-error').style.display = 'block';
          }
        } finally {
          if (submitBtn) submitBtn.disabled = false;
        }
      };
    }
    const fpwForm = $('fpw-form');
    if (fpwForm) {
      fpwForm.onsubmit = async (e) => {
        e.preventDefault();
        const cur = $('fpw-current') ? $('fpw-current').value : '';
        const np = $('fpw-new') ? $('fpw-new').value : '';
        const cp = $('fpw-confirm') ? $('fpw-confirm').value : '';
        const errEl = $('fpw-error');
        const setErr = (msg) => {
          if (!errEl) return;
          errEl.textContent = msg;
          errEl.style.display = msg ? 'block' : 'none';
        };
        if (np.length < 8) {
          setErr('New password must be at least 8 characters');
          return;
        }
        if (np !== cp) {
          setErr('New password confirmation does not match');
          return;
        }
        setErr('');
        const submitBtn = $('fpw-submit');
        if (submitBtn) submitBtn.disabled = true;
        try {
          await api('/api/lite/account/password', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ current_password: cur, new_password: np }),
          });
          if ($('fpw-current')) $('fpw-current').value = '';
          if ($('fpw-new')) $('fpw-new').value = '';
          if ($('fpw-confirm')) $('fpw-confirm').value = '';
          hideForcePasswordGate();
          await bootstrap();
        } catch (err) {
          setErr(err.message || 'Password update failed');
        } finally {
          if (submitBtn) submitBtn.disabled = false;
        }
      };
    }

    const doSignOut = async () => {
      if (state.globalES) { state.globalES.close(); state.globalES = null; }
      if (state.runES) { state.runES.close(); state.runES = null; }
      state.projects = [];
      state.currentProject = null;
      state.cases = [];
      state.suites = [];
      state.runs = [];
      state.booted = false;
      try {
        if (window.location.hash && window.location.hash !== '#/overview') {
          window.location.hash = '#/overview';
        }
      } catch (_) {}
      try {
        await api('/api/lite/session/logout', { method: 'POST' });
      } catch (_) {}
      await bootstrap();
    };

    const logoutBtn = $('btn-logout');
    if (logoutBtn) logoutBtn.onclick = doSignOut;
    if ($('fpw-logout')) $('fpw-logout').onclick = doSignOut;
  }

  async function bootstrap() {
    try {
      const sess = await api('/api/lite/session');
      if (sess && typeof sess === 'object') {
        state.auth = sess;
      }
    } catch (_) {
      state.auth = {
        auth_enabled: false,
        authenticated: true,
        user: null,
        capabilities: { recorder_enabled: true, read_only: false, force_headless: false, video_enabled: true, email_login: false, api_key_login: false },
      };
    }

    if (state.auth.auth_enabled && !state.auth.authenticated) {
      showAuthGate('');
      return;
    }

    if (state.auth.auth_enabled && state.auth.authenticated && state.auth.user && state.auth.user.must_change_password) {
      showForcePasswordGate('');
      return;
    }

    hideAuthGate();
    applyCapabilities();
    if (!state.booted) {
      state.booted = true;
      parseHash();
      connectGlobalSSE();
      loadDoctor();
      await loadProjects();
    }
  }

  // --- Boot ---
  function initEvents() {
    window.addEventListener('hashchange', () => { parseHash(); render(); });
    $('global-project-select').onchange = (e) => selectProject(e.target.value);
    $('btn-sidebar-cta').onclick = () => {
      if (window.GoTestFlow && window.GoTestFlow.openCreateModal) window.GoTestFlow.openCreateModal();
      navigate('#/flow');
    };
    $('btn-cmdk').onclick = openCmdK;
    $('cmdk-backdrop').onclick = (e) => { if (e.target === $('cmdk-backdrop')) closeCmdK(); };
    $('cmdk-input').oninput = (e) => { state.cmdkQuery = e.target.value; state.cmdkIdx = 0; renderCmdK(); };
    $('cmdk-input').onkeydown = (e) => {
      const items = buildCmdKItems();
      if (e.key === 'ArrowDown') { e.preventDefault(); state.cmdkIdx = Math.min(items.length - 1, state.cmdkIdx + 1); renderCmdK(); }
      else if (e.key === 'ArrowUp') { e.preventDefault(); state.cmdkIdx = Math.max(0, state.cmdkIdx - 1); renderCmdK(); }
      else if (e.key === 'Enter' && items[state.cmdkIdx]) { e.preventDefault(); closeCmdK(); items[state.cmdkIdx].act(); }
      else if (e.key === 'Escape') { closeCmdK(); }
    };
    $('drawer-backdrop').onclick = closeDrawer;
    $('lightbox').onclick = () => { $('lightbox').style.display = 'none'; };
    document.addEventListener('keydown', (e) => {
      if (state.auth && state.auth.auth_enabled && !state.auth.authenticated) {
        return;
      }
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        state.cmdkOpen ? closeCmdK() : openCmdK();
      }
      if (e.key === 'Escape') {
        closeCmdK();
        closeDrawer();
        if (window.GoTestFlow && window.GoTestFlow.closeModal) window.GoTestFlow.closeModal();
        if (window.GoTestSuites && window.GoTestSuites.closeModal) window.GoTestSuites.closeModal();
        $('lightbox').style.display = 'none';
      }
    });
  }

  initTheme();
  initAuthEvents();
  initEvents();
  bootstrap();
})();
