import { DockerService } from '../types/docker';

export interface K8sManifestOptions {
  namespace?: string;
  domainName?: string;
  enableTLS?: boolean;
  replicas?: number;
}

export interface GeneratedK8sFile {
  path: string;
  content: string;
  description: string;
}

function toRfc1123Label(raw: string, fallback: string = 'dockcraft-app'): string {
  const sanitized = (raw || '')
    .toLowerCase()
    .replace(/[^a-z0-9-]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 63)
    .replace(/-+$/g, '');
  return sanitized || fallback;
}

function toBase64(value: string): string {
  if (typeof btoa === 'function') {
    const bytes = new TextEncoder().encode(value);
    let bin = '';
    bytes.forEach((b) => {
      bin += String.fromCharCode(b);
    });
    return btoa(bin);
  }
  return Buffer.from(value, 'utf-8').toString('base64');
}

function getServicePorts(service: DockerService): number[] {
  const fromPorts = (service.ports || [])
    .map((p) => Number(p.containerPort))
    .filter((n) => Number.isFinite(n) && n > 0);
  const fromExpose = (service.expose || []).filter((n) => Number.isFinite(n) && n > 0);
  const merged = Array.from(new Set([...fromPorts, ...fromExpose]));
  if (merged.length > 0) return merged;
  if (service.category === 'frontend' || service.category === 'gateway') return [80];
  if (service.category === 'database') return [5432];
  return [8080];
}

