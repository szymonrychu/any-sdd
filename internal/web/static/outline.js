// Keyboard shortcuts of the outline page. Navigation follows the card title
// links; every move key submits the same form the matching button submits, so
// the server stays the source of truth.
(function () {
  "use strict";
  var outline = document.getElementById("outline");
  if (!outline) { return; }

  var MOVES = {
    ArrowUp: "form-up",
    ArrowDown: "form-down",
    ArrowLeft: "form-outdent",
    ArrowRight: "form-indent"
  };

  function cards() { return Array.prototype.slice.call(outline.querySelectorAll(".ol-card")); }

  function active() { return outline.querySelector('.ol-card[aria-current="true"]'); }

  function go(card) {
    var link = card && card.querySelector("h2 a");
    if (!link) { return false; }
    link.click();
    return true;
  }

  function siblings(card) {
    return cards().filter(function (c) { return c.dataset.parent === card.dataset.parent; })
      .sort(function (a, b) { return Number(a.dataset.position) - Number(b.dataset.position); });
  }

  function navigate(card, key) {
    var sib = siblings(card);
    var i = sib.indexOf(card);
    if (key === "ArrowUp") { return go(sib[i - 1]); }
    if (key === "ArrowDown") { return go(sib[i + 1]); }
    if (key === "ArrowLeft") {
      return go(cards().filter(function (c) { return c.dataset.id === card.dataset.parent; })[0]);
    }
    return go(cards().filter(function (c) { return c.dataset.parent === card.dataset.id; })
      .sort(function (a, b) { return Number(a.dataset.position) - Number(b.dataset.position); })[0]);
  }

  function submit(id) {
    var form = document.getElementById(id);
    if (!form) { return false; }
    form.requestSubmit();
    return true;
  }

  // edit opens whatever edit control the page exposes: a link with id
  // link-edit, else the inline edit form.
  function edit() {
    var link = document.getElementById("link-edit");
    if (link) { link.click(); return true; }
    var field = document.querySelector("#form-edit input[name=title]");
    if (!field) { return false; }
    field.focus();
    return true;
  }

  // Shortcuts act only while the active card itself holds focus (it is
  // tabindex=0), so Tab keeps moving focus normally everywhere else.
  document.addEventListener("keydown", function (e) {
    if (e.defaultPrevented || e.altKey || e.metaKey || e.repeat || e.isComposing) { return; }
    var card = active();
    if (!card || e.target !== card) { return; }
    var did = false;
    if (e.key === "Enter" && !e.ctrlKey && !e.shiftKey) {
      did = edit();
    } else if (e.key === "Tab" && !e.ctrlKey) {
      did = submit(e.shiftKey ? "form-outdent" : "form-indent");
    } else if (e.key in MOVES && e.ctrlKey && !e.shiftKey) {
      did = submit(MOVES[e.key]);
    } else if (e.key in MOVES && !e.ctrlKey && !e.shiftKey) {
      did = navigate(card, e.key);
    }
    if (did) { e.preventDefault(); }
  });

  // Focus the active card after load so shortcuts work without a click and
  // chained presses keep working across page loads.
  (function focusActive() {
    var el = document.activeElement;
    if (el && /^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName)) { return; }
    var card = active();
    if (card) { card.focus({ preventScroll: true }); }
  })();
})();
