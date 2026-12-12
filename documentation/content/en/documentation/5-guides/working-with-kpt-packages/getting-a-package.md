---
title: "Getting a package"
weight: 1
description: >
  Getting a package
---

Packaging in kpt is based on Git forking. The producer publishes a package
by committing it to a Git repository. The consumer forks the package in order to use it.

Let us revisit the WordPress example:

```shell
kpt pkg get https://github.com/kptdev/kpt.git/package-examples/wordpress@v1.0.0-beta.61
```

A package in a Git repository can be fetched by specifying a branch, tag, or commit SHA. In the above example, the tag `v1.0.0-beta.61` is specified.

See the [get command reference]({{% relref "/documentation/6-references/cli/pkg/get" %}}) for usage.

The `Kptfile` contains the metadata about the origin of the forked package. Have a look at the content of the `Kptfile` on
your local filesystem:

```yaml
# wordpress/Kptfile
apiVersion: kpt.dev/v1
kind: Kptfile
metadata:
  name: wordpress
upstream:
  type: git
  git:
    repo: https://github.com/kptdev/kpt
    directory: /package-examples/wordpress
    ref: v1.0.0-beta.61
  updateStrategy: resource-merge
upstreamLock:
  type: git
  git:
    repo: https://github.com/kptdev/kpt
    directory: /package-examples/wordpress
    ref: package-examples/wordpress/v1.0.0-beta.61
    commit: b9ea0bca019dafa9f9f91fd428385597c708518c
info:
  emails:
    - road-runner@theacmecorporation.com
    - wily.e.coyote@theacmecorporation.com
  description: This is an example wordpress package with mysql subpackage.
pipeline:
  mutators:
    - image: ghcr.io/kptdev/krm-functions-catalog/set-labels:latest
      configMap:
        app: wordpress
  validators:
    - image: ghcr.io/kptdev/krm-functions-catalog/kubeconform:latest
status:
  conditions:
    - type: Rendered
      status: "True"
      reason: RenderSuccess
```

The `Kptfile` contains several sections to keep track of the package and its state, these are the `upstream` ,  `upstreamLock` and the `status` sections and are defined below as follows:

1. The `upstream` section contains the user-specified Git reference to the upstream package. This contains three pieces
   of information:
   - `repo`: This is the Git repository where the package can be found.
   - `directory`: This is the directory within the Git repository where this package can be found.
   - `ref`: This is the Git reference for the package. This can be a branch, tag, or a commit SHA.
2. The `upstreamLock` section records the upstream Git reference (the exact Git SHA) that was
   fetched by kpt. This section is managed by kpt and should not be changed manually.
3. The `status` section records the operational state of the package. This is managed by kpt and tracks the execution
   status of operations such as `render`. The `status.conditions` field contains a list of condition objects, similarly to the way in which Kubernetes tracks the conditions on the resources. For example, after running `kpt fn render`, a `Rendered` condition is automatically recorded to indicate whether the last render succeeded or failed.

Let us now look at the `Kptfile` for the `mysql` subpackage:

```yaml
# wordpress/mysql/Kptfile
apiVersion: kpt.dev/v1
kind: Kptfile
metadata:
  name: mysql
info:
  emails:
    - wily.e.coyote@theacmecorporation.com
  description: This is an example mysql package.
pipeline:
  mutators:
    - image: ghcr.io/kptdev/krm-functions-catalog/set-labels:latest
      configMap:
        tier: mysql
```

This `Kptfile` does not have the `upstream` and `upstreamLock` sections. This is because there are two different package types in kpt: the **independent package** and the **dependent package**:

- **Independent package:** This is a package in which the `Kptfile` has `upstream` defined.
- **Dependent package:** This is a package in which the `Kptfile` does not have `upstream` defined.

In this case, the `mysql` subpackage is a _dependent package_. The upstream package for `mysql` is automatically
inferred from the parent package. Think of the `Kptfile` in the `mysql` package as implicitly inheriting the `upstream` section
of its parent, with the only difference being that the `upstream.directory` in the subpackage instead points to `/package-examples/wordpress/mysql`.

### Fetching from private HTTPS repositories

kpt uses the Git executable to fetch packages, so it can use the same
[credential helpers](https://git-scm.com/docs/gitcredentials) as Git. Configure
a helper for the user account that runs kpt before fetching a private package.
A user-level Git configuration makes the helper available to the repositories
in kpt's cache as well as your working directory.

kpt disables terminal credential prompts by setting `GIT_TERMINAL_PROMPT=0`.
A configured helper can still supply credentials, but kpt cannot ask you to
enter a username or token in the terminal. For GitHub, GitLab, or Bitbucket,
use a helper that supports your host, such as
[Git Credential Manager](https://github.com/git-ecosystem/git-credential-manager).

For GitHub, another option is to configure the
[GitHub CLI as Git's credential helper](https://cli.github.com/manual/gh_auth_setup-git).
With the GitHub CLI installed, authenticate and configure Git:

```shell
gh auth login --hostname github.com --git-protocol https
gh auth setup-git --hostname github.com
```

Replace *OWNER* and *PRIVATE_REPO* with your repository's owner and name. Verify
that Git can access it without terminal prompts:

```shell
GIT_TERMINAL_PROMPT=0 git ls-remote https://github.com/OWNER/PRIVATE_REPO.git
```

Then fetch a package using its HTTPS URL. In this example, the package is in
*packages/app* on the *main* branch:

```shell
kpt pkg get https://github.com/OWNER/PRIVATE_REPO.git/packages/app@main app
```

Keep tokens out of repository URLs. kpt records upstream URLs in the `Kptfile`,
and Git also stores remote URLs in the repository cache. Let the credential
helper supply authentication separately.

If the package has private remote subpackages, the helper must also supply
credentials with read access to each subpackage's repository. This applies to
later `kpt pkg update` operations as well as the initial fetch.

In CI, configure the helper for the account running the job and provide its
credentials through the CI system's secret configuration. When using the
GitHub CLI, set `GH_TOKEN` from a secret with access to the required private
repositories, then run `gh auth setup-git --hostname github.com` before kpt.
The token does not need to appear in the package URL or `Kptfile`.

### Package name and identifier

It is possible to specify a different local directory name to the `get` command. For example, the following command fetches the packages to a directory named `mywordpress`:

```shell
kpt pkg get https://github.com/kptdev/kpt.git/package-examples/wordpress@v1.0.0-beta.61 mywordpress
```

The _name of a package_ is given by its directory name. Since the `Kptfile` is a KRM resource and follows the familiar
structure of the KRM resources, the name of the package is also available from the `metadata.name` field. This must always
be the name of the directory. kpt updates it automatically when forking a package. In this case, `metadata.name` is set to
`mywordpress`.

In general, the package name is not unique. The _unique identifier_ for a package is defined as the relative path from
the top package to the subpackage. For example, we could have two subpackages with the name `mysql` having the following
identifiers:

- `wordpress/backend/mysql`
- `wordpress/frontend/mysql`
