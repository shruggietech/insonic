# S083 implementation plan

## Approach

Keep the existing static Next.js export, Brand AppFrame and local browser runtime. The published content snapshots and generated schema remain unchanged. The presentation groups each version's declared topics, includes its own generated references, and uses the existing route helpers. Unclassified future topics remain reachable.

Build the outline from the Markdown renderer's existing identifiers. Use headings at levels two and three, retaining orphan subsections as valid top-level outline entries. Keep hash links native. The local runtime reflects the current section while keeping scrolled state separate from URL history. Use the same media query boundary in the stylesheet and disclosure logic.

Use version-scoped package metadata for download actions. Put a setup link near the Windows procedure only when that release has a setup file. Keep installed-version/help and the transcript prerequisite discoverable in the current CLI presentation. Use the existing landing and documentation index as entry points. Do not migrate the site to another framework or reproduce the reference site's styling.

## Verification

Run repository checks, site unit tests, site build, and maintained browser checks on candidate and elected release output. Sample current, historical and `file:` routes. Cover keyboard and direct fragments, dynamic current heading, 390/1024/1440px layouts, exact responsive threshold, scoped download links and no candidate release URLs. Use local fixtures and the prior verified published URLs. Review requires two authorized rounds and terminal green CI before handoff.
