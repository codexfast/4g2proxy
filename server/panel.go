package main

import (
	"strings"
	"sync"
)

// logBuffer guarda as últimas linhas de log para exibir no painel.
type logBuffer struct {
	mu    sync.Mutex
	max   int
	lines []string
	part  string
}

func newLogBuffer(max int) *logBuffer {
	return &logBuffer{max: max}
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	text := b.part + string(p)
	parts := strings.Split(text, "\n")
	b.part = parts[len(parts)-1]
	for _, line := range parts[:len(parts)-1] {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		b.lines = append(b.lines, line)
		if len(b.lines) > b.max {
			b.lines = b.lines[len(b.lines)-b.max:]
		}
	}
	return len(p), nil
}

func (b *logBuffer) Lines() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]string, len(b.lines))
	copy(out, b.lines)
	return out
}

const panelHTML = `<!doctype html>
<html lang="pt-BR" data-bs-theme="dark">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>4G2Proxy — Painel</title>
<link href="https://cdn.jsdelivr.net/npm/bootstrap@5.3.3/dist/css/bootstrap.min.css" rel="stylesheet">
<link href="https://cdn.jsdelivr.net/npm/bootstrap-icons@1.11.3/font/bootstrap-icons.min.css" rel="stylesheet">
<style>
  body { background: #0b1120; }
  .mono { font-family: ui-monospace, SFMono-Regular, Consolas, monospace; }
  .phone-card { background: #111827; border-color: #1f2937; }
  .config-box { background: #0b1120; border: 1px solid #1f2937; border-radius: .6rem; padding: .65rem .75rem; }
  .ip-big { font-size: 1.55rem; font-weight: 700; line-height: 1.2; color: #4ade80; }
  .ip-big.off { color: #64748b; }
  .config-box .btn-link { color: #93c5fd; text-decoration: none; }
  .logs { max-height: 300px; overflow: auto; font-size: .76rem; background: #020617; border: 1px solid #1f2937; border-radius: .5rem; padding: .75rem; white-space: pre-wrap; word-break: break-word; margin: 0; }
  .qr-img { max-width: 340px; width: 100%; background: #fff; padding: 10px; border-radius: .75rem; }
  .card-title-name { font-weight: 600; }
  .cred-row { display: flex; align-items: center; gap: .25rem; }
  .cred-row .val { flex: 1; overflow-wrap: anywhere; }
  .cred-row .lbl { width: 52px; color: #94a3b8; flex: none; }
  .cred-row .btn { padding: 0 .25rem; line-height: 1.2; }
</style>
</head>
<body>
<nav class="navbar bg-body-tertiary border-bottom sticky-top">
  <div class="container-fluid">
    <span class="navbar-brand fw-bold mb-0"><i class="bi bi-broadcast-pin text-primary me-1"></i>4G2Proxy</span>
    <span class="text-secondary small me-auto ms-2 d-none d-md-inline" id="srvInfo"></span>
    <span class="badge text-bg-secondary me-2" id="summary">0 dispositivos</span>
    <button class="btn btn-primary btn-sm" id="btnAdd" data-bs-toggle="modal" data-bs-target="#addModal">
      <i class="bi bi-plus-lg"></i> Adicionar dispositivo
    </button>
  </div>
</nav>

<main class="container-fluid py-4">
  <div class="d-flex align-items-center mb-3">
    <h5 class="mb-0"><i class="bi bi-phone me-1"></i> Dispositivos</h5>
    <span class="text-secondary small ms-auto" id="updated"></span>
  </div>
  <div class="row g-3" id="cards"></div>
  <div class="text-secondary text-center py-5 d-none" id="empty">
    <i class="bi bi-phone fs-1 d-block mb-2"></i>
    Nenhum dispositivo cadastrado. Clique em <b>Adicionar dispositivo</b>.
  </div>

  <div class="card mt-4 phone-card">
    <div class="card-header d-flex align-items-center border-secondary-subtle">
      <i class="bi bi-terminal me-2"></i>Logs do servidor
    </div>
    <div class="card-body p-2">
      <pre class="logs" id="logs">carregando...</pre>
    </div>
  </div>
</main>

<!-- Modal adicionar dispositivo -->
<div class="modal fade" id="addModal" tabindex="-1" aria-hidden="true">
  <div class="modal-dialog modal-dialog-centered">
    <form class="modal-content" id="addForm">
      <div class="modal-header">
        <h5 class="modal-title"><i class="bi bi-plus-circle me-2"></i>Adicionar dispositivo</h5>
        <button type="button" class="btn-close" data-bs-dismiss="modal" aria-label="Fechar"></button>
      </div>
      <div class="modal-body">
        <div class="mb-3">
          <label class="form-label">Nome do celular</label>
          <input class="form-control" id="fName" placeholder="phone2" required pattern="[a-z0-9_-]{2,32}" autocomplete="off">
          <div class="form-text">Letras minúsculas, números, - ou _. Esse nome é usado no app (LER QR).</div>
        </div>
        <div class="row g-3">
          <div class="col-6">
            <label class="form-label">Usuário do proxy</label>
            <input class="form-control" id="fUser" value="gilberto" autocomplete="off">
          </div>
          <div class="col-6">
            <label class="form-label">Senha do proxy</label>
            <input class="form-control" id="fPass" placeholder="vazio = gerar" autocomplete="off">
          </div>
        </div>
        <div class="mt-3">
          <label class="form-label">Porta pública do proxy (opcional)</label>
          <input class="form-control" id="fPort" type="number" min="10801" max="10900" placeholder="vazio = automática (10801-10900)">
        </div>
        <div class="alert alert-danger mt-3 mb-0 d-none" id="addError"></div>
      </div>
      <div class="modal-footer">
        <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">Cancelar</button>
        <button type="submit" class="btn btn-primary" id="btnCreate"><i class="bi bi-check-lg"></i> Criar e mostrar QR</button>
      </div>
    </form>
  </div>
</div>

<!-- Modal QR -->
<div class="modal fade" id="qrModal" tabindex="-1" aria-hidden="true">
  <div class="modal-dialog modal-dialog-centered">
    <div class="modal-content">
      <div class="modal-header">
        <h5 class="modal-title"><i class="bi bi-qr-code me-2"></i>QR — <span id="qrName"></span></h5>
        <button type="button" class="btn-close" data-bs-dismiss="modal" aria-label="Fechar"></button>
      </div>
      <div class="modal-body text-center">
        <img id="qrImg" class="qr-img" alt="QR code do dispositivo">
        <p class="text-secondary small mt-3 mb-2">No celular, abra o app <b>4G2Proxy</b> e toque em <b>LER QR</b>.</p>
        <div class="config-box text-start mono small" id="qrCfg"></div>
      </div>
      <div class="modal-footer">
        <button class="btn btn-outline-primary btn-sm" id="qrCopy"><i class="bi bi-clipboard"></i> Copiar config do proxy</button>
        <button class="btn btn-outline-secondary btn-sm" data-bs-dismiss="modal">Fechar</button>
      </div>
    </div>
  </div>
</div>

<div class="toast-container position-fixed bottom-0 end-0 p-3" id="toasts"></div>

<script src="https://cdn.jsdelivr.net/npm/bootstrap@5.3.3/dist/js/bootstrap.bundle.min.js"></script>
<script>
(function () {
  'use strict';

  const cards = new Map();
  let phonesData = new Map();
  let logsText = '';
  let refreshTimer = null;
  let qrModal = null;
  let addModal = null;
  let qrPhoneName = '';

  const $ = (id) => document.getElementById(id);

  function setText(el, text) {
    if (!el) return;
    text = text === null || text === undefined ? '' : String(text);
    if (el.textContent !== text) el.textContent = text;
  }

  function toast(msg, ok) {
    const el = document.createElement('div');
    el.className = 'toast align-items-center border-0 ' + (ok === false ? 'text-bg-danger' : 'text-bg-success');
    el.setAttribute('role', 'alert');
    el.innerHTML = '<div class="d-flex"><div class="toast-body"></div>' +
      '<button type="button" class="btn-close btn-close-white me-2 m-auto" data-bs-dismiss="toast"></button></div>';
    el.querySelector('.toast-body').textContent = msg;
    $('toasts').appendChild(el);
    const t = new bootstrap.Toast(el, { delay: 2800 });
    t.show();
    el.addEventListener('hidden.bs.toast', () => el.remove());
  }

  function copyText(text, label) {
    if (!text) return;
    const done = () => toast((label || 'Valor') + ' copiado');
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(text).then(done, () => fallbackCopy(text, done));
    } else {
      fallbackCopy(text, done);
    }
  }

  function fallbackCopy(text, done) {
    const ta = document.createElement('textarea');
    ta.value = text;
    ta.style.position = 'fixed';
    ta.style.opacity = '0';
    document.body.appendChild(ta);
    ta.select();
    try { document.execCommand('copy'); done(); } catch (e) {}
    ta.remove();
  }

  function fmtBytes(n) {
    n = Number(n) || 0;
    if (n < 1024) return n + ' B';
    if (n < 1048576) return (n / 1024).toFixed(1) + ' KB';
    if (n < 1073741824) return (n / 1048576).toFixed(1) + ' MB';
    return (n / 1073741824).toFixed(2) + ' GB';
  }

  function fmtDate(s) {
    if (!s) return '-';
    const d = new Date(s);
    if (isNaN(d.getTime())) return s;
    return d.toLocaleString();
  }

  function splitAddr(addr) {
    if (!addr) return ['-', '-'];
    const i = addr.lastIndexOf(':');
    if (i < 0) return [addr, '-'];
    return [addr.slice(0, i), addr.slice(i + 1)];
  }

  function proxyText(p) {
    if (!p) return '';
    const parts = splitAddr(p.proxy_addr);
    return 'Proxy SOCKS5/HTTP\nHost: ' + parts[0] + '\nPorta: ' + parts[1] +
      '\nUsuário: ' + (p.proxy_user || '') + '\nSenha: ' + (p.proxy_pass || '');
  }

  function createCard(name) {
    const col = document.createElement('div');
    col.className = 'col-12 col-md-6 col-xxl-4';
    col.innerHTML = ` + "`" + `
      <div class="card phone-card h-100">
        <div class="card-body d-flex flex-column">
          <div class="d-flex justify-content-between align-items-center mb-2">
            <h5 class="mb-0 d-flex align-items-center gap-2">
              <i class="bi bi-phone text-primary"></i><span class="p-name card-title-name"></span>
            </h5>
            <span class="badge p-badge text-bg-secondary">OFFLINE</span>
          </div>
          <div class="mb-2">
            <div class="text-secondary small">IP atual de saída (4G)</div>
            <div class="ip-big mono p-ip off">—</div>
          </div>
          <div class="config-box mb-2">
            <div class="d-flex justify-content-between align-items-center mb-1">
              <span class="text-secondary small text-uppercase">Proxy SOCKS5 / HTTP</span>
              <button class="btn btn-outline-primary btn-sm py-0 p-copy-all"><i class="bi bi-clipboard-check"></i> Copiar tudo</button>
            </div>
            <div class="mono small">
              <div class="cred-row"><span class="lbl">Host</span><span class="val p-host">-</span><button class="btn btn-link btn-sm p-copy-host" title="Copiar host"><i class="bi bi-clipboard"></i></button></div>
              <div class="cred-row"><span class="lbl">Porta</span><span class="val p-port">-</span><button class="btn btn-link btn-sm p-copy-port" title="Copiar porta"><i class="bi bi-clipboard"></i></button></div>
              <div class="cred-row"><span class="lbl">Usuário</span><span class="val p-user">-</span><button class="btn btn-link btn-sm p-copy-user" title="Copiar usuário"><i class="bi bi-clipboard"></i></button></div>
              <div class="cred-row"><span class="lbl">Senha</span><span class="val p-pass">-</span><button class="btn btn-link btn-sm p-copy-pass" title="Copiar senha"><i class="bi bi-clipboard"></i></button></div>
            </div>
          </div>
          <div class="d-flex justify-content-between text-secondary small mb-1">
            <span><i class="bi bi-arrow-up-right"></i> <span class="p-up">0 B</span></span>
            <span><i class="bi bi-arrow-down-left"></i> <span class="p-down">0 B</span></span>
          </div>
          <div class="text-secondary small mb-2">Conectado desde: <span class="p-since">-</span></div>
          <div class="mt-auto d-flex flex-wrap gap-2">
            <button class="btn btn-sm btn-info p-qr"><i class="bi bi-qr-code"></i> QR / config</button>
            <button class="btn btn-sm btn-warning p-rotate"><i class="bi bi-arrow-repeat"></i> Trocar IP (avião)</button>
            <button class="btn btn-sm btn-outline-danger p-del ms-auto" title="Remover dispositivo"><i class="bi bi-trash"></i></button>
          </div>
          <div class="small mt-2 p-msg text-info"></div>
        </div>
      </div>` + "`" + `;
    const q = (s) => col.querySelector(s);
    const c = { col: col, q: q, data: null, msgTimer: null };
    setText(q('.p-name'), name);

    q('.p-copy-all').onclick = () => copyText(proxyText(c.data), 'Config do proxy');
    q('.p-copy-host').onclick = () => copyText(splitAddr(c.data && c.data.proxy_addr)[0], 'Host');
    q('.p-copy-port').onclick = () => copyText(splitAddr(c.data && c.data.proxy_addr)[1], 'Porta');
    q('.p-copy-user').onclick = () => copyText(c.data && c.data.proxy_user, 'Usuário');
    q('.p-copy-pass').onclick = () => copyText(c.data && c.data.proxy_pass, 'Senha');

    q('.p-qr').onclick = () => openQr(name);
    q('.p-del').onclick = async () => {
      if (!confirm('Remover o dispositivo ' + name + '? Ele será desconectado.')) return;
      try {
        const r = await fetch('api/phone/' + encodeURIComponent(name), { method: 'DELETE' });
        if (!r.ok) throw new Error('HTTP ' + r.status);
        toast('Dispositivo removido');
        await refresh();
      } catch (e) {
        toast('Erro ao remover: ' + e.message, false);
      }
    };
    q('.p-rotate').onclick = async () => {
      const btn = q('.p-rotate');
      const msg = q('.p-msg');
      btn.disabled = true;
      setText(msg, 'Enviando comando...');
      try {
        const r = await fetch('api/phone/' + encodeURIComponent(name) + '/airplane', { method: 'POST' });
        const j = await r.json().catch(() => ({}));
        if (!r.ok) {
          setText(msg, 'Erro: ' + (j.error || ('HTTP ' + r.status)));
        } else if (j.result && String(j.result).indexOf('erro') === 0) {
          setText(msg, String(j.result));
        } else {
          setText(msg, 'Modo avião ligado/desligado; aguardando reconexão...');
        }
      } catch (e) {
        setText(msg, 'Erro ao enviar comando');
      }
      setTimeout(() => { btn.disabled = false; }, 6000);
      clearTimeout(c.msgTimer);
      c.msgTimer = setTimeout(() => setText(msg, ''), 12000);
      setTimeout(refresh, 1500);
    };
    return c;
  }

  function updateCard(c, p) {
    c.data = p;
    const badge = c.q('.p-badge');
    const label = p.online ? 'ONLINE' : 'OFFLINE';
    if (badge.textContent !== label) {
      badge.textContent = label;
      badge.className = 'badge p-badge ' + (p.online ? 'text-bg-success' : 'text-bg-danger');
    }
    const ipEl = c.q('.p-ip');
    const ipText = p.online ? (p.egress_ip || 'consultando...') : '—';
    setText(ipEl, ipText);
    ipEl.classList.toggle('off', !p.online);

    const parts = splitAddr(p.proxy_addr);
    setText(c.q('.p-host'), parts[0]);
    setText(c.q('.p-port'), parts[1]);
    setText(c.q('.p-user'), p.proxy_user || '-');
    setText(c.q('.p-pass'), p.proxy_pass || '-');
    setText(c.q('.p-up'), fmtBytes(p.up_bytes));
    setText(c.q('.p-down'), fmtBytes(p.down_bytes));
    setText(c.q('.p-since'), p.connected_at ? fmtDate(p.connected_at) : '-');
  }

  function renderStatus(data) {
    if (data.public_addr) {
      setText($('srvInfo'), 'Túnel: ' + data.public_addr + (data.tls ? ' · TLS' : ' · sem TLS'));
    }
    const list = data.phones || [];
    phonesData = new Map();
    const seen = new Set();
    let onlineCount = 0;
    for (const p of list) {
      phonesData.set(p.name, p);
      if (p.online) onlineCount++;
      seen.add(p.name);
      let c = cards.get(p.name);
      if (!c) {
        c = createCard(p.name);
        cards.set(p.name, c);
        $('cards').appendChild(c.col);
      }
      updateCard(c, p);
    }
    for (const name of Array.from(cards.keys())) {
      if (!seen.has(name)) {
        const c = cards.get(name);
        c.col.remove();
        cards.delete(name);
      }
    }
    $('empty').classList.toggle('d-none', list.length > 0);
    setText($('summary'), list.length + (list.length === 1 ? ' dispositivo · ' : ' dispositivos · ') + onlineCount + ' online');
  }

  function renderLogs(lines) {
    const text = (lines || []).join('\n');
    if (text === logsText) return;
    logsText = text;
    const pre = $('logs');
    const stick = pre.scrollTop + pre.clientHeight >= pre.scrollHeight - 20;
    pre.textContent = text || '(sem logs)';
    if (stick) pre.scrollTop = pre.scrollHeight;
  }

  async function refresh() {
    clearTimeout(refreshTimer);
    try {
      if (!document.hidden) {
        const rs = await fetch('api/status', { cache: 'no-store' });
        if (rs.ok) renderStatus(await rs.json());
        const rl = await fetch('api/logs', { cache: 'no-store' });
        if (rl.ok) renderLogs(await rl.json());
        setText($('updated'), 'Atualizado às ' + new Date().toLocaleTimeString());
      }
    } catch (e) {
      // tenta de novo no próximo ciclo
    }
    refreshTimer = setTimeout(refresh, 4000);
  }

  function openQr(name) {
    qrPhoneName = name;
    setText($('qrName'), name);
    const img = $('qrImg');
    img.src = 'qr/' + encodeURIComponent(name) + '.png?ts=' + Date.now();
    const p = phonesData.get(name);
    const cfg = $('qrCfg');
    cfg.textContent = proxyText(p);
    if (qrModal) qrModal.show();
  }

  function initModals() {
    qrModal = new bootstrap.Modal($('qrModal'));
    addModal = new bootstrap.Modal($('addModal'));
    $('qrCopy').onclick = () => copyText(proxyText(phonesData.get(qrPhoneName)), 'Config do proxy');
    $('addForm').addEventListener('submit', async (ev) => {
      ev.preventDefault();
      const errBox = $('addError');
      errBox.classList.add('d-none');
      const btn = $('btnCreate');
      btn.disabled = true;
      const body = {
        name: $('fName').value.trim().toLowerCase(),
        proxy_user: $('fUser').value.trim(),
        proxy_pass: $('fPass').value.trim(),
        proxy_port: parseInt($('fPort').value || '0', 10) || 0
      };
      try {
        const r = await fetch('api/phones', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(body)
        });
        const j = await r.json().catch(() => ({}));
        if (!r.ok || !j.ok) {
          errBox.textContent = j.error || ('HTTP ' + r.status);
          errBox.classList.remove('d-none');
          return;
        }
        addModal.hide();
        $('addForm').reset();
        $('fUser').value = 'gilberto';
        toast('Dispositivo ' + body.name + ' criado');
        await refresh();
        openQr(body.name);
      } catch (e) {
        errBox.textContent = 'Falha ao criar: ' + e.message;
        errBox.classList.remove('d-none');
      } finally {
        btn.disabled = false;
      }
    });
  }

  initModals();
  refresh();
})();
</script>
</body>
</html>`
