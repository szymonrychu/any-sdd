// Board drag and drop: a card dropped on a column submits the card's own move
// form with the button of that status; a review card dropped on approved opens
// its approvals page instead, as approving is a decision of its own.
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

  function clearDrops() {
    Array.prototype.forEach.call(board.querySelectorAll(".col.drop"), function (c) { c.classList.remove("drop"); });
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
    if (!allowed(col)) { return; }
    e.preventDefault();
    e.dataTransfer.dropEffect = "move";
    col.classList.add("drop");
  });

  board.addEventListener("drop", function (e) {
    var col = column(e);
    clearDrops();
    if (!allowed(col)) { return; }
    e.preventDefault();
    var card = dragged;
    dragged = null;
    if (col.dataset.status === "approved" && card.dataset.approvals) {
      window.location.assign(card.dataset.approvals);
      return;
    }
    var form = card.querySelector("form");
    var button = form.querySelector('button[value="' + col.dataset.status + '"]');
    if (button) { form.requestSubmit(button); }
  });

  board.addEventListener("dragend", function () {
    dragged = null;
    clearDrops();
  });
})();
