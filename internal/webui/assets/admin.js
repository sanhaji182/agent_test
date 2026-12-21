// GoTest Studio - Account, Admin Panel, Secrets, YAML Import/Export, & Sharing Views
(function () {
  'use strict';

  function $(id) { return document.getElementById(id); }

  function pKey(ctx, p) {
    if (!p) return '';
    if (ctx && typeof ctx.projKey === 'function') return ctx.projKey(p);
    return p.id || p.name || '';
  }

  async function renderAccount(root, ctx) {
    const esc = ctx.esc;
    root.innerHTML = `<div class="card"><div style="color:var(--text-muted);">Loading account details...</div></div>`;
    let acct = null;
    let keys = [];
    try {
      [acct, keys] = await Promise.all([
        ctx.api('/api/lite/account'),
        ctx.api('/api/lite/account/keys').catch(() => []),
      ]);
    } catch (err) {
      root.innerHTML = `<div class="alert-card danger"><strong>Unable to load account</strong><div style="margin-top:4px;font-size:12px;">${esc(err.message)}</div></div>`;
      return;
    }

    const canUserManage = !!(acct && acct.id && acct.id !== 'api-key' && acct.id !== 'dashboard');

    root.innerHTML = `
      <div class="stack-5 reveal">
        <div class="page-header">
          <div>
            <h1 class="page-title">Account &amp; Personal API Keys</h1>
            <p class="page-sub">Manage your Studio password and personal automation keys</p>
          </div>
          <a href="#/overview" class="btn btn-outline">Back to Overview</a>
        </div>

        <div class="grid-2">
          <div class="section-card">
            <div class="section-head"><h2 class="section-title">Profile &amp; Password</h2></div>
            <div class="section-body stack-3">
              <div style="padding:12px;border-radius:var(--radius-sm);background:var(--bg-subtle);border:1px solid var(--border);">
                <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;">
                  <strong>${esc(acct.name || acct.email || 'Authenticated User')}</strong>
                  <span class="badge">${esc(acct.role || 'member')}</span>
                  ${acct.must_change_password ? `<span class="badge badge-amber">Password change required</span>` : ''}
                </div>
                <div class="font-mono" style="font-size:11.5px;color:var(--text-muted);margin-top:4px;">${esc(acct.email || '-')}</div>
              </div>

              ${canUserManage ? `
                <form id="acct-pw-form" class="stack-3">
                  <div><label class="stat-label" for="acct-cur-pw" style="display:block;">Current Password</label><input id="acct-cur-pw" type="password" class="input" autocomplete="current-password" required /></div>
                  <div><label class="stat-label" for="acct-new-pw" style="display:block;">New Password (min 8 characters)</label><input id="acct-new-pw" type="password" class="input" autocomplete="new-password" required /></div>
                  <div><label class="stat-label" for="acct-conf-pw" style="display:block;">Confirm New Password</label><input id="acct-conf-pw" type="password" class="input" autocomplete="new-password" required /></div>
                  <button type="submit" id="acct-pw-save" class="btn btn-primary">Update Password</button>
                </form>
              ` : `<p style="font-size:12px;color:var(--text-muted);">Signed in via static API key; password changes apply to user accounts only.</p>`}
            </div>
          </div>

          <div class="section-card">
            <div class="section-head"><h2 class="section-title">Personal API Keys (<code class="font-mono">gta_</code>)</h2></div>
            <div class="section-body stack-3">
              ${canUserManage ? `
                <form id="acct-key-form" style="display:flex;gap:8px;align-items:flex-end;">
                  <div style="flex:1;"><label class="stat-label" for="acct-key-label" style="display:block;">Key Label</label><input id="acct-key-label" class="input" placeholder="Laptop CLI / CI Runner" required /></div>
                  <button type="submit" id="acct-key-create" class="btn btn-primary">Create Key</button>
                </form>
                <div id="acct-new-key-box" class="alert-card" style="display:none;border-color:var(--emerald);background:var(--bg-subtle);"></div>
                <div class="stack-2" id="acct-keys-list">
                  ${(keys || []).length === 0 ? `<p style="font-size:12px;color:var(--text-muted);">No personal API keys created yet.</p>` : keys.map((k) => `
                    <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;padding:10px 12px;border-radius:var(--radius-sm);background:var(--bg-subtle);border:1px solid var(--border);">
                      <div>
                        <div style="font-weight:600;font-size:13px;">${esc(k.label)} <span class="badge">${esc(k.role)}</span></div>
                        <div class="font-mono" style="font-size:11px;color:var(--text-muted);">ID: ${esc(k.id)} · ${k.active ? 'Active' : 'Revoked'}</div>
                      </div>
                      <button type="button" class="btn btn-outline btn-xs" style="color:var(--rose);border-color:var(--rose-border);" data-del-mykey="${esc(k.id)}">Revoke</button>
                    </div>
                  `).join('')}
                </div>
              ` : `<p style="font-size:12px;color:var(--text-muted);">Personal API keys are available only for database user accounts.</p>`}
            </div>
          </div>
        </div>
      </div>
    `;

    if ($('acct-pw-form')) {
      $('acct-pw-form').onsubmit = async (e) => {
        e.preventDefault();
        const cur = $('acct-cur-pw').value;
        const np = $('acct-new-pw').value;
        const cp = $('acct-conf-pw').value;
        if (np.length < 8) {
          ctx.showToast('New password must be at least 8 characters', 'error');
          return;
        }
        if (np !== cp) {
          ctx.showToast('New password confirmation does not match', 'error');
          return;
        }
        try {
          await ctx.api('/api/lite/account/password', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ current_password: cur, new_password: np }),
          });
          $('acct-cur-pw').value = '';
          $('acct-new-pw').value = '';
          $('acct-conf-pw').value = '';
          ctx.showToast('Password updated and previous sessions invalidated', 'success');
        } catch (err) {
          ctx.showToast(err.message, 'error');
        }
      };
    }

    if ($('acct-key-form')) {
      $('acct-key-form').onsubmit = async (e) => {
        e.preventDefault();
        const label = $('acct-key-label').value.trim();
        if (!label) return;
        try {
          const created = await ctx.api('/api/lite/account/keys', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ label }),
          });
          $('acct-key-label').value = '';
          ctx.showToast('API key generated — copy it now, it will not be shown again', 'success');
          await renderAccount(root, ctx);
          const box = $('acct-new-key-box');
          if (box && created && created.key) {
            box.style.display = 'block';
            box.innerHTML = `<div style="font-weight:600;margin-bottom:4px;">Save this API key now (shown once):</div><code class="font-mono" style="user-select:all;word-break:break-all;">${esc(created.key)}</code>`;
          }
        } catch (err) {
          ctx.showToast(err.message, 'error');
        }
      };
    }

    root.querySelectorAll('[data-del-mykey]').forEach((btn) => {
      btn.onclick = async () => {
        try {
          await ctx.api(`/api/lite/account/keys/${encodeURIComponent(btn.dataset.delMykey)}`, { method: 'DELETE' });
          ctx.showToast('API key revoked', 'success');
          await renderAccount(root, ctx);
        } catch (err) {
          ctx.showToast(err.message, 'error');
        }
      };
    });
  }

  async function renderAdmin(root, ctx) {
    const esc = ctx.esc;
    const authUser = (ctx.state.auth && ctx.state.auth.user) || null;
    if (!authUser || authUser.role !== 'admin') {
      root.innerHTML = `<div class="alert-card danger"><strong>Admin access required</strong></div>`;
      return;
    }

    root.innerHTML = `<div class="card"><div style="color:var(--text-muted);">Loading admin workspace...</div></div>`;
    let users = [];
    let blockedInfo = { env_deny_hosts: [], blocked_hosts: [] };
    try {
      [users, blockedInfo] = await Promise.all([
        ctx.api('/api/lite/admin/users'),
        ctx.api('/api/lite/admin/blocked-hosts').catch(() => ({ env_deny_hosts: [], blocked_hosts: [] })),
      ]);
    } catch (err) {
      root.innerHTML = `<div class="alert-card danger"><strong>Failed to load Admin Panel</strong><div style="font-size:12px;margin-top:4px;">${esc(err.message)}</div></div>`;
      return;
    }

    const envHosts = blockedInfo.env_deny_hosts || [];
    const dbHosts = blockedInfo.blocked_hosts || [];

    root.innerHTML = `
      <div class="stack-5 reveal">
        <div class="page-header">
          <div>
            <h1 class="page-title">Admin Panel</h1>
            <p class="page-sub">Manage invite-only team accounts and global egress blocked hosts</p>
          </div>
          <a href="#/overview" class="btn btn-outline">Back to Overview</a>
        </div>

        <div class="grid-2">
          <div class="section-card">
            <div class="section-head"><h2 class="section-title">Create User Account</h2></div>
            <div class="section-body">
              <form id="adm-create-user-form" class="stack-3">
                <div><label class="stat-label" for="adm-u-email" style="display:block;">Email</label><input id="adm-u-email" type="email" class="input" placeholder="qa.member@company.com" required /></div>
                <div><label class="stat-label" for="adm-u-name" style="display:block;">Full Name</label><input id="adm-u-name" class="input" placeholder="QA Engineer" /></div>
                <div class="grid-2">
                  <div>
                    <label class="stat-label" for="adm-u-role" style="display:block;">Role</label>
                    <select id="adm-u-role" class="input">
                      <option value="member" selected>Member</option>
                      <option value="admin">Admin</option>
                    </select>
                  </div>
                  <div><label class="stat-label" for="adm-u-pass" style="display:block;">Temporary Password (min 8 chars)</label><input id="adm-u-pass" type="password" class="input" required /></div>
                </div>
                <button type="submit" id="adm-u-submit" class="btn btn-primary">Create User (Force Password Change)</button>
              </form>
            </div>
          </div>

          <div class="section-card">
            <div class="section-head"><h2 class="section-title">Blocked Hosts &amp; SSRF Policy</h2></div>
            <div class="section-body stack-3">
              <div>
                <p class="stat-label">Immutable Server Env Rules (<code class="font-mono">GOTEST_DENY_HOSTS</code>)</p>
                <div style="display:flex;flex-wrap:wrap;gap:6px;">
                  ${envHosts.length === 0 ? `<span style="font-size:12px;color:var(--text-muted);">None configured in env</span>` : envHosts.map((h) => `<span class="badge font-mono">${esc(h)}</span>`).join('')}
                </div>
              </div>
              <form id="adm-hosts-form" class="stack-2">
                <div class="grid-2">
                  <input id="adm-h-pattern" class="input font-mono" placeholder="evil.example.com or 10.15.36.0/24" required />
                  <input id="adm-h-reason" class="input" placeholder="Reason (e.g. prod database subnet)" />
                </div>
                <button type="submit" id="adm-h-add" class="btn btn-outline">Add Dynamic Blocked Host</button>
              </form>
              <div class="stack-2" id="adm-db-hosts">
                ${dbHosts.length === 0 ? `<p style="font-size:12px;color:var(--text-muted);">No dynamic DB blocked host overrides.</p>` : dbHosts.map((h) => `
                  <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;padding:8px 10px;border-radius:var(--radius-sm);background:var(--bg-subtle);border:1px solid var(--border);">
                    <div>
                      <code class="font-mono" style="font-size:12px;">${esc(h.pattern)}</code>
                      ${h.reason ? `<span style="font-size:11.5px;color:var(--text-muted);margin-left:8px;">${esc(h.reason)}</span>` : ''}
                    </div>
                    <button type="button" class="btn btn-outline btn-xs" style="color:var(--rose);border-color:var(--rose-border);" data-del-host="${esc(h.pattern)}">Remove</button>
                  </div>
                `).join('')}
              </div>
            </div>
          </div>
        </div>

        <div class="section-card">
          <div class="section-head"><h2 class="section-title">Team Accounts (${users.length})</h2></div>
          <div class="section-body stack-2" id="adm-users-list">
            ${users.map((u) => {
              const isSelf = authUser.id === u.id;
              return `
                <div style="padding:10px 12px;border-radius:var(--radius-sm);background:var(--bg-subtle);border:1px solid var(--border);display:flex;justify-content:space-between;align-items:center;flex-wrap:wrap;gap:10px;">
                  <div>
                    <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;">
                      <strong>${esc(u.name || u.email)}</strong>
                      <span class="font-mono" style="font-size:11.5px;color:var(--text-muted);">${esc(u.email)}</span>
                      <span class="badge">${esc(u.role)}</span>
                      <span class="badge ${u.is_active ? 'badge-done' : 'badge-failed'}">${u.is_active ? 'Active' : 'Inactive'}</span>
                      ${u.must_change_password ? `<span class="badge badge-amber">Must change pw</span>` : ''}
                      <span class="badge">Owns ${u.owned_projects_count || 0} project(s)</span>
                    </div>
                  </div>
                  <div style="display:flex;gap:6px;flex-wrap:wrap;">
                    ${!isSelf ? `
                      <button type="button" class="btn btn-outline btn-xs" data-toggle-role="${esc(u.id)}" data-cur-role="${esc(u.role)}" data-cur-active="${u.is_active ? '1' : '0'}">${u.role === 'admin' ? 'Make Member' : 'Make Admin'}</button>
                      <button type="button" class="btn btn-outline btn-xs" data-toggle-active="${esc(u.id)}" data-cur-role="${esc(u.role)}" data-cur-active="${u.is_active ? '1' : '0'}">${u.is_active ? 'Deactivate' : 'Activate'}</button>
                      <button type="button" class="btn btn-outline btn-xs" data-reset-user="${esc(u.id)}">Reset PW</button>
                      <button type="button" class="btn btn-outline btn-xs" style="color:var(--rose);border-color:var(--rose-border);" data-del-user="${esc(u.id)}" data-owned="${u.owned_projects_count || 0}">Delete</button>
                    ` : `<span style="font-size:11.5px;color:var(--text-muted);">Current Admin</span>`}
                  </div>
                  <div id="adm-user-inline-${esc(u.id)}" style="width:100%;display:none;"></div>
                </div>
              `;
            }).join('')}
          </div>
        </div>
      </div>
    `;

    $('adm-create-user-form').onsubmit = async (e) => {
      e.preventDefault();
      try {
        await ctx.api('/api/lite/admin/users', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            email: $('adm-u-email').value.trim(),
            name: $('adm-u-name').value.trim(),
            role: $('adm-u-role').value,
            password: $('adm-u-pass').value,
          }),
        });
        ctx.showToast('User account created', 'success');
        await renderAdmin(root, ctx);
      } catch (err) {
        ctx.showToast(err.message, 'error');
      }
    };

    $('adm-hosts-form').onsubmit = async (e) => {
      e.preventDefault();
      try {
        await ctx.api('/api/lite/admin/blocked-hosts', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            pattern: $('adm-h-pattern').value.trim(),
            reason: $('adm-h-reason').value.trim(),
          }),
        });
        ctx.showToast('Blocked host pattern saved', 'success');
        await renderAdmin(root, ctx);
      } catch (err) {
        ctx.showToast(err.message, 'error');
      }
    };

    root.querySelectorAll('[data-del-host]').forEach((b) => {
      b.onclick = async () => {
        try {
          await ctx.api(`/api/lite/admin/blocked-hosts?pattern=${encodeURIComponent(b.dataset.delHost)}`, { method: 'DELETE' });
          ctx.showToast('Blocked host removed', 'success');
          await renderAdmin(root, ctx);
        } catch (err) {
          ctx.showToast(err.message, 'error');
        }
      };
    });

    root.querySelectorAll('[data-toggle-active]').forEach((b) => {
      b.onclick = async () => {
        const uid = b.dataset.toggleActive;
        const curActive = b.dataset.curActive === '1';
        try {
          await ctx.api(`/api/lite/admin/users/${encodeURIComponent(uid)}`, {
            method: 'PATCH',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ is_active: !curActive }),
          });
          ctx.showToast(curActive ? 'User deactivated & sessions revoked' : 'User activated', 'success');
          await renderAdmin(root, ctx);
        } catch (err) {
          ctx.showToast(err.message, 'error');
        }
      };
    });

    root.querySelectorAll('[data-toggle-role]').forEach((b) => {
      b.onclick = async () => {
        const uid = b.dataset.toggleRole;
        const nextRole = b.dataset.curRole === 'admin' ? 'member' : 'admin';
        try {
          await ctx.api(`/api/lite/admin/users/${encodeURIComponent(uid)}`, {
            method: 'PATCH',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ role: nextRole }),
          });
          ctx.showToast(`User role updated to ${nextRole}`, 'success');
          await renderAdmin(root, ctx);
        } catch (err) {
          ctx.showToast(err.message, 'error');
        }
      };
    });

    root.querySelectorAll('[data-reset-user]').forEach((b) => {
      b.onclick = () => {
        const uid = b.dataset.resetUser;
        const box = $(`adm-user-inline-${uid}`);
        if (!box) return;
        box.style.display = 'block';
        box.innerHTML = `
          <div style="display:flex;gap:8px;align-items:center;margin-top:8px;flex-wrap:wrap;">
            <input id="adm-rst-pw-${esc(uid)}" type="password" class="input" style="max-width:260px;" placeholder="New temp password (min 8)" />
            <button type="button" class="btn btn-primary btn-xs" id="adm-rst-go-${esc(uid)}">Save Temp Password</button>
            <button type="button" class="btn btn-ghost btn-xs" id="adm-rst-cancel-${esc(uid)}">Cancel</button>
          </div>
        `;
        $(`adm-rst-cancel-${uid}`).onclick = () => { box.style.display = 'none'; box.innerHTML = ''; };
        $(`adm-rst-go-${uid}`).onclick = async () => {
          try {
            await ctx.api(`/api/lite/admin/users/${encodeURIComponent(uid)}/reset-password`, {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ password: $(`adm-rst-pw-${uid}`).value, force_change: true }),
            });
            ctx.showToast('Temporary password set; user sessions revoked', 'success');
            await renderAdmin(root, ctx);
          } catch (err) {
            ctx.showToast(err.message, 'error');
          }
        };
      };
    });

    root.querySelectorAll('[data-del-user]').forEach((b) => {
      b.onclick = async () => {
        const uid = b.dataset.delUser;
        const ownedCount = parseInt(b.dataset.owned || '0', 10);
        if (ownedCount === 0) {
          try {
            await ctx.api(`/api/lite/admin/users/${encodeURIComponent(uid)}`, { method: 'DELETE' });
            ctx.showToast('User deleted', 'success');
            await renderAdmin(root, ctx);
          } catch (err) {
            ctx.showToast(err.message, 'error');
          }
          return;
        }
        const box = $(`adm-user-inline-${uid}`);
        if (!box) return;
        const candidates = users.filter((x) => x.id !== uid && x.is_active);
        box.style.display = 'block';
        box.innerHTML = `
          <div style="margin-top:8px;padding:10px;border-radius:6px;border:1px solid var(--rose-border);background:var(--bg-card);" class="stack-2">
            <div style="font-size:12px;font-weight:600;">User owns ${ownedCount} project(s). Transfer ownership or delete them?</div>
            <div style="display:flex;gap:8px;flex-wrap:wrap;align-items:center;">
              <select id="adm-del-xfer-${esc(uid)}" class="input" style="max-width:260px;">
                <option value="">-- Delete owned projects --</option>
                ${candidates.map((c) => `<option value="${esc(c.id)}">Transfer to ${esc(c.email)}</option>`).join('')}
              </select>
              <button type="button" class="btn btn-danger btn-xs" id="adm-del-go-${esc(uid)}">Confirm Delete User</button>
              <button type="button" class="btn btn-outline btn-xs" id="adm-del-cancel-${esc(uid)}">Cancel</button>
            </div>
          </div>
        `;
        $(`adm-del-cancel-${uid}`).onclick = () => { box.style.display = 'none'; box.innerHTML = ''; };
        $(`adm-del-go-${uid}`).onclick = async () => {
          const xfer = $(`adm-del-xfer-${uid}`).value;
          const query = xfer ? `?transfer_to_user_id=${encodeURIComponent(xfer)}` : '?delete_owned=true';
          try {
            await ctx.api(`/api/lite/admin/users/${encodeURIComponent(uid)}${query}`, { method: 'DELETE' });
            ctx.showToast('User deleted cleanly', 'success');
            await renderAdmin(root, ctx);
          } catch (err) {
            ctx.showToast(err.message, 'error');
          }
        };
      };
    });
  }

  async function renderProjectExtras(container, ctx, proj) {
    if (!container || !proj) return;
    const esc = ctx.esc;
    const key = pKey(ctx, proj);
    const caps = (ctx.state.auth && ctx.state.auth.capabilities) || {};
    const isMulti = !!caps.multi_user;
    const myRole = proj.my_role || 'owner';
    const canEdit = !caps.read_only && (myRole === 'owner' || myRole === 'editor');
    const isOwner = myRole === 'owner';

    let secretKeys = [];
    let members = [];
    if (canEdit) {
      const secData = await ctx.api(`/api/lite/projects/${encodeURIComponent(key)}/secrets`).catch(() => ({ keys: [] }));
      secretKeys = (secData && secData.keys) || [];
    }
    if (isMulti) {
      members = (await ctx.api(`/api/lite/projects/${encodeURIComponent(key)}/members`).catch(() => [])) || [];
    }

    container.innerHTML = `
      ${canEdit ? `
        <div class="section-card">
          <div class="section-head"><h2 class="section-title">Write-Only Secrets (<code class="font-mono">.env.local</code>)</h2></div>
          <div class="section-body stack-3">
            <p style="font-size:12px;color:var(--text-muted);margin:0;">Values are saved in a 0600-permission file on disk (plaintext to the host, gitignored) and never returned back to the browser. Reference keys in YAML as <code class="font-mono">\${VAR_NAME}</code>.</p>
            <form id="sec-form" style="display:flex;gap:8px;flex-wrap:wrap;align-items:flex-end;">
              <div style="flex:1;min-width:160px;"><label class="stat-label" for="sec-key" style="display:block;">Key</label><input id="sec-key" class="input font-mono" placeholder="LOGIN_PASS" required /></div>
              <div style="flex:1;min-width:180px;"><label class="stat-label" for="sec-val" style="display:block;">Value (write-only)</label><input id="sec-val" type="password" class="input font-mono" placeholder="••••••••" required /></div>
              <button type="submit" id="sec-save" class="btn btn-primary">Save Secret</button>
            </form>
            <div class="stack-2">
              ${secretKeys.length === 0 ? `<p style="font-size:12px;color:var(--text-muted);margin:0;">No secret keys stored yet.</p>` : secretKeys.map((s) => `
                <div style="display:flex;justify-content:space-between;align-items:center;padding:8px 10px;border-radius:var(--radius-sm);background:var(--bg-subtle);border:1px solid var(--border);">
                  <div><code class="font-mono" style="font-weight:600;">${esc(s.key)}</code> <span class="badge" style="margin-left:8px;">••••••••</span></div>
                  <button type="button" class="btn btn-outline btn-xs" style="color:var(--rose);border-color:var(--rose-border);" data-del-secret="${esc(s.key)}">Delete</button>
                </div>
              `).join('')}
            </div>
          </div>
        </div>
      ` : ''}

      <div class="section-card">
        <div class="section-head"><h2 class="section-title">YAML Import &amp; Export</h2></div>
        <div class="section-body stack-3">
          <div style="display:flex;gap:10px;flex-wrap:wrap;align-items:center;">
            <a class="btn btn-outline btn-xs" href="/api/lite/projects/${encodeURIComponent(key)}/export?kind=project" download="project.yaml">Download project.yaml</a>
            ${canEdit ? `
              <input id="imp-files" type="file" multiple accept=".yaml,.yml" class="input" style="max-width:300px;padding:4px 8px;" />
              <button type="button" id="imp-submit" class="btn btn-primary btn-xs">Import Case / Suite YAML</button>
            ` : ''}
          </div>
        </div>
      </div>

      ${isMulti ? `
        <div class="section-card">
          <div class="section-head"><h2 class="section-title">Project Members &amp; Sharing</h2></div>
          <div class="section-body stack-3">
            <div class="stack-2">
              ${members.map((m) => `
                <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;padding:8px 10px;border-radius:var(--radius-sm);background:var(--bg-subtle);border:1px solid var(--border);">
                  <div>
                    <strong>${esc(m.name || m.email || m.user_id)}</strong>
                    <span class="font-mono" style="font-size:11.5px;color:var(--text-muted);margin-left:6px;">${esc(m.email || '')}</span>
                    <span class="badge" style="margin-left:6px;">${esc(m.role)}</span>
                  </div>
                  ${isOwner && m.role !== 'owner' ? `
                    <div style="display:flex;gap:6px;">
                      <button type="button" class="btn btn-outline btn-xs" data-mem-role="${esc(m.user_id)}" data-next="${m.role === 'editor' ? 'viewer' : 'editor'}">${m.role === 'editor' ? 'Set Viewer' : 'Set Editor'}</button>
                      <button type="button" class="btn btn-outline btn-xs" style="color:var(--rose);border-color:var(--rose-border);" data-rm-mem="${esc(m.user_id)}">Remove</button>
                    </div>
                  ` : ''}
                </div>
              `).join('')}
            </div>

            ${isOwner && !caps.read_only ? `
              <form id="mem-add-form" style="display:flex;gap:8px;flex-wrap:wrap;align-items:flex-end;">
                <div style="flex:1;min-width:180px;"><label class="stat-label" for="mem-email" style="display:block;">Invite User Email</label><input id="mem-email" type="email" class="input" placeholder="teammate@company.com" required /></div>
                <div>
                  <label class="stat-label" for="mem-role" style="display:block;">Role</label>
                  <select id="mem-role" class="input"><option value="viewer">Viewer</option><option value="editor">Editor</option></select>
                </div>
                <button type="submit" id="mem-add" class="btn btn-primary">Share Project</button>
              </form>

              <div style="border-top:1px solid var(--border);padding-top:12px;display:flex;gap:10px;flex-wrap:wrap;align-items:center;justify-content:space-between;">
                <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap;">
                  <input id="xfer-email" type="email" class="input" style="max-width:220px;" placeholder="New owner email" />
                  <button type="button" id="xfer-btn" class="btn btn-outline btn-xs">Transfer Ownership</button>
                </div>
                <button type="button" id="proj-delete-btn" class="btn btn-danger btn-xs">Delete Project</button>
              </div>
            ` : ''}
          </div>
        </div>
      ` : ''}
    `;

    if ($('sec-form')) {
      $('sec-form').onsubmit = async (e) => {
        e.preventDefault();
        try {
          await ctx.api(`/api/lite/projects/${encodeURIComponent(key)}/secrets`, {
            method: 'PUT',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ key: $('sec-key').value.trim(), value: $('sec-val').value }),
          });
          $('sec-key').value = '';
          $('sec-val').value = '';
          ctx.showToast('Secret saved to .env.local', 'success');
          await renderProjectExtras(container, ctx, proj);
        } catch (err) {
          ctx.showToast(err.message, 'error');
        }
      };
    }

    container.querySelectorAll('[data-del-secret]').forEach((b) => {
      b.onclick = async () => {
        try {
          await ctx.api(`/api/lite/projects/${encodeURIComponent(key)}/secrets/${encodeURIComponent(b.dataset.delSecret)}`, { method: 'DELETE' });
          ctx.showToast('Secret removed', 'success');
          await renderProjectExtras(container, ctx, proj);
        } catch (err) {
          ctx.showToast(err.message, 'error');
        }
      };
    });

    if ($('imp-submit')) {
      $('imp-submit').onclick = async () => {
        const inp = $('imp-files');
        if (!inp || !inp.files || inp.files.length === 0) {
          ctx.showToast('Select one or more .yaml files first', 'error');
          return;
        }
        const fd = new FormData();
        for (const f of inp.files) fd.append('files', f);
        try {
          const res = await ctx.api(`/api/lite/projects/${encodeURIComponent(key)}/import`, { method: 'POST', body: fd });
          const count = (res && res.imported && res.imported.length) || 0;
          ctx.showToast(`Imported ${count} YAML file(s)`, 'success');
          await ctx.selectProject(key);
        } catch (err) {
          ctx.showToast(err.message, 'error');
        }
      };
    }

    if ($('mem-add-form')) {
      $('mem-add-form').onsubmit = async (e) => {
        e.preventDefault();
        try {
          await ctx.api(`/api/lite/projects/${encodeURIComponent(key)}/members`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ email: $('mem-email').value.trim(), role: $('mem-role').value }),
          });
          ctx.showToast('Member added to project', 'success');
          await renderProjectExtras(container, ctx, proj);
        } catch (err) {
          ctx.showToast(err.message, 'error');
        }
      };
    }

    container.querySelectorAll('[data-mem-role]').forEach((b) => {
      b.onclick = async () => {
        try {
          await ctx.api(`/api/lite/projects/${encodeURIComponent(key)}/members`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ user_id: b.dataset.memRole, role: b.dataset.next }),
          });
          ctx.showToast(`Member updated to ${b.dataset.next}`, 'success');
          await renderProjectExtras(container, ctx, proj);
        } catch (err) {
          ctx.showToast(err.message, 'error');
        }
      };
    });

    container.querySelectorAll('[data-rm-mem]').forEach((b) => {
      b.onclick = async () => {
        try {
          await ctx.api(`/api/lite/projects/${encodeURIComponent(key)}/members/${encodeURIComponent(b.dataset.rmMem)}`, { method: 'DELETE' });
          ctx.showToast('Member removed', 'success');
          await renderProjectExtras(container, ctx, proj);
        } catch (err) {
          ctx.showToast(err.message, 'error');
        }
      };
    });

    if ($('xfer-btn')) {
      $('xfer-btn').onclick = async () => {
        const email = ($('xfer-email') ? $('xfer-email').value : '').trim();
        if (!email) {
          ctx.showToast('Enter target active teammate email', 'error');
          return;
        }
        try {
          await ctx.api(`/api/lite/projects/${encodeURIComponent(key)}/transfer`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ email }),
          });
          ctx.showToast('Ownership transferred', 'success');
          await ctx.loadProjects();
        } catch (err) {
          ctx.showToast(err.message, 'error');
        }
      };
    }

    if ($('proj-delete-btn')) {
      $('proj-delete-btn').onclick = async () => {
        const btn = $('proj-delete-btn');
        if (btn.dataset.armed !== '1') {
          btn.dataset.armed = '1';
          btn.textContent = 'Click again to confirm Delete Project';
          return;
        }
        try {
          await ctx.api(`/api/lite/projects/${encodeURIComponent(key)}`, { method: 'DELETE' });
          ctx.showToast('Project deleted', 'success');
          await ctx.loadProjects();
        } catch (err) {
          ctx.showToast(err.message, 'error');
        }
      };
    }
  }

  window.GoTestAdmin = {
    renderAccount,
    renderAdmin,
    renderProjectExtras,
  };
})();
