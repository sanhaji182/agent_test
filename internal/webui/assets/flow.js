(() => {
  'use strict';

  const ACTION_META = {
    goto: { label: 'Open Page', cat: 'nav', desc: 'Navigate browser to a target URL', fields: ['url', 'capture'] },
    switch_auth: { label: 'Switch Role', cat: 'role', desc: 'Switch authenticated browser session to another role', fields: ['profile'] },
    wait_for_url: { label: 'Wait for URL', cat: 'nav', desc: 'Wait until the current page URL matches the target', fields: ['url', 'timeout'] },
    reload: { label: 'Reload Page', cat: 'nav', desc: 'Refresh the active browser tab', fields: ['capture'] },
    back: { label: 'Go Back', cat: 'nav', desc: 'Navigate back to the previous page', fields: ['capture'] },

    click: { label: 'Click Element', cat: 'interact', desc: 'Click a button, link, tab, or menu item', fields: ['target', 'capture'] },
    click_if_visible: { label: 'Click If Visible', cat: 'interact', desc: 'Click only if element appears; otherwise continue', fields: ['target', 'timeout', 'capture'] },
    dblclick: { label: 'Double Click', cat: 'interact', desc: 'Double-click on a target element', fields: ['target', 'capture'] },
    fill: { label: 'Fill Input', cat: 'interact', desc: 'Enter text into an input box or textarea', fields: ['target', 'value', 'capture'] },
    type: { label: 'Type Slowly', cat: 'interact', desc: 'Type keystrokes one character at a time', fields: ['target', 'value', 'capture'] },
    select: { label: 'Select Option', cat: 'interact', desc: 'Choose an option from a <select> dropdown', fields: ['target', 'select_opt', 'capture'] },
    check: { label: 'Check Box', cat: 'interact', desc: 'Enable a checkbox or radio button', fields: ['target', 'capture'] },
    uncheck: { label: 'Uncheck Box', cat: 'interact', desc: 'Clear a checkbox selection', fields: ['target', 'capture'] },
    press: { label: 'Press Key', cat: 'interact', desc: 'Press a keyboard key like Enter, Tab, or Escape', fields: ['key', 'target'] },
    upload: { label: 'Upload File', cat: 'interact', desc: 'Attach a file to a file upload input', fields: ['target', 'files', 'capture'] },
    hover: { label: 'Hover Element', cat: 'interact', desc: 'Move mouse pointer over an element', fields: ['target'] },
    scroll: { label: 'Scroll Page', cat: 'interact', desc: 'Scroll vertically up or down on the page', fields: ['y'] },
    wait_for_selector: { label: 'Wait for Element', cat: 'interact', desc: 'Wait until a selector reaches the expected state', fields: ['target', 'state', 'timeout'] },
    wait: { label: 'Wait Duration', cat: 'interact', desc: 'Pause execution for a fixed time (ms)', fields: ['ms'] },

    assert_visible: { label: 'Assert Visible', cat: 'assert', desc: 'Verify a button or section is visible on screen', fields: ['target', 'timeout', 'capture'] },
    assert_hidden: { label: 'Assert Hidden', cat: 'assert', desc: 'Verify an element (modal/spinner) is hidden', fields: ['target', 'timeout'] },
    assert_text: { label: 'Assert Text', cat: 'assert', desc: 'Verify page or container includes expected text', fields: ['target', 'contains', 'not_contains', 'capture'] },
    assert_url: { label: 'Assert URL', cat: 'assert', desc: 'Verify the current browser URL matches expectations', fields: ['contains', 'regex'] },
    assert_count: { label: 'Assert Count', cat: 'assert', desc: 'Verify row or item count matches min/max bounds', fields: ['target', 'count', 'min_count', 'max_count'] },
    assert_no_dom_errors: { label: 'Check Clean Page', cat: 'assert', desc: 'Verifies the page is clean with no server or application crash messages', fields: ['capture'] },
    screenshot: { label: 'Take Screenshot', cat: 'assert', desc: 'Capture an evidence screenshot at this step', fields: ['capture'] },
    expect_dialog: { label: 'Handle Browser Dialog', cat: 'assert', desc: 'Accept or dismiss the next JS alert/confirm dialog', fields: ['dialog'] },
  };

  const PICKER_GROUPS = [
    {
      title: 'Navigation & Auth Roles',
      actions: ['goto', 'switch_auth', 'wait_for_url', 'reload', 'back'],
    },
    {
      title: 'User Interactions',
      actions: ['click', 'fill', 'select', 'click_if_visible', 'check', 'uncheck', 'press', 'wait_for_selector', 'wait', 'upload', 'hover', 'scroll', 'type', 'dblclick'],
    },
    {
      title: 'Assertions & Evidence',
      actions: ['assert_text', 'assert_visible', 'assert_hidden', 'assert_url', 'assert_count', 'assert_no_dom_errors', 'screenshot', 'expect_dialog'],
    },
  ];

  const CATEGORY_NAMES = {
    nav: 'Navigation',
    role: 'Auth Role',
    interact: 'Action',
    assert: 'Assertion',
    api: 'API Request',
  };

  const flowState = {
    caseId: '',
    snapshot: '',
    draft: null,
    dirty: false,
    selected: 'start', // 'start' | 'end' | number
    dragIdx: null,
    modal: null, // null | 'picker' | 'create' | 'delete'
    insertIdx: 0,
    recActive: false,
    recStopping: false,
    recSessionId: '',
    recInsertIdx: 0,
    recSteps: [],
    recPollTimer: null,
    searchCase: '',
    pendingCreateOpen: false,
  };

  const FLOW_ICONS = {
    grip: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><circle cx="9" cy="6" r="1"/><circle cx="9" cy="12" r="1"/><circle cx="9" cy="18" r="1"/><circle cx="15" cy="6" r="1"/><circle cx="15" cy="12" r="1"/><circle cx="15" cy="18" r="1"/></svg>`,
    up: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="m18 15-6-6-6 6"/></svg>`,
    down: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg>`,
    copy: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect width="14" height="14" x="8" y="8" rx="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/></svg>`,
    trash: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18"/><path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6"/><path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2"/></svg>`,
    user: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><path d="M22 21v-2a4 4 0 0 0-3-3.87"/><path d="M16 3.13a4 4 0 0 1 0 7.75"/></svg>`,
  };

  function clone(obj) {
    return obj ? JSON.parse(JSON.stringify(obj)) : null;
  }

  function actionInfo(action) {
    const k = String(action || '').toLowerCase();
    return ACTION_META[k] || {
      label: k || 'Custom Step',
      cat: 'interact',
      desc: 'Custom Playwright action',
      fields: ['url', 'target', 'value', 'contains', 'capture'],
    };
  }

  function maskVars(v) {
    const s = String(v == null ? '' : v);
    if (/^\$\{.+\}$/.test(s.trim())) return '(masked variable)';
    return s;
  }

  function parseSelectorMode(sel) {
    const s = String(sel || '').trim();
    const m = /^text=(.+)$/i.exec(s);
    if (m) {
      let inner = m[1].trim();
      if ((inner.startsWith('"') && inner.endsWith('"')) || (inner.startsWith("'") && inner.endsWith("'"))) {
        inner = inner.slice(1, -1);
      }
      return { mode: 'text', value: inner };
    }
    return { mode: 'css', value: s };
  }

  function encodeSelectorMode(mode, raw) {
    const v = String(raw || '').trim();
    if (!v) return '';
    if (mode === 'text') {
      if (/^text=/i.test(v)) return v;
      return `text=${v}`;
    }
    return v;
  }

  function summarizeStep(step) {
    if (!step) return '';
    const act = String(step.action || '').toLowerCase();
    const parsed = parseSelectorMode(step.selector);
    const tgt = parsed.mode === 'text' ? `"${parsed.value}"` : (parsed.value || '');
    switch (act) {
      case 'goto': return `URL: ${step.url || '/'}`;
      case 'switch_auth': return `Switch to role: ${step.profile || '(unset)'}`;
      case 'wait_for_url': return `Wait until URL matches: ${step.url || '-'}`;
      case 'click':
      case 'click_if_visible':
      case 'dblclick':
      case 'hover':
        return tgt ? `Target: ${tgt}` : 'Target not set';
      case 'fill':
      case 'type':
        return `Fill ${tgt || 'field'} → ${step.value ? `"${maskVars(step.value)}"` : '(empty)'}`;
      case 'select':
        return `Select "${step.label || step.value || '-'}" in ${tgt || 'dropdown'}`;
      case 'check':
      case 'uncheck':
        return `Checkbox target: ${tgt || '-'}`;
      case 'press':
        return `Key ${step.key || 'Enter'}${tgt ? ` on ${tgt}` : ''}`;
      case 'upload':
        return `Files: ${(step.files || []).join(', ') || '(unset)'}`;
      case 'scroll':
        return `Scroll vertically ${step.y || 300}px`;
      case 'wait_for_selector':
        return `Wait for ${tgt || 'element'} (${step.state || 'visible'})`;
      case 'wait':
        return `Wait ${step.ms || 1000} ms`;
      case 'assert_visible':
      case 'assert_hidden':
        return `Target: ${tgt || '-'}`;
      case 'assert_text': {
        const parts = [];
        if (step.contains) parts.push(`contains "${step.contains}"`);
        if (step.not_contains) parts.push(`excludes "${step.not_contains}"`);
        return parts.join(' • ') || (tgt ? `Scope: ${tgt}` : 'Verify text');
      }
      case 'assert_url':
        return step.contains ? `URL must contain "${step.contains}"` : (step.regex ? `URL regex: ${step.regex}` : 'Verify URL');
      case 'assert_count': {
        if (step.count != null) return `${tgt || 'Element'}: exact ${step.count}`;
        if (step.min_count != null || step.max_count != null) return `${tgt || 'Element'}: min ${step.min_count ?? 0}, max ${step.max_count ?? '∞'}`;
        return `Count ${tgt || 'elements'}`;
      }
      case 'expect_dialog': {
        const d = step.expect_dialog || {};
        return `${d.action === 'dismiss' ? 'Dismiss (Cancel)' : 'Accept (OK)'}${d.message_contains ? ` if message contains "${d.message_contains}"` : ''}`;
      }
      case 'screenshot':
        return 'Capture visual evidence at this step';
      case 'assert_no_dom_errors':
        return 'Scan page for server or application crash messages';
      default:
        return [step.url, step.selector, step.value, step.contains].filter(Boolean).join(' • ') || act;
    }
  }

  function summarizeRequest(req) {
    if (!req) return '';
    const st = req.assert && req.assert.status != null ? `HTTP ${req.assert.status}` : '';
    const jsonCount = (req.assert && Array.isArray(req.assert.json)) ? req.assert.json.length : 0;
    return [req.url || '/', st, jsonCount ? `${jsonCount} JSON checks` : ''].filter(Boolean).join(' • ');
  }

  function defaultStepForAction(action) {
    const info = actionInfo(action);
    const s = { name: info.label, action };
    if (action === 'goto') s.url = '/';
    if (action === 'goto' || action === 'screenshot') s.capture = true;
    if (action === 'click' || action === 'assert_visible') s.selector = 'text=';
    if (action === 'fill') { s.selector = ''; s.value = ''; }
    if (action === 'assert_text') { s.selector = 'body'; s.contains = ''; }
    if (action === 'wait') s.ms = 1000;
    if (action === 'wait_for_selector') { s.selector = ''; s.state = 'visible'; }
    if (action === 'scroll') s.y = 400;
    if (action === 'press') s.key = 'Enter';
    if (action === 'expect_dialog') s.expect_dialog = { action: 'accept' };
    return s;
  }

  function defaultRequestForMethod(method) {
    return {
      name: `${method} Endpoint`,
      method: method || 'GET',
      url: '/',
      assert: { status: 200 },
    };
  }

  function loadCaseIntoDraft(cases, requestedId) {
    if (!cases || cases.length === 0) {
      flowState.caseId = '';
      flowState.draft = null;
      flowState.snapshot = '';
      flowState.dirty = false;
      flowState.selected = 'start';
      return;
    }
    let target = cases.find((c) => c.id === requestedId) || cases.find((c) => c.id === flowState.caseId) || cases[0];
    if (!flowState.dirty || target.id !== flowState.caseId) {
      flowState.caseId = target.id;
      flowState.draft = clone(target);
      if (!flowState.draft.type) {
        flowState.draft.type = (flowState.draft.requests && flowState.draft.requests.length && !(flowState.draft.steps || []).length) ? 'api' : 'ui';
      }
      if (flowState.draft.type === 'ui' && !Array.isArray(flowState.draft.steps)) flowState.draft.steps = [];
      if (flowState.draft.type === 'api' && !Array.isArray(flowState.draft.requests)) flowState.draft.requests = [];
      flowState.snapshot = JSON.stringify(flowState.draft);
      flowState.dirty = false;
      const itemLen = flowState.draft.type === 'api' ? flowState.draft.requests.length : flowState.draft.steps.length;
      flowState.selected = itemLen > 0 ? 0 : 'start';
    }
  }

  function markDirty(root, ctx) {
    if (!flowState.draft) return;
    flowState.dirty = JSON.stringify(flowState.draft) !== flowState.snapshot;
    updateTopbarStatus(root, ctx);
  }

  function stopRecordPolling() {
    if (flowState.recPollTimer) {
      clearInterval(flowState.recPollTimer);
      flowState.recPollTimer = null;
    }
  }

  function closeModal() {
    flowState.modal = null;
    const mh = document.getElementById('flow-modal-host');
    if (mh) mh.innerHTML = '';
  }

  function cleanup() {
    stopRecordPolling();
    closeModal();
  }

  function openCreateModal() {
    flowState.pendingCreateOpen = true;
  }

  function slugifyID(text) {
    const clean = String(text || '').toLowerCase().replace(/[^a-z0-9]+/g, '_').replace(/^_+|_+$/g, '');
    return clean || `flow_${Date.now().toString().slice(-4)}`;
  }

  function resolveRoleDefaultURL(proj, roleName) {
    const base = String((proj && proj.base_url) || '').replace(/\/+$/, '');
    const prof = (proj && proj.auth_profiles && roleName) ? proj.auth_profiles[roleName] : null;
    if (prof && prof.check_url) {
      if (/^https?:\/\//i.test(prof.check_url)) return prof.check_url;
      if (base) return base + '/' + String(prof.check_url).replace(/^\/+/, '');
      return prof.check_url;
    }
    return base || '';
  }

  function resolveRecordContextBeforeIndex(ctx, draft, insertIdx) {
    const proj = ctx.state.currentProject || {};
    const base = String(proj.base_url || '').replace(/\/+$/, '');
    let role = draft.auth_profile || '';
    let lastGoto = '';
    let switchedAfterGoto = false;
    const steps = draft.steps || [];
    const limit = Math.min(insertIdx, steps.length);
    for (let i = 0; i < limit; i++) {
      const s = steps[i];
      if (!s) continue;
      if (s.action === 'switch_auth' && s.profile) {
        role = s.profile;
        switchedAfterGoto = true;
      } else if (s.action === 'goto' && s.url) {
        lastGoto = s.url;
        switchedAfterGoto = false;
      }
    }
    let url = '';
    if (switchedAfterGoto || !lastGoto) {
      url = resolveRoleDefaultURL(proj, role) || lastGoto || proj.base_url || '';
    } else if (/^https?:\/\//i.test(lastGoto)) {
      url = lastGoto;
    } else if (base) {
      url = base + '/' + String(lastGoto).replace(/^\/+/, '');
    } else {
      url = lastGoto;
    }
    return { url, role };
  }

  function authProfileNames(ctx) {
    const profs = (ctx.state.currentProject && ctx.state.currentProject.auth_profiles) || {};
    return Object.keys(profs);
  }

  function updateTopbarStatus(root, ctx) {
    const pill = root.querySelector('#flow-dirty-pill');
    const btnRevert = root.querySelector('#flow-btn-revert');
    const btnSave = root.querySelector('#flow-btn-save');
    if (pill) pill.style.display = flowState.dirty ? 'inline-flex' : 'none';
    if (btnRevert) btnRevert.disabled = !flowState.dirty;
    if (btnSave) {
      btnSave.disabled = !flowState.dirty;
      btnSave.textContent = flowState.dirty ? 'Save Changes' : 'Saved';
    }
    const selEl = root.querySelector('#flow-case-select');
    if (selEl && flowState.draft) {
      const opt = selEl.querySelector(`option[value="${CSS.escape(flowState.caseId)}"]`);
      if (opt) opt.textContent = `${flowState.draft.name || flowState.draft.id} (${flowState.draft.id})`;
    }
  }

  function renderCanvasOnly(root, ctx) {
    const host = root.querySelector('#flow-canvas-host');
    if (!host) return;
    const esc = ctx.esc;
    const draft = flowState.draft;
    if (!draft) {
      host.innerHTML = `<div class="empty-state"><div style="font-weight:600;">No scenario selected</div><div style="font-size:12px;color:var(--text-muted);margin-top:4px;">Click "+ New Flow" above to create your first flow.</div></div>`;
      return;
    }

    const isAPI = draft.type === 'api';
    const items = isAPI ? (draft.requests || []) : (draft.steps || []);
    const roleCount = !isAPI ? items.filter((s) => s.action === 'switch_auth').length : 0;

    let html = `
      ${flowState.recActive ? `
        <div class="flow-rec-banner" style="margin:14px 16px 0;">
          <div style="display:flex;align-items:center;gap:10px;min-width:0;flex:1;">
            <span class="badge badge-failed"><span class="b-dot"></span>Recording in Chrome</span>
            <span style="font-size:12px;font-weight:600;color:var(--text-primary);">${flowState.recSteps.length} steps captured → insert after Step #${flowState.recInsertIdx}</span>
          </div>
          <div style="display:flex;gap:8px;flex-shrink:0;">
            <button id="flow-rec-cancel" class="btn btn-outline btn-xs">Cancel</button>
            <button id="flow-rec-finish" class="btn btn-primary btn-xs">■ Finish &amp; Insert (${flowState.recSteps.length})</button>
          </div>
        </div>
      ` : ''}
      <div class="flow-canvas">
        <div class="flow-node flow-node-start cat-start ${flowState.selected === 'start' ? 'selected' : ''}" data-select="start">
          <div class="flow-node-head">
            <div class="flow-node-title-row">
              <span class="flow-type-badge cat-assert">START FLOW</span>
              <span class="badge">${isAPI ? 'API TEST' : 'UI BROWSER'}</span>
              ${draft.auth_profile ? `<span class="flow-type-badge cat-role">${FLOW_ICONS.user} Initial Role: ${esc(draft.auth_profile)}</span>` : `<span class="badge">Public (No Login)</span>`}
              ${roleCount > 0 ? `<span class="badge">${roleCount}x Role Switch</span>` : ''}
            </div>
            <span style="font-size:11px;color:var(--text-muted);">${items.length} steps</span>
          </div>
          <div class="flow-node-title">${esc(draft.name || draft.id)}</div>
          <div class="flow-node-sub">${esc(draft.module ? `Module: ${draft.module} • ` : '')}<span class="font-mono">${esc(draft.id)}</span></div>
        </div>

        ${renderEdgeHTML(0)}
    `;

    items.forEach((item, idx) => {
      if (isAPI) {
        html += `
          <div class="flow-node cat-api ${flowState.selected === idx ? 'selected' : ''}" data-select="${idx}" data-idx="${idx}" draggable="true">
            <div class="flow-node-head">
              <div class="flow-node-title-row">
                <span class="flow-drag-handle" title="Drag to reorder">${FLOW_ICONS.grip}</span>
                <span class="flow-step-num">#${idx + 1}</span>
                <span class="flow-type-badge cat-api">${esc(item.method || 'GET')}</span>
                ${item.assert && item.assert.status != null ? `<span class="badge">Expect ${esc(item.assert.status)}</span>` : ''}
              </div>
              <div class="flow-node-actions">
                <button class="flow-icon-btn" data-move-up="${idx}" title="Move up" ${idx === 0 ? 'disabled' : ''}>${FLOW_ICONS.up}</button>
                <button class="flow-icon-btn" data-move-down="${idx}" title="Move down" ${idx === items.length - 1 ? 'disabled' : ''}>${FLOW_ICONS.down}</button>
                <button class="flow-icon-btn" data-dup-step="${idx}" title="Duplicate step">${FLOW_ICONS.copy}</button>
                <button class="flow-icon-btn danger" data-del-step="${idx}" title="Delete step">${FLOW_ICONS.trash}</button>
              </div>
            </div>
            <div class="flow-node-title">${esc(item.name || `${item.method || 'GET'} ${item.url || '/'}`)}</div>
            <div class="flow-node-sub font-mono">${esc(summarizeRequest(item))}</div>
          </div>
          ${renderEdgeHTML(idx + 1)}
        `;
      } else {
        const info = actionInfo(item.action);
        const isRole = item.action === 'switch_auth';
        html += `
          <div class="flow-node ${isRole ? 'flow-node-role' : ''} cat-${info.cat} ${flowState.selected === idx ? 'selected' : ''}" data-select="${idx}" data-idx="${idx}" draggable="true">
            <div class="flow-node-head">
              <div class="flow-node-title-row">
                <span class="flow-drag-handle" title="Drag to reorder">${FLOW_ICONS.grip}</span>
                <span class="flow-step-num">#${idx + 1}</span>
                <span class="flow-type-badge cat-${info.cat}">${isRole ? FLOW_ICONS.user : ''} ${esc(info.label)}</span>
                ${item.capture ? `<span class="badge badge-done" style="font-size:10px;">Photo Evidence</span>` : ''}
              </div>
              <div class="flow-node-actions">
                <button class="flow-icon-btn" data-move-up="${idx}" title="Move up" ${idx === 0 ? 'disabled' : ''}>${FLOW_ICONS.up}</button>
                <button class="flow-icon-btn" data-move-down="${idx}" title="Move down" ${idx === items.length - 1 ? 'disabled' : ''}>${FLOW_ICONS.down}</button>
                <button class="flow-icon-btn" data-dup-step="${idx}" title="Duplicate step">${FLOW_ICONS.copy}</button>
                <button class="flow-icon-btn danger" data-del-step="${idx}" title="Delete step">${FLOW_ICONS.trash}</button>
              </div>
            </div>
            <div class="flow-node-title">${esc(item.name || info.label)}</div>
            <div class="flow-node-sub">${esc(summarizeStep(item))}</div>
          </div>
          ${renderEdgeHTML(idx + 1)}
        `;
      }
    });

    html += `
        <div class="flow-node flow-node-end cat-end ${flowState.selected === 'end' ? 'selected' : ''}" data-select="end">
          <div class="flow-node-head">
            <div class="flow-node-title-row">
              <span class="flow-type-badge">END &amp; EXPECTED OUTCOME</span>
            </div>
          </div>
          <div class="flow-node-title">${esc(draft.expected_result || 'Flow completes cleanly without errors.')}</div>
          ${!draft.expected_result ? `<div class="flow-node-sub">Click this card to document the expected QA pass criteria.</div>` : ''}
        </div>
      </div>
    `;

    host.innerHTML = html;
    bindCanvasEvents(root, ctx, host);
  }

  function renderEdgeHTML(insertIdx) {
    return `
      <div class="flow-edge" data-edge="${insertIdx}">
        <button class="flow-insert-btn" data-insert="${insertIdx}" title="Insert step here">+</button>
      </div>
    `;
  }

  function reorderItem(root, ctx, fromIdx, toInsertIdx) {
    const draft = flowState.draft;
    if (!draft) return;
    const arr = draft.type === 'api' ? draft.requests : draft.steps;
    if (!arr || fromIdx < 0 || fromIdx >= arr.length) return;
    let target = toInsertIdx;
    if (target > fromIdx) target--;
    if (target === fromIdx || target < 0 || target >= arr.length) return;
    const [moved] = arr.splice(fromIdx, 1);
    arr.splice(target, 0, moved);
    flowState.selected = target;
    markDirty(root, ctx);
    renderCanvasOnly(root, ctx);
    renderInspectorOnly(root, ctx);
  }

  function bindCanvasEvents(root, ctx, host) {
    if ($El(host, '#flow-rec-cancel')) {
      $El(host, '#flow-rec-cancel').onclick = async () => {
        stopRecordPolling();
        if (flowState.recSessionId) {
          await ctx.api('/api/lite/record/stop', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ session_id: flowState.recSessionId }),
          }).catch(() => {});
        }
        flowState.recActive = false;
        flowState.recSessionId = '';
        flowState.recSteps = [];
        renderCanvasOnly(root, ctx);
      };
    }
    if ($El(host, '#flow-rec-finish')) {
      $El(host, '#flow-rec-finish').onclick = async () => {
        if (!flowState.recSessionId || flowState.recStopping) return;
        flowState.recStopping = true;
        stopRecordPolling();
        try {
          const res = await ctx.api('/api/lite/record/stop', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ session_id: flowState.recSessionId }),
          });
          const captured = Array.isArray(res.steps) ? res.steps : [];
          flowState.recActive = false;
          flowState.recStopping = false;
          flowState.recSessionId = '';
          flowState.recSteps = [];
          if (captured.length > 0 && flowState.draft && flowState.draft.type === 'ui') {
            const at = Math.max(0, Math.min(flowState.recInsertIdx, flowState.draft.steps.length));
            flowState.draft.steps.splice(at, 0, ...captured);
            flowState.selected = at;
            markDirty(root, ctx);
            const vaultNote = (res.vaulted_keys && res.vaulted_keys.length)
              ? ` (${res.vaulted_keys.length} secret vaulted to .env.local)`
              : '';
            ctx.showToast(`${captured.length} steps inserted into flow${vaultNote}`, 'success');
          } else {
            ctx.showToast('No new steps captured', 'error');
          }
          renderCanvasOnly(root, ctx);
          renderInspectorOnly(root, ctx);
        } catch (err) {
          flowState.recStopping = false;
          ctx.showToast(err.message, 'error');
        }
      };
    }

    host.querySelectorAll('[data-select]').forEach((el) => {
      el.onclick = (e) => {
        if (e.target.closest('.flow-node-actions')) return;
        const val = el.dataset.select;
        flowState.selected = (val === 'start' || val === 'end') ? val : Number(val);
        renderCanvasOnly(root, ctx);
        renderInspectorOnly(root, ctx);
      };
    });

    host.querySelectorAll('[data-insert]').forEach((btn) => {
      btn.onclick = (e) => {
        e.stopPropagation();
        flowState.insertIdx = Number(btn.dataset.insert);
        flowState.modal = 'picker';
        renderModalOnly(root, ctx);
      };
    });

    host.querySelectorAll('[data-move-up]').forEach((btn) => {
      btn.onclick = (e) => {
        e.stopPropagation();
        const idx = Number(btn.dataset.moveUp);
        if (idx > 0) reorderItem(root, ctx, idx, idx - 1);
      };
    });

    host.querySelectorAll('[data-move-down]').forEach((btn) => {
      btn.onclick = (e) => {
        e.stopPropagation();
        const idx = Number(btn.dataset.moveDown);
        reorderItem(root, ctx, idx, idx + 2);
      };
    });

    host.querySelectorAll('[data-dup-step]').forEach((btn) => {
      btn.onclick = (e) => {
        e.stopPropagation();
        const idx = Number(btn.dataset.dupStep);
        const arr = flowState.draft.type === 'api' ? flowState.draft.requests : flowState.draft.steps;
        const copy = clone(arr[idx]);
        copy.name = (copy.name || 'Langkah') + ' (Salinan)';
        arr.splice(idx + 1, 0, copy);
        flowState.selected = idx + 1;
        markDirty(root, ctx);
        renderCanvasOnly(root, ctx);
        renderInspectorOnly(root, ctx);
      };
    });

    host.querySelectorAll('[data-del-step]').forEach((btn) => {
      btn.onclick = (e) => {
        e.stopPropagation();
        const idx = Number(btn.dataset.delStep);
        const arr = flowState.draft.type === 'api' ? flowState.draft.requests : flowState.draft.steps;
        arr.splice(idx, 1);
        if (arr.length === 0) flowState.selected = 'start';
        else flowState.selected = Math.max(0, Math.min(idx, arr.length - 1));
        markDirty(root, ctx);
        renderCanvasOnly(root, ctx);
        renderInspectorOnly(root, ctx);
      };
    });

    host.querySelectorAll('.flow-node[data-idx]').forEach((node) => {
      node.ondragstart = (e) => {
        flowState.dragIdx = Number(node.dataset.idx);
        node.classList.add('dragging');
        if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move';
      };
      node.ondragend = () => {
        flowState.dragIdx = null;
        node.classList.remove('dragging');
        host.querySelectorAll('.drop-active').forEach((x) => x.classList.remove('drop-active'));
      };
    });

    host.querySelectorAll('.flow-edge[data-edge]').forEach((edge) => {
      edge.ondragover = (e) => {
        if (flowState.dragIdx == null) return;
        e.preventDefault();
        edge.classList.add('drop-active');
      };
      edge.ondragleave = () => edge.classList.remove('drop-active');
      edge.ondrop = (e) => {
        e.preventDefault();
        edge.classList.remove('drop-active');
        if (flowState.dragIdx == null) return;
        const edgeIdx = Number(edge.dataset.edge);
        const fromIdx = flowState.dragIdx;
        flowState.dragIdx = null;
        reorderItem(root, ctx, fromIdx, edgeIdx);
      };
    });
  }

  function $El(parent, sel) {
    return parent ? parent.querySelector(sel) : null;
  }

  function renderInspectorOnly(root, ctx) {
    const insp = root.querySelector('#flow-inspector');
    if (!insp) return;
    const esc = ctx.esc;
    const draft = flowState.draft;
    if (!draft) {
      insp.innerHTML = `<div class="flow-inspector-body"><div style="color:var(--text-muted);font-size:12px;">Pilih atau buat alur test untuk mulai mengedit.</div></div>`;
      return;
    }

    if (flowState.selected === 'start' || flowState.selected === 'end') {
      renderCaseInspector(insp, root, ctx, draft, esc);
      return;
    }

    const idx = Number(flowState.selected);
    if (draft.type === 'api') {
      const req = (draft.requests || [])[idx];
      if (!req) { renderCaseInspector(insp, root, ctx, draft, esc); return; }
      renderAPIRequestInspector(insp, root, ctx, req, idx, esc);
      return;
    }

    const step = (draft.steps || [])[idx];
    if (!step) { renderCaseInspector(insp, root, ctx, draft, esc); return; }
    renderUIStepInspector(insp, root, ctx, step, idx, esc);
  }

  function renderCaseInspector(insp, root, ctx, draft, esc) {
    const roles = authProfileNames(ctx);
    const modules = Array.from(new Set((ctx.state.cases || []).map((c) => c.module).filter(Boolean))).sort();
    const g = draft.guards || {};

    insp.innerHTML = `
      <div class="flow-inspector-head">
        <div>
          <div style="font-size:11px;font-weight:700;text-transform:uppercase;letter-spacing:0.06em;color:var(--text-muted);">FLOW SETTINGS</div>
          <div style="font-size:14px;font-weight:700;margin-top:2px;">Metadata &amp; Initial Role</div>
        </div>
        <span class="badge">${draft.type === 'api' ? 'API' : 'UI'}</span>
      </div>
      <div class="flow-inspector-body stack-3">
        <div class="flow-field">
          <label class="flow-label">Flow Title</label>
          <input id="fi-case-name" class="input" value="${esc(draft.name || '')}" placeholder="e.g. Create Procurement Package by PPK" />
        </div>
        <div class="grid-2" style="gap:10px;">
          <div class="flow-field">
            <label class="flow-label">Module / Feature</label>
            <input id="fi-case-module" class="input" list="fi-module-list" value="${esc(draft.module || '')}" placeholder="e.g. ep2027" />
            <datalist id="fi-module-list">${modules.map((m) => `<option value="${esc(m)}"></option>`).join('')}</datalist>
          </div>
          <div class="flow-field">
            <label class="flow-label">Initial Login Role</label>
            <select id="fi-case-auth" class="input">
              <option value="">Public (No Login)</option>
              ${roles.map((r) => `<option value="${esc(r)}" ${draft.auth_profile === r ? 'selected' : ''}>${esc(r)}</option>`).join('')}
            </select>
          </div>
        </div>
        <div class="flow-field">
          <label class="flow-label">Expected Outcome (Pass Criteria)</label>
          <textarea id="fi-case-expected" class="input" rows="3" style="resize:vertical;">${esc(draft.expected_result || '')}</textarea>
          <span class="flow-hint">Describe what success looks like for the QA team.</span>
        </div>
        <div class="grid-2" style="gap:10px;">
          <div class="flow-field">
            <label class="flow-label">Requirement ID (UAT Traceability)</label>
            <input id="fi-case-reqid" class="input font-mono" value="${esc(draft.requirement_id || '')}" placeholder="e.g. REQ-EP-04" />
          </div>
          <div class="flow-field">
            <label class="flow-label">Tags (comma-separated)</label>
            <input id="fi-case-tags" class="input" value="${esc((draft.tags || []).join(', '))}" placeholder="e.g. uat, e2e, regression" />
          </div>
        </div>
        <div class="flow-field">
          <label class="flow-label">Acceptance Criteria (QC Sign-Off)</label>
          <textarea id="fi-case-ac" class="input" rows="2" style="resize:vertical;" placeholder="e.g. Nominal sesuai DPA dan status berubah ke Pokja">${esc(draft.acceptance_criteria || '')}</textarea>
        </div>
        ${(draft.dataset && draft.dataset.length > 0) || draft.dataset_file ? `
          <div style="padding:7px 10px;border-radius:var(--radius-sm);background:var(--cyan-bg);border:1px solid var(--cyan-border);font-size:11.5px;color:var(--cyan);">
            Data-Driven Configured: ${draft.dataset && draft.dataset.length ? `${draft.dataset.length} inline row(s)` : ''}${draft.dataset_file ? ` ${draft.dataset_file}` : ''}
          </div>
        ` : ''}

        <details class="flow-details">
          <summary>Advanced Developer Options</summary>
          <div class="flow-details-body stack-3">
            <div class="flow-field">
              <label class="flow-label">Case ID (unique)</label>
              <input id="fi-case-id" class="input font-mono" value="${esc(draft.id || '')}" />
            </div>
            <div class="flow-field">
              <label class="flow-label">YAML File Path</label>
              <div class="font-mono" style="font-size:11px;color:var(--text-muted);word-break:break-all;">${esc(draft.file_path || '(new file)')}</div>
            </div>
            <div class="flow-field">
              <label class="flow-label">Allowed HTTP Statuses (comma-separated)</label>
              <input id="fi-guard-http" class="input font-mono" value="${esc((g.allow_http_statuses || []).join(', '))}" placeholder="e.g. 404, 422" />
            </div>
            <label style="display:flex;align-items:center;gap:8px;font-size:12px;cursor:pointer;">
              <input id="fi-guard-dialog" type="checkbox" ${g.fail_on_dialog === false ? 'checked' : ''} />
              <span>Allow browser JS dialogs without failing automatically</span>
            </label>
          </div>
        </details>
      </div>
    `;

    const bind = (id, fn) => { const el = $(id); if (el) el.oninput = (e) => { fn(e.target); markDirty(root, ctx); renderCanvasOnly(root, ctx); }; };
    bind('fi-case-name', (el) => { draft.name = el.value; });
    bind('fi-case-module', (el) => { draft.module = el.value.trim(); });
    bind('fi-case-expected', (el) => { draft.expected_result = el.value; });
    bind('fi-case-reqid', (el) => { draft.requirement_id = el.value.trim(); });
    bind('fi-case-ac', (el) => { draft.acceptance_criteria = el.value; });
    bind('fi-case-tags', (el) => { draft.tags = el.value.split(',').map((s) => s.trim()).filter(Boolean); });
    bind('fi-case-id', (el) => { draft.id = el.value.trim(); });
    if ($('fi-case-auth')) {
      $('fi-case-auth').onchange = (e) => {
        draft.auth_profile = e.target.value;
        markDirty(root, ctx);
        renderCanvasOnly(root, ctx);
      };
    }
    if ($('fi-guard-http')) {
      $('fi-guard-http').oninput = (e) => {
        const nums = e.target.value.split(',').map((x) => parseInt(x.trim(), 10)).filter((n) => !Number.isNaN(n));
        if (!draft.guards) draft.guards = {};
        draft.guards.allow_http_statuses = nums;
        markDirty(root, ctx);
      };
    }
    if ($('fi-guard-dialog')) {
      $('fi-guard-dialog').onchange = (e) => {
        if (!draft.guards) draft.guards = {};
        draft.guards.fail_on_dialog = e.target.checked ? false : undefined;
        markDirty(root, ctx);
      };
    }
  }

  function renderUIStepInspector(insp, root, ctx, step, idx, esc) {
    const info = actionInfo(step.action);
    const fields = info.fields || [];
    const roles = authProfileNames(ctx);
    const selInfo = parseSelectorMode(step.selector);
    let targetMode = selInfo.mode;

    insp.innerHTML = `
      <div class="flow-inspector-head">
        <div>
          <div style="font-size:11px;font-weight:700;text-transform:uppercase;letter-spacing:0.06em;color:var(--text-muted);">STEP #${idx + 1}</div>
          <div style="font-size:14px;font-weight:700;margin-top:2px;">${esc(info.label)}</div>
        </div>
        <button id="fi-del-step" class="btn btn-outline btn-xs" style="color:var(--rose);border-color:var(--rose-border);">${FLOW_ICONS.trash} Delete</button>
      </div>
      <div class="flow-inspector-body stack-3">
        <div class="flow-field">
          <label class="flow-label">Step Name / Description</label>
          <input id="fi-step-name" class="input" value="${esc(step.name || '')}" placeholder="e.g. Click Save Submission button" />
        </div>

        <div class="flow-field">
          <label class="flow-label">Action Type</label>
          <select id="fi-step-action" class="input">
            ${PICKER_GROUPS.map((grp) => `
              <optgroup label="${esc(grp.title)}">
                ${grp.actions.map((a) => `<option value="${esc(a)}" ${step.action === a ? 'selected' : ''}>${esc(actionInfo(a).label)}</option>`).join('')}
              </optgroup>
            `).join('')}
          </select>
          <span class="flow-hint">${esc(info.desc)}</span>
        </div>

        ${fields.includes('profile') ? `
          <div class="flow-field">
            <label class="flow-label">Switch to Auth Role</label>
            <select id="fi-step-profile" class="input">
              <option value="">-- Choose Auth Role --</option>
              ${roles.map((r) => `<option value="${esc(r)}" ${step.profile === r ? 'selected' : ''}>${esc(r)}</option>`).join('')}
            </select>
            <span class="flow-hint">The browser session automatically switches to this role for subsequent steps.</span>
          </div>
        ` : ''}

        ${fields.includes('url') ? `
          <div class="flow-field">
            <label class="flow-label">${step.action === 'wait_for_url' ? 'Target URL Pattern' : 'Page URL'}</label>
            <input id="fi-step-url" class="input" value="${esc(step.url || '')}" placeholder="e.g. /ppk/paket or /home/news" />
          </div>
        ` : ''}

        ${fields.includes('target') ? `
          <div class="flow-field">
            <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;">
              <label class="flow-label">Target Element</label>
              <div class="flow-mode-pills">
                <button type="button" class="flow-mode-pill ${targetMode === 'text' ? 'active' : ''}" data-tmode="text">Button / Link Text</button>
                <button type="button" class="flow-mode-pill ${targetMode === 'css' ? 'active' : ''}" data-tmode="css">CSS Selector</button>
              </div>
            </div>
            <input id="fi-step-target" class="input ${targetMode === 'css' ? 'font-mono' : ''}" value="${esc(selInfo.value)}" placeholder="${targetMode === 'text' ? 'Enter visible button text, e.g. Save' : 'e.g. #btn-save or table#tablez tbody tr'}" />
            <span class="flow-hint">${targetMode === 'text' ? 'Match directly by visible button/link text (automatically prefixed with text=).' : 'Direct CSS / Playwright selector to the HTML element.'}</span>
          </div>
        ` : ''}

        ${fields.includes('value') ? `
          <div class="flow-field">
            <label class="flow-label">Text Value</label>
            <input id="fi-step-value" class="input" value="${esc(step.value || '')}" placeholder="e.g. Laptop Procurement Package 2026" />
          </div>
        ` : ''}

        ${fields.includes('select_opt') ? `
          <div class="grid-2" style="gap:10px;">
            <div class="flow-field">
              <label class="flow-label">Option Label</label>
              <input id="fi-step-label" class="input" value="${esc(step.label || '')}" placeholder="e.g. Active" />
            </div>
            <div class="flow-field">
              <label class="flow-label">Or Option Value</label>
              <input id="fi-step-value" class="input font-mono" value="${esc(step.value || '')}" placeholder="e.g. 1" />
            </div>
          </div>
        ` : ''}

        ${fields.includes('contains') ? `
          <div class="flow-field">
            <label class="flow-label">${step.action === 'assert_url' ? 'URL Must Contain' : 'Expected Text'}</label>
            <input id="fi-step-contains" class="input" value="${esc(step.contains || '')}" placeholder="e.g. Successfully saved" />
          </div>
        ` : ''}

        ${fields.includes('not_contains') ? `
          <div class="flow-field">
            <label class="flow-label">Forbidden Text (Optional)</label>
            <input id="fi-step-not-contains" class="input" value="${esc(step.not_contains || '')}" placeholder="e.g. Failed / Denied" />
          </div>
        ` : ''}

        ${fields.includes('regex') ? `
          <div class="flow-field">
            <label class="flow-label">URL Regex Pattern (Optional)</label>
            <input id="fi-step-regex" class="input font-mono" value="${esc(step.regex || '')}" placeholder="e.g. /dashboard$" />
          </div>
        ` : ''}

        ${fields.includes('key') ? `
          <div class="flow-field">
            <label class="flow-label">Keyboard Key</label>
            <select id="fi-step-key" class="input">
              ${['Enter', 'Tab', 'Escape', 'Backspace', 'ArrowDown', 'ArrowUp', 'Space'].map((k) => `<option value="${k}" ${(step.key || 'Enter') === k ? 'selected' : ''}>${k}</option>`).join('')}
            </select>
          </div>
        ` : ''}

        ${fields.includes('ms') ? `
          <div class="flow-field">
            <label class="flow-label">Wait Duration (ms)</label>
            <input id="fi-step-ms" type="number" min="100" step="100" class="input" value="${esc(step.ms || 1000)}" />
            <span class="flow-hint">1000 ms = 1 second.</span>
          </div>
        ` : ''}

        ${fields.includes('y') ? `
          <div class="flow-field">
            <label class="flow-label">Vertical Scroll Distance (px)</label>
            <input id="fi-step-y" type="number" step="50" class="input" value="${esc(step.y || 400)}" />
          </div>
        ` : ''}

        ${fields.includes('files') ? `
          <div class="flow-field">
            <label class="flow-label">File Paths to Upload (one per line)</label>
            <textarea id="fi-step-files" class="input font-mono" rows="2">${esc((step.files || []).join('\n'))}</textarea>
          </div>
        ` : ''}

        ${fields.includes('state') ? `
          <div class="flow-field">
            <label class="flow-label">Expected Element State</label>
            <select id="fi-step-state" class="input">
              <option value="visible" ${(step.state || 'visible') === 'visible' ? 'selected' : ''}>Visible</option>
              <option value="hidden" ${step.state === 'hidden' ? 'selected' : ''}>Hidden</option>
              <option value="attached" ${step.state === 'attached' ? 'selected' : ''}>Attached in DOM</option>
            </select>
          </div>
        ` : ''}

        ${fields.includes('count') ? `
          <div class="grid-3" style="gap:8px;">
            <div class="flow-field"><label class="flow-label">Exact</label><input id="fi-step-count" type="number" class="input" value="${step.count != null ? esc(step.count) : ''}" /></div>
            <div class="flow-field"><label class="flow-label">Min</label><input id="fi-step-mincount" type="number" class="input" value="${step.min_count != null ? esc(step.min_count) : ''}" /></div>
            <div class="flow-field"><label class="flow-label">Max</label><input id="fi-step-maxcount" type="number" class="input" value="${step.max_count != null ? esc(step.max_count) : ''}" /></div>
          </div>
        ` : ''}

        ${fields.includes('dialog') ? `
          <div class="stack-2">
            <div class="flow-field">
              <label class="flow-label">Browser Dialog Action</label>
              <select id="fi-step-dlg-act" class="input">
                <option value="accept" ${(!step.expect_dialog || step.expect_dialog.action !== 'dismiss') ? 'selected' : ''}>Accept / Click OK</option>
                <option value="dismiss" ${(step.expect_dialog && step.expect_dialog.action === 'dismiss') ? 'selected' : ''}>Dismiss / Click Cancel</option>
              </select>
            </div>
            <div class="flow-field">
              <label class="flow-label">Dialog Message Contains (Optional)</label>
              <input id="fi-step-dlg-msg" class="input" value="${esc((step.expect_dialog && step.expect_dialog.message_contains) || '')}" />
            </div>
          </div>
        ` : ''}

        ${fields.includes('capture') ? `
          <label style="display:flex;align-items:center;gap:8px;font-size:12px;cursor:pointer;padding:4px 0;">
            <input id="fi-step-capture" type="checkbox" ${step.capture ? 'checked' : ''} />
            <span>Capture screenshot evidence after this step</span>
          </label>
        ` : ''}

        <details class="flow-details">
          <summary>Advanced Developer Options</summary>
          <div class="flow-details-body stack-3">
            <div class="flow-field">
              <label class="flow-label">Custom Timeout (ms)</label>
              <input id="fi-step-timeout" type="number" min="0" step="500" class="input font-mono" value="${step.timeout_ms ? esc(step.timeout_ms) : ''}" placeholder="Project default (10000 ms)" />
            </div>
            <div class="flow-field">
              <label class="flow-label">Save Text/Attribute to Variable (<code>save_as</code>)</label>
              <input id="fi-step-saveas" class="input font-mono" value="${esc(step.save_as || '')}" placeholder="e.g. package_code" />
            </div>
            <div class="flow-field">
              <label class="flow-label">Extract HTML Attribute (<code>attribute</code>, optional)</label>
              <input id="fi-step-attr" class="input font-mono" value="${esc(step.attribute || '')}" placeholder="e.g. value or data-id" />
            </div>
            <label style="display:flex;align-items:center;gap:8px;font-size:12px;cursor:pointer;">
              <input id="fi-step-exact" type="checkbox" ${step.exact ? 'checked' : ''} />
              <span>Exact text matching (<code>exact</code>)</span>
            </label>
          </div>
        </details>
      </div>
    `;

    const bindInput = (id, fn) => {
      const el = $(id);
      if (el) el.oninput = (e) => { fn(e.target); markDirty(root, ctx); renderCanvasOnly(root, ctx); };
    };
    const bindChange = (id, fn, rerenderInsp = false) => {
      const el = $(id);
      if (el) el.onchange = (e) => {
        fn(e.target);
        markDirty(root, ctx);
        renderCanvasOnly(root, ctx);
        if (rerenderInsp) renderInspectorOnly(root, ctx);
      };
    };

    if ($('fi-del-step')) {
      $('fi-del-step').onclick = () => {
        flowState.draft.steps.splice(idx, 1);
        flowState.selected = flowState.draft.steps.length ? Math.max(0, Math.min(idx, flowState.draft.steps.length - 1)) : 'start';
        markDirty(root, ctx);
        renderCanvasOnly(root, ctx);
        renderInspectorOnly(root, ctx);
      };
    }

    bindInput('fi-step-name', (el) => { step.name = el.value; });
    bindChange('fi-step-action', (el) => {
      const oldAct = step.action;
      step.action = el.value;
      if (!step.name || step.name === actionInfo(oldAct).label) {
        step.name = actionInfo(step.action).label;
      }
      if (step.action === 'expect_dialog' && !step.expect_dialog) {
        step.expect_dialog = { action: 'accept' };
      }
    }, true);
    bindChange('fi-step-profile', (el) => { step.profile = el.value; });
    bindInput('fi-step-url', (el) => { step.url = el.value.trim(); });
    bindInput('fi-step-target', (el) => { step.selector = encodeSelectorMode(targetMode, el.value); });
    bindInput('fi-step-value', (el) => { step.value = el.value; });
    bindInput('fi-step-label', (el) => { step.label = el.value; });
    bindInput('fi-step-contains', (el) => { step.contains = el.value; });
    bindInput('fi-step-not-contains', (el) => { step.not_contains = el.value; });
    bindInput('fi-step-regex', (el) => { step.regex = el.value; });
    bindChange('fi-step-key', (el) => { step.key = el.value; });
    bindInput('fi-step-ms', (el) => { step.ms = parseInt(el.value, 10) || 0; });
    bindInput('fi-step-y', (el) => { step.y = parseInt(el.value, 10) || 0; });
    bindInput('fi-step-files', (el) => { step.files = el.value.split('\n').map((s) => s.trim()).filter(Boolean); });
    bindChange('fi-step-state', (el) => { step.state = el.value; });
    bindInput('fi-step-count', (el) => { step.count = el.value === '' ? undefined : parseInt(el.value, 10); });
    bindInput('fi-step-mincount', (el) => { step.min_count = el.value === '' ? undefined : parseInt(el.value, 10); });
    bindInput('fi-step-maxcount', (el) => { step.max_count = el.value === '' ? undefined : parseInt(el.value, 10); });
    bindChange('fi-step-dlg-act', (el) => {
      if (!step.expect_dialog) step.expect_dialog = {};
      step.expect_dialog.action = el.value;
    });
    bindInput('fi-step-dlg-msg', (el) => {
      if (!step.expect_dialog) step.expect_dialog = { action: 'accept' };
      step.expect_dialog.message_contains = el.value;
    });
    bindChange('fi-step-capture', (el) => { step.capture = el.checked; });
    bindInput('fi-step-timeout', (el) => { step.timeout_ms = parseInt(el.value, 10) || 0; });
    bindInput('fi-step-saveas', (el) => { step.save_as = el.value.trim(); });
    bindInput('fi-step-attr', (el) => { step.attribute = el.value.trim(); });
    bindChange('fi-step-exact', (el) => { step.exact = el.checked; });

    insp.querySelectorAll('[data-tmode]').forEach((b) => {
      b.onclick = () => {
        targetMode = b.dataset.tmode;
        const curRaw = $('fi-step-target') ? $('fi-step-target').value : selInfo.value;
        step.selector = encodeSelectorMode(targetMode, curRaw);
        markDirty(root, ctx);
        renderCanvasOnly(root, ctx);
        renderInspectorOnly(root, ctx);
      };
    });
  }

  function formatHeadersMap(obj) {
    if (!obj) return '';
    return Object.entries(obj).map(([k, v]) => `${k}: ${v}`).join('\n');
  }

  function parseHeadersMap(txt) {
    const out = {};
    String(txt || '').split('\n').forEach((line) => {
      const i = line.indexOf(':');
      if (i > 0) {
        const k = line.slice(0, i).trim();
        const v = line.slice(i + 1).trim();
        if (k) out[k] = v;
      }
    });
    return Object.keys(out).length ? out : undefined;
  }

  function renderAPIRequestInspector(insp, root, ctx, req, idx, esc) {
    if (!req.assert) req.assert = {};
    const bodyText = req.json_body != null ? JSON.stringify(req.json_body, null, 2) : (req.raw_body || '');
    const jsonRules = Array.isArray(req.assert.json) ? req.assert.json : [];

    insp.innerHTML = `
      <div class="flow-inspector-head">
        <div>
          <div style="font-size:11px;font-weight:700;text-transform:uppercase;letter-spacing:0.06em;color:var(--text-muted);">API REQUEST #${idx + 1}</div>
          <div style="font-size:14px;font-weight:700;margin-top:2px;">${esc(req.method || 'GET')} Endpoint</div>
        </div>
        <button id="fi-del-req" class="btn btn-outline btn-xs" style="color:var(--rose);border-color:var(--rose-border);">${FLOW_ICONS.trash} Delete</button>
      </div>
      <div class="flow-inspector-body stack-3">
        <div class="flow-field">
          <label class="flow-label">Request Name / Purpose</label>
          <input id="fi-req-name" class="input" value="${esc(req.name || '')}" placeholder="e.g. Fetch Active Packages" />
        </div>
        <div class="grid-2" style="gap:10px;">
          <div class="flow-field">
            <label class="flow-label">HTTP Method</label>
            <select id="fi-req-method" class="input">
              ${['GET', 'POST', 'PUT', 'PATCH', 'DELETE'].map((m) => `<option value="${m}" ${(req.method || 'GET') === m ? 'selected' : ''}>${m}</option>`).join('')}
            </select>
          </div>
          <div class="flow-field">
            <label class="flow-label">Expected HTTP Status</label>
            <input id="fi-req-status" type="number" class="input font-mono" value="${req.assert.status != null ? esc(req.assert.status) : ''}" placeholder="200" />
          </div>
        </div>
        <div class="flow-field">
          <label class="flow-label">Endpoint URL</label>
          <input id="fi-req-url" class="input font-mono" value="${esc(req.url || '')}" placeholder="/api/v1/status" />
        </div>
        <div class="flow-field">
          <label class="flow-label">Response Must Contain Text (one per line)</label>
          <textarea id="fi-req-contain" class="input" rows="2">${esc((req.assert.body_contains || []).join('\n'))}</textarea>
        </div>
        <div class="flow-field">
          <label class="flow-label">Response Must NOT Contain Text</label>
          <textarea id="fi-req-notcontain" class="input" rows="2">${esc((req.assert.body_not_contains || []).join('\n'))}</textarea>
        </div>

        <div class="flow-field">
          <div style="display:flex;align-items:center;justify-content:space-between;">
            <label class="flow-label">JSON Field Assertions</label>
            <button type="button" id="fi-add-json-rule" class="btn btn-outline btn-xs">+ JSON Rule</button>
          </div>
          <div class="stack-2">
            ${jsonRules.length === 0 ? `<div class="flow-hint">No JSON assertions yet. Click "+ JSON Rule" to validate response fields.</div>` : jsonRules.map((jr, jIdx) => `
              <div style="padding:8px;border:1px solid var(--border);border-radius:6px;background:var(--bg-subtle);" class="stack-2">
                <div style="display:flex;gap:6px;align-items:center;">
                  <input class="input font-mono" data-jpath="${jIdx}" value="${esc(jr.path || '')}" placeholder="JSON path, e.g. data.status" style="flex:1;padding:5px 8px;font-size:11.5px;" />
                  <button type="button" class="flow-icon-btn danger" data-jdel="${jIdx}" title="Remove rule">${FLOW_ICONS.trash}</button>
                </div>
                <div class="grid-2" style="gap:6px;">
                  <input class="input" data-jequals="${jIdx}" value="${jr.equals != null ? esc(String(jr.equals)) : ''}" placeholder="equals (=)" style="padding:5px 8px;font-size:11.5px;" />
                  <input class="input" data-jcontains="${jIdx}" value="${esc(jr.contains || '')}" placeholder="contains text" style="padding:5px 8px;font-size:11.5px;" />
                </div>
              </div>
            `).join('')}
          </div>
        </div>

        <details class="flow-details">
          <summary>Advanced Options (Headers, Query, JSON Body)</summary>
          <div class="flow-details-body stack-3">
            <div class="flow-field">
              <label class="flow-label">Headers (<code>Name: Value</code>, per line)</label>
              <textarea id="fi-req-headers" class="input font-mono" rows="2">${esc(formatHeadersMap(req.headers))}</textarea>
            </div>
            <div class="flow-field">
              <label class="flow-label">Query Params (<code>key: value</code>, per line)</label>
              <textarea id="fi-req-query" class="input font-mono" rows="2">${esc(formatHeadersMap(req.query))}</textarea>
            </div>
            <div class="flow-field">
              <label class="flow-label">Request Body (JSON or Raw)</label>
              <textarea id="fi-req-body" class="input font-mono" rows="4">${esc(bodyText)}</textarea>
            </div>
            <div class="flow-field">
              <label class="flow-label">Max Latency Limit (ms, optional)</label>
              <input id="fi-req-latency" type="number" class="input font-mono" value="${req.assert.max_latency_ms ? esc(req.assert.max_latency_ms) : ''}" />
            </div>
          </div>
        </details>
      </div>
    `;

    const bind = (id, fn) => { const el = $(id); if (el) el.oninput = (e) => { fn(e.target); markDirty(root, ctx); renderCanvasOnly(root, ctx); }; };
    bind('fi-req-name', (el) => { req.name = el.value; });
    bind('fi-req-url', (el) => { req.url = el.value.trim(); });
    bind('fi-req-status', (el) => { req.assert.status = el.value === '' ? undefined : parseInt(el.value, 10); });
    bind('fi-req-contain', (el) => { req.assert.body_contains = el.value.split('\n').map((s) => s.trim()).filter(Boolean); });
    bind('fi-req-notcontain', (el) => { req.assert.body_not_contains = el.value.split('\n').map((s) => s.trim()).filter(Boolean); });
    bind('fi-req-headers', (el) => { req.headers = parseHeadersMap(el.value); });
    bind('fi-req-query', (el) => { req.query = parseHeadersMap(el.value); });
    bind('fi-req-latency', (el) => { req.assert.max_latency_ms = parseInt(el.value, 10) || 0; });
    bind('fi-req-body', (el) => {
      const txt = el.value.trim();
      if (!txt) { delete req.json_body; delete req.raw_body; return; }
      try { req.json_body = JSON.parse(txt); delete req.raw_body; }
      catch (_) { req.raw_body = el.value; delete req.json_body; }
    });
    if ($('fi-req-method')) {
      $('fi-req-method').onchange = (e) => {
        req.method = e.target.value;
        markDirty(root, ctx);
        renderCanvasOnly(root, ctx);
        renderInspectorOnly(root, ctx);
      };
    }
    if ($('fi-del-req')) {
      $('fi-del-req').onclick = () => {
        flowState.draft.requests.splice(idx, 1);
        flowState.selected = flowState.draft.requests.length ? Math.max(0, Math.min(idx, flowState.draft.requests.length - 1)) : 'start';
        markDirty(root, ctx);
        renderCanvasOnly(root, ctx);
        renderInspectorOnly(root, ctx);
      };
    }
    if ($('fi-add-json-rule')) {
      $('fi-add-json-rule').onclick = () => {
        if (!req.assert.json) req.assert.json = [];
        req.assert.json.push({ path: '', not_empty: true });
        markDirty(root, ctx);
        renderCanvasOnly(root, ctx);
        renderInspectorOnly(root, ctx);
      };
    }
    insp.querySelectorAll('[data-jpath]').forEach((el) => {
      el.oninput = () => { req.assert.json[Number(el.dataset.jpath)].path = el.value.trim(); markDirty(root, ctx); };
    });
    insp.querySelectorAll('[data-jequals]').forEach((el) => {
      el.oninput = () => {
        const jr = req.assert.json[Number(el.dataset.jequals)];
        const v = el.value;
        if (v === '') delete jr.equals;
        else if (v === 'true') jr.equals = true;
        else if (v === 'false') jr.equals = false;
        else if (!Number.isNaN(Number(v)) && v.trim() !== '') jr.equals = Number(v);
        else jr.equals = v;
        markDirty(root, ctx);
      };
    });
    insp.querySelectorAll('[data-jcontains]').forEach((el) => {
      el.oninput = () => { req.assert.json[Number(el.dataset.jcontains)].contains = el.value; markDirty(root, ctx); };
    });
    insp.querySelectorAll('[data-jdel]').forEach((btn) => {
      btn.onclick = () => {
        req.assert.json.splice(Number(btn.dataset.jdel), 1);
        markDirty(root, ctx);
        renderCanvasOnly(root, ctx);
        renderInspectorOnly(root, ctx);
      };
    });
  }

  function $(id) {
    return document.getElementById(id);
  }

  function renderModalOnly(root, ctx) {
    const modalHost = document.getElementById('flow-modal-host');
    if (!modalHost) return;
    const esc = ctx.esc;

    if (!flowState.modal) {
      modalHost.innerHTML = '';
      return;
    }

    if (flowState.modal === 'picker') {
      const draft = flowState.draft;
      const isAPI = draft && draft.type === 'api';
      const roles = authProfileNames(ctx);
      const profs = (ctx.state.currentProject && ctx.state.currentProject.auth_profiles) || {};
      const recCtx = !isAPI ? resolveRecordContextBeforeIndex(ctx, draft, flowState.insertIdx) : { url: '', role: '' };
      modalHost.innerHTML = `
        <div class="flow-modal-backdrop" id="fm-backdrop">
          <div class="flow-modal" role="dialog" aria-label="Insert Step">
            <div class="flow-modal-head">
              <div>
                <div style="font-size:15px;font-weight:700;">Insert Step after #${flowState.insertIdx}</div>
                <div style="font-size:12px;color:var(--text-muted);">${isAPI ? 'Choose an HTTP request method to add' : 'Choose a step action or record live actions directly in Chrome'}</div>
              </div>
              <button class="icon-btn" id="fm-close">${ctx.ICONS.x}</button>
            </div>
            <div class="flow-modal-body">
              ${!isAPI ? `
                <div class="flow-picker-rec" style="flex-direction:column;align-items:stretch;gap:10px;">
                  <div style="display:flex;align-items:flex-start;justify-content:space-between;gap:12px;flex-wrap:wrap;">
                    <div style="min-width:220px;flex:1;">
                      <div style="font-size:13.5px;font-weight:700;color:var(--text-primary);">Record Steps Live in Chrome</div>
                      <div style="font-size:12px;color:var(--text-secondary);margin-top:2px;">Open Chrome with the active role session, click/fill in your app, and insert captured steps at #${flowState.insertIdx + 1}.</div>
                    </div>
                    <button id="fm-rec-start" class="btn btn-primary" style="flex-shrink:0;">${ctx.ICONS.video} Open Chrome &amp; Record</button>
                  </div>
                  <div class="grid-2" style="gap:10px;">
                    <div class="flow-field">
                      <label class="flow-label" for="fm-rec-role">Chrome Session Role</label>
                      <select id="fm-rec-role" class="input" style="padding:6px 9px;font-size:12px;">
                        <option value="">Public (No Login)</option>
                        ${roles.map((r) => {
                          const p = profs[r] || {};
                          return `<option value="${esc(r)}" ${recCtx.role === r ? 'selected' : ''}>${esc(r)} ${p.session_ready ? '(✓ Session Ready)' : '(Not Logged In)'}</option>`;
                        }).join('')}
                      </select>
                    </div>
                    <div class="flow-field">
                      <label class="flow-label" for="fm-rec-url">Start URL</label>
                      <input id="fm-rec-url" class="input" style="padding:6px 9px;font-size:12px;" value="${esc(recCtx.url)}" placeholder="/" />
                    </div>
                  </div>
                  <div style="margin-top:8px;">
                    <label class="switch-label" style="font-size:11.5px;color:var(--text-secondary);">
                      <input type="checkbox" class="switch-input" id="fm-rec-passwords" />
                      <span class="switch"></span>
                      <span>Record &amp; auto-vault password (.env.local)</span>
                    </label>
                    <div id="fm-rec-pass-warn" class="hidden" style="margin-top:6px;padding:6px 8px;border-radius:6px;background:rgba(245,158,11,0.12);border:1px solid rgba(245,158,11,0.35);color:var(--amber);font-size:11px;">
                      Password otomatis disimpan ke <code>.env.local</code> (gitignored) dan YAML hanya menulis placeholder <code>\${REC_PASS_...}</code>.
                    </div>
                  </div>
                </div>
                ${PICKER_GROUPS.map((grp) => `
                  <div class="flow-picker-group-title">${esc(grp.title)}</div>
                  <div class="flow-picker-grid">
                    ${grp.actions.map((a) => {
                      const info = actionInfo(a);
                      return `<button class="flow-picker-item" data-pick-action="${esc(a)}">
                        <div class="flow-picker-item-title">${esc(info.label)}</div>
                        <div class="flow-picker-item-desc">${esc(info.desc)}</div>
                      </button>`;
                    }).join('')}
                  </div>
                `).join('')}
              ` : `
                <div class="flow-picker-grid">
                  ${['GET', 'POST', 'PUT', 'PATCH', 'DELETE'].map((m) => `
                    <button class="flow-picker-item" data-pick-method="${m}">
                      <div class="flow-picker-item-title">HTTP ${m}</div>
                      <div class="flow-picker-item-desc">Add an ${m} request &amp; response assertion</div>
                    </button>
                  `).join('')}
                </div>
              `}
            </div>
          </div>
        </div>
      `;

      $('fm-close').onclick = () => { flowState.modal = null; renderModalOnly(root, ctx); };
      $('fm-backdrop').onclick = (e) => { if (e.target.id === 'fm-backdrop') { flowState.modal = null; renderModalOnly(root, ctx); } };

      modalHost.querySelectorAll('[data-pick-action]').forEach((b) => {
        b.onclick = () => {
          const step = defaultStepForAction(b.dataset.pickAction);
          const at = Math.max(0, Math.min(flowState.insertIdx, draft.steps.length));
          draft.steps.splice(at, 0, step);
          flowState.selected = at;
          flowState.modal = null;
          markDirty(root, ctx);
          renderModalOnly(root, ctx);
          renderCanvasOnly(root, ctx);
          renderInspectorOnly(root, ctx);
        };
      });

      modalHost.querySelectorAll('[data-pick-method]').forEach((b) => {
        b.onclick = () => {
          const req = defaultRequestForMethod(b.dataset.pickMethod);
          const at = Math.max(0, Math.min(flowState.insertIdx, draft.requests.length));
          draft.requests.splice(at, 0, req);
          flowState.selected = at;
          flowState.modal = null;
          markDirty(root, ctx);
          renderModalOnly(root, ctx);
          renderCanvasOnly(root, ctx);
          renderInspectorOnly(root, ctx);
        };
      });

      if ($('fm-rec-role')) {
        $('fm-rec-role').onchange = (e) => {
          const r = e.target.value;
          const nextURL = resolveRoleDefaultURL(ctx.state.currentProject || {}, r);
          if ($('fm-rec-url') && nextURL) $('fm-rec-url').value = nextURL;
        };
      }
      if ($('fm-rec-passwords')) {
        $('fm-rec-passwords').onchange = (e) => {
          if ($('fm-rec-pass-warn')) $('fm-rec-pass-warn').classList.toggle('hidden', !e.target.checked);
        };
      }

      if ($('fm-rec-start')) {
        $('fm-rec-start').onclick = async () => {
          if (!ctx.state.currentProject) return;
          const pickedRole = $('fm-rec-role') ? $('fm-rec-role').value : '';
          const pickedURL = $('fm-rec-url') ? $('fm-rec-url').value.trim() : '';
          const recCtx = resolveRecordContextBeforeIndex(ctx, draft, flowState.insertIdx);
          try {
            const res = await ctx.api('/api/lite/record/start', {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({
                project: (ctx.projKey ? ctx.projKey(ctx.state.currentProject) : (ctx.state.currentProject.id || ctx.state.currentProject.name)),
                url: pickedURL || recCtx.url,
                auth_profile: pickedRole,
                insert_only: true,
                skip_initial_goto: true,
                case_id: draft.id,
                module: draft.module || 'uat',
                record_passwords: !!($('fm-rec-passwords') && $('fm-rec-passwords').checked),
              }),
            });
            flowState.modal = null;
            flowState.recActive = true;
            flowState.recStopping = false;
            flowState.recSessionId = res.session_id;
            flowState.recInsertIdx = flowState.insertIdx;
            flowState.recSteps = [];
            stopRecordPolling();
            flowState.recPollTimer = setInterval(async () => {
              if (!flowState.recSessionId || flowState.recStopping) return;
              const st = await ctx.api(`/api/lite/record/status/${encodeURIComponent(flowState.recSessionId)}`).catch(() => null);
              if (!st) return;
              if (Array.isArray(st.steps)) {
                flowState.recSteps = st.steps;
              }
              if (st.active === false) {
                flowState.recStopping = true;
                stopRecordPolling();
                try {
                  const stopRes = await ctx.api('/api/lite/record/stop', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ session_id: flowState.recSessionId }),
                  });
                  const captured = Array.isArray(stopRes.steps) ? stopRes.steps : [];
                  flowState.recActive = false;
                  flowState.recStopping = false;
                  flowState.recSessionId = '';
                  flowState.recSteps = [];
                  if (captured.length > 0 && flowState.draft && flowState.draft.type === 'ui') {
                    const at = Math.max(0, Math.min(flowState.recInsertIdx, flowState.draft.steps.length));
                    flowState.draft.steps.splice(at, 0, ...captured);
                    flowState.selected = at;
                    markDirty(root, ctx);
                    const vaultNote = (stopRes.vaulted_keys && stopRes.vaulted_keys.length)
                      ? ` (${stopRes.vaulted_keys.length} secret vaulted to .env.local)`
                      : '';
                    ctx.showToast(`${captured.length} steps inserted into flow${vaultNote}`, 'success');
                  } else {
                    ctx.showToast('No new steps captured', 'error');
                  }
                  renderCanvasOnly(root, ctx);
                  renderInspectorOnly(root, ctx);
                } catch (err) {
                  flowState.recStopping = false;
                  ctx.showToast(err.message, 'error');
                }
                return;
              }
              renderCanvasOnly(root, ctx);
            }, 900);
            renderModalOnly(root, ctx);
            renderCanvasOnly(root, ctx);
          } catch (err) {
            ctx.showToast(err.message, 'error');
          }
        };
      }
      return;
    }

    if (flowState.modal === 'create') {
      const roles = authProfileNames(ctx);
      const modules = Array.from(new Set((ctx.state.cases || []).map((c) => c.module).filter(Boolean))).sort();
      modalHost.innerHTML = `
        <div class="flow-modal-backdrop" id="fm-backdrop">
          <div class="flow-modal" role="dialog" aria-label="Create New Test Flow" style="max-width:540px;">
            <div class="flow-modal-head">
              <div>
                <div style="font-size:15px;font-weight:700;">Create New Test Flow</div>
                <div style="font-size:12px;color:var(--text-muted);">Automatically creates a clean YAML spec in the active project</div>
              </div>
              <button class="icon-btn" id="fm-close">${ctx.ICONS.x}</button>
            </div>
            <div class="flow-modal-body stack-3">
              <div class="flow-field">
                <label class="flow-label">Flow Title</label>
                <input id="fc-name" class="input" placeholder="e.g. Create Procurement Package EP2027" />
              </div>
              <div class="grid-2" style="gap:10px;">
                <div class="flow-field">
                  <label class="flow-label">Test Type</label>
                  <select id="fc-type" class="input">
                    <option value="ui">UI Web (Chrome Browser)</option>
                    <option value="api">API Endpoint (HTTP/JSON)</option>
                  </select>
                </div>
                <div class="flow-field">
                  <label class="flow-label">Module / Feature</label>
                  <input id="fc-module" class="input" list="fc-mod-list" value="uat" />
                  <datalist id="fc-mod-list">${modules.map((m) => `<option value="${esc(m)}"></option>`).join('')}</datalist>
                </div>
              </div>
              <div class="grid-2" style="gap:10px;">
                <div class="flow-field">
                  <label class="flow-label">Initial Login Role (for UI)</label>
                  <select id="fc-auth" class="input">
                    <option value="">Public (No Login)</option>
                    ${roles.map((r) => `<option value="${esc(r)}">${esc(r)}</option>`).join('')}
                  </select>
                </div>
                <div class="flow-field">
                  <label class="flow-label">Start URL</label>
                  <input id="fc-url" class="input" value="/" placeholder="/" />
                </div>
              </div>
              <div class="flow-field">
                <label class="flow-label">Expected Outcome</label>
                <input id="fc-expected" class="input" placeholder="e.g. Page renders cleanly without issues" />
              </div>
              <div class="flow-field">
                <label class="flow-label">Case ID (auto-generated from title)</label>
                <input id="fc-id" class="input font-mono" placeholder="auto_from_title" />
              </div>
              <div style="display:flex;justify-content:flex-end;gap:8px;margin-top:6px;">
                <button class="btn btn-outline" id="fc-cancel">Cancel</button>
                <button class="btn btn-primary" id="fc-submit">${ctx.ICONS.plus} Create Flow</button>
              </div>
            </div>
          </div>
        </div>
      `;

      const close = () => { flowState.modal = null; renderModalOnly(root, ctx); };
      $('fm-close').onclick = close;
      $('fc-cancel').onclick = close;
      $('fm-backdrop').onclick = (e) => { if (e.target.id === 'fm-backdrop') close(); };
      $('fc-name').oninput = (e) => {
        if (!$('fc-id').dataset.touched) {
          $('fc-id').value = slugifyID(e.target.value);
        }
      };
      $('fc-id').oninput = () => { $('fc-id').dataset.touched = '1'; };
      $('fc-url').oninput = () => { $('fc-url').dataset.touched = '1'; };
      $('fc-auth').onchange = (e) => {
        if ($('fc-url').dataset.touched) return;
        const prof = (ctx.state.currentProject && ctx.state.currentProject.auth_profiles) ? ctx.state.currentProject.auth_profiles[e.target.value] : null;
        if (prof && prof.check_url) $('fc-url').value = prof.check_url;
        else if (!e.target.value) $('fc-url').value = '/';
      };
      $('fc-submit').onclick = async () => {
        const name = $('fc-name').value.trim();
        if (!name) { ctx.showToast('Flow title is required', 'error'); return; }
        const type = $('fc-type').value;
        const url = $('fc-url').value.trim() || '/';
        const id = $('fc-id').value.trim() || slugifyID(name);
        const mod = $('fc-module').value.trim() || 'general';
        const auth = type === 'ui' ? $('fc-auth').value : '';
        const expected = $('fc-expected').value.trim() || 'Completes cleanly without errors.';

        const payloadCase = {
          id,
          name,
          module: mod,
          type,
          tags: ['uat'],
          auth_profile: auth || undefined,
          expected_result: expected,
        };
        if (type === 'api') {
          payloadCase.requests = [{ name: `GET ${url}`, method: 'GET', url, assert: { status: 200 } }];
        } else {
          payloadCase.steps = [
            { name: `Open ${url}`, action: 'goto', url, capture: true },
            { name: 'Check Clean Page', action: 'assert_no_dom_errors' },
          ];
        }
        try {
          const pKey = ctx.projKey ? ctx.projKey(ctx.state.currentProject) : (ctx.state.currentProject.id || ctx.state.currentProject.name);
          const created = await ctx.api(`/api/lite/projects/${encodeURIComponent(pKey)}/cases`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ case: payloadCase }),
          });
          flowState.modal = null;
          flowState.dirty = false;
          ctx.showToast(`Flow "${created.name}" created`, 'success');
          await ctx.selectProject(pKey);
          ctx.navigate(`#/flow/${encodeURIComponent(created.id)}`);
        } catch (err) {
          ctx.showToast(err.message, 'error');
        }
      };
      return;
    }

    if (flowState.modal === 'delete' && flowState.draft) {
      const d = flowState.draft;
      const targetID = flowState.caseId || d.id;
      modalHost.innerHTML = `
        <div class="flow-modal-backdrop" id="fm-backdrop">
          <div class="flow-modal" role="dialog" aria-label="Delete Scenario" style="max-width:460px;">
            <div class="flow-modal-head">
              <div style="font-size:15px;font-weight:700;color:var(--rose);">Delete Test Scenario?</div>
              <button class="icon-btn" id="fm-close">${ctx.ICONS.x}</button>
            </div>
            <div class="flow-modal-body stack-3">
              <p style="margin:0;font-size:13px;">Scenario <strong>${esc(d.name || targetID)}</strong> (<code class="font-mono">${esc(targetID)}</code>) will be permanently removed from this project's YAML specs.</p>
              ${d.file_path ? `<div class="font-mono" style="font-size:11px;color:var(--text-muted);padding:8px 10px;border-radius:6px;background:var(--bg-subtle);border:1px solid var(--border);word-break:break-all;">${esc(d.file_path)}</div>` : ''}
              <div style="display:flex;justify-content:flex-end;gap:8px;margin-top:6px;">
                <button class="btn btn-outline" id="fd-cancel">Cancel</button>
                <button class="btn btn-danger" id="fd-confirm">${FLOW_ICONS.trash} Yes, Delete Scenario</button>
              </div>
            </div>
          </div>
        </div>
      `;
      const close = () => { flowState.modal = null; renderModalOnly(root, ctx); };
      $('fm-close').onclick = close;
      $('fd-cancel').onclick = close;
      $('fm-backdrop').onclick = (e) => { if (e.target.id === 'fm-backdrop') close(); };
      $('fd-confirm').onclick = async () => {
        try {
          const pKey = ctx.projKey ? ctx.projKey(ctx.state.currentProject) : (ctx.state.currentProject.id || ctx.state.currentProject.name);
          await ctx.api(`/api/lite/projects/${encodeURIComponent(pKey)}/cases/${encodeURIComponent(targetID)}`, {
            method: 'DELETE',
          });
          flowState.modal = null;
          flowState.dirty = false;
          flowState.caseId = '';
          renderModalOnly(root, ctx);
          ctx.showToast(`Scenario "${targetID}" deleted`, 'success');
          await ctx.selectProject(pKey);
          const next = ctx.state.cases[0];
          ctx.navigate(next ? `#/flow/${encodeURIComponent(next.id)}` : '#/flow');
        } catch (err) {
          ctx.showToast(err.message, 'error');
        }
      };
    }
  }

  async function saveDraft(root, ctx) {
    const d = flowState.draft;
    if (!d || !ctx.state.currentProject) return false;
    const origId = flowState.caseId;
    try {
      const pKey = ctx.projKey ? ctx.projKey(ctx.state.currentProject) : (ctx.state.currentProject.id || ctx.state.currentProject.name);
      const saved = await ctx.api(`/api/lite/projects/${encodeURIComponent(pKey)}/cases/${encodeURIComponent(origId)}`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(d),
      });
      flowState.caseId = saved.id;
      flowState.draft = clone(saved);
      flowState.snapshot = JSON.stringify(flowState.draft);
      flowState.dirty = false;
      ctx.showToast(`Flow "${saved.name}" saved to YAML`, 'success');
      if (saved.id !== origId) {
        await ctx.selectProject(pKey);
        ctx.navigate(`#/flow/${encodeURIComponent(saved.id)}`);
      } else {
        await ctx.selectProject(pKey);
      }
      return true;
    } catch (err) {
      ctx.showToast(err.message, 'error');
      return false;
    }
  }

  function renderFlowBuilder(root, ctx) {
    const esc = ctx.esc;
    const cases = ctx.state.cases || [];
    loadCaseIntoDraft(cases, ctx.state.flowCaseId);

    if (flowState.pendingCreateOpen) {
      flowState.pendingCreateOpen = false;
      flowState.modal = 'create';
    }

    const q = flowState.searchCase.toLowerCase();
    const filteredList = q
      ? cases.filter((c) => `${c.id} ${c.name} ${c.module || ''}`.toLowerCase().includes(q))
      : cases;
    if (flowState.draft && !filteredList.some((c) => c.id === flowState.draft.id)) {
      filteredList.unshift(flowState.draft);
    }

    root.innerHTML = `
      <div class="stack-4 reveal">
        <div class="page-header">
          <div>
            <h1 class="page-title">Visual Flow Builder</h1>
            <p class="page-sub">Inspect and edit test steps visually from start to finish — without editing YAML manually</p>
          </div>
          <div class="header-actions">
            <button id="flow-btn-new" class="btn btn-outline">${ctx.ICONS.plus} New Flow</button>
            ${flowState.draft ? `
              <button id="flow-btn-dup" class="btn btn-outline">${FLOW_ICONS.copy} Duplicate</button>
              <button id="flow-btn-del" class="btn btn-outline" style="color:var(--rose);border-color:var(--rose-border);">${FLOW_ICONS.trash} Delete</button>
            ` : ''}
          </div>
        </div>

        <div class="flow-topbar">
          <div class="flow-topbar-left">
            <input id="flow-case-search" class="input" style="width:170px;padding:6px 10px;font-size:12px;" placeholder="Filter flows..." value="${esc(flowState.searchCase)}" />
            <div class="select-shell select-shell-md flow-case-select-wrap">
              <select id="flow-case-select" class="select-clean" ${cases.length === 0 ? 'disabled' : ''}>
                ${filteredList.length === 0
                  ? '<option value="">No scenarios yet</option>'
                  : filteredList.map((c) => `<option value="${esc(c.id)}" ${flowState.draft && c.id === flowState.draft.id ? 'selected' : ''}>${esc(c.name || c.id)} (${esc(c.id)})</option>`).join('')}
              </select>
              ${ctx.ICONS.chevron}
            </div>
            <span id="flow-dirty-pill" class="flow-dirty-pill" style="display:${flowState.dirty ? 'inline-flex' : 'none'};">Unsaved changes</span>
          </div>
          ${flowState.draft ? `
            <div class="flow-topbar-right">
              <button id="flow-btn-yaml" class="btn btn-outline btn-xs">${ctx.ICONS.fileText} YAML Mode</button>
              <button id="flow-btn-revert" class="btn btn-outline btn-xs" ${flowState.dirty ? '' : 'disabled'}>Discard</button>
              <button id="flow-btn-save" class="btn btn-outline" ${flowState.dirty ? '' : 'disabled'}>${flowState.dirty ? 'Save Changes' : 'Saved'}</button>
              <button id="flow-btn-run" class="btn btn-primary">${ctx.ICONS.play} Run Flow</button>
              ${flowState.draft.type !== 'api' ? `<button id="flow-btn-uat" class="btn btn-outline" title="Run visibly in local Chrome">${ctx.ICONS.eye} Watch UAT</button>` : ''}
            </div>
          ` : ''}
        </div>

        <div class="flow-split">
          <div class="flow-canvas-panel" id="flow-canvas-host"></div>
          <div class="flow-inspector" id="flow-inspector"></div>
        </div>
      </div>
    `;

    renderCanvasOnly(root, ctx);
    renderInspectorOnly(root, ctx);
    renderModalOnly(root, ctx);

    $('flow-btn-new').onclick = () => {
      if (!ctx.state.currentProject) { ctx.showToast('Select a project first', 'error'); return; }
      flowState.modal = 'create';
      renderModalOnly(root, ctx);
    };

    if ($('flow-case-search')) {
      $('flow-case-search').oninput = (e) => {
        flowState.searchCase = e.target.value;
        const sel = $('flow-case-select');
        if (!sel) return;
        const nq = flowState.searchCase.toLowerCase();
        const nextList = nq
          ? cases.filter((c) => `${c.id} ${c.name} ${c.module || ''}`.toLowerCase().includes(nq))
          : cases;
        if (flowState.draft && !nextList.some((c) => c.id === flowState.draft.id)) {
          nextList.unshift(flowState.draft);
        }
        sel.innerHTML = nextList.length === 0
          ? '<option value="">No scenarios yet</option>'
          : nextList.map((c) => `<option value="${esc(c.id)}" ${flowState.draft && c.id === flowState.draft.id ? 'selected' : ''}>${esc(c.name || c.id)} (${esc(c.id)})</option>`).join('');
      };
    }

    if ($('flow-case-select')) {
      $('flow-case-select').onchange = (e) => {
        const nextId = e.target.value;
        flowState.dirty = false;
        ctx.navigate(`#/flow/${encodeURIComponent(nextId)}`);
      };
    }

    if ($('flow-btn-dup')) {
      $('flow-btn-dup').onclick = async () => {
        if (!flowState.draft || !ctx.state.currentProject) return;
        try {
          const pKey = ctx.projKey ? ctx.projKey(ctx.state.currentProject) : (ctx.state.currentProject.id || ctx.state.currentProject.name);
          const cloned = await ctx.api(`/api/lite/projects/${encodeURIComponent(pKey)}/cases/${encodeURIComponent(flowState.caseId)}/duplicate`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: '{}',
          });
          flowState.dirty = false;
          ctx.showToast(`Flow duplicated as "${cloned.id}"`, 'success');
          await ctx.selectProject(pKey);
          ctx.navigate(`#/flow/${encodeURIComponent(cloned.id)}`);
        } catch (err) {
          ctx.showToast(err.message, 'error');
        }
      };
    }

    if ($('flow-btn-del')) {
      $('flow-btn-del').onclick = () => {
        flowState.modal = 'delete';
        renderModalOnly(root, ctx);
      };
    }

    if ($('flow-btn-revert')) {
      $('flow-btn-revert').onclick = () => {
        if (!flowState.snapshot) return;
        flowState.draft = JSON.parse(flowState.snapshot);
        flowState.dirty = false;
        updateTopbarStatus(root, ctx);
        renderCanvasOnly(root, ctx);
        renderInspectorOnly(root, ctx);
        ctx.showToast('Changes discarded', 'success');
      };
    }

    if ($('flow-btn-save')) {
      $('flow-btn-save').onclick = () => saveDraft(root, ctx);
    }

    if ($('flow-btn-yaml')) {
      $('flow-btn-yaml').onclick = () => {
        if (flowState.dirty) {
          ctx.showToast('Save or discard visual changes before opening YAML mode', 'error');
          return;
        }
        if (flowState.draft && flowState.draft.file_path) {
          ctx.openSpecEditorDrawer(flowState.draft.file_path, flowState.draft.id);
        }
      };
    }

    if ($('flow-btn-run')) {
      $('flow-btn-run').onclick = async () => {
        if (flowState.dirty) {
          const ok = await saveDraft(root, ctx);
          if (!ok) return;
        }
        ctx.startRun({ case_id: flowState.draft.id });
      };
    }

    if ($('flow-btn-uat')) {
      $('flow-btn-uat').onclick = async () => {
        if (flowState.dirty) {
          const ok = await saveDraft(root, ctx);
          if (!ok) return;
        }
        ctx.startRun({ case_id: flowState.draft.id, uat_mode: true });
      };
    }
  }

  function renderRunFlowView(container, ctx) {
    if (!container || !ctx.curCase) return;
    const esc = ctx.esc;
    const curCase = ctx.curCase;
    const specCase = ctx.specCase || null;
    const execSteps = curCase.steps || [];
    const curStepIdx = ctx.curStepIdx || 0;
    const specSteps = specCase && specCase.type !== 'api' ? (specCase.steps || []) : [];

    let html = `<div class="run-flow-canvas">`;

    html += `
      <div class="flow-node flow-node-start cat-start" style="cursor:default;">
        <div class="flow-node-head">
          <div class="flow-node-title-row">
            <span class="flow-type-badge cat-assert">START TEST</span>
            ${specCase && specCase.auth_profile ? `<span class="flow-type-badge cat-role">${FLOW_ICONS.user} ${esc(specCase.auth_profile)}</span>` : ''}
          </div>
          <span class="tabular" style="font-size:11px;color:var(--text-muted);">${execSteps.length} steps executed</span>
        </div>
        <div class="flow-node-title">${esc(curCase.name || curCase.id)}</div>
      </div>
      <div class="run-flow-edge ${execSteps[0] ? (execSteps[0].status === 'passed' ? 'pass' : 'fail') : ''}"></div>
    `;

    if (execSteps.length === 0) {
      html += `<div class="empty-state" style="padding:24px;">No execution steps recorded yet.</div>`;
    } else {
      execSteps.forEach((s, idx) => {
        const isPass = s.status === 'passed';
        const info = actionInfo(s.action);
        const shotURL = s.screenshot ? ctx.artifactURL(ctx.run.id, s.screenshot) : '';
        html += `
          <button type="button" class="run-flow-node ${isPass ? 'pass' : 'fail'} ${idx === curStepIdx ? 'selected' : ''}" data-sel-flow-step="${idx}">
            <div class="flow-node-head">
              <div class="flow-node-title-row">
                <span class="flow-step-num">#${s.index}</span>
                <span class="flow-type-badge cat-${s.action === 'switch_auth' ? 'role' : info.cat}">${esc(info.label)}</span>
                <span class="badge ${isPass ? 'badge-done' : 'badge-failed'}">${isPass ? 'Passed' : 'Failed'}</span>
              </div>
              <span class="tabular" style="font-size:11px;color:var(--text-muted);">${s.duration_ms}ms</span>
            </div>
            <div class="flow-node-title">${esc(s.name)}</div>
            ${s.target ? `<div class="flow-node-sub">${esc(s.target)}</div>` : ''}
            ${s.error ? `<div class="alert-card danger" style="margin-top:8px;font-size:11.5px;padding:7px 9px;">${esc(s.error)}</div>` : ''}
            ${shotURL ? `<img class="run-flow-thumb" src="${shotURL}" data-zoom="${shotURL}" alt="Step ${s.index} Evidence" />` : ''}
          </button>
          <div class="run-flow-edge ${isPass ? 'pass' : 'fail'}"></div>
        `;
      });

      if (curCase.status !== 'passed' && specSteps.length > execSteps.length) {
        for (let k = execSteps.length; k < specSteps.length; k++) {
          const sp = specSteps[k];
          const info = actionInfo(sp.action);
          html += `
            <div class="run-flow-node skipped">
              <div class="flow-node-head">
                <div class="flow-node-title-row">
                  <span class="flow-step-num">#${k + 1}</span>
                  <span class="flow-type-badge cat-${info.cat}">${esc(info.label)}</span>
                  <span class="badge">Skipped</span>
                </div>
              </div>
              <div class="flow-node-title">${esc(sp.name || info.label)}</div>
              <div class="flow-node-sub">${esc(summarizeStep(sp))}</div>
            </div>
            <div class="run-flow-edge"></div>
          `;
        }
      }
    }

    const overallPass = curCase.status === 'passed';
    html += `
      <div class="flow-node flow-node-end" style="cursor:default;">
        <div class="flow-node-head">
          <div class="flow-node-title-row">
            <span class="flow-type-badge ${overallPass ? 'cat-assert' : ''}">END</span>
            <span class="badge ${overallPass ? 'badge-done' : 'badge-failed'}">${overallPass ? 'Flow Passed' : 'Flow Failed'}</span>
          </div>
        </div>
        ${specCase && specCase.expected_result ? `<div class="flow-node-sub" style="margin-top:6px;">Expected: ${esc(specCase.expected_result)}</div>` : ''}
      </div>
    </div>`;

    container.innerHTML = html;
    container.querySelectorAll('[data-sel-flow-step]').forEach((b) => {
      b.onclick = (e) => {
        if (e.target && e.target.dataset && e.target.dataset.zoom) return;
        ctx.onSelectStep(Number(b.dataset.selFlowStep));
      };
    });
  }

  function openDeleteCaseModal(caseObj, ctx, onDeleted) {
    const modalHost = document.getElementById('flow-modal-host');
    if (!modalHost || !caseObj || !ctx.state.currentProject) return;
    const esc = ctx.esc;
    modalHost.innerHTML = `
      <div class="flow-modal-backdrop" id="fm-backdrop">
        <div class="flow-modal" role="dialog" aria-label="Delete Scenario" style="max-width:460px;">
          <div class="flow-modal-head">
            <div style="font-size:15px;font-weight:700;color:var(--rose);">Delete Test Scenario?</div>
            <button class="icon-btn" id="fm-close">${ctx.ICONS.x}</button>
          </div>
          <div class="flow-modal-body stack-3">
            <p style="margin:0;font-size:13px;">Scenario <strong>${esc(caseObj.name || caseObj.id)}</strong> (<code class="font-mono">${esc(caseObj.id)}</code>) will be permanently deleted from this project's YAML files.</p>
            ${caseObj.file_path ? `<div class="font-mono" style="font-size:11px;color:var(--text-muted);padding:8px 10px;border-radius:6px;background:var(--bg-subtle);border:1px solid var(--border);word-break:break-all;">${esc(caseObj.file_path)}</div>` : ''}
            <div style="display:flex;justify-content:flex-end;gap:8px;margin-top:6px;">
              <button class="btn btn-outline" id="fd-cancel">Cancel</button>
              <button class="btn btn-danger" id="fd-confirm">${FLOW_ICONS.trash} Yes, Delete Scenario</button>
            </div>
          </div>
        </div>
      </div>
    `;
    $('fm-close').onclick = closeModal;
    $('fd-cancel').onclick = closeModal;
    $('fm-backdrop').onclick = (e) => { if (e.target.id === 'fm-backdrop') closeModal(); };
    $('fd-confirm').onclick = async () => {
      try {
        const pKey = ctx.projKey ? ctx.projKey(ctx.state.currentProject) : (ctx.state.currentProject.id || ctx.state.currentProject.name);
        await ctx.api(`/api/lite/projects/${encodeURIComponent(pKey)}/cases/${encodeURIComponent(caseObj.id)}`, {
          method: 'DELETE',
        });
        closeModal();
        if (flowState.caseId === caseObj.id) {
          flowState.caseId = '';
          flowState.draft = null;
          flowState.dirty = false;
        }
        ctx.showToast(`Scenario "${caseObj.id}" deleted`, 'success');
        await ctx.selectProject(pKey);
        if (typeof onDeleted === 'function') onDeleted();
      } catch (err) {
        ctx.showToast(err.message, 'error');
      }
    };
  }

  window.GoTestFlow = {
    renderFlowBuilder,
    renderRunFlowView,
    openCreateModal,
    openDeleteCaseModal,
    closeModal,
    cleanup,
  };
})();
