(function () {
  var box = document.getElementById("graph");
  if (!box || typeof cytoscape === "undefined") return;
  var colours = { todo: "#8c959f", in_progress: "#0969da", review: "#bf8700", done: "#1a7f37", dropped: "#6e7781", draft: "#d0d7de", approved: "#8250df", archived: "#57606a" };
  fetch(box.dataset.src, { credentials: "same-origin" })
    .then(function (r) { if (!r.ok) throw new Error("graph data " + r.status); return r.json(); })
    .then(function (g) {
      var cy = cytoscape({
        container: box,
        elements: g.nodes.map(function (n) { return { group: "nodes", data: n, classes: n.class }; })
          .concat(g.edges.map(function (e) { return { group: "edges", data: e }; })),
        layout: { name: "breadthfirst", directed: true, animate: false },
        style: Object.keys(colours).map(function (k) { return { selector: "node." + k, style: { "background-color": colours[k] } }; }).concat([
          { selector: "node", style: { label: "data(label)", "font-size": 10, "background-color": "#8c959f", "text-wrap": "wrap", "text-max-width": 120 } },
          { selector: "node.blocked", style: { "border-width": 3, "border-color": "#cf222e" } },
          { selector: "edge", style: { label: "data(label)", "font-size": 8, width: 1.5, "curve-style": "bezier", "target-arrow-shape": "triangle", "line-color": "#8c959f", "target-arrow-color": "#8c959f" } }
        ])
      });
      cy.on("tap", "node", function (ev) { var u = ev.target.data("url"); if (u) window.location.assign(u); });
    })
    .catch(function (e) { box.textContent = String(e); });
})();
