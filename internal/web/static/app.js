// Small progressive enhancements; every page works without JS.
(function () {
  // Submit GET/POST forms when a [data-autosubmit] field changes (month pickers).
  document.querySelectorAll('[data-autosubmit]').forEach(function (el) {
    el.addEventListener('change', function () { if (el.value) el.form.submit(); });
  });

  // Card and installments only make sense for credit purchases: hide them
  // (and leave them out of the form) for any other payment method.
  document.querySelectorAll('[data-card-fields]').forEach(function (box) {
    var form = box.closest('form'), pay = form && form.elements['payment_method'];
    if (!pay) return;
    function sync() {
      var credit = pay.value === 'credito';
      box.hidden = !credit;
      box.querySelectorAll('select, input').forEach(function (el) { el.disabled = !credit; });
    }
    pay.addEventListener('change', sync);
    sync();
  });

  // The exchange rate only makes sense for another currency.
  document.querySelectorAll('[data-currency-select]').forEach(function (sel) {
    var form = sel.closest('form');
    function sync() {
      form.querySelectorAll('[data-fx-field]').forEach(function (el) { el.hidden = sel.value === 'BRL'; });
    }
    sel.addEventListener('change', sync);
    sync();
  });

  // A checkbox that saves its form as soon as it changes.
  document.querySelectorAll('[data-autosubmit-check]').forEach(function (el) {
    el.addEventListener('change', function () { el.form.submit(); });
  });

  // A link to a <details id> (e.g. back from saving it) opens it.
  if (location.hash.length > 1) {
    var target = document.getElementById(location.hash.slice(1));
    if (target && target.tagName === 'DETAILS') target.open = true;
  }

  // Confirm destructive actions.
  document.querySelectorAll('form[data-confirm]').forEach(function (f) {
    f.addEventListener('submit', function (e) {
      if (!window.confirm(f.dataset.confirm)) e.preventDefault();
    });
  });

  // Copy buttons: [data-copy="#input"] copies that input's value.
  document.querySelectorAll('[data-copy]').forEach(function (btn) {
    btn.addEventListener('click', function () {
      var input = document.querySelector(btn.dataset.copy);
      if (!input) return;
      input.select();
      var done = function () {
        var label = btn.textContent;
        btn.textContent = 'Copiado';
        setTimeout(function () { btn.textContent = label; }, 1500);
      };
      if (navigator.clipboard) navigator.clipboard.writeText(input.value).then(done, function () { document.execCommand('copy'); done(); });
      else { document.execCommand('copy'); done(); }
    });
  });

  // Recurrence fields: show only the duration input that matters.
  document.querySelectorAll('[data-recurrence]').forEach(function (box) {
    var mode = box.querySelector('[data-endmode]');
    function sync() {
      box.querySelectorAll('[data-show]').forEach(function (l) {
        var on = l.dataset.show === mode.value;
        l.style.display = on ? '' : 'none';
        l.querySelector('input').disabled = !on;
      });
    }
    mode.addEventListener('change', sync);
    sync();
  });

  // Close other "Confirmar" popovers when one opens.
  document.querySelectorAll('details.pop').forEach(function (d) {
    d.addEventListener('toggle', function () {
      if (!d.open) return;
      document.querySelectorAll('details.pop[open]').forEach(function (o) { if (o !== d) o.open = false; });
    });
  });
})();

// The header's "+" pop-up: one form for a gasto or a receita. Fields marked
// data-kind-only show (and are sent) only for that kind. An opener can preset
// the kind (data-kind) and the repeat box (data-repeat).
(function () {
  var box = document.getElementById('quick-add');
  var form = box && box.querySelector('[data-quick-form]');
  if (!form) return;
  function sync() {
    var k = form.elements['kind'].value;
    form.querySelectorAll('[data-kind-only]').forEach(function (el) {
      var on = el.getAttribute('data-kind-only') === k;
      el.hidden = !on;
      el.querySelectorAll('select, input').forEach(function (f) { f.disabled = !on; });
    });
    // re-apply the credit-only card fields
    var pay = form.elements['payment_method'];
    if (pay && k === 'expense') pay.dispatchEvent(new Event('change'));
  }
  form.addEventListener('change', function (e) { if (e.target.name === 'kind') sync(); });
  sync();
  document.addEventListener('click', function (e) {
    var b = e.target.closest && e.target.closest('[popovertarget="quick-add"]');
    if (!b || b.getAttribute('popovertargetaction') === 'hide') return;
    var k = b.getAttribute('data-kind');
    if (k) {
      form.querySelectorAll('input[name=kind]').forEach(function (r) { r.checked = r.value === k; });
      sync();
    }
    form.elements['repeat'].checked = b.hasAttribute('data-repeat');
    if (b.hasAttribute('data-repeat')) form.querySelector('details.more-opts').open = true;
    // the list pages follow the saved month; elsewhere, come back here
    form.querySelector('[data-quick-back]').value =
      /^\/(gastos|receitas)$/.test(location.pathname) ? '' : location.pathname + location.search;
  });
  box.addEventListener('toggle', function (e) {
    if (e.newState === 'open') form.elements['amount'].focus();
  });
})();

