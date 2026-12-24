# S093 implementation plan

1. Compare the ordinary-user Setup and raw MSI cleanup receipts on main and
   S092, including registration states and Windows Installer authorization.
2. Exercise documented removal using the complete validated source MSI. Use
   the same entry point for the owned raw-MSI qualification fixture.
3. Verify source authority, refusal handling, prior choices and exact files.
   Run packaged Setup, interactive and exact-byte checks. Keep incomplete
   recovery visible whenever any required verification fails.
