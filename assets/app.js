(function () {
  "use strict";

  // ---- Live reload ---------------------------------------------------
  if (document.body.dataset.livereload === "1") {
    var backoff = 500;
    var connect = function () {
      var proto = location.protocol === "https:" ? "wss://" : "ws://";
      var ws = new WebSocket(proto + location.host + "/-/ws");
      ws.onopen = function () { backoff = 500; };
      ws.onmessage = function (ev) {
        try {
          var msg = JSON.parse(ev.data);
          if (msg.type === "reload") {
            sessionStorage.setItem("df-scroll", String(window.scrollY));
            location.reload();
          }
        } catch (e) { /* ignore */ }
      };
      ws.onclose = function () {
        setTimeout(connect, backoff + Math.random() * 200);
        backoff = Math.min(backoff * 2, 30000);
      };
      ws.onerror = function () { ws.close(); };
    };
    connect();

    var saved = sessionStorage.getItem("df-scroll");
    if (saved !== null) {
      sessionStorage.removeItem("df-scroll");
      window.scrollTo(0, parseInt(saved, 10));
    }
  }

  // ---- Mobile sidebar toggle ----------------------------------------
  var menuBtn = document.getElementById("df-menu-toggle");
  if (menuBtn) {
    menuBtn.addEventListener("click", function () {
      document.querySelector(".df-layout").classList.toggle("df-nav-open");
    });
  }

  // ---- Search --------------------------------------------------------
  var index = null;
  var fetchIndex = function (cb) {
    if (index !== null) { cb(); return; }
    fetch("/-/search.json")
      .then(function (r) { return r.json(); })
      .then(function (data) { index = data; cb(); })
      .catch(function () { index = []; cb(); });
  };

  var escapeHtml = function (s) {
    return s.replace(/[&<>"']/g, function (c) {
      return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c];
    });
  };

  var search = function (query) {
    var tokens = query.toLowerCase().split(/\s+/).filter(Boolean);
    if (tokens.length === 0 || !index) return [];
    var results = [];
    for (var i = 0; i < index.length; i++) {
      var e = index[i];
      var title = e.title.toLowerCase();
      var heads = (e.headings || []).join(" ").toLowerCase();
      var text = (e.text || "").toLowerCase();
      var score = 0;
      var matched = true;
      for (var j = 0; j < tokens.length; j++) {
        var tok = tokens[j];
        var s = 0;
        if (title.indexOf(tok) !== -1) s += 100;
        if (heads.indexOf(tok) !== -1) s += 20;
        if (text.indexOf(tok) !== -1) s += 1;
        if (s === 0) { matched = false; break; }
        score += s;
      }
      if (matched) results.push({ entry: e, score: score });
    }
    results.sort(function (a, b) { return b.score - a.score; });
    return results.slice(0, 12);
  };

  var renderResults = function (list, query) {
    var hits = search(query);
    list.innerHTML = "";
    if (hits.length === 0) {
      var li = document.createElement("li");
      li.innerHTML = '<span class="df-hit-empty">' +
        (query ? "No results for \u201c" + escapeHtml(query) + "\u201d" : "Type to search") + "</span>";
      list.appendChild(li);
      return;
    }
    hits.forEach(function (h) {
      var li = document.createElement("li");
      var a = document.createElement("a");
      a.href = "/" + h.entry.path;
      a.innerHTML = '<span class="df-hit-title">' + escapeHtml(h.entry.title) + "</span><br>" +
        '<span class="df-hit-path">/' + escapeHtml(h.entry.path) + "</span>";
      a.addEventListener("click", function () { closeOverlay(); });
      li.appendChild(a);
      list.appendChild(li);
    });
  };

  var overlay = document.getElementById("df-overlay");
  var modalInput = document.getElementById("df-modal-search");
  var results = document.getElementById("df-results");
  var debTimer = null;

  if (!overlay || !modalInput || !results) return;

  var openOverlay = function (initial) {
    overlay.classList.add("df-open");
    modalInput.value = initial || "";
    renderResults(results, modalInput.value);
    setTimeout(function () { modalInput.focus(); }, 0);
  };

  var closeOverlay = function () {
    overlay.classList.remove("df-open");
    var sideSearch = document.getElementById("df-search");
    if (sideSearch) sideSearch.blur();
  };

  var schedule = function () {
    clearTimeout(debTimer);
    debTimer = setTimeout(function () {
      fetchIndex(function () { renderResults(results, modalInput.value); });
    }, 150);
  };

  modalInput.addEventListener("input", schedule);
  modalInput.addEventListener("keydown", function (ev) {
    if (ev.key === "Escape") closeOverlay();
    if (ev.key === "Enter") {
      var first = results.querySelector("a");
      if (first) { closeOverlay(); location.assign(first.href); }
    }
  });
  overlay.addEventListener("click", function (ev) {
    if (ev.target === overlay) closeOverlay();
  });

  var sideSearch = document.getElementById("df-search");
  if (sideSearch) {
    sideSearch.addEventListener("focus", function () {
      var v = sideSearch.value;
      sideSearch.blur();
      openOverlay(v);
    });
  }

  document.addEventListener("keydown", function (ev) {
    var tag = (document.activeElement && document.activeElement.tagName) || "";
    var typing = tag === "INPUT" || tag === "TEXTAREA" || document.activeElement.isContentEditable;
    if ((ev.key === "/" && !typing) || (ev.key === "k" && (ev.ctrlKey || ev.metaKey))) {
      ev.preventDefault();
      openOverlay("");
    }
    if (ev.key === "Escape") closeOverlay();
  });
})();
