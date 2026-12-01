'use strict';

/**
 * The Health page's checks and which preset each runs in (checks.js).
 *
 *   GET /api/checks           -> { checks: [...] }
 *   POST /api/checks          { places: { id: 'fast'|'full'|'off' }, reset? } -> { checks }
 *
 * Nothing here talks to a switch: the collector reads the presets on its next
 * tick. Behind the request guard like every route.
 */

const checks = require('../checks');
const log = require('../logger');

module.exports = function register(app) {
  app.get('/api/checks', (req, res) => {
    res.json({ checks: checks.list() });
  });

  app.post('/api/checks', (req, res) => {
    const body = req.body || {};
    const places = body.places && typeof body.places === 'object' && !Array.isArray(body.places) ? body.places : {};
    let list;
    try {
      list = checks.update(places, body.reset === true);
    } catch (e) {
      if (!e.userError) log.error('checks', 'Could not save checks.json', { message: e.message });
      return res.status(e.userError ? 400 : 500).json({ error: e.userError ? e.message : 'The checks could not be saved: ' + e.message });
    }
    log.info('checks', body.reset ? 'Health checks put back to the usual presets' : 'Health check presets changed', { places });
    res.json({ checks: list });
  });
};
