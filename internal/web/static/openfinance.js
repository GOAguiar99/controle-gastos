// Open Finance (Pluggy Connect): asks the server for a connect token, opens
// the widget and posts the item it created back to the server. The widget
// script is pinned (data-pluggy-js + SRI) and loaded only on click.
// Review: count the rows left out and offer to leave out, in one click, the
// small pix and transfers of the bank account (usually between friends or
// one's own accounts, not spending).
(function () {
  const boxes = [...document.querySelectorAll('[data-of-row]')];
  if (!boxes.length) return;
  const count = document.getElementById('of-discard-count');
  const update = () => {
    const n = boxes.filter((b) => b.checked).length;
    count.textContent = n ? n + ' desconsiderado(s)' : '';
  };
  boxes.forEach((b) => b.addEventListener('change', update));
  const account = boxes.filter((b) => b.dataset.card !== 'true' && (b.dataset.pay === 'pix' || b.dataset.kind === 'income'));
  const bulk = document.getElementById('of-bulk');
  if (!account.length || !bulk) return;
  bulk.hidden = false;
  document.getElementById('of-bulk-apply').addEventListener('click', () => {
    const raw = document.getElementById('of-bulk-max').value.replace(/\./g, '').replace(',', '.');
    const max = Math.round(parseFloat(raw) * 100);
    if (!(max > 0)) return;
    account.forEach((b) => { if (Number(b.dataset.amount) <= max) b.checked = true; });
    update();
  });
  document.getElementById('of-bulk-clear').addEventListener('click', () => {
    boxes.forEach((b) => { b.checked = false; });
    update();
  });
})();

(function () {
  const form = document.getElementById('of-link');
  if (!form) return;
  const status = document.getElementById('of-status');
  const say = (msg) => { status.textContent = msg; };

  let loading = null;
  function loadWidget() {
    if (window.PluggyConnect) return Promise.resolve();
    if (loading) return loading;
    loading = new Promise((resolve, reject) => {
      const s = document.createElement('script');
      s.src = form.dataset.pluggyJs;
      s.integrity = form.dataset.pluggySri;
      s.crossOrigin = 'anonymous';
      s.onload = () => resolve();
      s.onerror = () => { loading = null; reject(new Error('não foi possível carregar a janela da Pluggy')); };
      document.head.appendChild(s);
    });
    return loading;
  }

  async function token(id) {
    const body = new URLSearchParams();
    if (id) body.set('id', id);
    const res = await fetch('/config/open-finance/token', { method: 'POST', body, credentials: 'same-origin' });
    if (!res.ok) throw new Error((await res.text()).trim() || 'erro ao iniciar a conexão');
    return (await res.json()).token;
  }

  async function open(id, itemId) {
    say('Abrindo a Pluggy…');
    try {
      const [connectToken] = await Promise.all([token(id), loadWidget()]);
      const opts = {
        connectToken,
        language: 'pt',
        onSuccess: (data) => {
          const itemId = data && data.item && data.item.id;
          if (!itemId) { say('A Pluggy não devolveu a conexão. Tente de novo.'); return; }
          if (id) { say('Acesso renovado. Sincronizando…'); }
          else { say('Conectado. Importando lançamentos…'); }
          form.elements.item_id.value = itemId;
          form.submit();
        },
        onError: (err) => say((err && err.message) || 'A conexão falhou.'),
        onClose: () => { if (!form.elements.item_id.value) say(''); },
      };
      if (form.dataset.pluggySandbox) {
        // dev: only Meu Pluggy (real data) and the Open Finance sandbox, not
        // the dozen "Pluggy Bank" test variants
        opts.includeSandbox = true;
        opts.connectorIds = form.dataset.pluggySandbox.split(',').map(Number);
      }
      if (itemId) opts.updateItem = itemId; // straight to that bank's consent
      new window.PluggyConnect(opts).init();
    } catch (e) {
      say(e.message);
    }
  }

  document.getElementById('of-connect').addEventListener('click', () => {
    if (!form.reportValidity()) return;
    open(0);
  });
  document.querySelectorAll('[data-of-renew]').forEach((b) => {
    b.addEventListener('click', () => open(b.dataset.ofRenew, b.dataset.ofItem));
  });
})();
