# Redesign (branch `redesign-next`)

A separate line of work for an all-new design. `main` and the release flow are untouched;
nothing here is merged or released unless Joe asks.

- `mockup.html` — the clickable concept. Open it in a browser. "Where everything lives" maps
  every v1.27 feature to its new home.

## Concept in short

- **Switch strip** across the top replaces the tabs: each switch shows its state word and a CPU line.
  All switches (topology), Find (Ctrl K), MIB Explorer, Updates and App log sit on the same strip.
- **One section list** down the left replaces Overview / Configuration / CLI / Connection:
  Watch (Health, Events and logs), Configure (Ports, VLANs, Voice VLAN, Spanning tree, Security,
  IP and routing, QoS, System), Maintain (Saved configuration, Firmware and files, Reboot,
  Diagnostics, Command line, Connection). Status and settings for one thing share one section.
- **The pulse**: the six 30-second checks (answering, CPU, PoE power, CPU input rate, saved
  configuration, restarts) sit under the switch name on every page, with a countdown to the next one.
  Health lists every check with its rule and reading, the 30-second ones and the full-read ones.
- **Port sheet** slides in from the right with the same tabs as today's port popup.
- **Find** (Ctrl K) reaches any setting, section, port or VLAN by name.
- Look: light "patch room" palette (painted steel, white sheets, port-LED signal colours, cobalt for
  interaction) with a matching dark theme; Archivo for names and readings, IBM Plex for text.
