---
title: "Rendering a package"
weight: 5
description: >
  Rendering a package
---

Regardless of how you have edited the package, you need to _render_ it. Use the following command to render the package:

```shell
kpt fn render wordpress
```

See the [render command reference]({{% relref "/documentation/6-references/cli/fn/render" %}}) for command usage.

`render` is a critical step in the package lifecycle. At a high level, it performs the following steps:

1. It enforces the package preconditions. For example, it validates the `Kptfile`.
2. It executes the functions declared in the package hierarchy in a depth-first order. By default, the packages are modified in-place.
3. It guarantees the package postconditions. For example, it enforces consistent formatting of resources, even though a function (developed by different people using different toolchains) may have modified the formatting in some way.
4. It records the render execution status in the root `Kptfile` as a `Rendered` condition, under `status.conditions`. If the render execution was a success, then the condition has `status: "True"` and `reason: RenderSuccess`. If the render execution was unsuccessful, then the condition has `status: "False"` and `reason: RenderFailed`, and includes the error details in the `message` field.

Note that status conditions are only written for in-place renders (this is the default behavior). When using out-of-place output modes, such as `kpt fn render -o stdout` or `kpt fn render -o <dir>`,
no status condition is indicated because the package is not being updated on disk.

[Working with Functions]({{% relref "/documentation/5-guides/working-with-functions/_index" %}}) discusses in detail the different ways of running the functions.
