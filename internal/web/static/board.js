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

  function column(el) {
    return el && el.closest && el.closest(".col");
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
  function slot(col, target, y) {
    var cards = Array.prototype.filter.call(col.querySelectorAll(".bcard"), function (c) { return c !== dragged; });
    if (cards.length === 0) { return null; }
    var over = target && target.closest && target.closest(".bcard");
    if (over === dragged) { return null; }
    if (over) {
      var r = over.getBoundingClientRect();
      return { card: over, before: y < r.top + r.height / 2 };
    }
    var first = cards[0].getBoundingClientRect();
    if (y < first.top) { return { card: cards[0], before: true }; }
    return { card: cards[cards.length - 1], before: false };
  }

  function preview(col, target, y) {
    clearDrops();
    if (sameColumn(col)) {
      var s = slot(col, target, y);
      if (!s) { return false; }
      s.card.classList.add(s.before ? "drop-before" : "drop-after");
      return true;
    }
    if (!allowed(col)) { return false; }
    col.classList.add("drop");
    return true;
  }

  function drop(col, target, y) {
    var s = sameColumn(col) ? slot(col, target, y) : null;
    clearDrops();
    var card = dragged;
    if (s) {
      dragged = null;
      var move = card.querySelector("form.bmove");
      move.elements.relative.value = s.card.dataset.spec;
      move.elements.position.value = s.before ? "before" : "after";
      move.requestSubmit();
      return true;
    }
    if (!allowed(col)) { return false; }
    dragged = null;
    if (col.dataset.status === "approved" && card.dataset.approvals) {
      window.location.assign(card.dataset.approvals);
      return true;
    }
    var form = card.querySelector("form:not(.bmove)");
    form.elements.status.value = col.dataset.status;
    form.requestSubmit();
    return true;
  }

  var HOLD_MS = 300;
  var SLOP = 10;
  var EDGE = 40;
  var MAX_STEP = 14;
  var touch = null;
  var lastPointer = "";

  function touchEnd() {
    if (!touch) { return; }
    clearTimeout(touch.timer);
    cancelAnimationFrame(touch.raf);
    if (touch.ghost) {
      touch.ghost.remove();
      document.addEventListener("click", swallow, true);
      setTimeout(function () { document.removeEventListener("click", swallow, true); }, 400);
    }
    touch = null;
    dragged = null;
    clearDrops();
  }

  function swallow(e) {
    e.preventDefault();
    e.stopPropagation();
    document.removeEventListener("click", swallow, true);
  }

  function scrollStep() {
    var b = board.getBoundingClientRect();
    var left = touch.x - b.left;
    var right = b.right - touch.x;
    if (left < EDGE) { return -MAX_STEP * Math.min(1, (EDGE - left) / EDGE); }
    if (right < EDGE) { return MAX_STEP * Math.min(1, (EDGE - right) / EDGE); }
    return 0;
  }

  function autoScroll() {
    if (!touch || !touch.ghost) { return; }
    var step = scrollStep();
    if (step) {
      board.scrollLeft += step;
      var at = touchPoint({ clientX: touch.x, clientY: touch.y });
      preview(at.col, at.target, touch.y);
    }
    touch.raf = requestAnimationFrame(autoScroll);
  }

  function touchPoint(e) {
    touch.ghost.style.left = (e.clientX - touch.dx) + "px";
    touch.ghost.style.top = (e.clientY - touch.dy) + "px";
    var under = document.elementFromPoint(e.clientX, e.clientY);
    return { col: column(under), target: under };
  }

  function touchStart() {
    var r = touch.card.getBoundingClientRect();
    touch.dx = touch.x - r.left;
    touch.dy = touch.y - r.top;
    touch.ghost = touch.card.cloneNode(true);
    touch.ghost.classList.add("lifted");
    touch.ghost.removeAttribute("draggable");
    touch.ghost.style.width = r.width + "px";
    document.body.appendChild(touch.ghost);
    dragged = touch.card;
    if (navigator.vibrate) { navigator.vibrate(15); }
    var at = touchPoint({ clientX: touch.x, clientY: touch.y });
    preview(at.col, at.target, touch.y);
    touch.raf = requestAnimationFrame(autoScroll);
  }

  board.addEventListener("pointerdown", function (e) {
    lastPointer = e.pointerType;
    if (e.pointerType !== "touch" || touch) { return; }
    var card = e.target.closest && e.target.closest(".bcard");
    if (!card || e.target.closest("button, input, select, textarea")) { return; }
    touch = { id: e.pointerId, card: card, x: e.clientX, y: e.clientY, ghost: null };
    touch.timer = setTimeout(touchStart, HOLD_MS);
  });

  document.addEventListener("pointermove", function (e) {
    if (!touch || e.pointerId !== touch.id) { return; }
    if (!touch.ghost) {
      if (Math.abs(e.clientX - touch.x) + Math.abs(e.clientY - touch.y) > SLOP) { touchEnd(); }
      return;
    }
    touch.x = e.clientX;
    touch.y = e.clientY;
    var at = touchPoint(e);
    preview(at.col, at.target, e.clientY);
  });

  document.addEventListener("touchmove", function (e) {
    if (touch && touch.ghost && e.cancelable) { e.preventDefault(); }
  }, { passive: false });

  document.addEventListener("pointerup", function (e) {
    if (!touch || e.pointerId !== touch.id) { return; }
    if (touch.ghost) {
      var at = touchPoint(e);
      drop(at.col, at.target, e.clientY);
    }
    touchEnd();
  });

  document.addEventListener("pointercancel", function (e) {
    if (touch && e.pointerId === touch.id) { touchEnd(); }
  });

  board.addEventListener("contextmenu", function (e) {
    if (touch) { e.preventDefault(); }
  });

  board.addEventListener("dragstart", function (e) {
    var card = e.target.closest && e.target.closest(".bcard");
    if (!card) { return; }
    if (lastPointer === "touch") { e.preventDefault(); return; }
    dragged = card;
    e.dataTransfer.effectAllowed = "move";
    e.dataTransfer.setData("text/plain", card.dataset.moves);
  });

  board.addEventListener("dragover", function (e) {
    if (preview(column(e.target), e.target, e.clientY)) {
      e.preventDefault();
      e.dataTransfer.dropEffect = "move";
    }
  });

  board.addEventListener("drop", function (e) {
    if (drop(column(e.target), e.target, e.clientY)) { e.preventDefault(); }
  });

  board.addEventListener("dragend", function () {
    dragged = null;
    clearDrops();
  });
})();
