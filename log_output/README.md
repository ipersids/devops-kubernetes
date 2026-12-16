# Log Output

**1. Set up the cluster and deploy**

Follow the [Local k3d setup](../README.md#local-k3d-setup) in the root README.

**2. Verify the application output**

```bash
kubectl logs -n exercises deployment/logoutput-dep -c logoutput-generator
kubectl logs -n exercises deployment/logoutput-dep -c logoutput-reader
```

**3. Access the application in browser**

```bash
kubectl get gateway -n exercises   # PROGRAMMED=True
```

Access the application on `http://localhost:8081/logoutput`.
