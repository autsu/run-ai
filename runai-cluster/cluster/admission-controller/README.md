# Run:AI Addmission Controller

![image](https://user-images.githubusercontent.com/10087174/126780343-c72eac67-ad5d-4482-acb4-933caa8d8187.png)

## Alternate scheduler for Kubernetes Jobs

A namespace administrator can set `runai/alternate-scheduler-name` on a
Run:ai project namespace. When a Pod explicitly selects that scheduler, the
Run:ai admission controller leaves its scheduling and resource fields alone.
The annotation also works on namespaces with
`runai/enforce-scheduler-name: "true"`.

To run a `batch/v1` Job with Kueue and Volcano, set the namespace annotation
to `volcano`. Set `spec.template.spec.schedulerName: volcano` and select a
Kueue LocalQueue with the Job label `kueue.x-k8s.io/queue-name`. Kueue admits
the Job and Volcano binds its Pods.

This mode uses standard Kubernetes resource requests. Run:ai GPU sharing and
the KAI quota and preemption features require their own scheduling path.
