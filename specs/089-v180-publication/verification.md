# S089 verification

## Release preparation

The maintained version preparation advanced the application, native package
metadata, documentation and schemas to v1.8.0. The v1.7.0 and older
documentation and schema trees retain their published bytes.

The repository and schema checks, 227 maintainer tests, 119 desktop frontend
tests, and 24 site tests passed. Both static and offline documentation exports
validated 439 pages. The affected Go packages and release, Pages, native
qualification and Windows resource tests passed.

The Windows desktop loaded complete offline help in its executable. The
preparation build measured 134,951,219 bytes before UTF-8 resource injection,
above the previous 128 MiB input limit. A 144 MiB limit applies to the desktop
build and the corresponding qualification path. Other callers retain the
existing bound. The local desktop and CLI resource readbacks passed.

## Disposable Windows predecessor

The verified v1.7.0 CLI opened a local SQLite copy at catalog schema 15. It
read the accepted answer with two current citations, listed the original
occurrences of both recordings, and exported the selected originals with
matching digests and lengths. The sample's real audio, transcripts, and
detailed receipts remain in the private local fixture.

The v1.8.0 local runtime opened that same workspace at schema 15. It read
and exported the unchanged accepted v1.7.0 answer with both citations
still current, listed the same five occurrences, and exported both
originals with equal lengths and SHA-256 digests.

The Go regression reads a retained v1.7.0 answer package with the original
literal quote and source reference. It rejects a mixed-version answer and
an altered quote, and confirms that new requests use the current version.

## Pages projection

A clean preparation build produced 141,918,050 bytes of public files. The
existing Pages projection kept the historical routes, projected 317
compatibility paths and matched 373 previous schema digests. Its
166,416,504 bytes fit the established 160 MiB staging limit.
