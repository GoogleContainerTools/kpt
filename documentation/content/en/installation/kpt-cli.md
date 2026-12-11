# Installation

Users can get kpt CLI in a variety of ways:

## Binaries

Download pre-compiled binaries:

{{< tabpane text=true >}}
{{% tab header="Linux amd64" %}}
```shell
curl -LO https://github.com/kptdev/kpt/releases/download/cli/v{{< kpt_version >}}/kpt_linux_amd64-{{< kpt_version >}}.tar.gz
```
{{% /tab %}}
{{% tab header="Linux arm64" %}}
```shell
curl -LO https://github.com/kptdev/kpt/releases/download/cli/v{{< kpt_version >}}/kpt_linux_arm64-{{< kpt_version >}}.tar.gz
```
{{% /tab %}}
{{% tab header="macOS amd64" %}}
```shell
curl -LO https://github.com/kptdev/kpt/releases/download/cli/v{{< kpt_version >}}/kpt_darwin_amd64-{{< kpt_version >}}.tar.gz
```
{{% /tab %}}
{{% tab header="macOS arm64" %}}
```shell
curl -LO https://github.com/kptdev/kpt/releases/download/cli/v{{< kpt_version >}}/kpt_darwin_arm64-{{< kpt_version >}}.tar.gz
```
{{% /tab %}}
{{< /tabpane >}}

