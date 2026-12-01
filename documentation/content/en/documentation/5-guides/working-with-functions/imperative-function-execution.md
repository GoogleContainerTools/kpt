---
title: "Imperative function execution"
weight: 2
description: >
  Imperative function execution
---

The `fn eval` command enables you to execute a single function without declaring it in the package. This is referred to as an imperative function execution.

For example, to set the namespace of all resources in the `wordpress` package hierarchy, use the following command:

```shell
kpt fn eval wordpress --image ghcr.io/kptdev/krm-functions-catalog/set-namespace:latest -- namespace=mywordpress
```

Alternatively, for convenience, you can use the short-hand form of the above command:

```shell
kpt fn eval wordpress -i set-namespace:latest -- namespace=mywordpress
```

See the [eval command reference]({{% relref "/documentation/6-references/cli/fn/eval" %}}) for usage.

This changes the resources in the `wordpress` package and the `mysql` subpackage.

For comparison, this has the same effect as the following declaration:

```yaml
# wordpress/Kptfile (Excerpt)
apiVersion: kpt.dev/v1
kind: Kptfile
metadata:
  name: wordpress
pipeline:
  mutators:
    - image: ghcr.io/kptdev/krm-functions-catalog/set-namespace:latest
      configMap:
        namespace: mywordpress
```

When should you execute a function using `eval`, instead of `render`?

When you have one of the following use cases:

- Performing a one-time operation.
- Executing a function from a CI/CD system on packages authored by other teams.
- Developing shell scripts and chain functions with the Unix pipe (`|`).
- Executing the function with privileges (not allowed by the `render` command).

These topics will be covered in detail later on.

### Specifying `functionConfig`

There are two ways to specify the `functionConfig`:

- `fn-config` flag
- CLI arguments

#### `fn-config` flag

The general way to provide a `functionConfig` of the arbitrary kind (core or custom resources) is to declare the resource in a separate file and use the `fn-config` flag.

```shell
cat << EOF > /tmp/fn-config.yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: ns
data:
  namespace: mywordpress
EOF
```

```shell
kpt fn eval wordpress -i set-namespace:latest --fn-config /tmp/fn-config.yaml
```

#### CLI arguments

Many functions take a `functionConfig` of the kind `ConfigMap`, since they only need simple key/value pairs as an argument. For convenience, there is a way to provide the key/value pairs as command line arguments. The following is equivalent to that which we showed in the previous example:

```shell
kpt fn eval wordpress -i set-namespace:latest -- namespace=mywordpress
```

{{% alert title="Note" color="primary" %}}
The arguments must come after the separator `--`.
{{% /alert %}}

### Specifying `selectors`

Selectors can be used to target specific resources for a function execution.

For example, you can selectively add an annotation to the resources if it has the kind `Deployment` and the name `wordpress`:

```shell
kpt fn eval wordpress -i set-annotations:latest --match-kind Deployment --match-name wordpress -- foo=bar
```

The available selector matcher flags are as follows:

1. `match-api-version`
2. `match-kind`
3. `match-name`
4. `match-namespace`
5. `match-annotations`
6. `match-labels`

### Specifying `exclusions`

Exclusions can be used to exclude specific resources for a function execution.

For example, you can set the namespaces of all the resources in the `wordpress` package, except for the ones that have the label `foo: bar`:

```shell
kpt fn eval wordpress -i set-namespace:latest --exclude-labels foo=bar -- namespace=my-namespace
```

If you use multiple exclusions, it will exclude the resources that match all the provided exclusions. For example, you can set the namespaces of all the resources, except for those that have both the kind `Deployment` and the name `nginx`, as follows:

```shell
kpt fn eval wordpress -i set-namespace:latest --exclude-kind Deployment --exclude-name nginx -- namespace=my-namespace
```

The list of available exclusion flags is as follows:

1. `exclude-api-version`
2. `exclude-kind`
3. `exclude-name`
4. `exclude-namespace`
5. `exclude-annotations`
6. `exclude-labels`

### Privileged Execution

Since the function is provided explicitly by the user, the `eval` command can be more privileged and low-level than a declarative invocation using the `render` command. For example,
it can have access to the host system.

In general, we recommend against having functions that require privileged access to the host. Such functions can only be executed imperatively and may pose a challenge in terms of security, correctness, portability, and speed. If possible, the functions should be executed hermetically with all the required dependencies, either passed in as KRM resources (input items or `functionConfig`), or included in the container image. However, there are some legitimate use cases in which the only available
option requires either network access or mounting a volume from the host. In such situations, you can use the `eval` command, as described below.

#### Network access

By default, the functions cannot access the network. You can enable network access by using the `--network` flag.

The `kubeconform` function can, for example, download a JSON schema file, as follows:

```shell
kpt fn eval wordpress -i kubeconform:latest --network -- schema_location="https://kubernetesjsonschema.dev"
```

#### Mounting directories

By default, the functions cannot access the host file system. You can use the `--mount` flag to mount the host volumes. kpt accepts the same options to `--mount`, as specified on the [Docker Volumes](https://docs.docker.com/engine/storage/volumes/) page.

The `kubeconform` function can, for example, consume a JSON schema file, as follows:

```shell
kpt fn eval -i kubeconform:latest --mount type=bind,src="/path/to/schema-dir",dst=/schema-dir --as-current-user wordpress -- schema_location=file:///schema-dir
```

{{% alert title="Note" color="primary" %}}
The `--as-current-user` flag may be required to run the function as your uid, instead of the default `nobody`, to access the host filesystem.
{{% /alert %}}

All the volumes are mounted as _readonly_ by default. To mount volumes in _read-write_ mode, specify `rw=true`, as follows:

```shell
--mount type=bind,src="/path/to/schema-dir",dst=/schema-dir,rw=true
```

### Chaining functions using the Unix pipe

As an alternative to declaring a pipeline in the `Kptfile`, you can chain functions using the Unix pipe.

Here is an example:

```shell
kpt fn source wordpress \
  | kpt fn eval - -i set-namespace:latest -- namespace=mywordpress \
  | kpt fn eval - -i set-labels:latest -- app=wordpress env=prod \
  | kpt fn sink my-wordpress
```

See the command reference for usage of the [source]({{% relref "/documentation/6-references/cli/fn/source" %}}) command and the
[sink]({{% relref "/documentation/6-references/cli/fn/sink" %}}) command.

The above pipeline can be described as follows:

1. The `source` command is used to read the resources in the package hierarchy (the `wordpress` and `mysql` packages). The output of the `source` command follows the KRM Function Specification standard, which we will look at in chapter 5.
2. The output of the `source` function is piped into the `set-namespace` function. The `eval` command is instructed to read the inputs items from the `stdin`, using `-`. This is the convention used in all commands in kpt that can read from `stdin`. The `set-namespace` function mutates the input items and emits the output items.
3. The output of the `set-namespace` function is piped into `set-labels` function. This adds the given labels to all the resources.
4. The `sink` command writes the output of the `set-labels` to the filesystem.

This is a low-level and less abstracted approach to executing functions. You can instead write the output of the pipeline to a different directory, instead of mutating the directory in-place. You can also pipe to other programs (such as `sed` and `yq`) that are not functions. Be mindful that the cost of this low-level flexibility is not having the benefits provided by the functions: scalability, reusability, and encapsulation.
