# S093 Windows Installer recovery

A failed per-user Windows upgrade can restore the old program files but leave
its Windows Installer registration advertised. On the current Windows CI
image, both Setup recovery and raw-MSI fixture cleanup then fail with native
result 1603. The failure reproduces on the S092 base commit.

## Requirements

- Keep the prior installation usable after a failed or cancelled Setup upgrade.
  Recovery must verify the old registration, program bytes, and prior choices.
- Use the validated local full MSI for recovery and respect Windows Installer
  authorization. Retain the original transaction result and pending recovery
  state if the engine refuses restoration.
- Finish validating the upgrade before committing old-version removal, then
  start the replacement transaction. Preserve existing wizard choices and
  cancellation before commitment.
- Preserve direct raw MSI upgrades. If removal has committed and replacement
  fails, reinstalling the original full MSI must restore the prior registration
  and files. Document the manual recovery path and qualify it in both contexts.
- Verify the ordinary-user Setup and interactive package scopes and their
  exact-byte join on the candidate Windows packages.

## Evidence

- [Reproduction on main](https://github.com/shruggietech/insonic/actions/runs/51617663976)
- [S092 Setup diagnostic](https://github.com/shruggietech/insonic/actions/runs/51642439744/artifacts/17792320964)
- [Supported Windows Installer removal sequencing](https://learn.microsoft.com/en-us/windows/win32/msi/removeexistingproducts-action)
