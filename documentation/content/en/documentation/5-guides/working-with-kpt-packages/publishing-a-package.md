---
title: "Publishing a package"
weight: 10
description: >
  Publishing a package
---

A kpt package is published as a Git subdirectory containing the KRM resources. Publishing a package simply requires a normal Git push. This also means that any existing Git directory of the KRM resources is a valid kpt package.

As an example, republish the local `wordpress` package to your own repository.

Start by initializing the `wordpress` directory as a Git repository, if you have not already done so:

```shell
cd wordpress; git init; git add .; git commit -m "My wordpress package"
```

Tag the commit:

```shell
git tag v0.1
```

Push the commit, which requires you to have access to the repository:

```shell
git push origin v0.1
```

You can then fetch the published package:

```shell
kpt pkg get <MY_REPO_URL>/@v0.1
```

### Monorepo versioning

You may have a Git repository containing multiple packages. kpt provides a tagging convention to enable packages to be independently versioned.

For example, let us assume the `wordpress` directory is not at the root of the repository, but is instead in the `packages/wordpress` directory.

Tag the commit, using the following command:

```shell
git tag packages/wordpress/v0.1
```

Push the commit, using the following command:

```shell
git push origin packages/wordpress/v0.1
```

You can then fetch the published package:

```shell
kpt pkg get <MY_REPO_URL>/packages/wordpress@v0.1
```

[tagging]: https://git-scm.com/book/en/v2/Git-Basics-Tagging
