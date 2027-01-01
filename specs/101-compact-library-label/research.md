# S101 layout and qualification decisions

The release audit measured 141 CSS pixels for the label at 720 × 600
and 200% text. The existing prefix occupied about 147 pixels. The issue
is layout clipping, and selection state already remains scoped to the
accepted library. The fix reflows the label rather than relying on a
tooltip. The browser and native package checks share a geometry
observer, and native qualification supplies real workspace switching
and the packaged renderer. [Audit finding](https://github.com/shruggietech/insonic/issues/317)
