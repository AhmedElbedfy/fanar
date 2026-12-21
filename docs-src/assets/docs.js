// The docs site's small helpers: theme, menu on a phone, search, copy
// buttons on code, tabs, heading links and "On this page". No outside
// requests, no innerHTML with text from the index: every element is built
// with the DOM, like Fanar's own window.
(function () {
  'use strict';
  var root = document.documentElement;

  function h(tag, attrs, kids) {
    var el = document.createElement(tag);
    if (attrs) Object.keys(attrs).forEach(function (k) {
      if (k === 'text') el.textContent = attrs[k];
      else if (k === 'cls') el.className = attrs[k];
      else el.setAttribute(k, attrs[k]);
    });
    (kids || []).forEach(function (c) { if (c) el.appendChild(typeof c === 'string' ? document.createTextNode(c) : c); });
    return el;
  }

  /* ---- theme: Auto, Light, Dark ---- */
  var media = window.matchMedia('(prefers-color-scheme: dark)');
  function applyTheme(pref) {
    var dark = pref === 'dark' || (pref === 'auto' && media.matches);
    root.setAttribute('data-theme', dark ? 'night' : 'day');
    root.setAttribute('data-pref', pref);
    document.querySelectorAll('.theme-seg button').forEach(function (b) {
      b.setAttribute('aria-pressed', String(b.getAttribute('data-t') === pref));
    });
  }
  function currentPref() { return root.getAttribute('data-pref') || 'auto'; }
  document.querySelectorAll('.theme-seg button').forEach(function (b) {
    b.addEventListener('click', function () {
      var pref = b.getAttribute('data-t');
      try { localStorage.setItem('fanar-docs-theme', pref); } catch (e) { /* private window */ }
      applyTheme(pref);
    });
  });
  media.addEventListener('change', function () { if (currentPref() === 'auto') applyTheme('auto'); });
  applyTheme(currentPref());

  /* ---- side bar as a drawer on a phone ---- */
  var side = document.getElementById('side');
  var menu = document.getElementById('menu');
  var scrim = document.getElementById('scrim');
  function drawer(open) {
    document.body.classList.toggle('drawer', open);
    menu.setAttribute('aria-expanded', String(open));
    scrim.hidden = !open;
    if (open) { var cur = side.querySelector('[aria-current]') || side.querySelector('a'); if (cur) cur.focus(); }
  }
  menu.addEventListener('click', function () { drawer(!document.body.classList.contains('drawer')); });
  scrim.addEventListener('click', function () { drawer(false); });
  document.addEventListener('keydown', function (e) {
    if (e.key === 'Escape' && document.body.classList.contains('drawer')) { drawer(false); menu.focus(); }
  });
  var cur = side.querySelector('[aria-current]');
  if (cur && cur.scrollIntoView) cur.scrollIntoView({ block: 'nearest' });

  /* ---- copy buttons on code ---- */
  document.querySelectorAll('.doc pre').forEach(function (pre) {
    var code = pre.querySelector('code') || pre;
    var wrap = h('div', { cls: 'code' });
    pre.parentNode.insertBefore(wrap, pre);
    var bar = h('div', { cls: 'code-bar' }, [
      h('span', { cls: 'lang', text: pre.getAttribute('data-lang') || 'text' })
    ]);
    var btn = h('button', { type: 'button', cls: 'copy', text: 'Copy', 'aria-label': 'Copy this code' });
    btn.addEventListener('click', function () {
      var text = code.textContent.replace(/\n$/, '');
      var done = function () { btn.textContent = 'Copied'; btn.classList.add('ok'); setTimeout(function () { btn.textContent = 'Copy'; btn.classList.remove('ok'); }, 1600); };
      if (navigator.clipboard && navigator.clipboard.writeText) navigator.clipboard.writeText(text).then(done, function () { btn.textContent = 'Select and copy'; });
      else btn.textContent = 'Select and copy';
    });
    bar.appendChild(btn);
    wrap.appendChild(bar);
    wrap.appendChild(pre);
  });

  /* ---- tabs: <div class="tabs"><section data-tab="FortiGate">…</section>…</div> ---- */
  document.querySelectorAll('.doc .tabs').forEach(function (box, n) {
    var panes = Array.prototype.slice.call(box.children).filter(function (c) { return c.hasAttribute('data-tab'); });
    if (panes.length < 2) return;
    var list = h('div', { cls: 'tablist', role: 'tablist' });
    var btns = panes.map(function (p, i) {
      var id = 'tab' + n + '-' + i;
      p.id = p.id || id + '-p';
      p.setAttribute('role', 'tabpanel');
      p.setAttribute('aria-labelledby', id);
      var b = h('button', { type: 'button', role: 'tab', id: id, 'aria-controls': p.id, text: p.getAttribute('data-tab') });
      b.addEventListener('click', function () { pick(i); });
      b.addEventListener('keydown', function (e) {
        var d = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0;
        if (d) { e.preventDefault(); var j = (i + d + panes.length) % panes.length; pick(j); btns[j].focus(); }
      });
      list.appendChild(b);
      return b;
    });
    function pick(i) {
      btns.forEach(function (b, j) { b.setAttribute('aria-selected', String(i === j)); b.tabIndex = i === j ? 0 : -1; panes[j].hidden = i !== j; });
    }
    box.insertBefore(list, box.firstChild);
    box.classList.add('live');
    pick(0);
  });

  /* ---- a link on each heading ---- */
  document.querySelectorAll('.doc h2[id], .doc h3[id]').forEach(function (hd) {
    var a = h('a', { cls: 'anchor', href: '#' + hd.id, 'aria-label': 'Link to this section', text: '#' });
    hd.appendChild(a);
  });

  /* ---- On this page: mark the section being read ---- */
  var links = {};
  document.querySelectorAll('.toc a[href^="#"]').forEach(function (a) { links[a.getAttribute('href').slice(1)] = a; });
  var heads = Array.prototype.slice.call(document.querySelectorAll('.doc h2[id], .doc h3[id]')).filter(function (x) { return links[x.id]; });
  if (heads.length && 'IntersectionObserver' in window) {
    var active = null;
    var mark = function () {
      var y = 110, best = heads[0];
      heads.forEach(function (x) { if (x.getBoundingClientRect().top <= y) best = x; });
      if (active !== best) {
        if (active) links[active.id].removeAttribute('aria-current');
        links[best.id].setAttribute('aria-current', 'true');
        active = best;
      }
    };
    var io = new IntersectionObserver(mark, { rootMargin: '-100px 0px -60% 0px' });
    heads.forEach(function (x) { io.observe(x); });
    window.addEventListener('scroll', mark, { passive: true });
    mark();
  }

  /* ---- search ---- */
  var q = document.getElementById('q');
  var hits = document.getElementById('hits');
  var index = window.FANAR_DOCS_INDEX || [];
  var shown = [], sel = -1;

  function words(s) { return s.toLowerCase().split(/[^a-z0-9\u0600-\u06ff.:/_-]+/).filter(Boolean); }
  function score(e, ws) {
    var t = e.t.toLowerCase(), s = e.s.toLowerCase(), x = e.x.toLowerCase(), total = 0;
    for (var i = 0; i < ws.length; i++) {
      var w = ws[i], n = 0;
      if (t.indexOf(w) >= 0) n += 8;
      if (s.indexOf(w) >= 0) n += 12;
      var at = x.indexOf(w);
      if (at >= 0) n += 2 + (at < 120 ? 1 : 0);
      if (!n) return 0;
      total += n;
    }
    return total;
  }
  // snippet returns text around the first match, with the matches marked.
  function snippet(text, ws) {
    var low = text.toLowerCase(), at = -1;
    ws.forEach(function (w) { var i = low.indexOf(w); if (i >= 0 && (at < 0 || i < at)) at = i; });
    var from = Math.max(0, at - 50), part = text.slice(from, from + 170);
    if (from > 0) part = '…' + part.slice(part.indexOf(' ') + 1);
    if (from + 170 < text.length) part = part.slice(0, part.lastIndexOf(' ')) + ' …';
    var out = h('span', { cls: 'snip' }), lowp = part.toLowerCase(), i = 0;
    while (i < part.length) {
      var next = -1, len = 0;
      ws.forEach(function (w) { var j = lowp.indexOf(w, i); if (j >= 0 && (next < 0 || j < next)) { next = j; len = w.length; } });
      if (next < 0) { out.appendChild(document.createTextNode(part.slice(i))); break; }
      if (next > i) out.appendChild(document.createTextNode(part.slice(i, next)));
      out.appendChild(h('mark', { text: part.slice(next, next + len) }));
      i = next + len;
    }
    return out;
  }
  function render() {
    var ws = words(q.value).filter(function (w) { return w.length > 1 || /\d/.test(w); });
    hits.textContent = '';
    shown = []; sel = -1;
    if (!ws.length) { close(); return; }
    shown = index.map(function (e) { return { e: e, n: score(e, ws) }; })
      .filter(function (r) { return r.n > 0; })
      .sort(function (a, b) { return b.n - a.n; })
      .slice(0, 8);
    if (!shown.length) {
      hits.appendChild(h('p', { cls: 'none', text: 'Nothing found. Try another word, such as "service", "Telegram" or "SNMP".' }));
    }
    shown.forEach(function (r, i) {
      var href = r.e.p + '.html' + (r.e.a ? '#' + r.e.a : '');
      var a = h('a', { href: href, role: 'option', id: 'hit' + i, 'aria-selected': 'false' }, [
        h('span', { cls: 'where' }, [h('b', { text: r.e.t }), r.e.s ? h('span', { text: ' › ' + r.e.s }) : null]),
        snippet(r.e.x, ws)
      ]);
      a.addEventListener('mousemove', function () { move(i); });
      hits.appendChild(a);
    });
    hits.hidden = false;
    q.setAttribute('aria-expanded', 'true');
  }
  function move(i) {
    var items = hits.querySelectorAll('a');
    if (!items.length) return;
    sel = (i + items.length) % items.length;
    items.forEach(function (a, j) { a.setAttribute('aria-selected', String(j === sel)); });
    q.setAttribute('aria-activedescendant', 'hit' + sel);
    items[sel].scrollIntoView({ block: 'nearest' });
  }
  function close() { hits.hidden = true; q.setAttribute('aria-expanded', 'false'); q.removeAttribute('aria-activedescendant'); }
  q.addEventListener('input', render);
  q.addEventListener('focus', function () { if (q.value) render(); });
  q.addEventListener('keydown', function (e) {
    if (e.key === 'ArrowDown') { e.preventDefault(); move(sel + 1); }
    else if (e.key === 'ArrowUp') { e.preventDefault(); move(sel - 1); }
    else if (e.key === 'Enter') {
      var items = hits.querySelectorAll('a');
      var go = items[sel >= 0 ? sel : 0];
      if (go) { e.preventDefault(); window.location.href = go.getAttribute('href'); close(); }
    } else if (e.key === 'Escape') { q.value = ''; close(); q.blur(); }
  });
  document.addEventListener('click', function (e) { if (!document.getElementById('find').contains(e.target)) close(); });
  document.addEventListener('keydown', function (e) {
    var t = e.target, typing = t && (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.isContentEditable);
    if (!typing && (e.key === '/' || ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k'))) { e.preventDefault(); q.focus(); q.select(); }
  });
})();
