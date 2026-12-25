# S093 implementation plan

1. Compare the ordinary-user Setup and raw MSI cleanup receipts on main and
   S092, including registration states and Windows Installer authorization.
2. Record the native refusal with the full MSI supplied. Schedule
   `RemoveExistingProducts` between `InstallValidate` and `InstallInitialize`
   so a failed replacement starts recovery with the old registration absent.
3. Verify Setup restores from the pinned original package. Check both product
   registrations at the failure and cancellation pages, then verify old bytes
   and choices after the coordinator returns. Exercise raw MSI manual recovery
   in each qualification context and preserve native failure results.
4. Run the exact-byte installer join and elected acceptance. Then verify S092
   against the qualified installer changes.
