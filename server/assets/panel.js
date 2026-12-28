(() => {
  'use strict';
  const $ = id => document.getElementById(id);
  const phones = new Map();
  const rows = new Map();
  const rotating = new Set();
  const deleting = new Set();
  const rotationMessages = new Map();
  const detailModal = new bootstrap.Modal($('detail-modal'));
  const addModal = new bootstrap.Modal($('add-modal'));
  const qrModal = new bootstrap.Modal($('qr-modal'));
  const editModal = new bootstrap.Modal($('edit-modal'));
  const notice = new bootstrap.Toast($('notice'), { delay: 3500 });
  let detailName = '';
  let qrName = '';
  let editName = '';
  let refreshTimer;
  let refreshing;
  let logsText = '';
  let loaded = false;

  function setText(el, text) {
    text = text == null ? '' : String(text);
    if (el.textContent !== text) el.textContent = text;
  }
  function setValue(el, value) {
    value = value == null ? '' : String(value);
    if (el.value !== value) el.value = value;
  }
  function errorBox(id, message) {
    setText($(id), message);
    $(id).classList.toggle('d-none', !message);
  }
  function toast(message) { setText($('notice-text'), message); notice.show(); }
  function bytes(n) {
    n = Number(n) || 0;
    if (n < 1024) return n + ' B';
    if (n < 1048576) return (n / 1024).toFixed(1) + ' KB';
    if (n < 1073741824) return (n / 1048576).toFixed(1) + ' MB';
    return (n / 1073741824).toFixed(2) + ' GB';
  }
  function address(p) {
    const value = p.proxy_addr || '';
    const i = value.lastIndexOf(':');
    return i < 0 ? [value, ''] : [value.slice(0, i), value.slice(i + 1)];
  }
  function proxyText(p) {
    const [host, port] = address(p);
    return 'Proxy SOCKS5/HTTP\nHost: ' + host + '\nPorta: ' + port +
      '\nUsuário: ' + (p.proxy_user || '') + '\nSenha: ' + (p.proxy_pass || '');
  }
  async function copy(text) {
    try {
      if (navigator.clipboard && window.isSecureContext) {
        await navigator.clipboard.writeText(text);
      } else {
        const ta = document.createElement('textarea');
        ta.value = text;
        ta.style.cssText = 'position:fixed;opacity:0';
        // Keep the fallback inside the active modal's focus trap.
        const parent = document.querySelector('.modal.show .modal-body') || document.body;
        parent.appendChild(ta);
        ta.select();
        let copied;
        try { copied = document.execCommand('copy'); }
        finally { ta.remove(); }
        if (!copied) throw new Error('clipboard');
      }
      toast('Copiado');
    } catch (_) { toast('Não foi possível copiar. Selecione o campo e copie manualmente.'); }
  }
  async function request(path, options = {}) {
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), 20000);
    try {
      const response = await fetch(path, { ...options, cache: 'no-store', signal: controller.signal });
      const data = await response.json().catch(() => ({}));
      if (!response.ok) {
        const message = response.status === 401 ? 'Login do painel expirou. Recarregue a página.' :
          data.error || 'Falha HTTP ' + response.status;
        throw new Error(message);
      }
      return data;
    } catch (e) {
      if (e.name === 'AbortError' || e instanceof TypeError) {
        throw new Error(options.method ? 'Sem confirmação do servidor. Confira o estado antes de tentar novamente.' :
          'Servidor indisponível. Os dados exibidos podem estar desatualizados.');
      }
      throw e;
    } finally { clearTimeout(timer); }
  }
  function statusBadge(el, p) {
    setText(el, p.online ? 'Online' : 'Offline');
    el.classList.remove('bg-green-lt', 'bg-secondary-lt');
    el.classList.add('badge', p.online ? 'bg-green-lt' : 'bg-secondary-lt');
  }
  function createRow(name) {
    const tr = document.createElement('tr');
    tr.innerHTML = '<td><button class="btn btn-link p-0 name"></button></td>' +
      '<td><span class="badge status"></span></td><td class="font-monospace ip"></td>' +
      '<td class="port"></td><td class="text-secondary traffic"></td>' +
      '<td class="text-end"><button class="btn btn-sm details">Detalhes</button></td>';
    setText(tr.querySelector('.name'), name);
    tr.querySelectorAll('button').forEach(b => b.addEventListener('click', () => openDetails(name)));
    return tr;
  }
  function filterRows() {
    const query = $('search').value.trim().toLowerCase();
    let visible = 0;
    for (const [name, row] of rows) {
      row.hidden = !name.toLowerCase().includes(query);
      if (!row.hidden) visible++;
    }
    $('empty-state').hidden = visible > 0;
    if (loaded) setText($('empty-state'), phones.size ? 'Nenhum dispositivo encontrado.' :
      'Nenhum dispositivo cadastrado. Clique em Adicionar para começar.');
  }
  function renderStatus(data) {
    if (!Array.isArray(data.phones)) throw new Error('Resposta de status inválida.');
    loaded = true;
    const seen = new Set();
    for (const p of data.phones) {
      phones.set(p.name, p);
      seen.add(p.name);
      if (!rows.has(p.name)) {
        const row = createRow(p.name);
        rows.set(p.name, row);
        $('rows').appendChild(row);
      }
      const row = rows.get(p.name);
      statusBadge(row.querySelector('.status'), p);
      setText(row.querySelector('.ip'), p.online ? p.egress_ip || 'Consultando…' : '—');
      setText(row.querySelector('.port'), address(p)[1]);
      setText(row.querySelector('.traffic'), bytes(p.down_bytes) + ' / ' + bytes(p.up_bytes));
    }
    for (const [name, row] of rows) {
      if (!seen.has(name)) {
        row.remove(); rows.delete(name); phones.delete(name); rotationMessages.delete(name);
        if (detailName === name) detailModal.hide();
        if (qrName === name) qrModal.hide();
        if (editName === name) editModal.hide();
      }
    }
    const online = data.phones.filter(p => p.online).length;
    setText($('total-count'), data.phones.length);
    setText($('summary'), data.phones.length + ' dispositivos · ' + online + ' online · ' + (data.phones.length - online) + ' offline');
    setText($('server-address'), data.public_addr || 'Endereço público não configurado');
    setText($('tls-status'), data.tls ? 'TLS' : 'Sem TLS');
    $('tls-status').className = 'badge ' + (data.tls ? 'bg-blue-lt' : 'bg-yellow-lt');
    filterRows();
    updateDetails();
  }
  function updateDetails() {
    const p = phones.get(detailName);
    if (!p) return;
    const [host, port] = address(p);
    setText($('detail-title'), p.name);
    statusBadge($('detail-status'), p);
    setText($('detail-ip'), p.online ? p.egress_ip || 'Consultando IP…' : '—');
    setValue($('detail-host'), host); setValue($('detail-port'), port);
    setValue($('detail-user'), p.proxy_user); setValue($('detail-pass'), p.proxy_pass);
    const since = p.connected_at ? new Date(p.connected_at) : null;
    setText($('detail-since'), p.online && since && !isNaN(since) ? since.toLocaleString('pt-BR') : '—');
    setText($('detail-traffic'), bytes(p.down_bytes) + ' / ' + bytes(p.up_bytes));
    $('rotate-ip').disabled = !p.online || rotating.has(p.name) || deleting.has(p.name);
    $('delete-phone').disabled = deleting.has(p.name);
    setText($('rotate-ip'), rotating.has(p.name) ? 'Aguardando…' : 'Trocar IP');
  }
  function hidePassword() {
    $('detail-pass').type = 'password';
    $('reveal-password').setAttribute('aria-pressed', 'false');
    setText($('reveal-password'), 'Mostrar');
  }
  function openDetails(name) {
    detailName = name;
    hidePassword();
    setText($('detail-feedback'), rotationMessages.get(name) || '');
    updateDetails();
    detailModal.show();
  }
  function openQr(name) {
    qrName = name;
    setText($('qr-title'), 'QR · ' + name);
    errorBox('qr-error', '');
    $('qr-image').src = 'qr/' + encodeURIComponent(name) + '.png?ts=' + Date.now();
    qrModal.show();
  }
  function afterModalHidden(element, modal, callback) {
    element.addEventListener('hidden.bs.modal', callback, { once: true });
    modal.hide();
  }
  async function refresh() {
    if (refreshing) return refreshing;
    clearTimeout(refreshTimer);
    refreshing = (async () => {
      if (document.hidden) return;
      try {
        renderStatus(await request('api/status'));
        errorBox('refresh-error', '');
        setText($('updated'), 'Atualizado às ' + new Date().toLocaleTimeString('pt-BR'));
      } catch (e) { errorBox('refresh-error', e.message); }
      try {
        const lines = await request('api/logs');
        if (!Array.isArray(lines)) throw new Error('Resposta de logs inválida.');
        const text = lines.join('\n') || 'Sem logs.';
        if (text !== logsText) {
          const pre = $('logs');
          const atEnd = pre.scrollTop + pre.clientHeight >= pre.scrollHeight - 20;
          setText(pre, text); logsText = text;
          if (atEnd) pre.scrollTop = pre.scrollHeight;
        }
        errorBox('logs-error', '');
      } catch (e) { errorBox('logs-error', e.message); }
    })();
    try { await refreshing; }
    finally {
      refreshing = null;
      refreshTimer = setTimeout(refresh, 4000);
    }
  }
  $('search').addEventListener('input', filterRows);
  $('reveal-password').onclick = () => {
    const show = $('detail-pass').type === 'password';
    $('detail-pass').type = show ? 'text' : 'password';
    $('reveal-password').setAttribute('aria-pressed', String(show));
    setText($('reveal-password'), show ? 'Ocultar' : 'Mostrar');
  };
  $('detail-modal').addEventListener('hidden.bs.modal', () => {
    hidePassword(); detailName = '';
    ['host', 'port', 'user', 'pass'].forEach(k => setValue($('detail-' + k), ''));
  });
  $('qr-modal').addEventListener('hidden.bs.modal', () => {
    $('qr-image').removeAttribute('src'); qrName = '';
  });
  $('qr-image').onerror = () => errorBox('qr-error', 'Não foi possível carregar o QR. Feche e tente novamente.');
  document.querySelectorAll('[data-copy]').forEach(button => button.onclick = () => {
    const p = phones.get(detailName);
    if (!p) return;
    const key = button.dataset.copy;
    copy(key === 'all' ? proxyText(p) : $('detail-' + key).value);
  });
  $('qr-copy').onclick = () => {
    const p = phones.get(qrName);
    if (p) copy(proxyText(p));
  };
  $('show-qr').onclick = () => {
    const name = detailName;
    afterModalHidden($('detail-modal'), detailModal, () => openQr(name));
  };
  $('edit-proxy').onclick = () => {
    const p = phones.get(detailName);
    if (!p) return;
    editName = p.name;
    setText($('edit-title'), 'Editar proxy · ' + p.name);
    setValue($('edit-port'), address(p)[1]);
    setValue($('edit-user'), p.proxy_user);
    setValue($('edit-pass'), '');
    errorBox('edit-error', '');
    afterModalHidden($('detail-modal'), detailModal, () => editModal.show());
  };
  $('edit-modal').addEventListener('hidden.bs.modal', () => {
    editName = '';
    setValue($('edit-pass'), '');
  });
  $('edit-form').addEventListener('submit', async event => {
    event.preventDefault();
    const name = editName;
    const button = $('save-proxy');
    if (!name || button.disabled) return;
    button.disabled = true;
    errorBox('edit-error', '');
    const body = { proxy_user: $('edit-user').value.trim(), proxy_port: Number($('edit-port').value) };
    if ($('edit-pass').value) body.proxy_pass = $('edit-pass').value;
    try {
      await request('api/phone/' + encodeURIComponent(name), {
        method: 'PATCH', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body)
      });
      editModal.hide();
      toast('Proxy atualizado na VPS. O celular mantém o mesmo pareamento.');
      await refresh();
    } catch (e) {
      errorBox('edit-error', e.message);
      if (!$('edit-modal').classList.contains('show')) toast(e.message);
    } finally { button.disabled = false; }
  });
  $('delete-phone').onclick = async () => {
    const name = detailName;
    if (!name || deleting.has(name) || !confirm('Remover ' + name + '? O dispositivo será desconectado.')) return;
    deleting.add(name); updateDetails();
    try {
      await request('api/phone/' + encodeURIComponent(name), { method: 'DELETE' });
      if (detailName === name) detailModal.hide();
      toast('Dispositivo removido');
      await refresh();
    } catch (e) {
      if (detailName === name) setText($('detail-feedback'), e.message);
      else toast(e.message);
    } finally { deleting.delete(name); updateDetails(); }
  };
  $('rotate-ip').onclick = async () => {
    const name = detailName;
    const p = phones.get(name);
    if (!p || !p.online || rotating.has(name)) return;
    rotating.add(name); updateDetails();
    setText($('detail-feedback'), 'Enviando comando…');
    let message;
    try {
      const result = await request('api/phone/' + encodeURIComponent(name) + '/airplane', { method: 'POST' });
      message = result.result && String(result.result).toLowerCase().startsWith('erro') ?
        String(result.result) : 'Comando recebido. Aguarde a reconexão; a operadora pode manter o mesmo IP.';
    } catch (e) { message = e.message; }
    rotationMessages.set(name, message);
    if (detailName === name) setText($('detail-feedback'), message);
    else toast(name + ': ' + message);
    // A timeout is not proof of failure. Never retry the mutation automatically.
    setTimeout(() => { rotating.delete(name); updateDetails(); }, 6000);
    refresh();
  };
  $('add-modal').addEventListener('show.bs.modal', () => errorBox('add-error', ''));
  $('add-modal').addEventListener('shown.bs.modal', () => $('new-name').focus());
  $('add-form').addEventListener('submit', async event => {
    event.preventDefault();
    const button = $('create-phone');
    if (button.disabled) return;
    button.disabled = true;
    errorBox('add-error', '');
    const body = {
      name: $('new-name').value.trim().toLowerCase(),
      proxy_user: $('new-user').value.trim(),
      proxy_pass: $('new-pass').value,
      proxy_port: parseInt($('new-port').value || '0', 10) || 0
    };
    try {
      const result = await request('api/phones', {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body)
      });
      if (!result.ok) throw new Error(result.error || 'Não foi possível criar o dispositivo.');
      phones.set(body.name, result.phone);
      // Only open a second modal once the first one's focus trap is gone.
      if ($('add-modal').classList.contains('show')) {
        afterModalHidden($('add-modal'), addModal, () => openQr(body.name));
      } else { openQr(body.name); }
      $('add-form').reset();
      toast('Dispositivo criado');
      await refresh();
    } catch (e) {
      errorBox('add-error', e.message);
      if (!$('add-modal').classList.contains('show')) toast(e.message);
    } finally { button.disabled = false; }
  });
  document.addEventListener('visibilitychange', () => { if (!document.hidden) refresh(); });
  refresh();
})();
