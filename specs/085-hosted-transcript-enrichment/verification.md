# S085 qualification

## Local Windows source probe

The normal CLI imported a generated recording and accepted transcript into a disposable SQLite workspace. Its loopback Responses fixture observed three whole target groups starting at cue ordinals `0`, `64`, and `128`. The two-call election was rejected before transmission. A four-call job started the first two groups, accepted the first and was cancelled while the second was outstanding. Its same-ID retry sent ordinals `64` and `128`. The fixture observed `0, 64, 64, 128` across both attempts. The current findings remained visible through cancellation. Final acceptance wrote two findings, including one from a group with unreported usage. Two groups reported a total of 104 input and eight output tokens.

The CLI timeline returned current document authority and exact source spans for both findings. The first began at 0 seconds and the second at 0.128 seconds. The playback descriptor resolved those spans to bytes matching the current media digest. This used a freshly compiled Windows CLI with pinned native companions. The installed-package CI lane exercises the maintained fixture independently.

The runtime test also supplied a context-only citation during retry. Validation failed, the previously accepted chunk survived and the owner-imported finding was preserved when a later valid retry committed. The version compatibility test verified that a v1.5.0 window plan resumes only when the reconstructed identity has the same digest.

SQLite tests passed the v13-to-v14 migration and exercised work recovery from a portable snapshot. The equivalent checkpoint integration passed against a disposable PostgreSQL 18.3 server. Both exercised the request cap, source replacement and retention of owner-imported findings. The full Go suite, npm checks and desktop frontend tests passed in the Windows fixture environment.

The exact v1.6.0 candidate documentation packages passed local web and offline validation. Pages staging included all 2,211 historical paths and kept all 309 historical schema files byte-identical to the retained release evidence.

## Installed-package CI

The [first CI run](https://github.com/shruggietech/insonic/actions/runs/47451074287) exposed a generated contextual-help example that combined the default extractor with hosted-only credential fields. The versioned input schema now supplies an explicit built-in example. Installed-package qualification executes that generated example after supplying the observed recording identity. Final CI and review disposition are tracked on [PR #286](https://github.com/shruggietech/insonic/pull/286).

## Catalog recovery

The SQLite tests passed a schema 13 to 14 upgrade and restored a snapshot captured after one accepted group and one outstanding request. The restored work preserved both reservations. Tests rejected changed transcript and extraction revisions, refused more requests when the remaining budget could no longer finish the job, and verified that publication retires staging exactly once. The same checkpoint and recovery test passed on a disposable local PostgreSQL 18.3 cluster.

## Boundaries

The provider fixture tests request and response compatibility, workload accounting and citation handling. It makes no claim about extraction quality or latency against a live OpenAI model. No live S4 archive or backup was used. The branch prepares v1.6.0 contracts and documentation for later publication.
