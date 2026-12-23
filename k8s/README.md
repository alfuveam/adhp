# Kubernetes: adhp

Manifests Kustomize gerados a partir do compose de produção. **Ainda não rodaram em um cluster**: valide em
um ambiente de teste antes de trocar a produção.

## Pré-requisitos

- CNI que aplica NetworkPolicy (Cilium, Calico ou o do k3s). Sem isso, `networkpolicy.yaml` não tem efeito.
- Um controlador de Ingress. Marque o namespace dele, senão a NetworkPolicy barra o tráfego externo:
  `kubectl label namespace <namespace-do-ingress> rede/ingress=true`
- Banco acessível por IP público ou liberado em `networkpolicy.yaml` (faixas privadas são bloqueadas).
- Criptografia de Secrets em repouso ligada no cluster.

## Subir

```sh
kubectl config current-context   # confira que é o cluster certo
kubectl apply -f k8s/namespace.yaml
# Copie cada k8s/secrets/*.env.example para *.env (ignorado pelo git) e preencha, sem aspas.
kubectl -n adhp create secret generic backend-env --from-env-file=k8s/secrets/backend.env
kubectl -n adhp create secret generic frontend-env --from-env-file=k8s/secrets/frontend.env
kubectl -n adhp create secret generic code-handler-env --from-env-file=k8s/secrets/code-handler.env
kubectl -n adhp create secret docker-registry ghcr --docker-server=ghcr.io --docker-username=<usuario> --docker-password=<token read:packages>
kubectl -n adhp create secret tls adhp-tls --cert=<crt> --key=<key>
# Troque TROQUE_PELO_SHA em k8s/kustomization.yaml pelo commit publicado pelo CI.
kubectl diff -k k8s && kubectl apply -k k8s
```

## O que já vem travado

Pod Security `restricted`, usuário não-root, raiz somente leitura, sem capabilities, sem token da API, limites de
memória e disco, e rede negada por padrão. As probes substituem o `autoheal`, que exigia o `docker.sock`.

O nginx central (`proxys_nginx`) também faz rate limit, cabeçalhos de segurança, limite de upload e IP real do
Cloudflare. Reproduza isso no controlador de Ingress antes de migrar o tráfego.

## code-handler

O init container `aquece-cache-go` compila um programa mínimo antes de o serviço receber tráfego. Sem ele, o
primeiro exercício em Go depois de cada reinício passa dos 15 s de limite.

Executa código de aluno. Por isso não tem saída de rede, só o `backend` fala com ele e ele não tem Ingress. Para
isolamento mais forte, use um RuntimeClass com gVisor (`runtimeClassName`) e limite de processos no kubelet
(`podPidsLimit`): o `pids_limit: 128` do compose não tem equivalente no manifest.
