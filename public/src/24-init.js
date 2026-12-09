  // =================================================================
  // 24-init.js: Start-up: load products and restore what was open last time.
  // =================================================================

  // =================================================================
  // Load the product registry up front so product detection, feature gating
  // and the Explorer default work from the first render (it is tiny).
  loadProducts();

  // Put back what was open last time; an empty first tab if there was
  // nothing, or nothing readable.
  restoreState().then((restored) => {
    if (restored === 'locked') return;
    if (!restored) createSwitch();
    // The terminal library loads with the first session (01-core.js), so it
    // is not reported here.
    appLog('info', 'Page loaded', { restored: !!restored });
  });
