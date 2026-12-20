// Grows each note textarea with its content where CSS field-sizing is not
// supported, and adds an Expand button that edits the note in a large dialog.
(function () {
  var native = window.CSS && CSS.supports && CSS.supports("field-sizing", "content");

  function grow(area) {
    area.style.height = "auto";
    area.style.height = area.scrollHeight + "px";
  }

  function dialogFor(area) {
    var dlg = document.createElement("dialog");
    dlg.className = "note-dialog";
    var big = document.createElement("textarea");
    big.className = "note";
    big.maxLength = area.maxLength;
    var save = document.createElement("button");
    save.type = "button";
    save.textContent = "Save";
    var cancel = document.createElement("button");
    cancel.type = "button";
    cancel.textContent = "Cancel";
    var bar = document.createElement("p");
    bar.append(save, " ", cancel);
    dlg.append(big, bar);
    document.body.append(dlg);
    save.addEventListener("click", function () {
      area.value = big.value;
      area.dispatchEvent(new Event("input"));
      dlg.close();
    });
    cancel.addEventListener("click", function () {
      dlg.close();
    });
    return { dlg: dlg, big: big };
  }

  document.querySelectorAll("textarea.note").forEach(function (area) {
    if (!native) {
      area.addEventListener("input", function () {
        grow(area);
      });
      grow(area);
    }
    if (area.name !== "note") {
      return;
    }
    var open = document.createElement("button");
    open.type = "button";
    open.className = "note-expand";
    open.textContent = "Expand";
    area.insertAdjacentElement("afterend", open);
    var editor = null;
    open.addEventListener("click", function () {
      editor = editor || dialogFor(area);
      editor.big.value = area.value;
      editor.dlg.showModal();
      editor.big.focus();
    });
  });
})();
