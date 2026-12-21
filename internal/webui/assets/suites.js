(() => {
  'use strict';

  const suiteState = {
    suiteId: '',
    snapshot: '',
    draft: null,
    dirty: false,
    dragIdx: null,
    catalogQuery: '',
    catalogModule: '',
    catalogType: 'all',
    modal: null, // null | 'create' | 'delete'
    prefillCaseIDs: [],
    pendingCreateOpen: false,
  };

  const ICONS = {
    grip: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><circle cx="9" cy="6" r="1"/><circle cx="9" cy="12" r="1"/><circle cx="9" cy="18" r="1"/><circle cx="15" cy="6" r="1"/><circle cx="15" cy="12" r="1"/><circle cx="15" cy="18" r="1"/></svg>`,
    up: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="m18 15-6-6-6 6"/></svg>`,
    down: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg>`,
    trash: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18"/><path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6"/><path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2"/></svg>`,
    user: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/></svg>`,
    layers: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m12.83 2.18a2 2 0 0 0-1.66 0L2.6 6.08a1 1 0 0 0 0 1.83l8.58 3.91a2 2 0 0 0 1.66 0l8.58-3.9a1 1 0 0 0 0-1.83Z"/><path d="m22 17.65-9.17 4.16a2 2 0 0 1-1.66 0L2 17.65"/><path d="m22 12.65-9.17 4.16a2 2 0 0 1-1.66 0L2 12.65"/></svg>`,
  };

  function $(id) {
    return document.getElementById(id);
  }

  function clone(obj) {
    return obj ? JSON.parse(JSON.stringify(obj)) : null;
  }

  function slugifyID(text) {
    const clean = String(text || '').toLowerCase().replace(/[^a-z0-9]+/g, '_').replace(/^_+|_+$/g, '');
    return clean || `suite_${Date.now().toString().slice(-4)}`;
  }

  function closeModal() {
    suiteState.modal = null;
    const mh = $('flow-modal-host');
    if (mh) mh.innerHTML = '';
  }

  function cleanup() {
    closeModal();
  }

  function openCreateSuiteWithCases(caseIDs) {
    suiteState.prefillCaseIDs = Array.isArray(caseIDs) ? caseIDs.filter(Boolean) : [];
    suiteState.pendingCreateOpen = true;
  }

  function lastResultMap(ctx) {
    const map = {};
    const runs = (ctx.state && ctx.state.runs) || [];
    for (let i = runs.length - 1; i >= 0; i--) {
      const r = runs[i];
      if (!r.result || !r.result.cases) continue;
      for (const c of r.result.cases) map[c.id] = c;
    }
    return map;
  }

  function loadSuiteIntoDraft(suites, requestedId) {
    if (!suites || suites.length === 0) {
      suiteState.suiteId = '';
      suiteState.draft = null;
      suiteState.snapshot = '';
      suiteState.dirty = false;
      return;
    }
    const target = suites.find((s) => s.id === requestedId) || suites.find((s) => s.id === suiteState.suiteId) || suites[0];
    if (!suiteState.dirty || target.id !== suiteState.suiteId) {
      suiteState.suiteId = target.id;
      suiteState.draft = clone(target);
      if (!Array.isArray(suiteState.draft.case_ids)) suiteState.draft.case_ids = [];
      suiteState.snapshot = JSON.stringify(suiteState.draft);
      suiteState.dirty = false;
    }
  }

  function markDirty(root) {
    if (!suiteState.draft) return;
    suiteState.dirty = JSON.stringify(suiteState.draft) !== suiteState.snapshot;
    const pill = root.querySelector('#suite-dirty-pill');
    const btnRevert = root.querySelector('#suite-btn-revert');
    const btnSave = root.querySelector('#suite-btn-save');
    if (pill) pill.style.display = suiteState.dirty ? 'inline-flex' : 'none';
    if (btnRevert) btnRevert.disabled = !suiteState.dirty;
    if (btnSave) {
      btnSave.disabled = !suiteState.dirty;
      btnSave.textContent = suiteState.dirty ? 'Save Suite' : 'Saved';
    }
    const sel = root.querySelector('#suite-select');
    if (sel) {
      const opt = sel.querySelector(`option[value="${CSS.escape(suiteState.suiteId)}"]`);
      if (opt) opt.textContent = `${suiteState.draft.name || suiteState.draft.id} (${suiteState.draft.case_ids.length} flows)`;
    }
  }

  function countStepsForCase(c) {
    if (!c) return 0;
    return c.type === 'api' ? (c.requests || []).length : (c.steps || []).length;
  }

  function reorderChain(root, ctx, fromIdx, toInsertIdx) {
    const ids = suiteState.draft && suiteState.draft.case_ids;
    if (!ids || fromIdx < 0 || fromIdx >= ids.length) return;
    let target = toInsertIdx;
    if (target > fromIdx) target--;
    if (target === fromIdx || target < 0 || target >= ids.length) return;
    const [moved] = ids.splice(fromIdx, 1);
    ids.splice(target, 0, moved);
    markDirty(root);
    renderChainOnly(root, ctx);
    renderCatalogListOnly(root, ctx);
  }

  function renderChainOnly(root, ctx) {
    const host = root.querySelector('#suite-chain-host');
    if (!host) return;
    const esc = ctx.esc;
    const draft = suiteState.draft;
    const cases = (ctx.state && ctx.state.cases) || [];
    const byID = {};
    cases.forEach((c) => { byID[c.id] = c; });
    const statusMap = lastResultMap(ctx);

    if (!draft) {
      host.innerHTML = `
        <div class="empty-state" style="padding:56px 24px;">
          <div class="empty-icon">${ICONS.layers}</div>
          <div style="font-size:14px;font-weight:700;">No Test Suites Yet</div>
          <div style="font-size:12.5px;color:var(--text-muted);max-width:380px;margin:6px auto 16px;">
            Combine multiple scenarios into a single ordered sequence (e.g. PPK → BPPBJ → UPPBJ → Pokja) and run them in one click.
          </div>
          <button id="suite-empty-new" class="btn btn-primary">${ctx.ICONS.plus} Create First Suite</button>
        </div>
      `;
      const btn = host.querySelector('#suite-empty-new');
      if (btn) {
        btn.onclick = () => {
          suiteState.modal = 'create';
          renderModalOnly(root, ctx);
        };
      }
      return;
    }

    const totalSteps = draft.case_ids.reduce((acc, cid) => acc + countStepsForCase(byID[cid]), 0);
    const hasUI = draft.case_ids.some((cid) => byID[cid] && byID[cid].type !== 'api');

    let html = `
      <div class="flow-canvas">
        <div class="flow-node flow-node-start cat-start" style="cursor:default;">
          <div class="flow-node-head">
            <div class="flow-node-title-row">
              <span class="flow-type-badge cat-assert">START SUITE</span>
              <span class="badge">${draft.case_ids.length} flows</span>
              <span class="badge">${totalSteps} total steps</span>
            </div>
            <span class="font-mono" style="font-size:11px;color:var(--text-muted);">${esc(draft.id)}</span>
          </div>
          <div class="stack-2" style="margin-top:10px;">
            <div class="flow-field">
              <label class="flow-label">Suite Name</label>
              <input id="suite-name-input" class="input" value="${esc(draft.name || '')}" placeholder="e.g. EP2027 End-to-End Regression Suite" />
            </div>
            <div class="flow-field">
              <label class="flow-label">Description (Optional)</label>
              <input id="suite-desc-input" class="input" value="${esc(draft.description || '')}" placeholder="Notes describing this test suite..." />
            </div>
            <label style="display:flex;align-items:center;gap:8px;font-size:12px;cursor:pointer;padding-top:2px;">
              <input id="suite-failfast" type="checkbox" ${draft.fail_fast ? 'checked' : ''} />
              <span><strong>Stop on Fail</strong> — Halt remaining flows if any scenario fails</span>
            </label>
          </div>
        </div>
        <div class="flow-edge" data-sedge="0"></div>
    `;

    if (draft.case_ids.length === 0) {
      html += `
        <div class="flow-node" style="cursor:default;text-align:center;border-style:dashed;">
          <div style="font-weight:600;">No scenarios in this suite yet</div>
          <div style="font-size:12px;color:var(--text-muted);margin-top:4px;">Click <strong>+ Add</strong> in the Scenario Catalog on the right to append flows.</div>
        </div>
        <div class="flow-edge" data-sedge="0"></div>
      `;
    } else {
      draft.case_ids.forEach((cid, idx) => {
        const c = byID[cid];
        const last = statusMap[cid];
        const isMissing = !c;
        const isAPI = c && c.type === 'api';
        const stepCount = countStepsForCase(c);
        html += `
          <div class="flow-node ${isMissing ? '' : (isAPI ? 'cat-api' : (c.auth_profile ? 'cat-role' : 'cat-nav'))}" data-sidx="${idx}" draggable="true" style="cursor:default;">
            <div class="flow-node-head">
              <div class="flow-node-title-row">
                <span class="flow-drag-handle" title="Drag to reorder">${ICONS.grip}</span>
                <span class="flow-step-num">#${idx + 1}</span>
                ${isMissing
                  ? `<span class="badge badge-failed">Scenario Missing</span>`
                  : `<span class="flow-type-badge ${isAPI ? 'cat-api' : 'cat-nav'}">${isAPI ? 'API' : 'UI'}</span>`
                }
                ${c && c.auth_profile ? `<span class="flow-type-badge cat-role">${ICONS.user} ${esc(c.auth_profile)}</span>` : ''}
                ${last ? ctx.statusBadge(last.status) : ''}
              </div>
              <div class="flow-node-actions">
                <button class="flow-icon-btn" data-smove-up="${idx}" title="Move up" ${idx === 0 ? 'disabled' : ''}>${ICONS.up}</button>
                <button class="flow-icon-btn" data-smove-down="${idx}" title="Move down" ${idx === draft.case_ids.length - 1 ? 'disabled' : ''}>${ICONS.down}</button>
                ${!isMissing ? `<button class="btn btn-outline btn-xs" data-sopen="${esc(cid)}" title="Open in Flow Builder">Edit Flow</button>` : ''}
                <button class="flow-icon-btn danger" data-srem="${idx}" title="Remove from suite">${ICONS.trash}</button>
              </div>
            </div>
            <div class="flow-node-title">${esc(isMissing ? cid : (c.name || c.id))}</div>
            <div class="flow-node-sub">
              ${isMissing
                ? 'Scenario not found in cases/ (may have been deleted or renamed).'
                : `${c.module ? `Module: ${esc(c.module)} • ` : ''}${stepCount} steps • <span class="font-mono">${esc(c.id)}</span>`
              }
            </div>
          </div>
          <div class="flow-edge" data-sedge="${idx + 1}"></div>
        `;
      });
    }

    html += `
        <div class="flow-node flow-node-end cat-end" style="cursor:default;">
          <div class="flow-node-head">
            <div class="flow-node-title-row">
              <span class="flow-type-badge">END SUITE</span>
              <span class="badge">${draft.fail_fast ? 'Stop on Fail Active' : 'Continue All Flows'}</span>
            </div>
          </div>
          <div class="flow-node-sub" style="margin-top:6px;">
            Flows execute strictly in order from #1 through #${draft.case_ids.length}.
          </div>
        </div>
      </div>
    `;

    host.innerHTML = html;

    const btnUAT = root.querySelector('#suite-btn-uat');
    if (btnUAT) btnUAT.style.display = hasUI ? '' : 'none';

    const nameInp = host.querySelector('#suite-name-input');
    if (nameInp) {
      nameInp.oninput = (e) => {
        draft.name = e.target.value;
        markDirty(root);
      };
    }
    const descInp = host.querySelector('#suite-desc-input');
    if (descInp) {
      descInp.oninput = (e) => {
        draft.description = e.target.value;
        markDirty(root);
      };
    }
    const ffInp = host.querySelector('#suite-failfast');
    if (ffInp) {
      ffInp.onchange = (e) => {
        draft.fail_fast = e.target.checked;
        markDirty(root);
        renderChainOnly(root, ctx);
      };
    }

    host.querySelectorAll('[data-smove-up]').forEach((b) => {
      b.onclick = () => {
        const idx = Number(b.dataset.smoveUp);
        if (idx > 0) reorderChain(root, ctx, idx, idx - 1);
      };
    });
    host.querySelectorAll('[data-smove-down]').forEach((b) => {
      b.onclick = () => {
        const idx = Number(b.dataset.smoveDown);
        reorderChain(root, ctx, idx, idx + 2);
      };
    });
    host.querySelectorAll('[data-sopen]').forEach((b) => {
      b.onclick = () => ctx.navigate(`#/flow/${encodeURIComponent(b.dataset.sopen)}`);
    });
    host.querySelectorAll('[data-srem]').forEach((b) => {
      b.onclick = () => {
        draft.case_ids.splice(Number(b.dataset.srem), 1);
        markDirty(root);
        renderChainOnly(root, ctx);
        renderCatalogListOnly(root, ctx);
      };
    });

    host.querySelectorAll('.flow-node[data-sidx]').forEach((node) => {
      node.ondragstart = (e) => {
        suiteState.dragIdx = Number(node.dataset.sidx);
        node.classList.add('dragging');
        if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move';
      };
      node.ondragend = () => {
        suiteState.dragIdx = null;
        node.classList.remove('dragging');
        host.querySelectorAll('.drop-active').forEach((x) => x.classList.remove('drop-active'));
      };
    });
    host.querySelectorAll('.flow-edge[data-sedge]').forEach((edge) => {
      edge.ondragover = (e) => {
        if (suiteState.dragIdx == null) return;
        e.preventDefault();
        edge.classList.add('drop-active');
      };
      edge.ondragleave = () => edge.classList.remove('drop-active');
      edge.ondrop = (e) => {
        e.preventDefault();
        edge.classList.remove('drop-active');
        if (suiteState.dragIdx == null) return;
        const fromIdx = suiteState.dragIdx;
        const edgeIdx = Number(edge.dataset.sedge);
        suiteState.dragIdx = null;
        reorderChain(root, ctx, fromIdx, edgeIdx);
      };
    });
  }

  function filteredCatalogCases(ctx) {
    const cases = (ctx.state && ctx.state.cases) || [];
    const q = suiteState.catalogQuery.toLowerCase().trim();
    return cases.filter((c) => {
      if (suiteState.catalogType !== 'all' && c.type !== suiteState.catalogType) return false;
      if (suiteState.catalogModule && (c.module || 'general') !== suiteState.catalogModule) return false;
      if (q) {
        const hay = `${c.id} ${c.name} ${c.module || ''} ${(c.tags || []).join(' ')}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  }

  function renderCatalogListOnly(root, ctx) {
    const listEl = root.querySelector('#suite-catalog-list');
    const addAllBtn = root.querySelector('#suite-cat-addall');
    if (!listEl) return;
    const esc = ctx.esc;
    const filtered = filteredCatalogCases(ctx);
    const currentIDs = (suiteState.draft && suiteState.draft.case_ids) || [];

    if (addAllBtn) {
      addAllBtn.disabled = !suiteState.draft || filtered.length === 0;
      addAllBtn.textContent = `+ Add All (${filtered.length})`;
    }

    if (filtered.length === 0) {
      listEl.innerHTML = `<div class="empty-state" style="padding:26px 12px;"><div style="font-size:12.5px;color:var(--text-muted);">No matching scenarios found.</div></div>`;
      return;
    }

    listEl.innerHTML = `<div class="stack-2">${filtered.map((c) => {
      const positions = [];
      currentIDs.forEach((id, i) => { if (id === c.id) positions.push(`#${i + 1}`); });
      return `
        <div class="suite-catalog-row">
          <div style="min-width:0;flex:1;">
            <div style="display:flex;align-items:center;gap:6px;flex-wrap:wrap;">
              <span style="font-size:12.5px;font-weight:600;color:var(--text-primary);">${esc(c.name || c.id)}</span>
              <span class="badge">${esc((c.type || 'ui').toUpperCase())}</span>
              ${positions.length > 0 ? `<span class="badge badge-done" style="font-size:10px;">Order ${esc(positions.join(', '))}</span>` : ''}
            </div>
            <div style="font-size:11px;color:var(--text-muted);margin-top:2px;">
              ${c.module ? `${esc(c.module)} • ` : ''}${countStepsForCase(c)} steps • <span class="font-mono">${esc(c.id)}</span>
            </div>
          </div>
          <button class="btn btn-outline btn-xs" data-add-case="${esc(c.id)}" ${!suiteState.draft ? 'disabled' : ''}>+ Add</button>
        </div>
      `;
    }).join('')}</div>`;

    listEl.querySelectorAll('[data-add-case]').forEach((b) => {
      b.onclick = () => {
        if (!suiteState.draft) return;
        suiteState.draft.case_ids.push(b.dataset.addCase);
        markDirty(root);
        renderChainOnly(root, ctx);
        renderCatalogListOnly(root, ctx);
      };
    });
  }

  function renderCatalogHost(root, ctx) {
    const catHost = root.querySelector('#suite-catalog-host');
    if (!catHost) return;
    const esc = ctx.esc;
    const cases = (ctx.state && ctx.state.cases) || [];
    const modules = [...new Set(cases.map((c) => c.module || 'general'))].sort();

    catHost.innerHTML = `
      <div class="flow-inspector-head">
        <div>
          <div style="font-size:11px;font-weight:700;text-transform:uppercase;letter-spacing:0.06em;color:var(--text-muted);">SCENARIO CATALOG</div>
          <div style="font-size:14px;font-weight:700;margin-top:2px;">Add to Sequence (${cases.length})</div>
        </div>
        <button id="suite-cat-addall" class="btn btn-outline btn-xs">+ Add All</button>
      </div>
      <div style="padding:12px 14px;border-bottom:1px solid var(--border);" class="stack-2">
        <input id="suite-cat-search" class="input" placeholder="Search flow title, ID, or tag..." value="${esc(suiteState.catalogQuery)}" />
        <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap;">
          <select id="suite-cat-mod" class="input" style="flex:1;min-width:130px;padding:6px 8px;font-size:12px;">
            <option value="">All Modules</option>
            ${modules.map((m) => `<option value="${esc(m)}" ${suiteState.catalogModule === m ? 'selected' : ''}>${esc(m)}</option>`).join('')}
          </select>
          <div class="flow-mode-pills">
            ${['all', 'ui', 'api'].map((tp) => `
              <button type="button" class="flow-mode-pill ${suiteState.catalogType === tp ? 'active' : ''}" data-scat-type="${tp}">${tp === 'all' ? 'All' : tp.toUpperCase()}</button>
            `).join('')}
          </div>
        </div>
      </div>
      <div class="suite-catalog-list" id="suite-catalog-list"></div>
    `;

    renderCatalogListOnly(root, ctx);

    $('suite-cat-search').oninput = (e) => {
      suiteState.catalogQuery = e.target.value;
      renderCatalogListOnly(root, ctx);
    };
    $('suite-cat-mod').onchange = (e) => {
      suiteState.catalogModule = e.target.value;
      renderCatalogListOnly(root, ctx);
    };
    catHost.querySelectorAll('[data-scat-type]').forEach((b) => {
      b.onclick = () => {
        suiteState.catalogType = b.dataset.scatType;
        catHost.querySelectorAll('[data-scat-type]').forEach((x) => x.classList.toggle('active', x.dataset.scatType === suiteState.catalogType));
        renderCatalogListOnly(root, ctx);
      };
    });
    $('suite-cat-addall').onclick = () => {
      if (!suiteState.draft) return;
      const toAdd = filteredCatalogCases(ctx).map((c) => c.id);
      if (toAdd.length === 0) return;
      suiteState.draft.case_ids.push(...toAdd);
      markDirty(root);
      renderChainOnly(root, ctx);
      renderCatalogListOnly(root, ctx);
    };
  }

  function renderModalOnly(root, ctx) {
    const modalHost = $('flow-modal-host');
    if (!modalHost) return;
    const esc = ctx.esc;

    if (!suiteState.modal) {
      modalHost.innerHTML = '';
      return;
    }

    if (suiteState.modal === 'create') {
      const cases = (ctx.state && ctx.state.cases) || [];
      const prefill = suiteState.prefillCaseIDs.length > 0
        ? suiteState.prefillCaseIDs
        : (cases[0] ? [cases[0].id] : []);
      const defaultName = suiteState.prefillCaseIDs.length > 0
        ? `Suite of ${suiteState.prefillCaseIDs.length} Flows`
        : '';

      modalHost.innerHTML = `
        <div class="flow-modal-backdrop" id="fm-backdrop">
          <div class="flow-modal" role="dialog" aria-label="Create Test Suite" style="max-width:540px;">
            <div class="flow-modal-head">
              <div>
                <div style="font-size:15px;font-weight:700;">Create Test Suite</div>
                <div style="font-size:12px;color:var(--text-muted);">Chain multiple scenarios to execute sequentially</div>
              </div>
              <button class="icon-btn" id="fm-close">${ctx.ICONS.x}</button>
            </div>
            <div class="flow-modal-body stack-3">
              <div class="flow-field">
                <label class="flow-label">Suite Name</label>
                <input id="sc-name" class="input" value="${esc(defaultName)}" placeholder="e.g. Full EP2027 End-to-End Suite" />
              </div>
              <div class="flow-field">
                <label class="flow-label">Description (Optional)</label>
                <input id="sc-desc" class="input" placeholder="Relay workflow from PPK through Auditor" />
              </div>
              ${suiteState.prefillCaseIDs.length > 0 ? `
                <div class="flow-field">
                  <label class="flow-label">Selected Flows (${prefill.length})</label>
                  <div class="flow-pills">${prefill.map((id, i) => `<span class="flow-pill">#${i + 1} ${esc(id)}</span>`).join('')}</div>
                </div>
              ` : `
                <div class="flow-field">
                  <label class="flow-label">Starting Scenario (add more flows after creation)</label>
                  <select id="sc-starter" class="input" ${cases.length === 0 ? 'disabled' : ''}>
                    ${cases.length === 0
                      ? '<option value="">No scenarios available yet</option>'
                      : cases.map((c) => `<option value="${esc(c.id)}">${esc(c.name || c.id)} (${esc(c.id)})</option>`).join('')}
                  </select>
                </div>
              `}
              <label style="display:flex;align-items:center;gap:8px;font-size:12px;cursor:pointer;">
                <input id="sc-failfast" type="checkbox" />
                <span><strong>Stop on Fail</strong> — Halt remaining flows if any scenario fails</span>
              </label>
              <div class="flow-field">
                <label class="flow-label">Suite ID (unique)</label>
                <input id="sc-id" class="input font-mono" value="${esc(defaultName ? slugifyID(defaultName) : '')}" placeholder="auto_from_name" />
              </div>
              <div style="display:flex;justify-content:flex-end;gap:8px;margin-top:6px;">
                <button class="btn btn-outline" id="sc-cancel">Cancel</button>
                <button class="btn btn-primary" id="sc-submit">${ctx.ICONS.plus} Create Suite</button>
              </div>
            </div>
          </div>
        </div>
      `;

      const close = () => { suiteState.modal = null; suiteState.prefillCaseIDs = []; renderModalOnly(root, ctx); };
      $('fm-close').onclick = close;
      $('sc-cancel').onclick = close;
      $('fm-backdrop').onclick = (e) => { if (e.target.id === 'fm-backdrop') close(); };
      $('sc-name').oninput = (e) => {
        if (!$('sc-id').dataset.touched) $('sc-id').value = slugifyID(e.target.value);
      };
      $('sc-id').oninput = () => { $('sc-id').dataset.touched = '1'; };
      $('sc-submit').onclick = async () => {
        const name = $('sc-name').value.trim();
        if (!name) { ctx.showToast('Suite name is required', 'error'); return; }
        const id = $('sc-id').value.trim() || slugifyID(name);
        const caseIDs = suiteState.prefillCaseIDs.length > 0
          ? [...suiteState.prefillCaseIDs]
          : ($('sc-starter') && $('sc-starter').value ? [$('sc-starter').value] : []);
        if (caseIDs.length === 0) {
          ctx.showToast('Select at least 1 test flow', 'error');
          return;
        }
        try {
          const pKey = ctx.projKey ? ctx.projKey(ctx.state.currentProject) : (ctx.state.currentProject.id || ctx.state.currentProject.name);
          const created = await ctx.api(`/api/lite/projects/${encodeURIComponent(pKey)}/suites`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
              id,
              name,
              description: $('sc-desc').value.trim(),
              fail_fast: $('sc-failfast').checked,
              case_ids: caseIDs,
            }),
          });
          suiteState.modal = null;
          suiteState.prefillCaseIDs = [];
          suiteState.dirty = false;
          renderModalOnly(root, ctx);
          ctx.showToast(`Suite "${created.name}" created`, 'success');
          await ctx.selectProject(pKey);
          ctx.navigate(`#/suites/${encodeURIComponent(created.id)}`);
        } catch (err) {
          ctx.showToast(err.message, 'error');
        }
      };
      return;
    }

    if (suiteState.modal === 'delete' && suiteState.draft) {
      const d = suiteState.draft;
      const targetID = suiteState.suiteId || d.id;
      modalHost.innerHTML = `
        <div class="flow-modal-backdrop" id="fm-backdrop">
          <div class="flow-modal" role="dialog" aria-label="Delete Test Suite" style="max-width:460px;">
            <div class="flow-modal-head">
              <div style="font-size:15px;font-weight:700;color:var(--rose);">Delete Test Suite?</div>
              <button class="icon-btn" id="fm-close">${ctx.ICONS.x}</button>
            </div>
            <div class="flow-modal-body stack-3">
              <p style="margin:0;font-size:13px;">Suite <strong>${esc(d.name || targetID)}</strong> (<code class="font-mono">${esc(targetID)}</code>) will be deleted. Individual flows in Test Library remain untouched.</p>
              <div style="display:flex;justify-content:flex-end;gap:8px;margin-top:6px;">
                <button class="btn btn-outline" id="sd-cancel">Cancel</button>
                <button class="btn btn-danger" id="sd-confirm">${ICONS.trash} Yes, Delete Suite</button>
              </div>
            </div>
          </div>
        </div>
      `;
      const close = () => { suiteState.modal = null; renderModalOnly(root, ctx); };
      $('fm-close').onclick = close;
      $('sd-cancel').onclick = close;
      $('fm-backdrop').onclick = (e) => { if (e.target.id === 'fm-backdrop') close(); };
      $('sd-confirm').onclick = async () => {
        try {
          const pKey = ctx.projKey ? ctx.projKey(ctx.state.currentProject) : (ctx.state.currentProject.id || ctx.state.currentProject.name);
          await ctx.api(`/api/lite/projects/${encodeURIComponent(pKey)}/suites/${encodeURIComponent(targetID)}`, {
            method: 'DELETE',
          });
          suiteState.modal = null;
          suiteState.dirty = false;
          suiteState.suiteId = '';
          suiteState.draft = null;
          renderModalOnly(root, ctx);
          ctx.showToast(`Suite "${targetID}" deleted`, 'success');
          await ctx.selectProject(pKey);
          const next = (ctx.state.suites || [])[0];
          ctx.navigate(next ? `#/suites/${encodeURIComponent(next.id)}` : '#/suites');
        } catch (err) {
          ctx.showToast(err.message, 'error');
        }
      };
    }
  }

  async function saveDraft(root, ctx) {
    const d = suiteState.draft;
    if (!d || !ctx.state.currentProject) return false;
    const origId = suiteState.suiteId;
    try {
      const pKey = ctx.projKey ? ctx.projKey(ctx.state.currentProject) : (ctx.state.currentProject.id || ctx.state.currentProject.name);
      const saved = await ctx.api(`/api/lite/projects/${encodeURIComponent(pKey)}/suites/${encodeURIComponent(origId)}`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(d),
      });
      suiteState.suiteId = saved.id;
      suiteState.draft = clone(saved);
      suiteState.snapshot = JSON.stringify(suiteState.draft);
      suiteState.dirty = false;
      ctx.showToast(`Suite "${saved.name}" saved`, 'success');
      if (saved.id !== origId) {
        await ctx.selectProject(pKey);
        ctx.navigate(`#/suites/${encodeURIComponent(saved.id)}`);
      } else {
        await ctx.selectProject(pKey);
      }
      return true;
    } catch (err) {
      ctx.showToast(err.message, 'error');
      return false;
    }
  }

  function renderSuites(root, ctx) {
    const esc = ctx.esc;
    const suites = (ctx.state && ctx.state.suites) || [];
    loadSuiteIntoDraft(suites, ctx.state.suiteId);

    if (suiteState.pendingCreateOpen) {
      suiteState.pendingCreateOpen = false;
      suiteState.modal = 'create';
    }

    root.innerHTML = `
      <div class="stack-4 reveal">
        <div class="page-header">
          <div>
            <h1 class="page-title">Test Suites</h1>
            <p class="page-sub">Chain multiple test flows into an ordered end-to-end sequence and execute them together</p>
          </div>
          <div class="header-actions">
            <button id="suite-btn-new" class="btn btn-outline">${ctx.ICONS.plus} New Suite</button>
            ${suiteState.draft ? `<button id="suite-btn-del" class="btn btn-outline" style="color:var(--rose);border-color:var(--rose-border);">${ICONS.trash} Delete</button>` : ''}
          </div>
        </div>

        <div class="flow-topbar">
          <div class="flow-topbar-left">
            <div class="select-shell select-shell-md flow-case-select-wrap">
              <select id="suite-select" class="select-clean" ${suites.length === 0 ? 'disabled' : ''}>
                ${suites.length === 0
                  ? '<option value="">No saved suites yet</option>'
                  : suites.map((s) => `<option value="${esc(s.id)}" ${suiteState.draft && s.id === suiteState.draft.id ? 'selected' : ''}>${esc(s.name || s.id)} (${(s.case_ids || []).length} flows)</option>`).join('')}
              </select>
              ${ctx.ICONS.chevron}
            </div>
            <span id="suite-dirty-pill" class="flow-dirty-pill" style="display:${suiteState.dirty ? 'inline-flex' : 'none'};">Unsaved changes</span>
          </div>
          ${suiteState.draft ? `
            <div class="flow-topbar-right">
              <button id="suite-btn-revert" class="btn btn-outline btn-xs" ${suiteState.dirty ? '' : 'disabled'}>Discard</button>
              <button id="suite-btn-save" class="btn btn-outline" ${suiteState.dirty ? '' : 'disabled'}>${suiteState.dirty ? 'Save Suite' : 'Saved'}</button>
              <button id="suite-btn-run" class="btn btn-primary">${ctx.ICONS.play} Run Suite</button>
              <button id="suite-btn-uat" class="btn btn-outline" title="Watch visibly in Chrome">${ctx.ICONS.eye} Watch UAT</button>
            </div>
          ` : ''}
        </div>

        <div class="suite-split">
          <div class="flow-canvas-panel" id="suite-chain-host"></div>
          <div class="suite-catalog" id="suite-catalog-host"></div>
        </div>
      </div>
    `;

    renderChainOnly(root, ctx);
    renderCatalogHost(root, ctx);
    renderModalOnly(root, ctx);

    $('suite-btn-new').onclick = () => {
      if (!ctx.state.currentProject) { ctx.showToast('Select a project first', 'error'); return; }
      suiteState.prefillCaseIDs = [];
      suiteState.modal = 'create';
      renderModalOnly(root, ctx);
    };

    if ($('suite-select')) {
      $('suite-select').onchange = (e) => {
        const nextId = e.target.value;
        suiteState.dirty = false;
        ctx.navigate(`#/suites/${encodeURIComponent(nextId)}`);
      };
    }

    if ($('suite-btn-del')) {
      $('suite-btn-del').onclick = () => {
        suiteState.modal = 'delete';
        renderModalOnly(root, ctx);
      };
    }

    if ($('suite-btn-revert')) {
      $('suite-btn-revert').onclick = () => {
        if (!suiteState.snapshot) return;
        suiteState.draft = JSON.parse(suiteState.snapshot);
        suiteState.dirty = false;
        markDirty(root);
        renderChainOnly(root, ctx);
        renderCatalogListOnly(root, ctx);
        ctx.showToast('Changes discarded', 'success');
      };
    }

    if ($('suite-btn-save')) {
      $('suite-btn-save').onclick = () => saveDraft(root, ctx);
    }

    if ($('suite-btn-run')) {
      $('suite-btn-run').onclick = async () => {
        if (!suiteState.draft || suiteState.draft.case_ids.length === 0) {
          ctx.showToast('Select at least 1 flow to run', 'error');
          return;
        }
        if (suiteState.dirty) {
          const ok = await saveDraft(root, ctx);
          if (!ok) return;
        }
        ctx.startRun({
          suite_id: suiteState.draft.id,
          case_ids: suiteState.draft.case_ids,
          fail_fast: !!suiteState.draft.fail_fast,
        });
      };
    }

    if ($('suite-btn-uat')) {
      $('suite-btn-uat').onclick = async () => {
        if (!suiteState.draft || suiteState.draft.case_ids.length === 0) {
          ctx.showToast('Select at least 1 flow to run', 'error');
          return;
        }
        if (suiteState.dirty) {
          const ok = await saveDraft(root, ctx);
          if (!ok) return;
        }
        ctx.startRun({
          suite_id: suiteState.draft.id,
          case_ids: suiteState.draft.case_ids,
          fail_fast: !!suiteState.draft.fail_fast,
          uat_mode: true,
        });
      };
    }
  }

  window.GoTestSuites = {
    renderSuites,
    openCreateSuiteWithCases,
    closeModal,
    cleanup,
  };
})();
