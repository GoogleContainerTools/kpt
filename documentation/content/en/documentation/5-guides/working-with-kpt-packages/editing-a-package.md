---
title: "Editing a package"
weight: 4
description: >
  Editing a package
---

kpt does not maintain any state on your local machine outside the directory from where you fetched the package. Making changes to the package is achieved by manipulating the local filesystem. At the lowest level, _editing_ a package is simply a process that does one of the following:

- It changes the resources within the package. Examples are as follows:
  - Authoring a new Deployment resource.
  - Customizing an existing Deployment resource.
  - Modifying the `Kptfile`.
- It changes the package hierarchy, also called _package composition_. Examples are as follows:
  - Adding a subpackage.
  - Creating a new dependent subpackage.

Editing a package ultimately results in a Git commit that fully specifies the package. Depending on your use case, this process can be manual or automated.

We will cover package composition later in this chapter. For now, let us focus on editing the resources _within_ a package.

### Initializing the local repository

Before you make any changes to the package, first initialize and commit the pristine package, using the following command:

```shell
git init; git add .; git commit -m "Pristine wordpress package"
```

### Manual edits

As mentioned earlier, you can manually edit or author the KRM resources, using your favorite editor. Since every KRM resource has a known schema, you can take advantage of the tooling that assists in authoring and validating the resource configuration. For example, [Cloud Code](https://cloud.google.com/code) extensions for VS Code and IntelliJ provide IDE features such as auto-completion, inline documentation, linting, and snippets.

If, for example, you have VS Code installed, try modifying the resources in the `wordpress` package, as follows:

```shell
code wordpress
```

### Automation

It is often necessary to automate repetitive or complex operations. Having standardized on KRM for all resources in a package allows you to easily develop automation in different toolchains and languages, as well as at levels of abstraction.

For example, setting a label on all the resources in the `wordpress` package can be done using the following function:

```shell
kpt fn eval wordpress -i set-labels:latest -- env=dev
```

[Working with Functions]({{% relref "/documentation/5-guides/working-with-functions/_index" %}}) discusses in detail the different ways of running the functions.
