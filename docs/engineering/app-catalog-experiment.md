# Application manifest comparison fixture

This is a test-only [#42](https://github.com/baldbandit01/oikela/issues/42)
experiment under the [curated catalog decision](../decisions/adr-application-catalog.md).
It compares declarations for the reference Photos provider with a fictional
file-only Notes app. It changes no product runtime and establishes no
wire format, stable API, installer or supported second application.

The two machine-readable examples keep capability, provider, application
version and integration version separate. Names, license labels, sample sizes
and trust wording are illustrative; upstream notices and real custody require
their own verification. The examples declare a platform, required
permissions and storage purposes before any placement review. The Photos
example declares a database and distinguishes originals from regenerable
cache; the fictional example has no database. The values are illustrative,
not a capacity recommendation or proof that the listed Immich version and
database extensions work together. Both examples deliberately list only
`install` and `health`, without claiming those operations are implemented by
a general lifecycle runner. The real Photos path remains in the controller.

The [fixture tests](../../internal/catalogexperiment/contract_test.go) use a
strict, bounded decoder. Unknown fields, extra records, unsupported versions,
platforms, deployments, permissions and volume declarations fail. A pure
placement review refuses insufficient space and missing permissions before
any change. Tests compare the Photos sample at 31 and 32 GiB, reject an
overflowing total, and distinguish missing declarations from withheld grants.
This is a useful refusal shape, not an authorization or a
resource readback. It does not execute commands from the manifest.

Run `go test -count=1 ./internal/catalogexperiment` on current source.
The experiment cannot establish provenance, licensing, trust, actual storage
performance, database compatibility, protection consistency, interruption,
restore, export or removal. It does not test two integrations against an
unchanged production core binary. A later #42 slice must choose an
integration boundary, test real and contrasting implementations, and present
any externally relied-on format for a separate Class C decision. #61/#63
policies and #70 household qualification remain open.
