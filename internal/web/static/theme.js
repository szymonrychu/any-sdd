(function () {
  var key = "any.theme.v1";
  try {
    var q = new URLSearchParams(location.search).get("theme");
    if (q === "epaper") localStorage.setItem(key, "epaper");
    else if (q === "standard") localStorage.removeItem(key);
    if (localStorage.getItem(key) === "epaper") document.documentElement.dataset.contrast = "epaper";
  } catch (e) {
    return;
  }
})();
