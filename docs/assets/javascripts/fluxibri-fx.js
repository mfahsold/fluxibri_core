/* Pointer effects for fine pointers: card spotlight + 3D tilt, hero glow,
   magnetic buttons and click ripple. One delegated, rAF-throttled listener;
   sets CSS custom properties only (transform/opacity are applied in CSS).
   Skipped entirely for touch and prefers-reduced-motion. */
(function () {
  if (!window.matchMedia("(hover: hover) and (pointer: fine)").matches) return;
  if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;

  var CARD = ".fx-stat,.fx-kpi-card,.fx-track-card,.fx-audience-card,.fx-principle-card,.fx-solar-card,.grid.cards li";
  var HERO = ".fx-hero,.fx-page-hero";
  var BTN = ".fx-btn";
  var TILT = 2.2;
  var MAGNET = 0.08;
  var MAGNET_MAX = 2.5;
  var last = null;
  var queued = false;

  function clamp(v, max) { return Math.max(-max, Math.min(max, v)); }

  function apply() {
    queued = false;
    var event = last;
    var target = event && event.target;
    if (!target || !target.closest) return;
    var card = target.closest(CARD);
    if (card) {
      var rect = card.getBoundingClientRect();
      var x = event.clientX - rect.left;
      var y = event.clientY - rect.top;
      card.style.setProperty("--mx", x + "px");
      card.style.setProperty("--my", y + "px");
      card.style.setProperty("--ry", ((x / rect.width - 0.5) * 2 * TILT).toFixed(2) + "deg");
      card.style.setProperty("--rx", ((0.5 - y / rect.height) * 2 * TILT).toFixed(2) + "deg");
    }
    var hero = target.closest(HERO);
    if (hero) {
      var hr = hero.getBoundingClientRect();
      hero.style.setProperty("--hx", event.clientX - hr.left + "px");
      hero.style.setProperty("--hy", event.clientY - hr.top + "px");
    }
    var btn = target.closest(BTN);
    if (btn) {
      var br = btn.getBoundingClientRect();
      btn.style.setProperty("--bx", clamp((event.clientX - br.left - br.width / 2) * MAGNET, MAGNET_MAX).toFixed(1) + "px");
      btn.style.setProperty("--by", clamp((event.clientY - br.top - br.height / 2) * MAGNET, MAGNET_MAX).toFixed(1) + "px");
    }
  }

  document.addEventListener("pointermove", function (event) {
    last = event;
    if (!queued) {
      queued = true;
      requestAnimationFrame(apply);
    }
  }, { passive: true });

  document.addEventListener("pointerout", function (event) {
    var from = event.target;
    if (!from.closest) return;
    var card = from.closest(CARD);
    if (card && !card.contains(event.relatedTarget)) {
      card.style.removeProperty("--rx");
      card.style.removeProperty("--ry");
    }
    var btn = from.closest(BTN);
    if (btn && !btn.contains(event.relatedTarget)) {
      btn.style.removeProperty("--bx");
      btn.style.removeProperty("--by");
    }
  }, { passive: true });

  document.addEventListener("click", function (event) {
    var btn = event.target.closest && event.target.closest(BTN);
    if (!btn) return;
    var rect = btn.getBoundingClientRect();
    var ripple = document.createElement("span");
    ripple.className = "fx-ripple";
    ripple.style.left = event.clientX - rect.left + "px";
    ripple.style.top = event.clientY - rect.top + "px";
    ripple.addEventListener("animationend", function () { ripple.remove(); });
    btn.appendChild(ripple);
  });
})();
