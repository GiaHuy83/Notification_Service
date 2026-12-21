package console

const consoleHTML = `<!DOCTYPE html>
<html lang="vi">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>Notification Service Console</title>
  <style>
    :root {
      --bg: #0b0f19;
      --surface: #121826;
      --surface-2: #1a2235;
      --border: #263149;
      --text: #e6edf7;
      --muted: #8b9bb4;
      --accent: #3b82f6;
      --accent-hover: #2563eb;
      --green: #10b981;
      --amber: #f59e0b;
      --red: #ef4444;
    }
    * { box-sizing: border-box; margin: 0; padding: 0; }
    body {
      font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Inter, sans-serif;
      background: var(--bg);
      color: var(--text);
      line-height: 1.5;
      min-height: 100vh;
    }
    .hidden { display: none !important; }
    button {
      cursor: pointer; border: none; border-radius: 8px;
      font-weight: 600; font-size: 13px; padding: 8px 14px;
      transition: background 0.15s;
    }
    .btn-primary { background: var(--accent); color: #fff; }
    .btn-primary:hover { background: var(--accent-hover); }
    .btn-secondary { background: var(--surface-2); color: var(--text); border: 1px solid var(--border); }
    .btn-secondary:hover { background: #232d45; }
    .btn-danger { background: rgba(239,68,68,0.15); color: #fca5a5; border: 1px solid rgba(239,68,68,0.35); }
    .btn-sm { padding: 5px 10px; font-size: 12px; }
    input, select, textarea {
      width: 100%; background: #0d1320; color: var(--text);
      border: 1px solid var(--border); border-radius: 8px;
      padding: 9px 12px; font-size: 13px; outline: none;
    }
    textarea { min-height: 90px; font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; }
    input:focus, select:focus, textarea:focus { border-color: var(--accent); }

    #login-screen { display: flex; align-items: center; justify-content: center; min-height: 100vh; padding: 20px; }
    .login-card {
      width: 100%; max-width: 420px; background: var(--surface);
      border: 1px solid var(--border); border-radius: 14px; padding: 32px;
      box-shadow: 0 20px 50px rgba(0,0,0,0.4);
    }
    .login-card h1 { font-size: 20px; margin-bottom: 6px; }
    .login-card p { color: var(--muted); font-size: 13px; margin-bottom: 20px; }
    .form-group { margin-bottom: 13px; }
    .form-group label { display: block; font-size: 12px; color: var(--muted); margin-bottom: 5px; font-weight: 500; }

    header {
      background: var(--surface); border-bottom: 1px solid var(--border);
      padding: 14px 24px; display: flex; align-items: center; justify-content: space-between;
      gap: 16px; flex-wrap: wrap;
    }
    .brand { display: flex; align-items: center; gap: 10px; font-weight: 700; font-size: 16px; }
    .brand-dot { width: 10px; height: 10px; border-radius: 50%; background: var(--green); box-shadow: 0 0 10px var(--green); }
    .nav-tabs { display: flex; gap: 8px; flex-wrap: wrap; }
    .nav-tab { background: transparent; color: var(--muted); padding: 8px 14px; border-radius: 8px; }
    .nav-tab.active { background: var(--surface-2); color: var(--text); border: 1px solid var(--border); }
    main { max-width: 1280px; margin: 0 auto; padding: 24px; }

    .kpi-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(190px, 1fr)); gap: 14px; margin-bottom: 22px; }
    .kpi-card { background: var(--surface); border: 1px solid var(--border); border-radius: 12px; padding: 16px 18px; }
    .kpi-label { font-size: 12px; color: var(--muted); margin-bottom: 6px; }
    .kpi-val { font-size: 24px; font-weight: 700; }

    .panel { background: var(--surface); border: 1px solid var(--border); border-radius: 12px; padding: 18px; margin-bottom: 20px; }
    .toolbar { display: flex; gap: 10px; flex-wrap: wrap; align-items: center; justify-content: space-between; margin-bottom: 16px; }
    .toolbar-left { display: flex; gap: 10px; flex-wrap: wrap; flex: 1; }
    .toolbar-left input { max-width: 280px; }
    .toolbar-left select { max-width: 160px; }

    table { width: 100%; border-collapse: collapse; font-size: 13px; }
    th, td { text-align: left; padding: 11px 12px; border-bottom: 1px solid var(--border); }
    th { color: var(--muted); font-weight: 600; font-size: 12px; text-transform: uppercase; letter-spacing: 0.04em; }
    tr:hover td { background: rgba(255,255,255,0.02); }
    .mono { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 12px; }

    .badge { display: inline-block; padding: 3px 8px; border-radius: 999px; font-size: 11px; font-weight: 700; }
    .st-SENT { background: rgba(16,185,129,0.16); color: #34d399; }
    .st-PENDING, .st-RETRYING { background: rgba(245,158,11,0.16); color: #fbbf24; }
    .st-FAILED { background: rgba(239,68,68,0.16); color: #f87171; }

    .provider-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(340px, 1fr)); gap: 18px; }
    .provider-card { background: var(--surface); border: 1px solid var(--border); border-radius: 12px; padding: 20px; }
    .provider-head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 12px; }
    .provider-title { font-size: 15px; font-weight: 700; }
    .toggle-row { display: flex; align-items: center; gap: 8px; font-size: 13px; }
    .toggle-row input[type=checkbox] { width: 16px; height: 16px; }

    .modal-backdrop {
      position: fixed; inset: 0; background: rgba(0,0,0,0.65);
      display: flex; align-items: center; justify-content: center; padding: 20px; z-index: 50;
    }
    .modal {
      width: 100%; max-width: 660px; max-height: 90vh; overflow-y: auto;
      background: var(--surface); border: 1px solid var(--border); border-radius: 14px; padding: 22px;
    }
    .modal-head { display: flex; justify-content: space-between; align-items: center; margin-bottom: 16px; }
    pre {
      background: #0d1320; border: 1px solid var(--border); border-radius: 8px;
      padding: 12px; overflow-x: auto; font-size: 12px; color: #cbd5e1;
    }
    .toast {
      position: fixed; right: 20px; bottom: 20px; background: var(--surface-2);
      border: 1px solid var(--border); color: var(--text); padding: 11px 16px;
      border-radius: 10px; font-size: 13px; box-shadow: 0 10px 30px rgba(0,0,0,0.4); z-index: 100;
    }
  </style>
</head>
<body>
  <div id="login-screen">
    <div class="login-card">
      <h1>Notification Service Console</h1>
      <p>Đăng nhập bằng <code>X-API-Key</code> để quản lý lịch sử gửi, templates, và cấu hình Key của Resend, SMTP, Discord, Telegram.</p>
      <div class="form-group">
        <label>API Key (từ biến môi trường API_KEYS)</label>
        <input id="login-key" type="password" placeholder="Nhập API key..." />
      </div>
      <div id="login-err" style="color:#f87171;font-size:12px;margin-bottom:10px;" class="hidden"></div>
      <button class="btn-primary" style="width:100%" onclick="login()">Đăng nhập Console</button>
    </div>
  </div>

  <div id="app-shell" class="hidden">
    <header>
      <div class="brand">
        <span class="brand-dot"></span>
        <span>Notification Service Console</span>
        <span id="schema-badge" class="badge st-SENT" style="font-weight:600">schema: notifications</span>
      </div>
      <div class="nav-tabs">
        <button class="nav-tab active" data-tab="logs" onclick="switchTab('logs')">Lịch sử Gửi</button>
        <button class="nav-tab" data-tab="providers" onclick="switchTab('providers')">Cổng nhập Key Providers</button>
        <button class="nav-tab" data-tab="templates" onclick="switchTab('templates')">Templates</button>
        <button class="nav-tab" data-tab="mcp" onclick="switchTab('mcp')">MCP &amp; Tích hợp</button>
      </div>
      <button class="btn-secondary btn-sm" onclick="logout()">Đăng xuất</button>
    </header>

    <main>
      <!-- TAB 1: Delivery Logs -->
      <section id="tab-logs">
        <div class="kpi-grid">
          <div class="kpi-card"><div class="kpi-label">Tổng thông báo</div><div class="kpi-val" id="kpi-total">0</div></div>
          <div class="kpi-card"><div class="kpi-label">Đã gửi (SENT)</div><div class="kpi-val" style="color:var(--green)" id="kpi-sent">0</div></div>
          <div class="kpi-card"><div class="kpi-label">Đang chờ / Retry</div><div class="kpi-val" style="color:var(--amber)" id="kpi-pending">0</div></div>
          <div class="kpi-card"><div class="kpi-label">Thất bại (FAILED)</div><div class="kpi-val" style="color:var(--red)" id="kpi-failed">0</div></div>
        </div>

        <div class="panel">
          <div class="toolbar">
            <div class="toolbar-left">
              <input id="log-search" placeholder="Tìm theo ID, recipient, subject, template..." onkeydown="if(event.key==='Enter') loadLogs()" />
              <select id="log-status" onchange="loadLogs()">
                <option value="">Tất cả trạng thái</option>
                <option value="SENT">SENT</option>
                <option value="PENDING">PENDING</option>
                <option value="RETRYING">RETRYING</option>
                <option value="FAILED">FAILED</option>
              </select>
              <select id="log-channel" onchange="loadLogs()">
                <option value="">Tất cả kênh</option>
                <option value="EMAIL">EMAIL</option>
                <option value="WEBHOOK">WEBHOOK (Discord/Telegram)</option>
              </select>
              <button class="btn-secondary" onclick="loadLogs()">Làm mới</button>
            </div>
            <button class="btn-primary" onclick="openSendModal()">+ Gửi thông báo test</button>
          </div>
          <div style="overflow-x:auto">
            <table>
              <thead>
                <tr>
                  <th>ID</th>
                  <th>Kênh / Provider</th>
                  <th>Người nhận</th>
                  <th>Tiêu đề / Template</th>
                  <th>Trạng thái</th>
                  <th>Attempts</th>
                  <th>Thao tác</th>
                </tr>
              </thead>
              <tbody id="logs-tbody">
                <tr><td colspan="7" style="text-align:center;color:var(--muted)">Đang tải...</td></tr>
              </tbody>
            </table>
          </div>
        </div>
      </section>

      <!-- TAB 2: Providers -->
      <section id="tab-providers" class="hidden">
        <div style="margin-bottom:16px;color:var(--muted);font-size:13px;">
          Nhập key của <strong>Resend</strong>, <strong>SMTP</strong> (tự fallback khi Resend lỗi 5xx), <strong>Discord Webhook</strong> và <strong>Telegram Bot</strong>. Priority nhỏ hơn sẽ được ưu tiên gọi trước (Primary → Fallback). Lưu xong tự động <strong>hot-reload ngay lập tức</strong> không cần restart Render.
        </div>
        <div id="provider-grid" class="provider-grid"></div>
      </section>

      <!-- TAB 3: Templates -->
      <section id="tab-templates" class="hidden">
        <div class="panel">
          <div class="toolbar">
            <h3>Danh sách Templates ({{variable}})</h3>
            <button class="btn-primary" onclick="openTemplateModal()">+ Tạo / Sửa Template</button>
          </div>
          <div style="overflow-x:auto">
            <table>
              <thead>
                <tr><th>Template ID</th><th>Tên</th><th>Kênh</th><th>Format</th><th>Subject</th><th>Thao tác</th></tr>
              </thead>
              <tbody id="tpl-tbody">
                <tr><td colspan="6" style="text-align:center;color:var(--muted)">Chưa có template nào.</td></tr>
              </tbody>
            </table>
          </div>
        </div>
      </section>

      <!-- TAB 4: MCP -->
      <section id="tab-mcp" class="hidden">
        <div class="panel">
          <h3 style="margin-bottom:10px;">Kết nối AI Agent qua Streamable HTTP MCP</h3>
          <pre id="mcp-snippet"></pre>
        </div>
        <div class="panel">
          <h3 style="margin-bottom:10px;">Ví dụ gọi API gửi Discord / Email</h3>
          <pre id="curl-snippet"></pre>
        </div>
      </section>
    </main>
  </div>

  <!-- Send Test Modal -->
  <div id="send-modal" class="modal-backdrop hidden">
    <div class="modal">
      <div class="modal-head">
        <h3>Gửi thông báo trực tiếp</h3>
        <button class="btn-secondary btn-sm" onclick="closeModal('send-modal')">Đóng</button>
      </div>
      <div class="form-group">
        <label>Kênh (Channel)</label>
        <select id="sn-channel">
          <option value="WEBHOOK">WEBHOOK (Discord / Telegram)</option>
          <option value="EMAIL">EMAIL (Resend -> SMTP Fallback)</option>
        </select>
      </div>
      <div class="form-group">
        <label>Provider cụ thể (để trống để tự chọn theo priority + fallback)</label>
        <select id="sn-provider">
          <option value="">Tự động (Primary → Fallback)</option>
          <option value="discord">discord</option>
          <option value="telegram">telegram</option>
          <option value="resend">resend</option>
          <option value="smtp">smtp</option>
        </select>
      </div>
      <div class="form-group">
        <label>Người nhận (Email / Discord Webhook URL hoặc "default" / Telegram Chat ID)</label>
        <input id="sn-recipient" value="default" />
      </div>
      <div class="form-group">
        <label>Template ID (tuỳ chọn — bỏ trống nếu nhập Subject/Body trực tiếp)</label>
        <input id="sn-template" placeholder="welcome_email" />
      </div>
      <div class="form-group">
        <label>Subject / Tiêu đề Embed</label>
        <input id="sn-subject" value="Thông báo hệ thống" />
      </div>
      <div class="form-group">
        <label>Body (HTML / Markdown / Text — hỗ trợ {{variable}})</label>
        <textarea id="sn-body">Xin chào {{user_name}}, hệ thống Notification Service hoạt động ổn định!</textarea>
      </div>
      <div class="form-group">
        <label>Variables JSON</label>
        <input id="sn-vars" value='{"user_name":"Admin"}' />
      </div>
      <button class="btn-primary" style="width:100%" onclick="submitSend()">Gửi ngay (Sync)</button>
    </div>
  </div>

  <!-- Template Modal -->
  <div id="tpl-modal" class="modal-backdrop hidden">
    <div class="modal">
      <div class="modal-head">
        <h3>Tạo / Cập nhật Template</h3>
        <button class="btn-secondary btn-sm" onclick="closeModal('tpl-modal')">Đóng</button>
      </div>
      <div class="form-group"><label>Template ID (slug)</label><input id="tp-id" placeholder="otp_login" /></div>
      <div class="form-group"><label>Tên hiển thị</label><input id="tp-name" placeholder="OTP Đăng nhập" /></div>
      <div class="form-group">
        <label>Kênh</label>
        <select id="tp-channel"><option value="EMAIL">EMAIL</option><option value="WEBHOOK">WEBHOOK</option></select>
      </div>
      <div class="form-group">
        <label>Format</label>
        <select id="tp-format"><option value="html">html</option><option value="markdown">markdown</option><option value="text">text</option></select>
      </div>
      <div class="form-group"><label>Subject</label><input id="tp-subject" placeholder="Mã OTP của {{user_name}}" /></div>
      <div class="form-group"><label>Body</label><textarea id="tp-body">Xin chào {{user_name}}, mã xác thực của bạn là {{otp_code}}.</textarea></div>
      <button class="btn-primary" style="width:100%" onclick="saveTemplate()">Lưu Template</button>
    </div>
  </div>

  <!-- Detail Modal -->
  <div id="detail-modal" class="modal-backdrop hidden">
    <div class="modal">
      <div class="modal-head">
        <h3>Chi tiết Notification &amp; Attempt Logs</h3>
        <button class="btn-secondary btn-sm" onclick="closeModal('detail-modal')">Đóng</button>
      </div>
      <pre id="detail-json"></pre>
    </div>
  </div>

  <div id="toast" class="toast hidden"></div>

  <script>
    const PROVIDER_META = {
      resend: {
        title: "Resend API (Email Primary)",
        fields: [
          { key: "base_url", label: "Base URL", secret: false },
          { key: "api_key", label: "Resend API Key (re_...)", secret: true },
          { key: "from_email", label: "From Email", secret: false }
        ]
      },
      smtp: {
        title: "SMTP (Email Fallback)",
        fields: [
          { key: "host", label: "SMTP Host", secret: false },
          { key: "port", label: "SMTP Port (587)", secret: false },
          { key: "username", label: "Username", secret: false },
          { key: "password", label: "Password / App Password", secret: true },
          { key: "from_email", label: "From Email", secret: false }
        ]
      },
      discord: {
        title: "Discord Webhook (Chat/Alerts)",
        fields: [
          { key: "default_webhook_url", label: "Default Discord Webhook URL", secret: true },
          { key: "username", label: "Bot Username", secret: false },
          { key: "avatar_url", label: "Bot Avatar URL (optional)", secret: false }
        ]
      },
      telegram: {
        title: "Telegram Bot API (Chat/Alerts)",
        fields: [
          { key: "api_base_url", label: "API Base URL", secret: false },
          { key: "bot_token", label: "Bot Token (123456:ABC...)", secret: true },
          { key: "default_chat_id", label: "Default Chat ID", secret: false }
        ]
      }
    };

    let apiKey = sessionStorage.getItem("notif_api_key") || "";
    let overviewData = null;

    function toast(msg) {
      const el = document.getElementById("toast");
      el.textContent = msg;
      el.classList.remove("hidden");
      setTimeout(() => el.classList.add("hidden"), 3200);
    }

    async function apiFetch(url, opts = {}) {
      const headers = Object.assign({ "X-API-Key": apiKey }, opts.headers || {});
      const res = await fetch(url, Object.assign({}, opts, { headers }));
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error?.message || data.error || ("HTTP " + res.status));
      return data;
    }

    async function login() {
      const key = document.getElementById("login-key").value.trim();
      const errEl = document.getElementById("login-err");
      errEl.classList.add("hidden");
      if (!key) { errEl.textContent = "Vui lòng nhập API Key"; errEl.classList.remove("hidden"); return; }
      apiKey = key;
      try {
        await loadOverview();
        sessionStorage.setItem("notif_api_key", apiKey);
        document.getElementById("login-screen").classList.add("hidden");
        document.getElementById("app-shell").classList.remove("hidden");
        loadLogs(); loadProviders(); loadTemplates();
      } catch (e) {
        apiKey = "";
        errEl.textContent = "Đăng nhập thất bại: " + e.message;
        errEl.classList.remove("hidden");
      }
    }

    function logout() { sessionStorage.removeItem("notif_api_key"); location.reload(); }

    function switchTab(name) {
      ["logs", "providers", "templates", "mcp"].forEach(t => {
        document.getElementById("tab-" + t).classList.toggle("hidden", t !== name);
      });
      document.querySelectorAll(".nav-tab").forEach(btn => {
        btn.classList.toggle("active", btn.dataset.tab === name);
      });
      if (name === "logs") { loadOverview(); loadLogs(); }
      if (name === "providers") loadProviders();
      if (name === "templates") loadTemplates();
      if (name === "mcp") renderMCPSnippets();
    }

    async function loadOverview() {
      overviewData = await apiFetch("/console/api/overview");
      document.getElementById("schema-badge").textContent = "schema: " + (overviewData.db_schema || "notifications");
      const st = overviewData.stats || {};
      document.getElementById("kpi-total").textContent = st.total_count || 0;
      document.getElementById("kpi-sent").textContent = st.sent_count || 0;
      document.getElementById("kpi-pending").textContent = (st.pending_count || 0) + (st.retrying_count || 0);
      document.getElementById("kpi-failed").textContent = st.failed_count || 0;
      renderMCPSnippets();
    }

    async function loadLogs() {
      const qs = new URLSearchParams();
      const s = document.getElementById("log-search").value.trim();
      const st = document.getElementById("log-status").value;
      const ch = document.getElementById("log-channel").value;
      if (s) qs.set("search", s);
      if (st) qs.set("status", st);
      if (ch) qs.set("channel", ch);
      try {
        const data = await apiFetch("/console/api/notifications?" + qs.toString());
        const tbody = document.getElementById("logs-tbody");
        if (!data.items || data.items.length === 0) {
          tbody.innerHTML = '<tr><td colspan="7" style="text-align:center;color:var(--muted);padding:24px;">Chưa có thông báo nào.</td></tr>';
          return;
        }
        tbody.innerHTML = data.items.map(n => ` + "`" + `<tr>
          <td class="mono">${n.id}</td>
          <td><strong>${n.channel}</strong> <span style="color:var(--muted)">${n.provider || ""}</span></td>
          <td class="mono" style="max-width:220px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">${n.recipient}</td>
          <td>${n.subject || n.template_id || "(raw)"}</td>
          <td><span class="badge st-${n.status}">${n.status}</span></td>
          <td>${n.attempt_count}</td>
          <td><button class="btn-secondary btn-sm" onclick="inspectNotif('${n.id}')">Chi tiết</button></td>
        </tr>` + "`" + `).join("");
      } catch (e) { toast("Lỗi tải logs: " + e.message); }
    }

    async function inspectNotif(id) {
      try {
        const data = await apiFetch("/api/v1/notifications/" + encodeURIComponent(id));
        document.getElementById("detail-json").textContent = JSON.stringify(data, null, 2);
        document.getElementById("detail-modal").classList.remove("hidden");
      } catch (e) { toast("Lỗi: " + e.message); }
    }

    async function loadProviders() {
      try {
        const data = await apiFetch("/console/api/providers");
        const grid = document.getElementById("provider-grid");
        grid.innerHTML = (data.providers || []).map(p => {
          const meta = PROVIDER_META[p.provider] || { title: p.provider, fields: [] };
          const fieldsHTML = meta.fields.map(f => {
            const val = (p.config && p.config[f.key]) || "";
            return ` + "`" + `<div class="form-group">
              <label>${f.label}</label>
              <input id="prov-${p.provider}-${f.key}" type="${f.secret ? "password" : "text"}" value="${val.replace(/"/g, "&quot;")}" placeholder="${f.secret ? "Nhập secret mới (để trống nếu giữ nguyên)" : ""}" />
            </div>` + "`" + `;
          }).join("");
          return ` + "`" + `<div class="provider-card">
            <div class="provider-head">
              <div class="provider-title">${meta.title}</div>
              <label class="toggle-row">
                <input id="prov-${p.provider}-enabled" type="checkbox" ${p.enabled ? "checked" : ""} />
                <span>${p.enabled ? "Đang bật" : "Đang tắt"}</span>
              </label>
            </div>
            <div class="form-group">
              <label>Priority (nhỏ hơn = Primary, lớn hơn = Fallback)</label>
              <input id="prov-${p.provider}-priority" type="number" value="${p.priority || 10}" />
            </div>
            ${fieldsHTML}
            <button class="btn-primary" style="width:100%" onclick="saveProvider('${p.provider}')">Lưu &amp; Hot-Reload ${p.provider.toUpperCase()}</button>
          </div>` + "`" + `;
        }).join("");
      } catch (e) { toast("Lỗi tải providers: " + e.message); }
    }

    async function saveProvider(name) {
      const meta = PROVIDER_META[name];
      const enabled = document.getElementById("prov-" + name + "-enabled").checked;
      const priority = parseInt(document.getElementById("prov-" + name + "-priority").value, 10) || 10;
      const cfg = {};
      meta.fields.forEach(f => {
        cfg[f.key] = document.getElementById("prov-" + name + "-" + f.key).value.trim();
      });
      try {
        await apiFetch("/console/api/providers/" + name, {
          method: "PUT",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ enabled, priority, config: cfg })
        });
        toast("Đã lưu & hot-reload " + name.toUpperCase() + " thành công!");
        loadProviders(); loadOverview();
      } catch (e) { toast("Lỗi lưu " + name + ": " + e.message); }
    }

    async function loadTemplates() {
      try {
        const data = await apiFetch("/console/api/templates");
        const tbody = document.getElementById("tpl-tbody");
        if (!data.items || data.items.length === 0) {
          tbody.innerHTML = '<tr><td colspan="6" style="text-align:center;color:var(--muted);padding:20px;">Chưa có template nào.</td></tr>';
          return;
        }
        tbody.innerHTML = data.items.map(t => ` + "`" + `<tr>
          <td class="mono">${t.id}</td>
          <td>${t.name}</td>
          <td><strong>${t.channel}</strong></td>
          <td>${t.format}</td>
          <td>${t.subject}</td>
          <td><button class="btn-danger btn-sm" onclick="deleteTemplate('${t.id}')">Xóa</button></td>
        </tr>` + "`" + `).join("");
      } catch (e) { toast("Lỗi tải templates: " + e.message); }
    }

    function openTemplateModal() { document.getElementById("tpl-modal").classList.remove("hidden"); }
    async function saveTemplate() {
      const payload = {
        id: document.getElementById("tp-id").value.trim(),
        name: document.getElementById("tp-name").value.trim(),
        channel: document.getElementById("tp-channel").value,
        format: document.getElementById("tp-format").value,
        subject: document.getElementById("tp-subject").value.trim(),
        body: document.getElementById("tp-body").value
      };
      try {
        await apiFetch("/console/api/templates", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(payload)
        });
        closeModal("tpl-modal");
        toast("Đã lưu template: " + payload.id);
        loadTemplates();
      } catch (e) { toast("Lỗi lưu template: " + e.message); }
    }

    async function deleteTemplate(id) {
      if (!confirm("Xóa template " + id + "?")) return;
      try {
        await apiFetch("/console/api/templates/" + encodeURIComponent(id), { method: "DELETE" });
        toast("Đã xóa template " + id);
        loadTemplates();
      } catch (e) { toast("Lỗi xóa: " + e.message); }
    }

    function openSendModal() { document.getElementById("send-modal").classList.remove("hidden"); }
    function closeModal(id) { document.getElementById(id).classList.add("hidden"); }

    async function submitSend() {
      let vars = {};
      try { vars = JSON.parse(document.getElementById("sn-vars").value || "{}"); } catch (_) {}
      const payload = {
        channel: document.getElementById("sn-channel").value,
        provider: document.getElementById("sn-provider").value,
        recipient: document.getElementById("sn-recipient").value.trim(),
        template_id: document.getElementById("sn-template").value.trim(),
        subject: document.getElementById("sn-subject").value.trim(),
        body: document.getElementById("sn-body").value,
        variables: vars,
        sync: true
      };
      try {
        const res = await apiFetch("/api/v1/notifications", {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
            "Idempotency-Key": "console-" + Date.now()
          },
          body: JSON.stringify(payload)
        });
        closeModal("send-modal");
        toast("Kết quả gửi: " + res.status);
        loadOverview(); loadLogs();
        inspectNotif(res.id);
      } catch (e) { toast("Gửi thất bại: " + e.message); }
    }

    function renderMCPSnippets() {
      const base = (overviewData && overviewData.app_url) || location.origin;
      document.getElementById("mcp-snippet").textContent = JSON.stringify({
        mcpServers: {
          "notification-service": {
            url: base + "/mcp",
            headers: { "X-API-Key": apiKey || "<YOUR_API_KEY>" }
          }
        }
      }, null, 2);

      document.getElementById("curl-snippet").textContent =
        "curl -X POST " + base + "/api/v1/notifications \\\n" +
        "  -H 'Content-Type: application/json' \\\n" +
        "  -H 'X-API-Key: <YOUR_API_KEY>' \\\n" +
        "  -H 'Idempotency-Key: alert-001' \\\n" +
        "  -d '{\"channel\":\"WEBHOOK\",\"provider\":\"discord\",\"recipient\":\"default\",\"subject\":\"New Order\",\"body\":\"Order #1001 paid successfully!\"}'";
    }

    if (apiKey) {
      document.getElementById("login-key").value = apiKey;
      login();
    }
  </script>
</body>
</html>
`
