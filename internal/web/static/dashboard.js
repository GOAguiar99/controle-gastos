// Home page: the budget's pace charts (drawn once: another budget month or
// week is a page load) and the month area below it — cash KPIs, projected balance,
// categories and the flow card — which changes months in place, without
// reloading the page or the budget.
(function () {
  var el = document.getElementById('chart-data');
  if (!el) return;
  var d = JSON.parse(el.textContent);
  // colors come from the theme (app.css); 6-digit hex so an alpha suffix can be appended
  var css = getComputedStyle(document.documentElement);
  function v(name, def) { return css.getPropertyValue(name).trim() || def; }
  var C = {
    income: v('--income', '#2e7d32'), expense: v('--expense', '#c62828'), balance: v('--balance', '#1565c0'),
    card: v('--card', '#8e24aa'), fixed: v('--fixed', '#1e88e5'), other: v('--other', '#fb8c00'), forecast: v('--forecast', '#78909c'),
    grid: v('--chart-grid', '#e3e8ec'), muted: v('--muted', '#66727c')
  };
  document.addEventListener('cg:themechange', function () { location.reload(); });
  var brl = cgFx.money();
  var compact = cgFx.compact();
  function money(n) { return cgMoney.text(brl.format(n)); }

  var yAxis, xAxis, bare;
  if (window.Chart) {
    Chart.defaults.font.family = getComputedStyle(document.body).fontFamily;
    Chart.defaults.color = C.muted;
    Chart.defaults.maintainAspectRatio = false;
    Chart.defaults.plugins.legend.labels.boxWidth = 12;
    Chart.defaults.plugins.legend.labels.boxHeight = 12;
    if (window.matchMedia && matchMedia('(prefers-reduced-motion: reduce)').matches) Chart.defaults.animation = false;
    Chart.defaults.plugins.tooltip.callbacks.label = function (ctx) {
      var y = ctx.parsed.y;
      return y == null ? null : ' ' + ctx.dataset.label + ': ' + money(y);
    };
    yAxis = { grid: { color: C.grid }, border: { display: false }, ticks: { callback: function (y) { return cgMoney.hidden() ? '' : compact.format(y); } } };
    xAxis = { grid: { display: false }, ticks: { maxRotation: 0, autoSkip: true } };
    // small charts: no axes, no legend, a tooltip only
    bare = { x: { display: false }, y: { display: false, beginAtZero: true } };
  }

  // ---------- budget (once) ----------
  function drawBudget(b) {
    if (!window.Chart || !b) return;
    // Burn-up: purchases so far against the even pace to the target.
    var cb = document.getElementById('chartBudget');
    if (cb) {
      var days = [], acc = [], ideal = [], proj = [], sum = 0;
      for (var i = 0; i < b.days; i++) {
        days.push(i + 1);
        if (i < b.daily.length) { sum += b.daily[i]; acc.push(sum); } else acc.push(null);
        ideal.push(b.target * (i + 1) / b.days);
        proj.push(null);
      }
      var t = b.daily.length - 1;
      if (t < b.days - 1) { // dotted run from today to the month-end projection
        for (var k = t; k < b.days; k++) proj[k] = sum + (b.projected - sum) * (k - t) / (b.days - 1 - t);
      }
      new Chart(cb, {
        type: 'line',
        data: { labels: days, datasets: [
          { label: 'Compras', data: acc, borderColor: C.card, borderWidth: 2, pointRadius: 0, pointHitRadius: 6, tension: 0,
            segment: { borderColor: function (ctx) { return ctx.p1.parsed.y > ideal[ctx.p1DataIndex] ? C.expense : C.card; } } },
          { label: 'Projeção', data: proj, borderColor: C.muted, borderWidth: 2, borderDash: [2, 4], pointRadius: 0, pointHitRadius: 0 },
          { label: 'Ritmo da meta', data: ideal, borderColor: C.muted + '99', borderWidth: 2, borderDash: [6, 4], pointRadius: 0, pointHitRadius: 0 }
        ] },
        options: {
          interaction: { mode: 'index', intersect: false },
          plugins: { legend: { display: false }, tooltip: { filter: function (it) { return it.datasetIndex === 0; },
            callbacks: { title: function (it) { return 'Dia ' + it[0].label; },
              label: function (ctx) { return ' ' + money(ctx.parsed.y) + ' de ' + money(ideal[ctx.dataIndex]) + ' no ritmo'; } } } },
          scales: { x: { display: false }, y: { display: false, beginAtZero: true, suggestedMax: Math.max(b.target, b.projected) } }
        }
      });
    }

    // Week: purchases per day, Monday to Sunday, with the even daily quota.
    var cw = document.getElementById('chartWeek');
    if (cw && b.weekStart) {
      var ws = new Date(b.weekStart + 'T00:00:00');
      var names = ['seg', 'ter', 'qua', 'qui', 'sex', 'sáb', 'dom'];
      var dayQuota = b.weekQuota / 7;
      var week = b.week.map(function (y, i) { return i > b.weekToday ? null : y; });
      var hot = b.weekPast ? -1 : b.weekToday; // a past week has no "today"
      var solid = function (i) { return b.weekPast || i === hot; };
      new Chart(cw, {
        data: { labels: names, datasets: [
          { type: 'bar', data: week, borderRadius: 3, borderSkipped: 'start', barPercentage: .7, categoryPercentage: 1, minBarLength: 2,
            backgroundColor: week.map(function (y, i) { var c = y > dayQuota ? C.expense : C.card; return solid(i) ? c : c + '8c'; }) },
          { type: 'line', data: names.map(function () { return dayQuota; }), borderColor: C.muted, borderWidth: 1, borderDash: [3, 3], pointRadius: 0, pointHitRadius: 0 }
        ] },
        options: {
          plugins: { legend: { display: false }, tooltip: { displayColors: false, filter: function (it) { return it.datasetIndex === 0; },
            callbacks: { title: function (it) { var dt = new Date(ws); dt.setDate(ws.getDate() + it[0].dataIndex); return it[0].label + ' ' + dt.toLocaleDateString('pt-BR', { day: '2-digit', month: '2-digit' }); },
              label: function (ctx) { return money(ctx.parsed.y); } } } },
          scales: { x: { display: true, grid: { display: false }, border: { display: false }, ticks: { font: { size: 10 }, padding: 0,
            color: function (ctx) { return ctx.index === hot ? C.card : C.muted; } } }, y: { display: false, beginAtZero: true, suggestedMax: dayQuota * 1.4 } }
        }
      });
    }
  }

  // ---------- month area (redrawn on every month change) ----------
  var charts = [];
  var committed = null;

  function track(c) { charts.push(c); return c; }

  // Monthly bars, the last one (the month on screen) solid, the others faded.
  function sparkBars(id, data, color) {
    var c = document.getElementById(id);
    if (!c || !data || !data.length) return;
    track(new Chart(c, {
      type: 'bar',
      data: { labels: d.kpiX, datasets: [{ data: data, borderRadius: 3, borderSkipped: 'start', barPercentage: .7, categoryPercentage: 1,
        backgroundColor: data.map(function (_, i) { return i === data.length - 1 ? color : color + '59'; }) }] },
      options: { plugins: { legend: { display: false }, tooltip: { displayColors: false, callbacks: {
        label: function (ctx) { return money(ctx.parsed.y); } } } }, scales: bare, layout: { padding: { top: 2 } } }
    }));
  }

  function drawMonth() {
    charts.forEach(function (c) { c.destroy(); });
    charts = [];
    committed = null;
    if (window.Chart) {
      sparkBars('sparkIn', d.kpiIn, C.income);
      sparkBars('sparkOut', d.kpiOut, C.expense);

      // Realized and committed per month (Cartão / Fixos / Outros vs entradas).
      var cc = document.getElementById('chartCommitted');
      if (cc) {
        committed = track(new Chart(cc, {
          data: { labels: [], datasets: [
            { type: 'line', label: 'Entradas', data: [], borderColor: C.income, backgroundColor: C.income, pointRadius: 3, tension: .2, order: 0, stack: 'in' }
          ].concat(d.comBars.map(function (b) { return { type: 'bar', label: b.label, data: [], stack: 'out', order: 1 }; })) },
          options: {
            interaction: { mode: 'index', intersect: false },
            scales: { x: Object.assign({ stacked: true }, xAxis), y: Object.assign({ stacked: true }, yAxis) },
            plugins: { tooltip: { callbacks: { footer: function (items) {
              var ds = items[0].chart.data.datasets, i = items[0].dataIndex;
              var out = 0;
              for (var k = 1; k < ds.length; k++) out += ds[k].data[i] || 0;
              return 'Sobra: ' + money(ds[0].data[i] - out);
            } } } }
          }
        }));
      }

      // Future cash flow: stepped balance line, red below zero.
      var cf = document.getElementById('chartFlow');
      if (cf) {
        track(new Chart(cf, {
          type: 'line',
          data: {
            labels: d.flowX.map(function (s) { var p = s.split('-'); return p[2] + '/' + p[1] + '/' + p[0].slice(2); }),
            datasets: [{
              label: 'Saldo projetado', data: d.flowY, stepped: 'before', pointRadius: 0, pointHitRadius: 8, borderWidth: 2,
              borderColor: C.balance, fill: { target: { value: 0 }, above: C.balance + '1a', below: C.expense + '29' },
              segment: { borderColor: function (ctx) { return ctx.p1.parsed.y < 0 ? C.expense : C.balance; } }
            }]
          },
          options: {
            interaction: { mode: 'index', intersect: false },
            plugins: { legend: { display: false } },
            scales: { x: Object.assign({}, xAxis, { ticks: { maxTicksLimit: 8, autoSkip: true, maxRotation: 0 } }), y: yAxis }
          }
        }));
      }
    }
    setup('period', 'cg.flow.period', applyPeriod);
    setup('view', 'cg.flow.view', applyView);
  }

  // ---- flow card filters ----
  function keep(period) {
    return d.comPast.map(function (p) { return period === 'all' || (period === 'past') === p; });
  }

  function pick(arr, mask) { return arr.filter(function (_, i) { return mask[i]; }); }

  function applyPeriod(period) {
    document.querySelectorAll('.flow-table [data-when]').forEach(function (tr) {
      tr.hidden = period !== 'all' && tr.dataset.when !== period;
    });
    if (!committed) return;
    var m = keep(period);
    var past = pick(d.comPast, m);
    function colors(c) { return past.map(function (p) { return p ? c + '80' : c; }); }
    committed.data.labels = pick(d.comX, m);
    committed.data.datasets[0].data = pick(d.comIn, m);
    d.comBars.forEach(function (b, k) {
      committed.data.datasets[k + 1].data = pick(b.data, m);
      committed.data.datasets[k + 1].backgroundColor = colors(C[b.color] || C.other);
    });
    committed.update();
  }

  function applyView(view) {
    document.querySelectorAll('[data-flow-part]').forEach(function (n) {
      n.hidden = view !== 'all' && n.dataset.flowPart !== view;
    });
  }

  function load(key, def) { try { return localStorage.getItem(key) || def; } catch (e) { return def; } }
  function save(key, val) { try { localStorage.setItem(key, val); } catch (e) { /* private mode */ } }

  function setup(attr, key, apply) {
    var btns = document.querySelectorAll('[data-flow-filters] [data-' + attr + ']');
    function select(val) {
      btns.forEach(function (b) { b.classList.toggle('on', b.dataset[attr] === val); b.setAttribute('aria-pressed', b.dataset[attr] === val); });
      apply(val);
    }
    btns.forEach(function (b) {
      b.addEventListener('click', function () { save(key, b.dataset[attr]); select(b.dataset[attr]); });
    });
    select(load(key, 'all'));
  }

  // "detalhes →" links open the collapsed section they point to.
  document.addEventListener('click', function (e) {
    var a = e.target.closest && e.target.closest('[data-open-details]');
    if (!a) return;
    var t = document.getElementById(a.dataset.openDetails);
    if (t) t.open = true;
  });

  // ---- changing months in place ----
  var pending = null;

  function swapMonth(url, push) {
    var area = document.getElementById('month-area');
    if (!area || !window.fetch || !window.DOMParser) { location.href = url; return; }
    if (pending) pending.abort();
    var ctl = window.AbortController ? new AbortController() : null;
    pending = ctl;
    area.setAttribute('aria-busy', 'true');
    area.classList.add('loading');
    var open = Array.prototype.map.call(area.querySelectorAll('details[id][open]'), function (x) { return x.id; });
    fetch(url, { credentials: 'same-origin', signal: ctl && ctl.signal })
      .then(function (r) { if (!r.ok || r.redirected) throw new Error('http ' + r.status); return r.text(); })
      .then(function (html) {
        var doc = new DOMParser().parseFromString(html, 'text/html');
        var next = doc.getElementById('month-area'), data = doc.getElementById('chart-data');
        if (!next || !data) throw new Error('no month area');
        open.forEach(function (id) { var x = next.querySelector('#' + id); if (x) x.open = true; });
        area.replaceWith(document.adoptNode(next));
        d = JSON.parse(data.textContent);
        if (push) history.pushState({ month: true }, '', url);
        document.title = doc.title;
        drawMonth();
      })
      .catch(function (err) {
        if (err && err.name === 'AbortError') return;
        location.href = url; // fall back to a normal page load
      })
      .finally(function () { if (pending === ctl) pending = null; });
  }

  document.addEventListener('cg:month', function (e) {
    if (!e.target.closest || !e.target.closest('#month-area')) return;
    e.preventDefault();
    swapMonth(e.detail.url, true);
  });
  window.addEventListener('popstate', function () { swapMonth(location.href, false); });

  drawBudget(d.bud);
  drawMonth();
})();
