# S097 implementation plan

The desktop stays on the shared CLI and runtime contracts. Keep package
builds and test media inside their established qualification boundaries.
Make accessibility repairs in the application consumer, using the existing
branding and control patterns.

1. Reproduce keyboard and accessibility failures against S096 in the
   chooser, visual library, Relationships, player and return paths.
2. Fix confirmed focus, naming, status and reachability problems in the
   affected views. Extend focused frontend and native qualification checks.
3. Qualify packages on Windows and Ubuntu 24.04. Use a desktop session
   with a native screen reader for actual announcements and input, with
   separate records from scripted checks.
4. Replay the task outcomes on the packaged candidate. Report discrepancies
   and blockers to #296 and #304 with exact evidence.

The maintained qualification harness supplies deterministic, disposable
fixtures. A Playwright accessibility snapshot can confirm published names
and states for regression tests. Speech observation is an independent
check. No runtime contract, provider election, or new installer dependency
is required.

On Ubuntu 24.04, Orca spoke controls in the WebKitGTK document while both
implicit and explicit web live-region updates produced no speech. A
control using ATK's notification signal produced speech with focus still
on its trigger. Use that existing GTK facility for completed Library
counts when available. Keep the web status on Windows and other hosts
without that capability.
