import { DockerService, SecurityIssue } from '../types/docker';

const DANGEROUS_HOST_MOUNTS = ['/var/run/docker.sock', '/', '/etc', '/root', '/proc'];

const WEAK_PASSWORDS = new Set([
  'admin', 'root', 'password', '123456', 'postgres', 'secret', 'pass',
  'changeme', 'test', 'dev', 'default', 'qwerty', 'example', 'mysql', 'mongo', 'redis',
]);

export function runSecurityAndArchitectureAudit(services: DockerService[]): SecurityIssue[] {
  const issues: SecurityIssue[] = [];

  // 1. Port Collisions
  const portToServices = new Map<number | string, string[]>();
  services.forEach(s => {
    s.ports.forEach(p => {
      if (p.hostPort !== undefined && p.hostPort !== null && String(p.hostPort) !== '' && String(p.hostPort) !== '0') {
        const key = String(p.hostPort);
        const existing = portToServices.get(key) || [];
        existing.push(s.displayName);
        portToServices.set(key, existing);
      }
    });
  });

  portToServices.forEach((serviceNames, port) => {
    if (serviceNames.length > 1) {
      issues.push({
        id: `port_collision_${port}`,
        level: 'critical',
        category: 'network',
        title: `Host Port Conflict on Port ${port}`,
        message: `Services [${serviceNames.join(', ')}] are both trying to bind to host port ${port}.`,
        fixSuggestion: `Change the host port of one service (e.g. use ${Number(port) + 1}).`
      });
    }
  });

  // 2. Dangerous Host Bind Mounts
  services.forEach(s => {
    (s.volumes || []).forEach((v, idx) => {
      if (v.type !== 'bind') return;
      const cleanHost = (v.hostPath || '').trim();
      const isDangerous = DANGEROUS_HOST_MOUNTS.some(
        danger => cleanHost === danger || (danger !== '/' && cleanHost.startsWith(`${danger}/`))
      );
      if (isDangerous) {
        issues.push({
          id: `dangerous_mount_${s.id}_${idx}`,
          serviceId: s.id,
          level: 'critical',
          category: 'security',
          title: `Dangerous Host Mount in ${s.displayName}`,
          message: `${s.displayName} mounts sensitive host path "${cleanHost}" into "${v.containerPath}", creating a container escape risk.`,
          fixSuggestion: 'Avoid mounting the Docker socket or sensitive host directories; use scoped named volumes.'
        });
      }
    });
  });

  // 3. Missing Volume on Databases
  services.forEach(s => {
    if (s.category === 'database' && s.name !== 'redis') {
      const hasVolume = s.volumes && s.volumes.some(v => v.type === 'volume' || v.containerPath.includes('data') || v.containerPath.includes('db'));
      if (!hasVolume) {
        issues.push({
          id: `missing_db_volume_${s.id}`,
          serviceId: s.id,
          level: 'warning',
          category: 'reliability',
          title: `No Persistent Volume on ${s.displayName}`,
          message: `${s.displayName} has no persistent Docker volume configured. All data will be destroyed if the container is recreated.`,
          fixSuggestion: `Add a persistent volume mapping (e.g. \`${s.name}_data:/var/lib/${s.name}/data\`).`,
          autoFixable: true
        });
      }
    }
  });

  // 4. Unpinned or :latest Image Tags
  services.forEach(s => {
    if (!s.isCustomBuild && s.image && s.image.trim() !== '') {
      const tag = (s.tag || '').trim().toLowerCase();
      if (!tag || tag === 'latest') {
        issues.push({
          id: `unpinned_tag_${s.id}`,
          serviceId: s.id,
          level: 'warning',
          category: 'supply-chain',
          title: `Unpinned ':latest' Image Tag on ${s.displayName}`,
          message: `${s.displayName} uses "${s.image}:${tag || 'latest'}", which can break deployments or pull unverified upstream updates.`,
          fixSuggestion: 'Pin a specific immutable version tag (e.g. "16-alpine").'
        });
      }
    }
  });

  // 5. Database Ports Exposed Directly to Host
  services.forEach(s => {
    if (s.category === 'database' && s.ports && s.ports.length > 0) {
      issues.push({
        id: `exposed_db_port_${s.id}`,
        serviceId: s.id,
        level: 'warning',
        category: 'network',
        title: `Database Port Exposed to Host on ${s.displayName}`,
        message: `${s.displayName} publishes database port(s) to the host network. Keep databases isolated on internal networks in production.`,
        fixSuggestion: 'Move host ports to internal expose-only ports.',
        autoFixable: true
      });
    }
  });

  // 6. Insecure or Short Passwords & Secrets
  services.forEach(s => {
    s.env.forEach(e => {
      const lowerKey = e.key.toLowerCase();
      if (e.isSecret || lowerKey.includes('password') || lowerKey.includes('secret') || lowerKey.includes('token')) {
        const val = (e.value || '').trim();
        if (val.startsWith('${') && val.endsWith('}')) {
          return;
        }
        if (WEAK_PASSWORDS.has(val.toLowerCase()) || (val.length > 0 && val.length < 8)) {
          issues.push({
            id: `insecure_pwd_${s.id}_${e.key}`,
            serviceId: s.id,
            level: 'warning',
            category: 'security',
            title: `Weak or Short Secret (${e.key}) in ${s.displayName}`,
            message: `The value for "${e.key}" is weak or shorter than 8 characters.`,
            fixSuggestion: 'Generate a strong randomized high-entropy token.',
            autoFixable: true
          });
        }
      }
    });
  });

  // 7. depends_on healthcheck check
  services.forEach(s => {
    s.dependsOn.forEach(dep => {
      if (dep.condition === 'service_healthy') {
        const target = services.find(targetS => targetS.id === dep.serviceId);
        if (target && (!target.healthCheck || !target.healthCheck.enabled)) {
          issues.push({
            id: `missing_healthcheck_dep_${s.id}_${target.id}`,
            serviceId: target.id,
            level: 'warning',
            category: 'reliability',
            title: `Missing Healthcheck on Dependency: ${target.displayName}`,
            message: `${s.displayName} waits for "${target.displayName}" with condition: service_healthy, but ${target.displayName} has no healthcheck.`,
            fixSuggestion: `Enable healthcheck on ${target.displayName}.`,
            autoFixable: true
          });
        }
      }
    });
  });

  // 8. Missing Resource Limits, Restart Policy & Non-Root User (Best Practices)
  services.forEach(s => {
    if (!s.resources || (!s.resources.cpus?.trim() && !s.resources.memory?.trim())) {
      issues.push({
        id: `missing_resources_${s.id}`,
        serviceId: s.id,
        level: 'info',
        category: 'reliability',
        title: `No CPU/Memory Limits on ${s.displayName}`,
        message: `${s.displayName} has no resource limits configured, risking noisy-neighbor or OOM host instability.`,
        fixSuggestion: 'Configure CPU (0.50) and Memory (512M) limits.',
        autoFixable: true
      });
    }

    if (!s.restart || s.restart === 'no') {
      issues.push({
        id: `missing_restart_${s.id}`,
        serviceId: s.id,
        level: 'info',
        category: 'reliability',
        title: `No Restart Policy on ${s.displayName}`,
        message: `${s.displayName} will not restart automatically after a crash or host reboot.`,
        fixSuggestion: 'Set restart policy to "unless-stopped".',
        autoFixable: true
      });
    }

    if (s.isCustomBuild) {
      const user = (s.user || '').trim().toLowerCase();
      if (!user || user === 'root' || user === '0') {
        issues.push({
          id: `root_user_${s.id}`,
          serviceId: s.id,
          level: 'info',
          category: 'security',
          title: `Container Runs as Root (${s.displayName})`,
          message: `${s.displayName} does not specify a non-root user. Running as non-root limits container breakout impact.`,
          fixSuggestion: 'Set a non-root user (e.g. "1001:1001" or "node").'
        });
      }
    }
  });

  if (issues.filter(i => i.level === 'critical' || i.level === 'warning').length === 0 && services.length > 0) {
    issues.push({
      id: 'stack_healthy',
      level: 'success',
      category: 'security',
      title: 'Infrastructure Verified & Clean',
      message: `All ${services.length} services pass security checks.`
    });
  }

  return issues;
}
