# devops-kubernetes

Submissions for the DevOps with Kubernetes course at the University of Helsinki

This is the config repo: manifests, overlays and encrypted secrets. App source code and CI live in [ipersids/devops-kubernetes-apps](https://github.com/ipersids/devops-kubernetes-apps).

## Local k3d setup

**Prerequisites:**

- Docker
- [kubectl](https://kubernetes.io/docs/tasks/tools/install-kubectl/)
- [k3d](https://github.com/k3d-io/k3d#get)
- [SOPS: Secrets OPerationS](https://github.com/getsops/sops)
- [Argo Rollouts kubectl plugin](https://argo-rollouts.readthedocs.io/en/stable/installation/#kubectl-plugin-installation)
- [Helm](https://helm.sh/docs/intro/install/)
- [Argo CD CLI](https://argo-cd.readthedocs.io/en/stable/cli_installation/)
- [kubectx + kubens](https://github.com/ahmetb/kubectx) (optional)
- [age: File encryption](https://github.com/FiloSottile/age) (optional)

**1. Create the cluster with the Traefik proxy disabled:**

```bash
k3d cluster create --agents 2 -p 8081:80@loadbalancer --port 8082:30080@agent:0 --k3s-arg '--disable=traefik@server:0'
kubectl config current-context      # expect k3d-k3s-default
```

**2. Install Services**

Envoy Gateway:
```bash
kubectl apply --server-side -f https://github.com/envoyproxy/gateway/releases/download/v1.10.1/install.yaml
kubectl -n envoy-gateway-system rollout status deployment/envoy-gateway --timeout=180s
```

Argo Rollouts:
```bash
kubectl create namespace argo-rollouts
kubectl apply -n argo-rollouts --server-side -f https://github.com/argoproj/argo-rollouts/releases/download/v1.11.0/install.yaml
kubectl -n argo-rollouts rollout status deployment/argo-rollouts --timeout=180s
```

NATS:
```bash
helm repo add nats https://nats-io.github.io/k8s/helm/charts/
helm repo update
helm upgrade --install my-nats nats/nats \
  --namespace nats \
  --create-namespace \
  --set promExporter.enabled=true
```

[ArgoCD](https://argo-cd.readthedocs.io/en/stable/getting_started/):
```bash
kubectl create namespace argocd
kubectl apply -n argocd --server-side -f https://raw.githubusercontent.com/argoproj/argo-cd/stable/manifests/install.yaml
# access Argo CD from your browser or CLI:
kubectl patch svc argocd-server -n argocd -p '{"spec": {"type": "ClusterIP"}}'
kubectl port-forward svc/argocd-server -n argocd 8080:443
# get initial password for the admin account:
kubectl -n argocd get secret argocd-initial-admin-secret -o jsonpath="{.data.password}" | base64 -d; echo
```

**3. Apply infrastructure and secrets**

Secrets are applied manually, outside Argo CD:

```bash
kubectl apply -k deploy/infra/k3d
export SOPS_AGE_KEY_FILE=$(pwd)/secrets/key.txt
sops --decrypt pingpong/manifests/enc/secret.enc.yaml     | kubectl apply -f -
sops --decrypt todo_backend/manifests/enc/secret.enc.yaml | kubectl apply -n prod-project -f -
sops --decrypt todo_backend/manifests/enc/secret.enc.yaml | kubectl apply -n staging-project -f -
sops --decrypt broadcaster/manifests/enc/secret.enc.yaml  | kubectl apply -n prod-project -f -
```

**4. Create Argo CD applications**

```bash
argocd login localhost:8080 --username admin --insecure
REPO=https://github.com/ipersids/devops-kubernetes.git
argocd app create logoutput     --repo $REPO --path deploy/exercises/k3d           --dest-server https://kubernetes.default.svc --sync-policy automated --auto-prune --self-heal
argocd app create staging-todos --repo $REPO --path deploy/project/overlays/staging --dest-server https://kubernetes.default.svc --sync-policy automated --auto-prune --self-heal
argocd app create prod-todos    --repo $REPO --path deploy/project/overlays/prod    --dest-server https://kubernetes.default.svc --sync-policy automated --auto-prune --self-heal
```

Checks:

```bash
argocd app list                                 # Synced, Healthy
kubectl get gateway -n gateway                  # PROGRAMMED=True
kubectl describe httproute -A | grep -A3 Conditions
kubectl get pods -n prod-project
kubectl get pods -n staging-project
curl -i localhost:8081/
curl -i localhost:8081/logoutput
curl -i localhost:8081/pingpong/pings
kubectl argo rollouts get rollout pingpong-dep -n exercises   # Healthy
```

**5. Access the applications**

- Todo app (production): <http://localhost:8081/>
- Todo app (staging, private): `kubectl -n staging-project port-forward svc/todoapp-svc 8090:2346`, then <http://localhost:8090/>
- Log output: <http://localhost:8081/logoutput>
- Ping-pong: <http://localhost:8081/pingpong>

**6. Enable monitoring using Grafana**

Follow the instructions in the [monitoring README](https://github.com/ipersids/devops-kubernetes/tree/main/monitoring/README.md).

## Environments

| Environment | Namespace | Deployed when | Overlay |
| :---------- | :-------- | :------------ | :------ |
| Staging | `staging-project` | every push to `main` in the apps repo | `deploy/project/overlays/staging` |
| Production | `prod-project` | tag `vX.Y.Z` in the apps repo | `deploy/project/overlays/prod` (`prod-gke` on GKE) |

[gitops-project.yaml](https://github.com/ipersids/devops-kubernetes-apps/blob/main/.github/workflows/gitops-project.yaml) builds `ipersids/<staging|prod>-<app>` images and commits the new tags to the overlay in this repo using a deploy key; Argo CD syncs it. [gitops-logoutput.yaml](https://github.com/ipersids/devops-kubernetes-apps/blob/main/.github/workflows/gitops-logoutput.yaml) does the same for `deploy/exercises/k3d`.

Staging differences: no public route, broadcaster only logs (no Discord secret), no database backup, separate NATS subject.

Release to production (in the devops-kubernetes-apps repo):

```bash
git checkout main && git pull
git tag v1.0.0 && git push origin v1.0.0
```

## GKE differences

- Use the `gke` variants: `deploy/infra/gke`, `deploy/exercises/gke` (no Argo Rollouts) and `deploy/project/overlays/prod-gke` (adds the database backup CronJob).
- The backup needs a Workload Identity binding for `ns/prod-project/sa/todo-backup`.

## Course tasks

| Exercise | Tag | Description |
| :------: | :-: | :---------- |
| [1.1](https://github.com/ipersids/devops-kubernetes-apps/tree/main/log_output) | [1.1](https://github.com/ipersids/devops-kubernetes/tree/1.1) | Deploy an app (Log output) that generates a random string on startup, stores this string into memory, and outputs it every 5 seconds with a timestamp into a Kubernetes cluster. |
| [1.2](https://github.com/ipersids/devops-kubernetes-apps/tree/main/todo_app) | [1.2](https://github.com/ipersids/devops-kubernetes/tree/1.2) | Deploy a web server (Todo app) that outputs "Server started in port NNNN" when it is started. |
| [1.3](https://github.com/ipersids/devops-kubernetes-apps/tree/main/log_output) | [1.3](https://github.com/ipersids/devops-kubernetes/tree/1.3) | Log output app: move the deployment into a declarative file. |
| [1.4](https://github.com/ipersids/devops-kubernetes-apps/tree/main/todo_app) | [1.4](https://github.com/ipersids/devops-kubernetes/tree/1.4) | Todo app: move the deployment into a declarative file. |
| [1.5](https://github.com/ipersids/devops-kubernetes-apps/tree/main/todo_app) | [1.5](https://github.com/ipersids/devops-kubernetes/tree/1.5) | Todo app: add GET / endpoint. |
| [1.6](https://github.com/ipersids/devops-kubernetes-apps/tree/main/todo_app) | [1.6](https://github.com/ipersids/devops-kubernetes/tree/1.6) | Use a NodePort Service to enable access to the Todo app. |
| [1.7](https://github.com/ipersids/devops-kubernetes-apps/tree/main/log_output) | [1.7](https://github.com/ipersids/devops-kubernetes/tree/1.7) | Add an endpoint to request the current status in the Log output app and an Ingress to access it with a browser. |
| [1.8](https://github.com/ipersids/devops-kubernetes-apps/tree/main/todo_app) | [1.8](https://github.com/ipersids/devops-kubernetes/tree/1.8) | Switch to using Ingress instead of NodePort to access the Todo app. |
| [1.9](https://github.com/ipersids/devops-kubernetes-apps/tree/main/pingpong) | [1.9](https://github.com/ipersids/devops-kubernetes/tree/1.9) | Develop a second application that simply responds with "pong 0" to a GET request and increases a counter. |
| [1.10](https://github.com/ipersids/devops-kubernetes-apps/tree/main/log_output) | [1.10](https://github.com/ipersids/devops-kubernetes/tree/1.10) | Split the Log output app into two containers in one pod and add a shared volume (emptyDir). |
| [1.11](https://github.com/ipersids/devops-kubernetes-apps/tree/main/pingpong) | [1.11](https://github.com/ipersids/devops-kubernetes/tree/1.11) | Share data between "Ping-pong" and "Log output" applications using persistent volumes. |
| [1.12](https://github.com/ipersids/devops-kubernetes-apps/tree/main/todo_app) | [1.12](https://github.com/ipersids/devops-kubernetes/tree/1.12) | Get a random picture from Lorem Picsum, display it in the Todo app, and update it every 10 minutes. |
| [1.13](https://github.com/ipersids/devops-kubernetes-apps/tree/main/todo_app) | [1.13](https://github.com/ipersids/devops-kubernetes/tree/1.13) | Update the Todo app's functionality. |
| [2.1](https://github.com/ipersids/devops-kubernetes-apps/tree/main/log_output) | [2.1](https://github.com/ipersids/devops-kubernetes/tree/2.1) | Connect the Log output application and the Ping-pong application with HTTP. Remove the shared volume between those two applications. |
| [2.2](https://github.com/ipersids/devops-kubernetes-apps/tree/main/todo_backend) | [2.2](https://github.com/ipersids/devops-kubernetes/tree/2.2) | Create a Todo backend service. It should have a GET /todos endpoint for fetching the list of todos and a POST /todos endpoint for creating a new todo. |
| [2.3](https://github.com/ipersids/devops-kubernetes-apps/tree/main/log_output) | [2.3](https://github.com/ipersids/devops-kubernetes/tree/2.3) | Move the Log output and Ping-pong apps to the `exercises` namespace. |
| [2.4](https://github.com/ipersids/devops-kubernetes-apps/tree/main/todo_app) | [2.4](https://github.com/ipersids/devops-kubernetes/tree/2.4) | Move the Todo client and Todo backend to the `project` namespace. |
| [2.5](https://github.com/ipersids/devops-kubernetes-apps/tree/main/log_output) | [2.5](https://github.com/ipersids/devops-kubernetes/tree/2.5) | Create a ConfigMap for the Log output application to define one file information.txt and env variable MESSAGE. |
| [2.6](https://github.com/ipersids/devops-kubernetes-apps/tree/main/todo_app) | [2.6](https://github.com/ipersids/devops-kubernetes/tree/2.6) | Pass all the configurations to Todo as env variables that are defined either in a config map or in deployments. |
| [2.7](https://github.com/ipersids/devops-kubernetes-apps/tree/main/pingpong) | [2.7](https://github.com/ipersids/devops-kubernetes/tree/2.7) | Run a Postgres database as a StatefulSet (with one replica) and save the Ping-pong application's counter in the database. |
| [2.8](https://github.com/ipersids/devops-kubernetes-apps/tree/main/todo_backend) | [2.8](https://github.com/ipersids/devops-kubernetes/tree/2.8) | Run a Postgres database as a stateful set (with one replica) and save the Todo tasks into the database. |
| [2.9](https://github.com/ipersids/devops-kubernetes-apps/tree/main/todo_cron) | [2.9](https://github.com/ipersids/devops-kubernetes/tree/2.9) | Create a CronJob that generates a new todo every hour to remind to read a random wikipedia article. |
| [2.10](https://github.com/ipersids/devops-kubernetes/tree/main/monitoring) | [2.10](https://github.com/ipersids/devops-kubernetes/tree/2.10) | Add request logging so that you can monitor every todo that is sent to the backend. |
| [3.1](https://github.com/ipersids/devops-kubernetes-apps/tree/main/pingpong) | [release 3.1](https://github.com/ipersids/devops-kubernetes/tree/3.11) | Deploy the Ping-pong application to GKE. |
| [3.2](https://github.com/ipersids/devops-kubernetes-apps/tree/main/log_output) | [3.2](https://github.com/ipersids/devops-kubernetes/tree/3.2) | Deploy the "Log output" and "Ping-pong" applications to GKE and expose them with Ingress. "Ping-pong" responds at `/pingpong`. |
| [3.3](https://github.com/ipersids/devops-kubernetes-apps/tree/main/log_output) | [3.3](https://github.com/ipersids/devops-kubernetes/tree/3.3) | Replace the Ingress with Gateway API in the "Log output" and "Ping-pong" applications. |
| [3.4](https://github.com/ipersids/devops-kubernetes-apps/tree/main/pingpong) | [3.4](https://github.com/ipersids/devops-kubernetes/tree/3.4) | Move Ping-pong's counter increment handler to `/` and configure the HTTPRoute to rewrite `/pingpong` to `/`. |
| [3.5](https://github.com/ipersids/devops-kubernetes-apps/tree/main/todo_app) | [3.5](https://github.com/ipersids/devops-kubernetes/tree/3.5) | Configure the project to use Kustomize, and deploy it to Google Kubernetes Engine. |
| [3.6](https://github.com/ipersids/devops-kubernetes-apps/tree/main/.github/workflows) | [3.6](https://github.com/ipersids/devops-kubernetes/tree/3.6) | Setup automatic deployment for the project using GitHub Actions. |
| [3.7](https://github.com/ipersids/devops-kubernetes-apps/tree/main/.github/workflows) | [3.7](https://github.com/ipersids/devops-kubernetes/tree/3.7) | Improve the deployment so that each branch creates a separate environment. The main branch should still be deployed in the namespace project. |
| [3.8](https://github.com/ipersids/devops-kubernetes-apps/tree/main/.github/workflows) | [3.8](https://github.com/ipersids/devops-kubernetes/tree/3.8) | Create a new workflow so that deleting a branch deletes the environment. |
| [3.9](#DBaaS-vs-DIY) | [3.9](https://github.com/ipersids/devops-kubernetes/tree/3.9) | Do a pros/cons comparison of the DBaaS and DIY solutions. |
| [3.10](https://github.com/ipersids/devops-kubernetes-apps/tree/main/todo_cron_db_backup) | [3.10](https://github.com/ipersids/devops-kubernetes/tree/3.10) | Create a CronJob that makes a backup of your todo database (once per 24 hours) and saves it to Google Object Storage. |
| [3.11](https://github.com/ipersids/devops-kubernetes-apps/tree/main/todo_backend) | [release 3.11](https://github.com/ipersids/devops-kubernetes/tree/3.11.11) | Set sensible resource requests and limits for the project. |  
| [3.12](https://github.com/ipersids/devops-kubernetes/tree/main/assets/gke-logs-small.jpg) | [3.12](https://github.com/ipersids/devops-kubernetes/tree/3.12) | Add to your repository a picture of the logs when a new todo is created using Kubernetes Engine Monitoring. |  
| [4.1](https://github.com/ipersids/devops-kubernetes-apps/tree/main/pingpong) | [4.1](https://github.com/ipersids/devops-kubernetes/tree/4.1) | Create a ReadinessProbe for the Ping-pong application and another ReadinessProbe for Log output application. |  
| [4.2](https://github.com/ipersids/devops-kubernetes-apps/tree/main/todo_app) | [4.2](https://github.com/ipersids/devops-kubernetes/tree/4.2) | Create the required probes and endpoint for todo project. Add a button to your app that can be used to "break" the app. Ensure that once you "break" the app, the pod will be restarted soon and the app becomes healthy again. |  
| [4.3](#ex-4-3) | [4.3](https://github.com/ipersids/devops-kubernetes/tree/4.3) | Start now Prometheus with Helm, and use port-forward to access the GUI website. Write a query that shows the number of pods created by StatefulSets in *prometheus* namespace. For the above setup the Value should be 3 different pods. |    
| [4.4](https://github.com/ipersids/devops-kubernetes-apps/tree/main/pingpong) | [4.4](https://github.com/ipersids/devops-kubernetes/tree/4.4) | Create an AnalysisTemplate for the Pingpong app that will follow the CPU usage of all containers in the namespace. If the CPU usage rate sum for the namespace increases above a set value (you may choose a good hardcoded value) within 5 minutes, revert the update. |    
| [4.5](https://github.com/ipersids/devops-kubernetes-apps/tree/main/todo_app) | [4.5](https://github.com/ipersids/devops-kubernetes/tree/4.5) | Add `PUT request to /todos/<id>` to the project. |    
| [4.6](https://github.com/ipersids/devops-kubernetes-apps/tree/main/broadcaster) | [4.6](https://github.com/ipersids/devops-kubernetes/tree/4.6) | Create a separate "broadcaster" service that sends todo status messages from NATS to Discord. It must scale to 6 replicas without sending duplicates. |    
| [4.8](https://github.com/ipersids/devops-kubernetes-apps/tree/main/.github/workflows/gitops-project.yaml) | [4.8](https://github.com/ipersids/devops-kubernetes/tree/4.8) | Move the project to use GitOps so that when you commit to the repository, the application is automatically updated. In this exercise, it is enough that the main branch is deployed to cluster. |    
| [4.9](https://github.com/ipersids/devops-kubernetes/tree/main/deploy/project/overlays) | [4.9](https://github.com/ipersids/devops-kubernetes/tree/4.9) | Create separate production and staging environments. Each commit to main deploys to staging, each tagged commit deploys to production. |   
| [4.10](https://github.com/ipersids/devops-kubernetes-apps/tree/v0.0.1) | [4.10](https://github.com/ipersids/devops-kubernetes/tree/4.10) | Finalize the Project setup so that it uses different repositories for the code and configurations. |    
| [5.1](https://github.com/ipersids/devops-kubernetes/tree/main/dummysite-controller/manifests) | [5.1](https://github.com/ipersids/devops-kubernetes/tree/5.1) | Create a DummySite [custom resource definition](https://github.com/ipersids/devops-kubernetes-apps/tree/main/dummysite-controller) that can be used to create an HTML page from any URL. |       


<details>
  <summary><a id="DBaaS-vs-DIY"></a><b>3.9: DBaaS vs DIY</b></summary>

Database-as-a-service (DBaaS) is a managed database model provided as a service. DBaaS typically runs on a cloud computing platform and allows users to pay a cloud provider for database services and computing resources. This helps users focus more on development and outsource database management to the provider’s team.

Do-it-Yourself (DIY) means a self-hosted model where the operational work to set up and maintain the database is handled by an in-house team. It gives more control over infrastructure, compute, storage, network security, backups and software upgrades.

| Topic | Database-as-a-service | Self-Hosted Database |
| :---: | :-------------------: | :------------------- |
| Cost | Depends on compute, storage and managed features, including the provider’s management fees. | Infrastructure may cost less, but the overall cost includes operational work and engineering time to build and maintain the database infrastructure. |
| Setup | Choose a vendor, create an instance and configure access — usually fast and simple. | Choose infrastructure, configure the database, storage, networking, secrets and deployment — requires planning and development. |
| Maintenance | The provider’s team specialises in databases and handles routine maintenance. The client’s team still plans application compatibility, upgrades and maintenance timing. | An in-house team plans and handles database updates, patches and upgrades. Additional coordination with other development teams may be needed. |
| Backups and recovery | Managed backup and restore tools work according to the client’s configuration. The client is responsible for testing recovery. | The in-house team is responsible for creating backup jobs, storing backups and testing recovery. |
| Availability | Managed replication and automatic failover can reduce downtime when high availability is configured. | To ensure high availability, the team needs to configure replication, failover and routing, and perform failure testing. Backups are also needed for data recovery. A single database pod has downtime during recovery. |
| Security | The provider manages infrastructure security. The client is responsible for managing users, permissions, connections and data access. | In-house team manage database security as well as its deployment configuration. |
| Control | Limited by the vendor, which provides a high-level abstraction over the database. | More control over low-level database configuration, hosting and security features. |
| Monitoring | Built-in metrics and logs are available. The client still needs to configure useful alerts. | Additional work is needed to install and configure monitoring tools and alerts. |
| Required skills | 	Less database operations knowledge is needed, but database design and SQL skills remain necessary. A separate database operations team may not be needed. | Requires database, storage, networking, backup and recovery knowledge. Kubernetes knowledge is needed if the database runs in Kubernetes. Team size may grow with business needs. |


**In the DBaaS model**, vendors handle the underlying infrastructure, database engine maintenance and infrastructure security, and provide automated backups and recovery tools. The vendor creates a high-level abstraction over the database and provides user-friendly tools to configure it, monitor metrics and logs, and set up alerts. Clients still need to configure access, backup settings and recovery requirements.

This helps clients focus more on developing their core product and can reduce the need for a separate database operations team. DBaaS solutions are usually fast and simple to set up, which makes them a good choice when development speed is more important than low-level control over the database infrastructure.

However, there are some disadvantages as well. Vendors include management costs in their prices and can change prices over time. Less control over the database infrastructure can limit some business needs and desired database features or configurations. Another major risk is vendor lock-in, especially when the application depends on vendor-specific features. This can make it difficult to move away later when the service or its prices no longer meet business needs.

**In the DIY model**, the in-house team handles database setup, maintenance, security, backups and recovery. This requires more planning, technical knowledge and coordination with other development teams. Monitoring tools, alerts, replication and failover also need to be configured and maintained by the team.

This gives the business more control over database infrastructure, versions, extensions and configuration. DIY can be a good choice when specific business needs require features or settings that managed services do not support. It also gives more freedom to choose hosting and move the database to another provider.

However, this control comes with additional responsibilities. Infrastructure costs may be lower, but the overall cost includes engineering time and ongoing operational work. Updates, failures and recovery can take time away from developing the core product. The team also needs to test backups and failure scenarios regularly, because running the database successfully does not guarantee that its data can be recovered after a problem.

**Which approach works better depends on business needs**. Small startups may choose the DBaaS model because of limited team size and the need for fast development. Other companies with high database costs, specific technical needs or strict "no third-party" requirements for data storage may consider a self-hosted database a better choice. Both options should be compared based on the required level of control, total costs and the team’s ability to manage the database.

</details>


<details>
  <summary><a id="ex-4-3"></a><b>4.3: Prometheus query</b></summary>


**Exercise:** Write a query that shows the number of pods created by StatefulSets in prometheus namespace. For the above setup the Value should be 3 different pods.

**Solution:**  

```promql
count(kube_pod_info{namespace="monitoring", created_by_kind="StatefulSet"})
```

Prometheus runs in the `monitoring` namespace, so the query filters on `namespace="monitoring"`:

<img src="assets/prometheus-query-4.3.png" alt="Prometheus query" width="600">

</details>
