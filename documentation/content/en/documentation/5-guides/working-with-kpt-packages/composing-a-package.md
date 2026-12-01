---
title: "Composing a package"
weight: 9
description: >
  Composing a package
---

A package can be _composed_ of subpackages (_HAS A_ relationship). _Package composition_ is when you change the package hierarchy by adding or removing subpackages.

There are two different ways to add a subpackage to a package on the local filesystem:

1. [Create a new package]({{% relref "/documentation/5-guides/working-with-kpt-packages/creating-a-package" %}}) in a subdirectory.
2. [Get an existing package]({{% relref "/documentation/5-guides/working-with-kpt-packages/getting-a-package" %}}) in a subdirectory.

Let us revisit the `wordpress` package and see how it was composed in the first place. Currently, it has the following package hierarchy:

```shell
kpt pkg tree wordpress/
Package "wordpress" (independent)
├── [Kptfile]  Kptfile wordpress
├── [service.yaml]  Service wordpress
├── deployment
│   ├── [deployment.yaml]  Deployment wordpress
│   └── [volume.yaml]  PersistentVolumeClaim wp-pv-claim
└── Package "mysql" (dependent)
    ├── [Kptfile]  Kptfile mysql
    ├── [deployment.yaml]  PersistentVolumeClaim mysql-pv-claim
    ├── [deployment.yaml]  Deployment wordpress-mysql
    └── [service.yaml]  Service wordpress-mysql
```

First, delete the `mysql` subpackage. Deleting a subpackage is done by deleting the subdirectory, as follows:

```shell
rm -r wordpress/mysql
```

You now need to add back the `mysql` subpackage, using either of the following two approaches:

- creating a package
- getting an existing package

These two approaches are described in the following sections.

### Creating a `mysql` subpackage

Initialize the package, using the following command:

```shell
kpt pkg init wordpress/mysql
# author resources in mysql
```

This creates the `wordpress/mysql` directory, if it does not already exist, and initializes it as a [dependent package]({{% relref "/documentation/5-guides/working-with-kpt-packages/getting-a-package" %}}).

### Getting an existing package

Remove the existing directory, using the following command:

```shell
rm -rf wordpress/mysql
```

Fetch the package, using the following command:

```shell
kpt pkg get https://github.com/kubernetes/website.git/content/en/examples/application/mysql@snapshot-initial-v1.20 wordpress/mysql
```

This creates an [independent package]({{% relref "/documentation/5-guides/working-with-kpt-packages/getting-a-package" %}}). If you wish to make this a dependent package, then delete the `upstream` and `upstreamLock` sections of the `Kptfile` in the `mysql` directory.
