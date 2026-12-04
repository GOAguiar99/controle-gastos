// Fatura: filter the purchase list instantly (category from the chips, the
// bars or a purchase's category link, text search, order), keeping the filter
// in the URL so a reload or a shared link shows the same view. Without JS the
// chips are plain ?cat= links and the search submits the form via GET.
(function () {
  var form = document.querySelector('[data-purchase-filter]');
  var list = document.querySelector('[data-purchases]');
  if (!form || !list) return;
  var q = form.querySelector('[data-filter-q]'), cat = form.querySelector('[data-filter-select]'),
      order = form.querySelector('[data-filter-order]'), clear = form.querySelector('[data-filter-clear]'),
      count = form.querySelector('[data-filter-count]'), total = form.querySelector('[data-filter-total]'),
      label = form.querySelector('[data-filter-label]'), chips = form.querySelector('.filter-chips'),
      empty = document.querySelector('[data-filter-empty]'), section = document.getElementById('compras'),
      topbar = document.querySelector('.topbar'), toTop = document.querySelector('[data-to-top]');
  var rows = Array.prototype.slice.call(list.children);
  var brl = cgFx.money();
  function fold(s) { return s.normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase(); }

  // the filter bar sticks right under the top bar, whose height changes on
  // small screens (the nav wraps to a second line)
  function stickyTop() { return topbar ? topbar.offsetHeight : 0; }
  function measure() { document.documentElement.style.setProperty('--sticky-top', stickyTop() + 'px'); }
  measure();
  window.addEventListener('resize', measure);

  // bring the start of the list just under the stuck filter bar
  function scrollToList() {
    var y = section.getBoundingClientRect().top + window.scrollY - stickyTop() - 8;
    window.scrollTo({ top: Math.max(0, y), behavior: 'smooth' });
  }

  function apply(scroll) {
    var raw = q.value.trim(), term = fold(raw), c = cat.value, n = 0, sum = 0;
    rows.forEach(function (li) {
      var show = (!c || li.dataset.cat === c) && (!term || li.dataset.key.indexOf(term) >= 0);
      li.hidden = !show;
      if (show) { n++; sum += +li.dataset.amount; }
    });
    var by = order.value;
    rows.slice().sort(function (a, b) {
      if (by === 'valor') return b.dataset.amount - a.dataset.amount;
      if (by === 'categoria') return a.dataset.cat.localeCompare(b.dataset.cat, 'pt-BR') || b.dataset.amount - a.dataset.amount;
      return a.dataset.date > b.dataset.date ? -1 : a.dataset.date < b.dataset.date ? 1 : 0; // most recent first
    }).forEach(function (li) { list.appendChild(li); });
    count.textContent = n;
    total.innerHTML = cgMoney.html(brl.format(sum / 100));
    label.textContent = (c || 'Todas') + (raw ? ' · “' + raw + '”' : '');
    empty.hidden = n > 0;
    clear.hidden = !c && !term;
    document.querySelectorAll('[data-filter-cat]').forEach(function (a) {
      var on = a.dataset.filterCat === c;
      if (a.classList.contains('fchip')) {
        a.classList.toggle('on', on);
        if (on) a.setAttribute('aria-current', 'true'); else a.removeAttribute('aria-current');
      } else if (a.classList.contains('bar-filter')) a.classList.toggle('on', on);
    });
    var active = chips && chips.querySelector('.fchip.on');
    if (active) chips.scrollTo({ left: active.offsetLeft - chips.clientWidth / 2 + active.offsetWidth / 2, behavior: 'smooth' });
    var u = new URL(location.href);
    ['cat', 'q', 'ordem'].forEach(function (k) { u.searchParams.delete(k); });
    if (c) u.searchParams.set('cat', c);
    if (raw) u.searchParams.set('q', raw);
    if (by !== 'data') u.searchParams.set('ordem', by);
    history.replaceState(null, '', u.pathname + u.search + '#compras');
    // after a correction the app comes back here: keep the filter
    document.querySelectorAll('form.cat-pick input[name="back"]').forEach(function (b) { b.value = u.pathname + u.search; });
    if (scroll) scrollToList();
  }

  // a category chip, bar or link: filter by it. Outside the chips, picking the
  // active category again clears it; a chip always selects ("Todas" clears).
  document.addEventListener('click', function (e) {
    var a = e.target.closest('[data-filter-cat]');
    if (!a) return;
    e.preventDefault();
    var want = a.dataset.filterCat;
    cat.value = !a.classList.contains('fchip') && cat.value === want ? '' : want;
    apply(true);
  });
  q.addEventListener('input', function () { apply(false); });
  order.addEventListener('change', function () { apply(false); });
  form.addEventListener('submit', function (e) { e.preventDefault(); q.blur(); apply(true); });
  clear.addEventListener('click', function (e) { e.preventDefault(); q.value = ''; cat.value = ''; apply(true); });

  // "↑ Topo" once the categories are out of sight
  if (toTop) {
    var shown = false;
    var check = function () {
      var want = window.scrollY > window.innerHeight * 0.8;
      if (want !== shown) { shown = want; toTop.hidden = !want; }
    };
    window.addEventListener('scroll', check, { passive: true });
    check();
    toTop.addEventListener('click', function (e) { e.preventDefault(); window.scrollTo({ top: 0, behavior: 'smooth' }); });
  }

  // a link with ?cat= opens at the list with the active chip in view
  var active = chips && chips.querySelector('.fchip.on');
  if (active && active.dataset.filterCat) chips.scrollLeft = active.offsetLeft - chips.clientWidth / 2 + active.offsetWidth / 2;
})();
