---
title: "Updating a package"
weight: 6
description: >
  Updating a package
---

An independent package records the exact commit where the local fork and the upstream package diverged. This enables kpt to fetch any update to the upstream package and merge it with the local changes.

### Committing your local changes

Before you update the package, you must commit your local changes.

First, use the following command to see the changes you have made to the fork of the upstream package:

```shell
git diff
```

If you are happy with the changes, then commit them, using the following command:

```shell
git add .; git commit -m "My changes"
```

### Updating the package

You can, for example, update to the `main` version of the `wordpress` package, using the following command:

```shell
kpt pkg update wordpress@main
```

This is a porcelain for manually updating the `upstream` section in the `Kptfile`, as follows:

```yaml
upstream:
  type: git
  git:
    repo: https://github.com/kptdev/kpt
    directory: /package-examples/wordpress
    # Change this from v1.0.0-beta.61 to main
    ref: main
  updateStrategy: resource-merge
```

and then running the following command:

```shell
kpt pkg update wordpress
```

The `update` command updates the local `wordpress` package and the dependent `mysql` package to the upstream version `main` by doing a three-way merge between the following:

1. the original upstream commit
2. the new upstream commit
3. the local (edited) package

Several different strategies are available for handling the merge. By default, the `resource-merge` strategy is used. This performs a structural comparison of the resource using the OpenAPI schema.

See the [update command reference]({{% relref "/documentation/6-references/cli/pkg/update" %}}) for usage.

### Committing the updated resources

Once you have successfully updated the package, commit the changes, using the following command:

```shell
git add .; git commit -m "Updated wordpress to main"