export function generateKubernetesManifests(
  services: DockerService[],
  projectName: string = 'dockcraft-stack',
  options: K8sManifestOptions = {}
): GeneratedK8sFile[] {
  const namespace = toRfc1123Label(options.namespace || projectName, 'dockcraft-prod');
  const domain = (options.domainName || 'app.example.com').trim() || 'app.example.com';
  const enableTLS = options.enableTLS ?? true;
  const defaultReplicas = options.replicas && options.replicas > 0 ? options.replicas : 2;
  const secretName = `${namespace}-secrets`;

  const files: GeneratedK8sFile[] = [];
  const kustomizeResources: string[] = ['namespace.yaml', 'network-policy.yaml'];

  // 1. Namespace
  files.push({
    path: 'k8s/namespace.yaml',
    description: 'Isolated Kubernetes Namespace with Pod Security Standards',
    content: [
      'apiVersion: v1',
      'kind: Namespace',
      'metadata:',
      `  name: ${namespace}`,
      '  labels:',
      `    app.kubernetes.io/part-of: ${namespace}`,
      '    pod-security.kubernetes.io/enforce: restricted',
      '    pod-security.kubernetes.io/warn: restricted',
      '',
    ].join('\n'),
  });

  // 2. NetworkPolicy (Zero-Trust default deny ingress + intra-namespace communication)
  files.push({
    path: 'k8s/network-policy.yaml',
    description: 'Zero-Trust NetworkPolicy isolating pods inside the namespace',
    content: [
      'apiVersion: networking.k8s.io/v1',
      'kind: NetworkPolicy',
      'metadata:',
      '  name: default-deny-ingress',
      `  namespace: ${namespace}`,
      'spec:',
      '  podSelector: {}',
      '  policyTypes:',
      '    - Ingress',
      '---',
      'apiVersion: networking.k8s.io/v1',
      'kind: NetworkPolicy',
      'metadata:',
      '  name: allow-same-namespace',
      `  namespace: ${namespace}`,
      'spec:',
      '  podSelector: {}',
      '  policyTypes:',
      '    - Ingress',
      '  ingress:',
      '    - from:',
      '        - podSelector: {}',
      '',
    ].join('\n'),
  });

  // 3. Collect Secret Env Vars across stack
  const secretEntries: Record<string, string> = {};
  services.forEach((svc) => {
    (svc.env || []).forEach((envVar) => {
      const upperKey = envVar.key.toUpperCase();
      if (
        envVar.isSecret ||
        upperKey.includes('PASSWORD') ||
        upperKey.includes('SECRET') ||
        upperKey.includes('TOKEN') ||
        upperKey.includes('KEY')
      ) {
        secretEntries[envVar.key] = envVar.value || 'REPLACE_WITH_PRODUCTION_SECRET';
      }
    });
  });

  if (Object.keys(secretEntries).length > 0) {
    const secretLines = [
      '# WARNING: Replace placeholder secret values or manage via SealedSecrets / External Secrets Operator before committing.',
      'apiVersion: v1',
      'kind: Secret',
      'metadata:',
      `  name: ${secretName}`,
      `  namespace: ${namespace}`,
      'type: Opaque',
      'data:',
    ];
    Object.entries(secretEntries).forEach(([k, v]) => {
      secretLines.push(`  ${k}: ${toBase64(v)}`);
    });
    secretLines.push('');

    files.push({
      path: 'k8s/secrets.yaml',
      description: 'Kubernetes Opaque Secret template for sensitive stack credentials',
      content: secretLines.join('\n'),
    });
    kustomizeResources.push('secrets.yaml');
  }

  // 4. Deployments + Services (+ PVCs for databases)
  const ingressCandidates: { serviceName: string; port: number; path: string }[] = [];

  services.forEach((svc) => {
    const k8sName = toRfc1123Label(svc.name, 'service');
    const imageRef = svc.isCustomBuild
      ? `ghcr.io/your-org/${k8sName}:1.0.0`
      : `${svc.image || k8sName}:${svc.tag && svc.tag !== 'latest' ? svc.tag : 'stable'}`;
    const ports = getServicePorts(svc);
    const replicas = svc.category === 'database' ? 1 : defaultReplicas;
    const cpuLimit = svc.resources?.cpus || '500m';
    const memLimit = svc.resources?.memory || '512Mi';

    if (svc.category === 'gateway' || svc.category === 'frontend') {
      ingressCandidates.unshift({ serviceName: k8sName, port: ports[0], path: '/' });
    } else if (svc.category === 'backend') {
      ingressCandidates.push({ serviceName: k8sName, port: ports[0], path: '/api' });
    }

    const lines: string[] = [
      'apiVersion: apps/v1',
      'kind: Deployment',
      'metadata:',
      `  name: ${k8sName}`,
      `  namespace: ${namespace}`,
      '  labels:',
      `    app.kubernetes.io/name: ${k8sName}`,
      `    app.kubernetes.io/part-of: ${namespace}`,
      'spec:',
      `  replicas: ${replicas}`,
      '  selector:',
      '    matchLabels:',
      `      app.kubernetes.io/name: ${k8sName}`,
      '  template:',
      '    metadata:',
      '      labels:',
      `        app.kubernetes.io/name: ${k8sName}`,
      '    spec:',
      '      securityContext:',
      '        runAsNonRoot: true',
      '        seccompProfile:',
      '          type: RuntimeDefault',
      '      containers:',
      `        - name: ${k8sName}`,
      `          image: ${imageRef}`,
      '          imagePullPolicy: IfNotPresent',
      '          securityContext:',
      '            allowPrivilegeEscalation: false',
      '            readOnlyRootFilesystem: false',
      '            capabilities:',
      '              drop:',
      '                - ALL',
      '          ports:',
    ];

    ports.forEach((p) => {
      lines.push(`            - containerPort: ${p}`);
    });

    if (svc.env && svc.env.length > 0) {
      lines.push('          env:');
      svc.env.forEach((envVar) => {
        if (secretEntries[envVar.key] !== undefined) {
          lines.push(`            - name: ${envVar.key}`);
          lines.push('              valueFrom:');
          lines.push('                secretKeyRef:');
          lines.push(`                  name: ${secretName}`);
          lines.push(`                  key: ${envVar.key}`);
        } else {
          lines.push(`            - name: ${envVar.key}`);
          lines.push(`              value: "${String(envVar.value).replace(/"/g, '\\"')}"`);
        }
      });
    }

    lines.push('          resources:');
    lines.push('            requests:');
    lines.push('              cpu: "100m"');
    lines.push('              memory: "128Mi"');
    lines.push('            limits:');
    lines.push(`              cpu: "${cpuLimit}"`);
    lines.push(`              memory: "${memLimit}"`);

    if (svc.healthCheck?.enabled) {
      lines.push('          readinessProbe:');
      lines.push('            tcpSocket:');
      lines.push(`              port: ${ports[0]}`);
      lines.push('            initialDelaySeconds: 10');
      lines.push('            periodSeconds: 10');
      lines.push('          livenessProbe:');
      lines.push('            tcpSocket:');
      lines.push(`              port: ${ports[0]}`);
      lines.push('            initialDelaySeconds: 20');
      lines.push('            periodSeconds: 15');
    }

    const persistentVolumes = (svc.volumes || []).filter((v) => v.type === 'volume');
    if (persistentVolumes.length > 0) {
      lines.push('          volumeMounts:');
      persistentVolumes.forEach((v, idx) => {
        lines.push(`            - name: data-${idx}`);
        lines.push(`              mountPath: ${v.containerPath}`);
      });
      lines.push('      volumes:');
      persistentVolumes.forEach((_, idx) => {
        lines.push(`        - name: data-${idx}`);
        lines.push('          persistentVolumeClaim:');
        lines.push(`            claimName: ${k8sName}-pvc-${idx}`);
      });
    }

    // Service manifest
    lines.push('---');
    lines.push('apiVersion: v1');
    lines.push('kind: Service');
    lines.push('metadata:');
    lines.push(`  name: ${k8sName}`);
    lines.push(`  namespace: ${namespace}`);
    lines.push('spec:');
    lines.push('  type: ClusterIP');
    lines.push('  selector:');
    lines.push(`    app.kubernetes.io/name: ${k8sName}`);
    lines.push('  ports:');
    ports.forEach((p) => {
      lines.push(`    - name: port-${p}`);
      lines.push(`      port: ${p}`);
      lines.push(`      targetPort: ${p}`);
    });

    // PersistentVolumeClaim manifests
    persistentVolumes.forEach((_, idx) => {
      lines.push('---');
      lines.push('apiVersion: v1');
      lines.push('kind: PersistentVolumeClaim');
      lines.push('metadata:');
      lines.push(`  name: ${k8sName}-pvc-${idx}`);
      lines.push(`  namespace: ${namespace}`);
      lines.push('spec:');
      lines.push('  accessModes:');
      lines.push('    - ReadWriteOnce');
      lines.push('  resources:');
      lines.push('    requests:');
      lines.push('      storage: 10Gi');
    });

    lines.push('');
    const relFile = `deployments/${k8sName}.yaml`;
    kustomizeResources.push(relFile);
    files.push({
      path: `k8s/${relFile}`,
      description: `Hardened Kubernetes Deployment, ClusterIP Service & PVC for ${svc.displayName}`,
      content: lines.join('\n'),
    });
  });

  // 5. Ingress (if frontend, gateway, or backend exists)
  if (ingressCandidates.length > 0) {
    const seenPaths = new Set<string>();
    const uniqueRoutes = ingressCandidates.filter((c) => {
      if (seenPaths.has(c.path)) return false;
      seenPaths.add(c.path);
      return true;
    });

    const ingressLines = [
      'apiVersion: networking.k8s.io/v1',
      'kind: Ingress',
      'metadata:',
      `  name: ${namespace}-ingress`,
      `  namespace: ${namespace}`,
      '  annotations:',
      '    nginx.ingress.kubernetes.io/ssl-redirect: "true"',
      'spec:',
      '  ingressClassName: nginx',
    ];

    if (enableTLS) {
      ingressLines.push('  tls:');
      ingressLines.push('    - hosts:');
      ingressLines.push(`        - ${domain}`);
      ingressLines.push(`      secretName: ${namespace}-tls`);
    }

    ingressLines.push('  rules:');
    ingressLines.push(`    - host: ${domain}`);
    ingressLines.push('      http:');
    ingressLines.push('        paths:');
    uniqueRoutes.forEach((r) => {
      ingressLines.push(`          - path: ${r.path}`);
      ingressLines.push('            pathType: Prefix');
      ingressLines.push('            backend:');
      ingressLines.push('              service:');
      ingressLines.push(`                name: ${r.serviceName}`);
      ingressLines.push('                port:');
      ingressLines.push(`                  number: ${r.port}`);
    });
    ingressLines.push('');

    files.push({
      path: 'k8s/ingress.yaml',
      description: 'NGINX Ingress routing & TLS termination',
      content: ingressLines.join('\n'),
    });
    kustomizeResources.push('ingress.yaml');
  }

  // 6. Kustomization
  files.push({
    path: 'k8s/kustomization.yaml',
    description: 'Kustomize entrypoint (`kubectl apply -k k8s/`)',
    content: [
      'apiVersion: kustomize.config.k8s.io/v1beta1',
      'kind: Kustomization',
      `namespace: ${namespace}`,
      'resources:',
      ...kustomizeResources.map((r) => `  - ${r}`),
      '',
    ].join('\n'),
  });

  return files;
}
