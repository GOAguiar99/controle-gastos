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

  async function refresh(force) {
    if (busy) return;
    busy = true;
    say('Atualizando…');
    try {
      const body = new URLSearchParams({ force: force ? '1' : '0' });
      const res = await fetch('/investimentos/atualizar', { method: 'POST', body, credentials: 'same-origin' });
      if (!res.ok) throw new Error((await res.text()).trim() || 'erro ao atualizar');
      const out = await res.json();
      if (out.changed || out.error) {
        const page = await fetch(location.pathname, { credentials: 'same-origin', cache: 'no-store' });
        if (page.ok) swap(await page.text());
      }
      say(out.error || 'Atualizado agora.');
    } catch (e) {
      say('Não atualizou: ' + (e.message || 'sem conexão') + '. Os valores mostrados são os últimos guardados.');
    } finally {
      busy = false;
    }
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
