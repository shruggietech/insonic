# S098 implementation plan

1. Use the S097 merged package and synthetic fixtures as the baseline.
2. Reuse the native GTK announcement transport for completed Relationships
   results where supported. Keep the visible web status and use the web
   announcement on other hosts. Tie speech to the accepted result and
   active view. Keep recovery controls operable and preserve focus.
3. Extend the frontend regression for repeated results, errors and abandoned
   requests. Run the product and package qualification checks.
4. Use isolated packaged Windows and Ubuntu sessions for NVDA and Orca.
   Verify empty and unavailable results, keyboard fallback to Library,
   refresh after graph recovery, and both visual journeys.
5. Record the comparison in #296 and verify the PR merge requirements.

Use the existing disposable catalog and temporarily withhold only its
fixture graph database for the unavailable case. Restore it for the
refresh. The application and the shared runtime continue to use their
ordinary library and graph contracts.
