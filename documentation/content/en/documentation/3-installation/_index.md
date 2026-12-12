---
title: "Installation"
weight: 3
description: >
  kpt installation
---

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
