// Investimentos → Analisar: o patrimônio no período, em áreas empilhadas
// (caixa, cripto, bens) com a linha do total. A cripto sem histórico fica
// vazia (null), não zero.
(function () {
  const el = document.getElementById('nw-data');
  const cv = document.getElementById('chartNetWorth');
  if (!el || !cv || !window.Chart) return;
  const d = JSON.parse(el.textContent);
  const css = getComputedStyle(document.documentElement);
  const v = (n, def) => css.getPropertyValue(n).trim() || def;
  const C = { cash: v('--balance', '#1565c0'), crypto: v('--other', '#fb8c00'), assets: v('--fixed', '#1e88e5'),
    total: v('--heading', '#111'), grid: v('--chart-grid', '#e3e8ec'), muted: v('--muted', '#66727c') };
  document.addEventListener('cg:themechange', () => location.reload());
  const brl = cgFx.money(), compact = cgFx.compact();
  const money = (n) => cgMoney.text(brl.format(n));
  Chart.defaults.font.family = getComputedStyle(document.body).fontFamily;
  Chart.defaults.color = C.muted;
  Chart.defaults.maintainAspectRatio = false;
  if (window.matchMedia && matchMedia('(prefers-reduced-motion: reduce)').matches) Chart.defaults.animation = false;
  const area = (label, data, color) => ({ label, data, borderColor: color, backgroundColor: color + '55', fill: true,
    stack: 'p', borderWidth: 1.5, pointRadius: 0, pointHitRadius: 8, tension: 0.2, spanGaps: false });
  const sets = [area('Caixa', d.cash, C.cash)];
  if (d.crypto.some((x) => x !== null)) sets.push(area('Cripto', d.crypto, C.crypto));
  if (d.assets.some((x) => x !== 0)) sets.push(area('Outros bens', d.assets, C.assets));
  sets.push({ label: 'Patrimônio', data: d.total, borderColor: C.total, borderWidth: 2, borderDash: [4, 3], pointRadius: 0,
    pointHitRadius: 8, fill: false, stack: 'total', tension: 0.2 });
  new Chart(cv, {
    type: 'line',
    data: { labels: d.labels, datasets: sets },
    options: {
      interaction: { mode: 'index', intersect: false },
      scales: {
        x: { grid: { display: false }, ticks: { maxRotation: 0, autoSkip: true } },
        y: { stacked: true, beginAtZero: true, grid: { color: C.grid }, border: { display: false },
          ticks: { callback: (y) => (cgMoney.hidden() ? '' : compact.format(y)) } }
      },
      plugins: {
        legend: { position: 'bottom', labels: { boxWidth: 12, boxHeight: 12 } },
        tooltip: { callbacks: { label: (ctx) => (ctx.parsed.y == null ? null : ' ' + ctx.dataset.label + ': ' + money(ctx.parsed.y)) } }
      }
    }
  });
})();
