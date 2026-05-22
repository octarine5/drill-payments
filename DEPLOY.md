# Deploy

Single Go service (`cmd/server`) listening on **:8080** (`/health`, `/api/v1/*`).

## Backing services
- **PostgreSQL** — bundled `StatefulSet` (`k8s/postgres.yaml`, 10Gi PVC).
- **Redis** — provide externally (managed) or deploy via upstream chart; ConfigMap points to `redis:6379`.
- **Kafka** — provide externally (managed) or deploy via upstream chart; ConfigMap points to `kafka:9092`.

## Build & push
```bash
docker build -t <registry>/payments:<tag> .
docker push <registry>/payments:<tag>
# update image in k8s/deployment.yaml (or `kubectl set image`)
```

## Apply order
```bash
kubectl apply -f k8s/configmap.yaml
kubectl apply -f k8s/secret.yaml          # replace placeholders first
kubectl apply -f k8s/postgres.yaml
kubectl rollout status statefulset/postgres
kubectl apply -f k8s/migrations-job.yaml  # runs migrations/*.sql against Postgres
kubectl wait --for=condition=complete --timeout=300s job/payments-migrate
kubectl apply -f k8s/service.yaml
kubectl apply -f k8s/deployment.yaml
```

## Migrations
`migrations/*.sql` is mounted into a one-shot `Job` (`payments-migrate`) that uses
`psql` against the Postgres Service. The app `Deployment` has an `initContainer`
that waits for the Job to complete before starting. To add a migration, drop a
new `NNN_*.sql` into `migrations/` and regenerate the ConfigMap, e.g.:
```bash
kubectl create configmap payments-migrations \
  --from-file=migrations/ --dry-run=client -o yaml \
  | kubectl apply -f -
kubectl delete job payments-migrate && kubectl apply -f k8s/migrations-job.yaml
```

## Secrets
`k8s/secret.yaml` contains **placeholders only**. In real environments, source
values from a cloud secret manager (AWS Secrets Manager / GCP Secret Manager /
Azure Key Vault / Vault) via External Secrets Operator or the CSI driver.

## Portability
Manifests are vanilla Kubernetes — no cloud-specific resources. Works on EKS,
GKE, AKS, k3s, kind. Swap `StorageClass` / ingress as needed per cluster.

## Local sanity check
```bash
docker build -t payments:dev .
docker run --rm -p 8080:8080 payments:dev   # needs Redis/Postgres/Kafka reachable
curl localhost:8080/health
```
