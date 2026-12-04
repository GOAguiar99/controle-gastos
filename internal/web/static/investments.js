// Investimentos em quase tempo real: a página abre com os valores guardados e,
// se algo estiver velho (data-stale), pede ao servidor para atualizar em
// segundo plano (cripto: preços a cada minuto, saldos a cada 10 min; Open
// Finance: saldos a cada 20 min). Se mudou algo, relê a página e troca só os
// blocos marcados com data-live, sem recarregar. O botão "Atualizar" da cripto
// faz o mesmo à força, e a página aberta confere de novo a cada minuto. Sem
// JavaScript, o botão continua sendo um formulário.
(function () {
  const status = document.getElementById('inv-live');
  if (!status) return;
  let busy = false;
  const say = (msg) => { status.textContent = msg; };

  // swap troca os blocos data-live pelos da página nova, menos aquele em que a
  // pessoa está digitando (um campo com foco ou um <details> aberto).
  function swap(html) {
    const doc = new DOMParser().parseFromString(html, 'text/html');
    document.querySelectorAll('[data-live]').forEach((el) => {
      const next = doc.querySelector('[data-live="' + el.dataset.live + '"]');
      if (!next) return;
      if (el.contains(document.activeElement) && document.activeElement !== document.body) return;
      if (el.querySelector('details[open]')) return;
      el.replaceWith(document.importNode(next, true));
    });
  }

  // button is the cripto "Atualizar" button (the block is replaced on swap,
  // so it is looked up each time).
  const button = () => document.querySelector('[data-live-refresh] button');
  let queued = false; // a click while an automatic refresh runs: force after it

  // feedback shows on the button itself what the click did: the status line
  // at the top of the page is out of sight when the card is.
  function feedback(state, msg) {
    const b = button();
    if (!b) return;
    b.dataset.label = b.dataset.label || b.textContent;
    b.classList.remove('is-busy', 'is-done', 'is-error');
    const note = b.form.parentElement.querySelector('.bn-refresh-msg');
    if (note) note.remove();
    if (state === 'busy') {
      b.disabled = true;
      b.classList.add('is-busy');
      b.textContent = 'Atualizando…';
      return;
    }
    b.disabled = false;
    if (state === 'done') {
      b.classList.add('is-done');
      b.textContent = 'Atualizado ✓';
      setTimeout(() => { const c = button(); if (c && c.classList.contains('is-done')) { c.classList.remove('is-done'); c.textContent = c.dataset.label || 'Atualizar'; } }, 2500);
    } else if (state === 'error') {
      b.classList.add('is-error');
      b.textContent = 'Tentar de novo';
      const p = document.createElement('p');
      p.className = 'of-alert bn-refresh-msg';
      p.setAttribute('role', 'alert');
      p.textContent = msg;
      b.form.parentElement.after(p);
    } else {
      b.textContent = b.dataset.label;
    }
  }

  async function refresh(force) {
    if (busy) {
      if (force) { queued = true; feedback('busy'); }
      return;
    }
    busy = true;
    if (force) feedback('busy');
    say('Atualizando…');
    let err = '';
    try {
      const body = new URLSearchParams({ force: force ? '1' : '0' });
      const res = await fetch('/investimentos/atualizar', { method: 'POST', body, credentials: 'same-origin' });
      if (!res.ok) throw new Error((await res.text()).trim() || 'erro ao atualizar');
      const out = await res.json();
      // a forced refresh always rereads the page: "Atualizado há…" moves
      // even when no value changed
      if (force || out.changed || out.error) {
        const page = await fetch(location.pathname, { credentials: 'same-origin', cache: 'no-store' });
        if (page.ok) swap(await page.text());
      }
      err = out.error || '';
      say(err || 'Atualizado agora.');
    } catch (e) {
      err = 'Não atualizou: ' + (e.message || 'sem conexão') + '. Os valores mostrados são os últimos guardados.';
      say(err);
    } finally {
      busy = false;
    }
    if (queued) {
      queued = false;
      return refresh(true);
    }
    if (force) feedback(err ? 'error' : 'done', err);
  }

  document.addEventListener('submit', (ev) => {
    if (!ev.target.matches('[data-live-refresh]')) return;
    ev.preventDefault();
    refresh(true);
  });
  if (status.dataset.stale) refresh(false);
  // com a página aberta, confere a cada minuto (o servidor só chama a Binance
  // ou a Pluggy quando o que tem ficou velho)
  setInterval(() => { if (document.visibilityState === 'visible') refresh(false); }, 60000);
})();
