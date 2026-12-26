/* Cursor spotlight for cards: one delegated, rAF-throttled listener. */
(function () {
  if (!window.matchMedia("(hover: hover)").matches) return;
  var SELECTOR = ".fx-stat,.fx-kpi-card,.fx-track-card,.fx-audience-card,.fx-principle-card,.fx-solar-card,.grid.cards li";
  var pending = null;
  document.addEventListener("pointermove", function (event) {
    var card = event.target.closest && event.target.closest(SELECTOR);
    if (!card) return;
    pending = { card: card, x: event.clientX, y: event.clientY };
    if (pending.queued) return;
    pending.queued = true;
    requestAnimationFrame(function () {
      var rect = pending.card.getBoundingClientRect();
      pending.card.style.setProperty("--mx", pending.x - rect.left + "px");
      pending.card.style.setProperty("--my", pending.y - rect.top + "px");
      pending = null;
    });
  }, { passive: true });
})();
