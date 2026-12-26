# S094 tasks

- [x] T001 Add shared job grouping and verify pagination and backward compatibility.
- [x] T002 Render actionable Jobs and separate committed work from read failure.
- [x] T003 Link originating flows to exact Jobs, retain inputs, and announce outcomes.
- [ ] T004 Exercise recovery and both visual journeys in local and packaged checks.
- [ ] T005 Verify merge evidence and publish the owner handoff.

Local verification passed the root, frontend, and shared-runtime checks and the
hidden Windows WebView replay. The native recovery fixture uses real jobs,
injects an unavailable results read, then verifies that the original accepted
recording survives retry and reopens the same job when the library returns.
The final hosted archives remain the package proof.
