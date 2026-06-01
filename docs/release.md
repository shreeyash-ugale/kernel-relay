# Release process

Tag a release as `vMAJOR.MINOR.PATCH`. The release workflow builds the Linux amd64 artifact, produces checksums, creates an SPDX SBOM, signs checksums with Sigstore keyless signing, and publishes all artifacts to GitHub Releases.
