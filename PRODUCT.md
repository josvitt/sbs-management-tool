# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

The primary user is an IT admin at one business site who looks after a handful
of Cisco Catalyst 1200, 1300 and 1300X switches from one Windows PC. They open
the dashboard when something needs checking or changing (a port, a VLAN, PoE,
a config backup) and want to read the switch's state at a glance, then act on
it precisely without dropping to the CLI.

## Product Purpose

A local web app that replaces the switches' own web pages and most CLI work
with one dashboard across all saved switches. It reads state over SNMP, makes
changes over SNMP and SSH, receives syslog and traps, backs up and compares
configs, and gives a terminal (SSH or serial). Success is that the admin can
see what is wrong and fix it from one place, safely, and trust what the screen
shows is current.

## Positioning

It runs entirely on the admin's own PC with its own TFTP, syslog and trap
receivers, needs no cloud account, controller or separate server, and keeps
collecting as a service with no browser open. It is built for exactly this
switch family, so it knows how these models behave over SNMP and the CLI
(docs/SWITCH-NOTES.md) instead of being a generic SNMP browser.

## Operating Context

- One PC, usually Windows, running the app as a service or from the program's icon by the clock;
  the dashboard opens at `http://localhost:3000`.
- Each switch is a chip in the strip across the top. Down the left, one page
  at a time: **Watch** (Health with the six 30-second checks and the front
  panel, Events and logs), **Configure** (the chapters of the switch's own
  web page, in its order and with its names: Administration, Port Management,
  VLAN Management, Spanning Tree, Multicast, IPv4, IPv6 and General IP
  Configuration, Security, Access Control, Quality of Service, SNMP) and
  **Maintain** (configuration files, File Management, Reboot, diagnostics,
  command line, connection). docs/GUI-COVERAGE.md maps every page of the
  switch's web page to the app.
- Find (Ctrl K) jumps to any page, setting or port. Also: Topology, Terminal,
  `show tech-support` viewer, MIB Explorer, Updates.
- Used intermittently and often under pressure, when a port, device or link
  has a problem.

## Capabilities and Constraints

- Writes to live network equipment. Every hard-to-undo write asks for
  confirmation; a wrong click can cut off a site's network, including the
  admin's own path to the switch.
- SNMP polling has a cost budget per switch (docs/MODULE-STANDARD.md §B5a);
  panels that are not visible load on demand, so the UI must not assume every
  table is always fresh.
- No sign-in and no HTTPS; it listens on localhost only by default.
- Plain browser JavaScript with no framework: `public/src/` is joined into
  `public/app.js` by `go/cmd/build-app`. Behaviour rules and shared helpers are in
  docs/MODULE-STANDARD.md.
- Updates come from GitHub releases; every release carries plain-language
  notes.
- Terminology follows Cisco's: port, VLAN, PoE, port channel, spanning tree,
  ACL, running and startup config.

## Brand Commitments

- Name: "SBS Management Tool".
- Voice: plain language, sentence case, short labels, no jargon beyond the
  switch's own terms. Release notes and on-screen text are written for a
  non-developer admin.

## Evidence on Hand

- A replay of a real C1300-24MGP-4X with private details removed
  (`test/fixtures/live/`), usable for realistic screens and data.
- Supported models and their quirks: `public/mib/products.json`, docs/SWITCH-NOTES.md.
- No customers, testimonials or usage figures exist; do not invent them.

## Product Principles

1. The screen tells the truth. Show what the switch reports and how fresh it
   is; never show a guess or a stale value as current.
2. Reading is fast, acting is deliberate. State is scannable at a glance;
   changes are explicit and confirmed in proportion to how hard they are to
   undo.
3. One way to do each thing. Every panel is built from the same shared parts,
   so the whole app behaves and looks alike.
4. The switch's own vocabulary, explained plainly. Use Cisco's terms, with
   plain words where a term alone would not be clear.
