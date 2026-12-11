import { describe, it, expect } from 'vitest';
import { runSecurityAndArchitectureAudit } from '../engine/securityLinter';
import { DockerService } from '../types/docker';

describe('DevSecOps Security & Architecture Linter', () => {
  it('detects dangerous mounts, unpinned tags, exposed DB ports, weak secrets, and missing limits', () => {
    const insecureServices: DockerService[] = [
      {
        id: 'api_1',
        name: 'api_service',
        displayName: 'API Service',
        category: 'backend',
        isCustomBuild: true,
        ports: [{ id: 'p1', hostPort: 8080, containerPort: 8080 }],
        expose: [],
        networks: ['app-network'],
        env: [{ id: 'e1', key: 'JWT_SECRET', value: '123456', isSecret: true }],
        volumes: [{ id: 'v1', hostPath: '/var/run/docker.sock', containerPath: '/var/run/docker.sock', type: 'bind' }],
        dependsOn: [],
        restart: 'no',
        icon: 'Server',
        color: '#3B82F6',
        description: 'API'
      },
      {
        id: 'db_1',
        name: 'postgres_db',
        displayName: 'PostgreSQL',
        category: 'database',
        image: 'postgres',
        tag: 'latest',
        isCustomBuild: false,
        ports: [{ id: 'p2', hostPort: 5432, containerPort: 5432 }],
        expose: [],
        networks: ['app-network'],
        env: [],
        volumes: [],
        dependsOn: [],
        restart: 'unless-stopped',
        icon: 'Database',
        color: '#336791',
        description: 'DB'
      }
    ];

    const issues = runSecurityAndArchitectureAudit(insecureServices);
    const ids = new Set(issues.map((i) => i.id));

    expect(ids.has('dangerous_mount_api_1_0')).toBe(true);
    expect(ids.has('unpinned_tag_db_1')).toBe(true);
    expect(ids.has('exposed_db_port_db_1')).toBe(true);
    expect(ids.has('missing_db_volume_db_1')).toBe(true);
    expect(ids.has('insecure_pwd_api_1_JWT_SECRET')).toBe(true);
    expect(ids.has('missing_resources_api_1')).toBe(true);
    expect(ids.has('missing_restart_api_1')).toBe(true);
    expect(ids.has('root_user_api_1')).toBe(true);
    expect(ids.has('stack_healthy')).toBe(false);
  });

  it('reports stack_healthy when services are properly hardened', () => {
    const hardenedServices: DockerService[] = [
      {
        id: 'db_clean',
        name: 'postgres_db',
        displayName: 'PostgreSQL',
        category: 'database',
        image: 'postgres',
        tag: '16-alpine',
        isCustomBuild: false,
        ports: [],
        expose: [5432],
        networks: ['internal'],
        env: [{ id: 'e1', key: 'POSTGRES_PASSWORD', value: 'S3cure!RandomPass#2026', isSecret: true }],
        volumes: [{ id: 'v1', hostPath: 'postgres_data', containerPath: '/var/lib/postgresql/data', type: 'volume' }],
        dependsOn: [],
        healthCheck: { enabled: true, test: 'pg_isready -U postgres' },
        resources: { cpus: '1.0', memory: '512M' },
        restart: 'unless-stopped',
        icon: 'Database',
        color: '#336791',
        description: 'Hardened DB'
      }
    ];

    const issues = runSecurityAndArchitectureAudit(hardenedServices);
    expect(issues.some((i) => i.id === 'stack_healthy')).toBe(true);
  });
});
