---
title: "KRM Function Developer Guide"
weight: 6
description: >
  KRM Function Developer Guide
---

This guide walks through writing KRM functions with the
[Go SDK](https://github.com/kptdev/krm-functions-sdk). Start with the tutorial,
then dig into the topic guides as needed.

- [Tutorial]({{% relref "/documentation/5-guides/krm-function-developer-guide/tutorial" %}}) — build a working
  function end to end, with embedded documentation, golden tests, and support for
  `--help`, `--doc`, and standalone file mode.
- [Interfaces]({{% relref "/documentation/5-guides/krm-function-developer-guide/interfaces" %}}) — choose between
  `fn.Runner` (transformers, validators) and `fn.ResourceListProcessor`
  (generators, complex functions).
- [Effective KRM functions]({{% relref "/documentation/5-guides/krm-function-developer-guide/effective-krm-functions" %}}) — patterns
  for selecting, reading, and updating resources.
- [Testing]({{% relref "/documentation/5-guides/krm-function-developer-guide/testing" %}}) — golden test patterns
  and unit testing in depth.
- [Containerizing]({{% relref "/documentation/5-guides/krm-function-developer-guide/containerizing" %}}) — package
  your function as a container image.

For a complete working example, see
[`go/get-started/`](https://github.com/kptdev/krm-functions-sdk/tree/main/go/get-started).