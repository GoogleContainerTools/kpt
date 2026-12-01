---
title: "System Requirements"
weight: 1
description: >
  kpt system requirements
---

# kpt

Install the [kpt CLI]({{% relref "/documentation/3-installation/_index" %}}), using the following command:

```shell
kpt version
```

# Git

`kpt` requires that you have [Git](https://git-scm.com/book/en/v2/Getting-Started-Installing-Git) installed and
configured.

# Container runtime

`kpt` requires that you have at least one of the following runtimes installed and configured.

## Docker

Follow the [instructions](https://docs.docker.com/get-started/get-docker/) to install and configure Docker.

## Podman

Follow the [instructions](https://podman.io/getting-started/installation) to install and configure Podman.

If you want to set up a rootless container runtime, then [this](https://rootlesscontaine.rs/) may be a useful resource for you.

Environment variables can be used to control which container runtime to use. More details can be found in the reference
documents for [`kpt fn render`]({{% relref "/documentation/6-references/cli/fn/render" %}}) and [`kpt fn eval`]({{% relref "/documentation/6-references/cli/fn/eval" %}}).

# Kubernetes cluster

To deploy the examples, you need a Kubernetes cluster and a configured kubeconfig context.

For testing purposes, the [kind](https://kind.sigs.k8s.io/docs/user/quick-start/) tool is useful for running an ephemeral Kubernetes
cluster on your local host.
