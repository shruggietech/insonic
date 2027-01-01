# S101 consistency review

FR-001 and FR-002 map to T002 and T003. FR-003 maps to T003.
FR-004 maps to T003 and T004. The compact check measures the rendered
name and workspace geometry, and the existing selection fixtures check
which library actually owns the view. A baseline that only exposes the
name in the DOM does not pass the visual criterion.

The work stays inside the desktop UI and the existing owned qualification
flows. S101 uses the existing host, workspace boundaries, timing and
package gates. There are no unresolved constitution or implementation
prerequisites.