Optionally verify the [SLSA3 signatures](https://slsa.dev/) generated using the OpenSSF's
[slsa-framework/slsa-github-generator](https://github.com/slsa-framework/slsa-github-generator) during the release
process. To verify a release archive:

1. Install the verification tool from [slsa-framework/slsa-verifier#installation](https://github.com/slsa-framework/slsa-verifier#installation).
2. Download the signature file:

```shell
curl -LO https://github.com/kptdev/kpt/releases/download/cli/v{{< kpt_version >}}/multiple.intoto.jsonl
```
3. Run the verifier:

{{< tabpane text=true >}}
{{% tab header="Linux amd64" %}}
```shell
slsa-verifier verify-artifact \
  --provenance-path multiple.intoto.jsonl \
  --source-uri github.com/kptdev/kpt \
  --source-versioned-tag cli/v{{< kpt_version >}} \
  kpt_linux_amd64-{{< kpt_version >}}.tar.gz
```
{{% /tab %}}
{{% tab header="Linux arm64" %}}
```shell
slsa-verifier verify-artifact \
  --provenance-path multiple.intoto.jsonl \
  --source-uri github.com/kptdev/kpt \
  --source-versioned-tag cli/v{{< kpt_version >}} \
  kpt_linux_arm64-{{< kpt_version >}}.tar.gz
```
{{% /tab %}}
{{% tab header="macOS amd64" %}}
```shell
slsa-verifier verify-artifact \
  --provenance-path multiple.intoto.jsonl \
  --source-uri github.com/kptdev/kpt \
  --source-versioned-tag cli/v{{< kpt_version >}} \
  kpt_darwin_amd64-{{< kpt_version >}}.tar.gz
```
{{% /tab %}}
{{% tab header="macOS arm64" %}}
```shell
slsa-verifier verify-artifact \
  --provenance-path multiple.intoto.jsonl \
  --source-uri github.com/kptdev/kpt \
  --source-versioned-tag cli/v{{< kpt_version >}} \
  kpt_darwin_arm64-{{< kpt_version >}}.tar.gz
```
{{% /tab %}}
{{< /tabpane >}}

After downloading (and optionally verifying), extract the archive:

{{< tabpane text=true >}}
{{% tab header="Linux amd64" %}}
```shell
tar -xzf kpt_linux_amd64-{{< kpt_version >}}.tar.gz
```
{{% /tab %}}
{{% tab header="Linux arm64" %}}
```shell
tar -xzf kpt_linux_arm64-{{< kpt_version >}}.tar.gz
```
{{% /tab %}}
{{% tab header="macOS amd64" %}}
```shell
tar -xzf kpt_darwin_amd64-{{< kpt_version >}}.tar.gz
```
{{% /tab %}}
{{% tab header="macOS arm64" %}}
```shell
tar -xzf kpt_darwin_arm64-{{< kpt_version >}}.tar.gz
```
{{% /tab %}}
{{< /tabpane >}}

On MacOS the first time, it may be necessary to open the program from the finder with _ctrl-click open_.

Verify the version:

```shell
kpt version
```

## (Optional) enable shell auto-completion

kpt provides auto-completion support for several of the common shells.
To see the options for enabling shell auto-completion:

```shell
kpt completion -h
```

### Prerequisites

Previous installations of kpt completion may have added the following line to the shell's config file
(e.g. `.bashrc`, `.zshrc`, etc.):

```shell
complete -C <KPT_PATH> kpt
```

This line needs to be removed for kpt's completion implementation to function
properly.

### Enable kpt auto-completion

The kpt completion script for a shell can be generated with the commands `kpt completion bash`, `kpt completion zsh`,
etc.
For instructions on how to enable the script for the given shell, see the help page with the commands
`kpt completion bash -h`, `kpt completion zsh -h`, etc.

## Homebrew

kpt is available in [homebrew-core](https://github.com/Homebrew/homebrew-core/blob/HEAD/Formula/k/kpt.rb),
so you can install the latest release with Homebrew directly:

```shell
brew install kpt
```

```shell
kpt version
```

The version of kpt installed using `brew` is a tagged release. To build and
install the current `main` branch instead, use the `--HEAD` flag:

```shell
brew install --HEAD kpt
```

## Docker

The `kpt` container image (`ghcr.io/kptdev/kpt`) is deprecated and is no longer published for releases after v1.0.1.
Image tags up to and including v1.0.1 remain available but will not receive further updates.
Install `kpt` using one of the methods above instead.

For existing workflows that use the container image, bind-mount your current
directory and set the container working directory to the mount point. For
example, run the following from a shell on Linux or macOS:

```shell
docker run --rm --mount "type=bind,source=$(pwd),target=/work" \
  --workdir /work ghcr.io/kptdev/kpt:v1.0.1 \
  pkg get https://github.com/kptdev/kpt/package-examples/nginx@v1.0.0-beta.61
```

The fetched `nginx` directory appears in your current directory on the host.
On Linux, add `--user "$(id -u):$(id -g)"` before the image name to write files
with your host user and group IDs.

The `kpt-gcloud` images are also deprecated.

## Source

Install by compiling the source code. This requires having Go version 1.26+:

```shell
go install -v github.com/kptdev/kpt/cli@main
```

### Post-installation notes and troubleshooting

When installing with `go install`, the `kpt` binary is written to `$(go env GOPATH)/bin` by default. If `GOBIN` is set, Go installs binaries to that directory instead.

If that directory is not on your `PATH`, `kpt version` may return “command not found” even though the binary was installed successfully.

Verify where Go installed the binary, and confirm whether it is on your `PATH`:

```shell
go env GOPATH
ls "$(go env GOPATH)/bin"
echo "$PATH" | tr ':' '\n' | grep "$(go env GOPATH)/bin"
```

On Windows PowerShell:

```shell
go env GOPATH
Get-ChildItem "$(go env GOPATH)\bin" | Select-Object Name
$Env:Path -split ';' | Select-String -SimpleMatch "$(go env GOPATH)\bin"
```

If needed, add `$(go env GOPATH)/bin` to your `PATH` (adjust the shell profile file for your environment):

```shell
export PATH="$PATH:$(go env GOPATH)/bin"
```

On Windows PowerShell, you can update your user-level `PATH` for future sessions:

```shell
$gopath = (go env GOPATH)
[Environment]::SetEnvironmentVariable('Path', $Env:Path + ';' + "$gopath\bin", 'User')
```

Also note that `go install` may produce little or no output, and may complete very quickly, if Go reuses cached build artifacts.

If you suspect a stale module cache is affecting the build (for example, unexpected build results or missing updates), `go clean -modcache` can be a useful diagnostic step. This clears the module download cache and forces Go to re-fetch modules on the next build; it is not required for routine installs.

When installed with `go install`, `kpt version` reports the installed module version from Go build metadata. For pseudo-version installs, it also derives the git commit hash from the pseudo-version:

```shell
kpt version
```

[ghcr.io/kptdev/kpt]: https://github.com/kptdev/kpt/pkgs/container/kpt
[cloud-sdk]: https://github.com/GoogleCloudPlatform/cloud-sdk-docker
[bash-completion]: https://github.com/scop/bash-completion#installation
