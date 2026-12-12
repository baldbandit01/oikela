# Early Go controller and installer qualification

The Go control-plane decision preserved the Python provisioning tools for
rehearsal and behavior comparison. The first same-topology comparison used
read-only observation before reviewed provider mutation. See the
[controller bootstrap](controller-bootstrap.md) and
[fresh-image decision](decisions/adr-fresh-image-infrastructure-provisioning.md).

| Stage | Observed result | Limit |
|---|---|---|
| Local plan parity | Compared rendered VM request, provider readback and scoped allocation checks to the earlier fixture. | Offline plan evidence. |
| Native create-stopped | Created one disposable diskless VM, verified it stopped and read back its reviewed configuration. | Disk attachment, boot and LXC were separate. |
| First end-to-end controller validation | Verified a reviewed Debian image, scoped create, boot and read-only provider inspection over pinned SSH. Temporary access was revoked. | Evidence for one profile and narrowly scoped enrollment. |
| v0.2.0 installer | Packaged a static Linux AMD64 executable and launcher, verified archive and executable digests, and recorded installer recovery stages. | Later releases refined network discovery, console key capture, readiness and browser handoff. |

For a repeat, use current [installer guidance](install-controller.md), the
[portable fixtures](controller-enrollment-lab.md#repeatable-local-qualification),
a designated disposable site and a verified recovery path. Bind image digest,
allocation, account and actual requested operation to the approval. Verify
stopped readback before a separate reviewed start when applicable. Preserve
cleanup and revocation evidence. The earlier site-specific records remain
historical evidence.
