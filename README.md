# iget

[中文文档](./README.zh-CN.md)

`iget` stands for `image get`.

`iget` is a command-line tool for downloading Docker Hub image blobs concurrently, rebuilding them as a local OCI image layout, exporting a Docker-compatible `tar.gz`, and verifying that the downloaded content matches the remote image metadata.

The CLI is built with `cobra`. It keeps the simple `iget <image>` workflow while also supporting explicit subcommands, which makes it easier to extend later with commands such as `verify`, `save`, or `login`.

`iget` also reads default settings from `~/.iget/iget.config.json`. You can edit that file directly or manage it through `iget config`.

The current version is mainly useful for:

- learning how Docker image pulling works
- downloading and verifying public image manifests, configs, and layers

## Quick Start

Install:

Prerequisite: Go `1.25.0+` is required for source builds and `go install`.

1. Build from source:

```bash
git clone https://github.com/photowey/iget.git
cd iget
make build
```

2. Install with `go install`:

```bash
go install github.com/photowey/iget@latest
```

3. Download a prebuilt binary from the [Releases](https://github.com/photowey/iget/releases) page, extract the archive for your OS/architecture, and place the `iget` executable in your `PATH`.

Build from the current checkout:

```bash
go build
```

Run:

```bash
iget [flags] <image>
iget pull [flags] <image>
iget config
iget config set pull.platform=linux/arm64
```

Examples:

```bash
iget busybox:1.36
iget pull busybox:1.36
iget config
iget config set pull.concurrency=8
iget library/busybox:1.36
iget hello-world.latest
iget --platform linux/arm64 docker.io/library/alpine:3.20
iget --output path/to/images/busybox library/busybox:latest
```

## Development

Common local commands:

```bash
make help
make fmt
make lint
make test
make check
make build
```

Notes:

- `make check` runs the local quality gate
- `make lint` uses `golangci-lint`
- `make build` builds the local binary with version metadata injection support

## Configuration

Default config file path:

```text
~/.iget/iget.config.json
```

If the file does not exist, `iget config` prints the default values, and `iget config set ...` creates the file automatically.

Default config example:

```json
{
  "schemaVersion": 1,
  "network": {
    "proxy": ""
  },
  "pull": {
    "platform": "linux/amd64",
    "concurrency": 8,
    "timeout": "30m",
    "output": ""
  }
}
```

The generated `pull.concurrency` value depends on the machine.
If the config file does not specify it, `iget` uses `max(runtime.NumCPU(), 8)`.
The JSON snippet above shows `8` only as an example.

Show the current config:

```bash
iget config
```

Update config values:

```bash
iget config set pull.platform=linux/arm64
iget config set pull.concurrency=8
iget config set pull.timeout=30m
iget config set pull.output=/path/to/images/iget
iget config set network.proxy=http://127.0.0.1:7890
```

Supported config keys:

- `network.proxy`
- `pull.platform`
- `pull.concurrency`
- `pull.timeout`
- `pull.output`

Timeout notes:

- `pull.timeout` controls both the overall pull deadline and the HTTP request timeout used for blob downloads
- set `pull.timeout=0` to disable the timeout entirely

Proxy notes:

- `network.proxy` expects a full proxy URL, for example `http://127.0.0.1:7890`
- when set, `iget` sends Docker Hub requests through that proxy
- when empty, `iget` keeps the default Go HTTP client behavior

## Supported Image Reference Formats

The following reference formats are currently supported:

- `image:tag`
- `vendor/image:tag`
- `vendor/image.tag`
- `docker.io/vendor/image:tag`

Notes:

- `busybox:1.36` is normalized to `library/busybox:1.36`
- `hello-world.latest` is normalized to `library/hello-world:latest`
- if the tag itself contains multiple dots, prefer the standard `image:tag` form
- digest references such as `image@sha256:...` are not supported yet

## Core Capabilities

- pull public images from Docker Hub by default
- resolve multi-architecture manifest lists
- select a target platform via `--platform`
- download config and layer blobs concurrently
- print clear pull progress, including total layers and per-blob completion
- show per-layer progress bars in interactive terminals through a Bubble Tea TUI
- write the result as a standard OCI image layout
- export a Docker-compatible `tar.gz` that can be loaded with `docker load -i`
- verify blob `sha256` digests and sizes
- verify the final manifest digest against the remote registry value

## Command Flags

These flags apply to both `iget <image>` and `iget pull <image>`.

If a flag is not passed explicitly on the command line, `iget` falls back to the value from the config file.

- `--platform`
  Target platform in `os/arch` or `os/arch/variant` format. Default: `linux/amd64`
- `--concurrency`
  Maximum number of concurrent blob downloads. Default: `max(runtime.NumCPU(), 8)` when not set in config
- `--output`
  Output directory. Default: `dist/<repo>_<tag>_<platform>`; official Docker Hub images drop the `library/` prefix in generated names, for example `busybox_1_36_linux_amd64`
- `--timeout`
  Overall pull timeout and blob download HTTP timeout. Default: `30m`; use `0` to disable timeout

## Version

`iget` embeds build metadata through the internal version module.

You can inspect the CLI version with:

```bash
iget --version
```

Release and CI builds inject:

- `VERSION`
- `COMMIT`
- `BUILD_TIME`

The runtime helpers live in [internal/version](./internal/version).

## Workflow

When you run `iget`, it currently works in this order:

1. Parse the image reference into repository and tag.
2. Request an anonymous pull token from Docker Hub.
3. Fetch the manifest or manifest list.
4. If the image is multi-arch, select the target manifest by `--platform`.
5. Download the config blob and all layer blobs concurrently.
6. Write manifest, config, and layers into a local OCI layout.
7. Verify local blob digests against the remote descriptors.

## Output

The current pull output now includes two artifacts:

- an OCI image layout directory
- a Docker-compatible `tar.gz` archive for `docker load -i`

Example directory layout:

```text
dist/
  busybox_latest_linux_amd64-image.tar.gz
  busybox_latest_linux_amd64/
    blobs/
      sha256/
        <manifest>
        <config>
        <layer-1>
        <layer-2>
    index.json
    oci-layout
    metadata.json
```

Important files:

- `busybox_latest_linux_amd64-image.tar.gz`
  Docker-compatible archive that can be loaded with `docker load -i`
- `blobs/sha256/*`
  Raw manifest, config, and layer content
- `index.json`
  OCI entry index pointing to the selected manifest
- `oci-layout`
  OCI image layout version metadata
- `metadata.json`
  Pull summary, source, platform, digests, blob list, and verification result

## Verification

The current version performs four layers of verification:

1. Blob verification
   After each config or layer blob is downloaded, `iget` verifies both the local file size and `sha256` digest against the manifest descriptor.
2. Manifest verification
   After the manifest is written locally, `iget` verifies the local manifest digest against Docker Hub's `Docker-Content-Digest` header or the selected manifest descriptor digest.
3. Archive verification
   After exporting the Docker-compatible `tar.gz`, `iget` verifies the repo tag, config path, layer paths, and file digests inside the archive.
4. Archive file digest
   `iget` computes the exported archive file's `sha256` digest and records it in `metadata.json` and the pull summary.

## Current Limitations

- only anonymous pulls for public Docker Hub images are supported
- private registry authentication is not supported yet
- digest-based references are not supported yet
- the pull process still builds an OCI image layout as the intermediate source of truth
- this rebuilds image content from the manifest; it does not perform runtime-style rootfs layer merging

## Good Next Steps

- add username/password or access token authentication
- support `image@sha256:...`
- add progress display, retries, and resumable downloads
- add more complete integration tests

## CI And Release

The repository includes GitHub Actions workflows for both verification and release automation:

- `.github/workflows/ci.yml`
  Runs quality checks, lint, and a build matrix on pushes and pull requests
- `.github/workflows/release.yml`
  Runs on `v*` tags, builds release artifacts, generates checksums, and publishes a GitHub Release
