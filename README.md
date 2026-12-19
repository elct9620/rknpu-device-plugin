RKNPU Device Plugin
===

A Kubernetes device plugin that exposes the Rockchip NPU as `rock-chips.com/rknpu`.

It registers when the `rknpu` driver is loaded (`/sys/module/rknpu/version`) and hands the NPU's DRM nodes, found through `/dev/dri/by-path/platform-*.npu-*`, to the containers that request it. It also writes a [CDI](https://tags.cncf.io/container-device-interface) spec to `/var/run/cdi` that adds the groups owning those nodes to the container.

## Deploy

```bash
kubectl apply -f k8s-ds-rknpu-dp.yml
```

## Usage

Request the NPU in the container's limits:

```yaml
spec:
  containers:
    - name: app
      resources:
        limits:
          rock-chips.com/rknpu: 1
```

The RKNN runtime opens the NPU's card node, which belongs to the `video` group. A runtime with CDI enabled, such as containerd 2.0 or later (k3s included), adds that group to the container, so a non-root container needs nothing more.

A runtime without CDI, such as containerd 1.7 by default, still mounts the nodes but leaves the group to the pod:

```yaml
spec:
  securityContext:
    runAsUser: 65534
    supplementalGroups: [44] # video on Debian and Ubuntu
  containers:
    - name: app
      resources:
        limits:
          rock-chips.com/rknpu: 1
```

The group id comes from the node's OS. Debian and Ubuntu fix `video` at 44; on other systems, read it on the node:

```bash
stat -L -c '%g %G' /dev/dri/by-path/platform-*.npu-card
```

No `privileged` is needed.

## Sharing

By default one container holds the NPU. To let several share it, set `RKNPU_REPLICAS` on the plugin; the node then offers that many `rock-chips.com/rknpu`:

```yaml
env:
  - name: RKNPU_REPLICAS
    value: "3"
```

The `rknpu` driver queues each inference on one of the NPU's cores (three on the RK3588), and with `RKNN_NPU_CORE_AUTO` it picks the core with the fewest queued tasks, so containers spread across the cores on their own. Replicas only decide how many containers may hold the NPU at once:

- A container may request one replica; more add no capacity, and the plugin refuses them.
- An inference runs to completion once it starts, so a long one delays others on the same core.
- Containers share the NPU's memory mappings, so they are not isolated from each other. Share the NPU only between workloads that trust each other.

Loading a model (`rknn_init`) costs far more than an idle NPU, so keep a model loaded in a long-running container and run it per request, rather than starting a container per request.

## Uninstall

```bash
kubectl delete -f k8s-ds-rknpu-dp.yml
```

The CDI spec stays in `/var/run/cdi` on purpose: the kubelet restarts containers that hold the NPU with the CDI device they were given, so removing it would break them. `/var/run` is cleared at reboot; to remove it sooner, once no pod holds the NPU, run on the node:

```bash
rm /var/run/cdi/rock-chips.com-rknpu.json
```
