// Board drag and drop. A card dropped on another column submits the card's own
// status form with that status; a review card dropped on approved opens its
// approvals page instead, as approving is a decision of its own. A card dropped
// inside its own column is ranked before or after the card under the pointer
// (the upper half of a card is before, the lower half after; below the last
// card is after it, above the first is before it) by submitting its move form.
(function () {
  "use strict";
  var board = document.querySelector(".board");
  if (!board) { return; }
  var dragged = null;

  function column(e) {
    return e.target.closest && e.target.closest(".col");
  }

  function allowed(col) {
    return !!(dragged && col && dragged.dataset.moves.split(" ").indexOf(col.dataset.status) >= 0);
  }

  function sameColumn(col) {
    return !!(dragged && col && dragged.closest(".col") === col);
  }

  function clearDrops() {
    Array.prototype.forEach.call(board.querySelectorAll(".col.drop"), function (c) { c.classList.remove("drop"); });
    Array.prototype.forEach.call(board.querySelectorAll(".bcard.drop-before, .bcard.drop-after"), function (c) {
      c.classList.remove("drop-before", "drop-after");
    });
  }

  // slot returns the card the dragged card would be ranked against and the
  // side, or null when the pointer is over the card itself or the lane has no
  // other card.
  function slot(col, e) {
    var cards = Array.prototype.filter.call(col.querySelectorAll(".bcard"), function (c) { return c !== dragged; });
    if (cards.length === 0) { return null; }
    var over = e.target.closest && e.target.closest(".bcard");
    if (over === dragged) { return null; }
    if (over) {
      var r = over.getBoundingClientRect();
      return { card: over, before: e.clientY < r.top + r.height / 2 };
    }
    var first = cards[0].getBoundingClientRect();
    if (e.clientY < first.top) { return { card: cards[0], before: true }; }
    return { card: cards[cards.length - 1], before: false };
  }

  board.addEventListener("dragstart", function (e) {
    var card = e.target.closest && e.target.closest(".bcard");
    if (!card) { return; }
    dragged = card;
    e.dataTransfer.effectAllowed = "move";
    e.dataTransfer.setData("text/plain", card.dataset.moves);
  });

  board.addEventListener("dragover", function (e) {
    var col = column(e);
    clearDrops();
    if (sameColumn(col)) {
      var s = slot(col, e);
      if (!s) { return; }
      e.preventDefault();
      e.dataTransfer.dropEffect = "move";
      s.card.classList.add(s.before ? "drop-before" : "drop-after");
      return;
    }
    if (!allowed(col)) { return; }
    e.preventDefault();
    e.dataTransfer.dropEffect = "move";
    col.classList.add("drop");
  });

  board.addEventListener("drop", function (e) {
    var col = column(e);
    var s = sameColumn(col) ? slot(col, e) : null;
    clearDrops();
    var card = dragged;
    if (s) {
      e.preventDefault();
      dragged = null;
      var move = card.querySelector("form.bmove");
      move.elements.relative.value = s.card.dataset.spec;
      move.elements.position.value = s.before ? "before" : "after";
      move.requestSubmit();
      return;
    }
    if (!allowed(col)) { return; }
    e.preventDefault();
    dragged = null;
    if (col.dataset.status === "approved" && card.dataset.approvals) {
      window.location.assign(card.dataset.approvals);
      return;
    }
    var form = card.querySelector("form:not(.bmove)");
    form.elements.status.value = col.dataset.status;
    form.requestSubmit();
  });

  board.addEventListener("dragend", function () {
    dragged = null;
    clearDrops();
  });
})();
