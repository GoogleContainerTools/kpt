---
title: "Exploring a package"
weight: 2
description: >
  Exploring a package
---

After having fetched a package to your local filesystem, it is generally a good idea to analyze the package, in order to understand how it is structured and how it can be customized to suit your needs. Given that a kpt package is simply an ordinary directory of human-readable YAML files, you can use your favorite file explorer, shell commands, or editor to explore the
package.

kpt also provides the `tree` command which is handy for quickly viewing the package hierarchy and the constituent packages, files, and resources:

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

See the [tree command reference]({{% relref "/documentation/6-references/cli/pkg/tree" %}}) for usage.

In addition, you can use a kpt function, such as `search-replace`, to run a query on the package. For example, to search for resources that have a field with the
`spec.selector.tier` path, use the following kpt function:

```shell
kpt fn eval wordpress -i search-replace:latest -- 'by-path=spec.selector.tier'
```
