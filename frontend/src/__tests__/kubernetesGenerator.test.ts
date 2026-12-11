import { describe, it, expect } from 'vitest';
import { generateKubernetesManifests } from '../engine/kubernetesGenerator';
import { DockerService } from '../types/docker';

describe('Hardened Kubernetes Manifest Generator', () => {
  const services: DockerService[] = [
    {
      id: 'web_1',
      name: 'web_frontend',
      displayName: 'Web Frontend',
      category: 'frontend',
      image: 'nginx',
      tag: '1.27-alpine',
      isCustomBuild: false,
      ports: [{ id: 'p1', hostPort: 80, containerPort: 80 }],
      expose: [80],
      networks: ['public'],
      env: [],
      volumes: [],
      dependsOn: [],
      healthCheck: { enabled: true, test: 'wget -q --spider http://localhost/' },
      restart: 'unless-stopped',
      icon: 'Globe',
      color: '#10B981',
      description: 'Frontend'
    },
    {
      id: 'db_1',
      name: 'db_postgres',
      displayName: 'PostgreSQL',
      category: 'database',
      image: 'postgres',
      tag: '16-alpine',
      isCustomBuild: false,
      ports: [],
      expose: [5432],
      networks: ['internal'],
      env: [{ id: 'e1', key: 'POSTGRES_PASSWORD', value: 'SuperSecret99!', isSecret: true }],
      volumes: [{ id: 'v1', hostPath: 'postgres_data', containerPath: '/var/lib/postgresql/data', type: 'volume' }],
      dependsOn: [],
      restart: 'unless-stopped',
      icon: 'Database',
      color: '#336791',
      description: 'DB'
    }
  ];

  it('generates hardened namespace, network policies, secrets, deployments, PVCs, TLS ingress, and kustomization', () => {
    const files = generateKubernetesManifests(services, 'My Prod App', {
      domainName: 'prod.example.com',
      enableTLS: true
    });

    const byPath = Object.fromEntries(files.map((f) => [f.path, f.content]));

    expect(byPath['k8s/namespace.yaml']).toContain('name: my-prod-app');
    expect(byPath['k8s/namespace.yaml']).toContain('pod-security.kubernetes.io/enforce: restricted');
    expect(byPath['k8s/network-policy.yaml']).toContain('kind: NetworkPolicy');
    expect(byPath['k8s/network-policy.yaml']).toContain('default-deny-ingress');
    expect(byPath['k8s/secrets.yaml']).toContain('POSTGRES_PASSWORD:');

    expect(byPath['k8s/deployments/web-frontend.yaml']).toContain('runAsNonRoot: true');
    expect(byPath['k8s/deployments/web-frontend.yaml']).toContain('allowPrivilegeEscalation: false');
    expect(byPath['k8s/deployments/web-frontend.yaml']).toContain('- ALL');
    expect(byPath['k8s/deployments/web-frontend.yaml']).toContain('readinessProbe:');

    expect(byPath['k8s/deployments/db-postgres.yaml']).toContain('kind: PersistentVolumeClaim');
    expect(byPath['k8s/deployments/db-postgres.yaml']).toContain('secretKeyRef:');

    expect(byPath['k8s/ingress.yaml']).toContain('host: prod.example.com');
    expect(byPath['k8s/ingress.yaml']).toContain('secretName: my-prod-app-tls');
    expect(byPath['k8s/kustomization.yaml']).toContain('deployments/web-frontend.yaml');
  });
});
