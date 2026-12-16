# Ping Pong App

**1. Set up the cluster and deploy**

Follow the [Local k3d setup](../README.md#local-k3d-setup) in the root README.

**2. Verify the application output**

```bash
kubectl logs -n exercises -f deployment/pingpong-dep
```

Should see a message `Server started in port XXXX`.

**3. Access the application in browser**

```bash
kubectl get gateway -n exercises   # PROGRAMMED=True
```

Access the application on `http://localhost:8081/pingpong`.
