---
title: "Installation"
description: "Install cmu from a release, with go install, or from source."
weight: 20
---

## Prebuilt binaries

Every [release](https://github.com/tamnd/cmu15445-cli/releases) carries archives for Linux, macOS,
and Windows on amd64 and arm64, plus deb, rpm, and apk packages for Linux.
Download, unpack, put `cmu` on your `PATH`, done. The `checksums.txt`
on each release is signed with keyless [cosign](https://docs.sigstore.dev/) if
you want to verify before running.

## With Go

```bash
go install github.com/tamnd/cmu15445-cli/cmd/cmu@latest
```

That puts `cmu` in `$(go env GOPATH)/bin`, which is `~/go/bin` unless
you moved it. Make sure that directory is on your `PATH`.

## From source

```bash
git clone https://github.com/tamnd/cmu15445-cli
cd cmu15445-cli
make build        # produces ./bin/cmu
./bin/cmu version
```

## Container image

```bash
docker run --rm ghcr.io/tamnd/cmu:latest --help
```

## Checking the install

```bash
cmu version
```

prints the version and exits.
