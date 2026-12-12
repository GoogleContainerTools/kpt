---
title: "Homebrew"
weight: 1
description: >
  kpt Homebrew installation
---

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