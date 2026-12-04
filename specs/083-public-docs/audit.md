# S083 public website audit

Observed 2026-12-04 on the public v1.5.0 site at 390, 1024 and 1440 CSS pixels. Offline structure was checked in the retained release archive. The release already has signed-off package destinations and native anchor activation. The reference site shows grouped topics and visible current-section state.

| Journey | Observed behavior | Disposition |
| --- | --- | --- |
| [Landing downloads](https://insonic.io/#downloads) | Hero download jump and six version-pinned assets worked. Portable downloads and adjacent documentation links appeared at similar prominence. | Keep the hero and recommended links. Separate portable and advanced package alternatives and preserve the instructions as inline links. |
| [Windows install](https://insonic.io/docs/v1.5.0/windows-installation/) | The initial procedure sends readers to the general release page to locate a setup file. Warning subsections lack outline entries. | Add the exact released installer action and nested links beside the instructions. |
| [Getting started](https://insonic.io/docs/latest/#start-using-the-library) | The index links install, workspace setup, desktop, CLI and recovery. Task links are mixed into the documentation list. | Keep the existing start section and organize the surrounding sidebar by task. |
| [CLI everyday use](https://insonic.io/docs/v1.5.0/cli/#everyday-library-use) | The first example uses `--no-pipeline` and continues to transcript search. | Surface the installed version and help checks, and explain when the first imported recording is ready to search. |
| [References](https://insonic.io/docs/v1.5.0/references/contributing-md/) | The generated reference works but the sidebar shows a reference only when it is already open. | List available references for the selected documentation version. Keep existing changelog and schema links. |
| Long articles and offline help | Wide outline is sticky but contains only top-level headings and no active section. At 1024px it is above the article. The offline bundle has the same routes as files with local assets. | Retain the wide rail, add heading hierarchy and current location, and provide compact native disclosure at small widths. Preserve direct fragment navigation with and without scripts. |

The [brand toolchain guide](https://brand.shruggie.tech/docs/04-toolchain/) illustrates active section tracking. The [brand guidelines](https://brand.shruggie.tech/insonic/guidelines/brand-essentials/) illustrate grouped navigation. These guide interaction choices. The Insonic site retains its existing interface components and tokens.
