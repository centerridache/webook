#!/usr/bin/env bash
# 按依赖顺序应用仓库里的 K8s 清单（默认 namespace：当前 kubectl context 的 default）。
#
# 前置条件（需自行满足，脚本不安装）：
#   - kubectl 已配置且可连集群：kubectl cluster-info
#   - 集群已装 Ingress Nginx Controller（否则 k8s-ingress-nginx.yaml 的 ingressClassName: nginx 不会生效）
#   - PV/PVC：k8s-mysql-pv.yaml 使用 storageClassName=manual，k8s-mysql-pvc.yaml 使用 hostpath，二者不一致时
#     PVC 会一直处于 Pending，请先改成与你集群一致的 StorageClass（或统一为 manual）
#   - webook 镜像：k8s-webook-service.yaml 中为 webook/webook:v0.0.1，需已推送到仓库且节点可拉取
#
# 用法：
#   cd /path/to/webook && bash k8s-apply.sh apply    # 创建/更新资源
#   cd /path/to/webook && bash k8s-apply.sh delete # 删除（逆序）
#
# 等价一行命令（在 webook 目录下）：
#   bash k8s-apply.sh apply

set -euo pipefail

DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# PersistentVolume 为集群级资源，不要加 -n
apply_all() {
    echo "==> PV (cluster-scoped)"
    kubectl apply -f "${DIR}/k8s-mysql-pv.yaml"
    echo "==> PVC + MySQL + Redis + webook + Ingress"
    kubectl apply -f "${DIR}/k8s-mysql-pvc.yaml"
    kubectl apply -f "${DIR}/k8s-mysql-deployment.yaml"
    kubectl apply -f "${DIR}/k8s-mysql-service.yaml"
    kubectl apply -f "${DIR}/k8s-redis-deployment.yaml"
    kubectl apply -f "${DIR}/k8s-redis-service.yaml"
    kubectl apply -f "${DIR}/k8s-webook-service.yaml"
    kubectl apply -f "${DIR}/k8s-ingress-nginx.yaml"
    echo "done. check: kubectl get pods,svc,ingress,pvc,pv"
}

delete_all() {
    echo "==> delete (reverse-ish order)"
    kubectl delete -f "${DIR}/k8s-ingress-nginx.yaml" --ignore-not-found
    kubectl delete -f "${DIR}/k8s-webook-service.yaml" --ignore-not-found
    kubectl delete -f "${DIR}/k8s-redis-service.yaml" --ignore-not-found
    kubectl delete -f "${DIR}/k8s-redis-deployment.yaml" --ignore-not-found
    kubectl delete -f "${DIR}/k8s-mysql-service.yaml" --ignore-not-found
    kubectl delete -f "${DIR}/k8s-mysql-deployment.yaml" --ignore-not-found
    kubectl delete -f "${DIR}/k8s-mysql-pvc.yaml" --ignore-not-found
    kubectl delete -f "${DIR}/k8s-mysql-pv.yaml" --ignore-not-found
    echo "done."
}

case "${1:-apply}" in
    apply) apply_all ;;
    delete) delete_all ;;
    *)
        echo "Usage: $0 {apply|delete}" >&2
        exit 1
        ;;
esac
