'use strict';

/**
 * Self-update: the Updates window's routes. The work is in updater.js
 * (check, download, prepare) and update-boot.js (the swap and rollback).
 */

module.exports = function register(app, updater) {
  app.get('/api/update/status', (req, res) => {
    res.json(updater.status());
  });

  app.post('/api/update/check', async (req, res) => {
    try {
      res.json(await updater.check());
    } catch (e) {
      res.status(409).json({ error: e.message });
    }
  });

  // Answers at once with the status: the download, preparation and restart
  // go on in the background and show in GET /api/update/status (progress).
  // A refusal (nothing newer, an update already running) is a 409.
  app.post('/api/update/install', async (req, res) => {
    try {
      res.json(await updater.install());
    } catch (e) {
      res.status(409).json({ error: e.message });
    }
  });

  app.post('/api/update/rollback', (req, res) => {
    try {
      res.json(updater.requestRollback());
    } catch (e) {
      res.status(409).json({ error: e.message });
    }
  });

  app.post('/api/update/settings', (req, res) => {
    try {
      updater.saveSettings(req.body || {});
      res.json(updater.status());
    } catch (e) {
      res.status(500).json({ error: e.message });
    }
  });
};
