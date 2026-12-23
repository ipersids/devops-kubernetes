# Broadcaster

Subscribes to NATS subject `todos.events` (queue group `broadcaster`) and forwards todo events to a Discord webhook. Without `DISCORD_WEBHOOK_URL` it only logs messages.

**1. Set up the cluster and deploy**

Follow the [Local k3d setup](../README.md#local-k3d-setup) in the root README.

**2. Apply the Discord webhook secret (optional)**

```bash
export SOPS_AGE_KEY_FILE=$(pwd)/secrets/key.txt
sops --decrypt broadcaster/manifests/enc/secret.enc.yaml | kubectl apply -n project -f -
kubectl rollout restart -n project deployment/broadcaster-dep
```

**3. Verify the application output**

```bash
kubectl logs -n project -l app=broadcaster --prefix -f --max-log-requests=6
```

Should see a message `Server started in port XXXX` from each of 6 pods.

**4. Send a message**

Create or complete a todo on `http://localhost:8081`. Exactly one pod should log `sent to discord` (or the message text in log-only mode).
