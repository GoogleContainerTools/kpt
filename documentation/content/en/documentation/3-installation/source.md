---
title: "Source"
weight: 3
description: >
  kpt source installation
---

Install by compiling the source code. This requires having Go version 1.26+:

```shell
go install -v github.com/kptdev/kpt/cli@main
```

# Post-installation notes and troubleshooting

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
