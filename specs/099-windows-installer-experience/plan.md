# S099 implementation plan

Retain the native MSI wizard and existing S093 transaction order. Author a per-user Installed Apps entry that invokes full MSI removal, with MSI continuing to own registration, rollback and package maintenance. Use a scope selection before the execute sequence and apply confirmed deletion after a successful removal in the interactive UI sequence.

Use the native package action log for the read-only details control. Reuse Setup's protected log and the per-run MSI log for launcher-free MSI invocation. Give the license RTF its own body size. Extend the existing disposable Windows qualification with the authored entry point and fixtures.

Deletion eligibility is based on data ownership. An elected local workspace can remove its private managed control directory only when the active profiles are contained in it. No parent library folder, original outside the managed area, or shared or remote backend is deleted. Exact local settings targets are separately selectable.