// Menus built on <details data-menu>: close on a click outside or on Esc.
document.addEventListener('click', function (e) {
  document.querySelectorAll('details[data-menu][open]').forEach(function (d) {
    if (!d.contains(e.target)) d.open = false;
  });
});
document.addEventListener('keydown', function (e) {
  if (e.key !== 'Escape') return;
  document.querySelectorAll('details[data-menu][open]').forEach(function (d) {
    d.open = false;
    d.querySelector('summary').focus();
  });
});

// Pop-ups for rare actions: [data-dialog-open="id"] opens <dialog id>; without
// JS the link (if any) goes to the full page instead.
document.addEventListener('click', function (e) {
  var opener = e.target.closest && e.target.closest('[data-dialog-open]');
  if (opener) {
    var d = document.getElementById(opener.getAttribute('data-dialog-open'));
    if (d && d.showModal) {
      e.preventDefault();
      d.showModal();
      var first = d.querySelector('input:not([type=hidden])');
      if (first) first.focus();
    }
    return;
  }
  var closer = e.target.closest && e.target.closest('[data-dialog-close]');
  if (closer) {
    var dlg = closer.closest('dialog');
    if (dlg) dlg.close();
    return;
  }
  // a click on the backdrop closes the dialog
  if (e.target.tagName === 'DIALOG' && e.target.open) e.target.close();
});

// Month selector (partials.html "month-nav"): the arrows and the calendar on
// the month's name. Delegated, so it keeps working on content swapped in.
// Before navigating it fires a cancelable "cg:month" event: a page that wants
// to change months in place (the home page) cancels it and does it itself.
(function () {
  function go(nav, month) {
    if (!/^\d{4}-\d{2}$/.test(month)) return;
    var base = nav.dataset.base, url = base + (base.indexOf('?') < 0 ? '?' : '&') + 'mes=' + month;
    var ev = new CustomEvent('cg:month', { bubbles: true, cancelable: true, detail: { month: month, url: url } });
    if (nav.dispatchEvent(ev)) location.href = url;
  }
  document.addEventListener('click', function (e) {
    var a = e.target.closest && e.target.closest('[data-month-nav] a[data-month]');
    if (a && !e.metaKey && !e.ctrlKey && !e.shiftKey && e.button === 0) {
      e.preventDefault();
      go(a.closest('[data-month-nav]'), a.dataset.month);
      return;
    }
    var label = e.target.closest && e.target.closest('[data-month-nav] .mn-current');
    if (label) {
      var input = label.querySelector('input');
      if (input && input.showPicker && e.target !== input) {
        e.preventDefault();
        try { input.showPicker(); } catch (err) { input.focus(); }
      }
    }
  });
  document.addEventListener('change', function (e) {
    var input = e.target.closest && e.target.closest('[data-month-nav] input[type=month]');
    if (input && input.value) go(input.closest('[data-month-nav]'), input.value);
  });
})();

// A search box that hides the rows (data-filter-rows = their selector) whose
// text doesn't contain what was typed, ignoring case and accents.
(function () {
  function norm(s) { return s.toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, ''); }
  document.addEventListener('input', function (e) {
    var box = e.target.closest && e.target.closest('[data-filter-rows]');
    if (!box) return;
    var q = norm(box.value.trim());
    document.querySelectorAll(box.dataset.filterRows).forEach(function (tr) {
      tr.hidden = q !== '' && norm(tr.textContent).indexOf(q) < 0;
    });
  });
})();
