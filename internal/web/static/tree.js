// Keyboard and collapse behaviour of the decision tree (WAI-ARIA treeview
// pattern). Without this file the tree is a plain, fully expanded list.
(function () {
  var tree = document.querySelector("[role=tree]");
  if (!tree) {
    return;
  }
  var items = Array.prototype.slice.call(tree.querySelectorAll("[role=treeitem]"));
  var current = items[0];

  function groupOf(item) {
    return item.querySelector(":scope > [role=group]");
  }
  function visible() {
    return items.filter(function (el) {
      return !el.parentElement.closest("[role=group][hidden]");
    });
  }
  function parentOf(item) {
    return item.parentElement.closest("[role=treeitem]");
  }
  function setCurrent(el) {
    current.tabIndex = -1;
    current = el;
    el.tabIndex = 0;
  }
  function focusItem(el) {
    setCurrent(el);
    el.focus();
  }
  function setOpen(item, open) {
    var g = groupOf(item);
    if (!g) {
      return;
    }
    g.hidden = !open;
    item.setAttribute("aria-expanded", open ? "true" : "false");
    var b = item.querySelector(":scope > .dtoggle");
    if (b) {
      b.textContent = open ? "Collapse" : "Expand";
    }
  }

  items.forEach(function (item) {
    var g = groupOf(item);
    if (!g) {
      return;
    }
    var b = document.createElement("button");
    b.type = "button";
    b.className = "dtoggle";
    b.tabIndex = -1;
    b.textContent = "Collapse";
    b.addEventListener("click", function () {
      setCurrent(item); // a click does not focus a button in every browser
      setOpen(item, g.hidden);
    });
    item.insertBefore(b, item.firstChild);
  });
  if (current) {
    current.tabIndex = 0;
  }

  tree.addEventListener("focusin", function (e) {
    var item = e.target.closest("[role=treeitem]");
    if (item && item !== current) {
      setCurrent(item);
    }
  });

  tree.addEventListener("keydown", function (e) {
    var item = e.target;
    if (item.getAttribute("role") !== "treeitem" || e.altKey || e.ctrlKey || e.metaKey) {
      return;
    }
    var list = visible();
    var i = list.indexOf(item);
    var g = groupOf(item);
    var open = g && !g.hidden;
    var to = null;
    switch (e.key) {
      case "ArrowDown":
        to = list[i + 1];
        break;
      case "ArrowUp":
        to = list[i - 1];
        break;
      case "Home":
        to = list[0];
        break;
      case "End":
        to = list[list.length - 1];
        break;
      case "ArrowRight":
        if (g && !open) {
          setOpen(item, true);
        } else if (g) {
          to = g.querySelector("[role=treeitem]");
        }
        break;
      case "ArrowLeft":
        if (open) {
          setOpen(item, false);
        } else {
          to = parentOf(item);
        }
        break;
      case "Enter":
      case " ":
        if (g) {
          setOpen(item, !open);
        }
        break;
      default:
        return;
    }
    e.preventDefault();
    if (to) {
      focusItem(to);
    }
  });
})();
