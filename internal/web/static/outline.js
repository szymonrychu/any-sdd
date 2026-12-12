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
    if (link) { link.click(); }
  }

  function siblings(card) {
    return cards().filter(function (c) { return c.dataset.parent === card.dataset.parent; })
      .sort(function (a, b) { return Number(a.dataset.position) - Number(b.dataset.position); });
  }

  function navigate(card, key) {
    var sib = siblings(card);
    var i = sib.indexOf(card);
    if (key === "ArrowUp") { go(sib[i - 1]); }
    if (key === "ArrowDown") { go(sib[i + 1]); }
    if (key === "ArrowLeft") {
      go(cards().filter(function (c) { return c.dataset.id === card.dataset.parent; })[0]);
    }
    if (key === "ArrowRight") {
      go(cards().filter(function (c) { return c.dataset.parent === card.dataset.id; })
        .sort(function (a, b) { return Number(a.dataset.position) - Number(b.dataset.position); })[0]);
    }
  }

  function submit(id) {
    var form = document.getElementById(id);
    if (form) { form.requestSubmit(); }
  }

  // edit opens whatever edit control the page exposes: a link with id
  // link-edit, else the inline edit form.
  function edit() {
    var link = document.getElementById("link-edit");
    if (link) { link.click(); return; }
    var field = document.querySelector("#form-edit input[name=title]");
    if (field) { field.focus(); }
  }

  document.addEventListener("keydown", function (e) {
    if (e.defaultPrevented || e.altKey || e.metaKey) { return; }
    var t = e.target;
    if (t && t.matches && t.matches("input, textarea, select, button, [contenteditable]")) { return; }
    var card = active();
    if (!card) { return; }
    var handled = true;
    if (e.key === "Enter" && !e.ctrlKey && !e.shiftKey) {
      edit();
    } else if (e.key === "Tab") {
      submit(e.shiftKey ? "form-outdent" : "form-indent");
    } else if (e.key in MOVES && e.ctrlKey) {
      submit(MOVES[e.key]);
    } else if (e.key in MOVES && !e.ctrlKey && !e.shiftKey) {
      navigate(card, e.key);
    } else {
      handled = false;
    }
    if (handled) { e.preventDefault(); }
  });
})();
