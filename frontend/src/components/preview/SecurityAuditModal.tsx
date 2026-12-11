import React, { useState, useEffect, useMemo } from 'react';
import {
  X,
  ShieldCheck,
  AlertTriangle,
  AlertOctagon,
  Info,
  CheckCircle2,
  Wrench,
  Dices,
  ScanSearch,
  Network,
  HardDrive,
  Server,
  Loader2,
  RefreshCw,
  ChevronDown,
  ChevronRight
} from 'lucide-react';
import { useDockerStore } from '../../store/useDockerStore';
import { runSecurityAndArchitectureAudit } from '../../engine/securityLinter';
import {
  api,
  ImageScanResult,
  PortCheckResult,
  DockerContextInfo,
  DockerDiskUsageItem
} from '../../api/client';
import { toast } from '../ui/Toast';

type AuditTab = 'audit' | 'cve' | 'devops';

export const SecurityAuditModal: React.FC = () => {
  const {
    services,
    activeModal,
    setActiveModal,
    autoFixIssue,
    hardenAllStackSecretsAction,
    updateService
  } = useDockerStore();

  const [activeTab, setActiveTab] = useState<AuditTab>('audit');
  const [scanResults, setScanResults] = useState<Record<string, ImageScanResult>>({});
  const [scanningImages, setScanningImages] = useState<Record<string, boolean>>({});
  const [expandedImage, setExpandedImage] = useState<string | null>(null);

  const [portResults, setPortResults] = useState<PortCheckResult[]>([]);
  const [isCheckingPorts, setIsCheckingPorts] = useState(false);
  const [contexts, setContexts] = useState<DockerContextInfo[]>([]);
  const [diskUsage, setDiskUsage] = useState<DockerDiskUsageItem[]>([]);
  const [isLoadingOps, setIsLoadingOps] = useState(false);

  const uniqueImages = useMemo(() => {
    const imgs = new Set<string>();
    services.forEach((s) => {
      if (!s.isCustomBuild && s.image && s.image.trim() !== '') {
        const tag = (s.tag || 'latest').trim();
        imgs.add(`${s.image.trim()}:${tag}`);
      }
    });
    return Array.from(imgs);
  }, [services]);

  const stackPorts = useMemo(() => {
    const set = new Set<number>();
    services.forEach((s) => {
      s.ports.forEach((p) => {
        const num = Number(p.hostPort);
        if (Number.isFinite(num) && num > 0 && num <= 65535) {
          set.add(num);
        }
      });
    });
    return Array.from(set).sort((a, b) => a - b);
  }, [services]);

  const loadDevOpsState = async () => {
    setIsLoadingOps(true);
    try {
      const [ctxList, dfList] = await Promise.all([
        api.getDockerContexts(),
        api.getDockerDiskUsage()
      ]);
      setContexts(ctxList);
      setDiskUsage(dfList);
      if (stackPorts.length > 0) {
        const res = await api.checkHostPorts(stackPorts);
        setPortResults(res.results || []);
      }
    } catch (_) {
      // Backend offline handled gracefully
    } finally {
      setIsLoadingOps(false);
    }
  };

  useEffect(() => {
    if (activeModal === 'security' && activeTab === 'devops') {
      loadDevOpsState();
    }
  }, [activeModal, activeTab]);

  if (activeModal !== 'security') return null;

  const issues = runSecurityAndArchitectureAudit(services);
  const criticalCount = issues.filter((i) => i.level === 'critical').length;
  const warningCount = issues.filter((i) => i.level === 'warning').length;
  const infoCount = issues.filter((i) => i.level === 'info').length;
  const fixableIssues = issues.filter((i) => i.autoFixable && i.serviceId);

  let score = 100 - (criticalCount * 35 + warningCount * 15);
  score = Math.max(0, Math.min(100, score));

  const handleAutoFixAll = () => {
    fixableIssues.forEach((issue) => {
      autoFixIssue(issue.id, issue.serviceId);
    });
    toast.success('Auto-Fix Applied', `Resolved ${fixableIssues.length} fixable issue(s)`);
  };

  const handleScanImage = async (img: string) => {
    setScanningImages((prev) => ({ ...prev, [img]: true }));
    try {
      const result = await api.scanImageVulnerabilities(img);
      setScanResults((prev) => ({ ...prev, [img]: result }));
      setExpandedImage(img);
    } catch (err: any) {
      toast.error('Image Scan Failed', err.message || String(err));
    } finally {
      setScanningImages((prev) => ({ ...prev, [img]: false }));
    }
  };

  const handleScanAllImages = async () => {
    for (const img of uniqueImages) {
      await handleScanImage(img);
    }
  };

  const handleCheckPorts = async () => {
    if (stackPorts.length === 0) {
      setPortResults([]);
      return;
    }
    setIsCheckingPorts(true);
    try {
      const res = await api.checkHostPorts(stackPorts);
      setPortResults(res.results || []);
      if (res.conflicts > 0) {
        toast.warning('Port Conflicts Detected', `${res.conflicts} host port(s) already in use`);
      } else {
        toast.success('Ports Available', 'All stack host ports are free');
      }
    } catch (err: any) {
      toast.error('Port Check Failed', err.message || String(err));
    } finally {
      setIsCheckingPorts(false);
    }
  };

  const handleApplySuggestedPort = (oldPort: number, newPort: number) => {
    services.forEach((s) => {
      const hasPort = s.ports.some((p) => Number(p.hostPort) === oldPort);
      if (hasPort) {
        updateService(s.id, {
          ports: s.ports.map((p) =>
            Number(p.hostPort) === oldPort ? { ...p, hostPort: newPort } : p
          )
        });
      }
    });
    toast.success('Port Reassigned', `Port ${oldPort} updated to ${newPort}`);
    setPortResults((prev) =>
      prev.map((r) =>
        r.port === oldPort ? { ...r, port: newPort, inUse: false, status: 'available', suggestedPort: undefined } : r
      )
    );
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center p-4 sm:p-6 bg-black/80 backdrop-blur-md animate-fadeIn">
      <div className="bg-theme-card border border-theme-border rounded-2xl w-full max-w-4xl h-[85vh] flex flex-col shadow-2xl overflow-hidden">

        {/* Header */}
        <div className="px-6 py-4 border-b border-theme-border flex items-center justify-between bg-theme-header">
          <div className="flex items-center space-x-3">
            <div className="w-8 h-8 rounded-lg bg-emerald-500/20 text-emerald-400 border border-emerald-500/30 flex items-center justify-center">
              <ShieldCheck className="w-4 h-4" />
            </div>
            <div>
              <h2 className="text-base font-bold text-theme-text">DevSecOps Security &amp; Diagnostics Center</h2>
              <p className="text-xs text-theme-muted">Static hardening audit, container CVE scanning &amp; live host port checks</p>
            </div>
          </div>

          <button
            onClick={() => setActiveModal(null)}
            className="p-1.5 text-theme-muted hover:text-theme-text hover:bg-theme-hover rounded-lg transition-colors"
          >
            <X className="w-5 h-5" />
          </button>
        </div>

        {/* Navigation Tabs & Score Banner */}
        <div className="px-6 py-3 border-b border-theme-border bg-theme-bg/60 flex flex-wrap items-center justify-between gap-4">
          <div className="flex items-center gap-3">
            <span className={`text-2xl font-extrabold px-3 py-1 rounded-xl border ${
              score >= 90 ? 'text-emerald-400 border-emerald-500/40 bg-emerald-500/10' :
              score >= 70 ? 'text-amber-400 border-amber-500/40 bg-amber-500/10' :
              'text-red-400 border-red-500/40 bg-red-500/10'
            }`}>
              {score}%
            </span>
            <div className="text-xs text-theme-muted">
              <div className="font-semibold text-theme-text">Stack Security Score</div>
              <div>{criticalCount} Critical &bull; {warningCount} Warnings &bull; {infoCount} Best Practices</div>
            </div>
          </div>

          <div className="flex items-center bg-theme-card rounded-xl p-1 border border-theme-border text-xs font-mono">
            <button
              onClick={() => setActiveTab('audit')}
              className={`flex items-center space-x-1.5 px-3 py-1.5 rounded-lg transition-colors ${
                activeTab === 'audit' ? 'bg-theme-accent text-white font-bold' : 'text-theme-muted hover:text-theme-text'
              }`}
            >
              <ShieldCheck className="w-3.5 h-3.5" />
              <span>Static Audit</span>
            </button>
            <button
              onClick={() => setActiveTab('cve')}
              className={`flex items-center space-x-1.5 px-3 py-1.5 rounded-lg transition-colors ${
                activeTab === 'cve' ? 'bg-theme-accent text-white font-bold' : 'text-theme-muted hover:text-theme-text'
              }`}
            >
              <ScanSearch className="w-3.5 h-3.5" />
              <span>Image CVE Scan ({uniqueImages.length})</span>
            </button>
            <button
              onClick={() => setActiveTab('devops')}
              className={`flex items-center space-x-1.5 px-3 py-1.5 rounded-lg transition-colors ${
                activeTab === 'devops' ? 'bg-theme-accent text-white font-bold' : 'text-theme-muted hover:text-theme-text'
              }`}
            >
              <Network className="w-3.5 h-3.5" />
              <span>Host Ports &amp; Ops</span>
            </button>
          </div>
        </div>

        {/* Tab 1: Static Security & Architecture Audit */}
        {activeTab === 'audit' && (
          <div className="flex-1 flex flex-col overflow-hidden">
            <div className="px-6 py-2.5 border-b border-theme-border/60 bg-theme-card/60 flex flex-wrap items-center justify-between gap-2 text-xs">
              <span className="text-theme-muted">
                Inspects port collisions, host socket mounts, DB persistence, unpinned tags, weak credentials &amp; resource caps.
              </span>
              <div className="flex items-center space-x-2">
                <button
                  onClick={hardenAllStackSecretsAction}
                  className="px-3 py-1.5 rounded-lg bg-emerald-500/15 hover:bg-emerald-500/25 text-emerald-400 border border-emerald-500/30 font-semibold flex items-center space-x-1.5 transition-colors"
                >
                  <Dices className="w-3.5 h-3.5" />
                  <span>Harden All Secrets</span>
                </button>
                {fixableIssues.length > 0 && (
                  <button
                    onClick={handleAutoFixAll}
                    className="px-3 py-1.5 rounded-lg bg-theme-accent hover:opacity-90 text-white font-semibold flex items-center space-x-1.5 shadow transition-opacity"
                  >
                    <Wrench className="w-3.5 h-3.5" />
                    <span>Auto-Fix All ({fixableIssues.length})</span>
                  </button>
                )}
              </div>
            </div>

            <div className="flex-1 overflow-y-auto p-6 space-y-3 custom-scrollbar text-xs">
              {issues.map((issue) => {
                const isCritical = issue.level === 'critical';
                const isWarning = issue.level === 'warning';
                const isSuccess = issue.level === 'success';

                const borderStyle =
                  isCritical ? 'border-red-500/40 bg-red-500/5' :
                  isWarning ? 'border-amber-500/40 bg-amber-500/5' :
                  isSuccess ? 'border-emerald-500/40 bg-emerald-500/5' :
                  'border-blue-500/30 bg-blue-500/5';

                const Icon =
                  isCritical ? AlertOctagon :
                  isWarning ? AlertTriangle :
                  isSuccess ? CheckCircle2 : Info;

                const iconColor =
                  isCritical ? 'text-red-400' :
                  isWarning ? 'text-amber-400' :
                  isSuccess ? 'text-emerald-400' : 'text-blue-400';

                return (
                  <div key={issue.id} className={`p-4 rounded-xl border ${borderStyle} space-y-2`}>
                    <div className="flex items-start justify-between gap-3">
                      <div className="flex items-start space-x-2.5">
                        <Icon className={`w-4 h-4 ${iconColor} shrink-0 mt-0.5`} />
                        <div>
                          <div className="flex flex-wrap items-center gap-2">
                            <h4 className="font-bold text-theme-text text-sm">{issue.title}</h4>
                            {issue.category && (
                              <span className="px-1.5 py-0.5 rounded bg-theme-hover text-theme-muted border border-theme-border text-[10px] font-mono uppercase">
                                {issue.category}
                              </span>
                            )}
                          </div>
                          <p className="text-theme-muted mt-1 leading-relaxed">{issue.message}</p>
                          {issue.fixSuggestion && (
                            <p className="text-[11px] text-theme-text/80 mt-1.5 font-mono">
                              Tip: {issue.fixSuggestion}
                            </p>
                          )}
                        </div>
                      </div>

                      {issue.autoFixable && (
                        <button
                          onClick={() => autoFixIssue(issue.id, issue.serviceId)}
                          className="px-3 py-1.5 bg-theme-accent text-white rounded-lg font-medium text-xs flex items-center space-x-1.5 shrink-0 shadow"
                        >
                          <Wrench className="w-3.5 h-3.5" />
                          <span>Auto Fix</span>
                        </button>
                      )}
                    </div>
                  </div>
                );
              })}
            </div>
          </div>
        )}

        {/* Tab 2: Container Image CVE & Hygiene Scanner */}
        {activeTab === 'cve' && (
          <div className="flex-1 flex flex-col overflow-hidden">
            <div className="px-6 py-2.5 border-b border-theme-border/60 bg-theme-card/60 flex items-center justify-between text-xs">
              <span className="text-theme-muted">
                Scans Docker Hub / OCI image tags via Trivy (when installed) + built-in tag hygiene heuristics.
              </span>
              <button
                onClick={handleScanAllImages}
                disabled={uniqueImages.length === 0}
                className="px-3 py-1.5 rounded-lg bg-theme-accent hover:opacity-90 disabled:opacity-40 text-white font-semibold flex items-center space-x-1.5"
              >
                <ScanSearch className="w-3.5 h-3.5" />
                <span>Scan All Images</span>
              </button>
            </div>

            <div className="flex-1 overflow-y-auto p-6 space-y-3 custom-scrollbar text-xs">
              {uniqueImages.length === 0 ? (
                <div className="py-12 text-center text-theme-muted">
                  No pre-built container images in the current stack (custom builds only).
                </div>
              ) : (
                uniqueImages.map((img) => {
                  const res = scanResults[img];
                  const isScanning = !!scanningImages[img];
                  const isExpanded = expandedImage === img;

                  return (
                    <div key={img} className="p-4 rounded-xl border border-theme-border bg-theme-bg/70 space-y-3">
                      <div className="flex items-center justify-between gap-3">
                        <div className="flex items-center space-x-2 min-w-0">
                          <button
                            onClick={() => setExpandedImage(isExpanded ? null : img)}
                            className="text-theme-muted hover:text-theme-text"
                            disabled={!res}
                          >
                            {isExpanded ? <ChevronDown className="w-4 h-4" /> : <ChevronRight className="w-4 h-4" />}
                          </button>
                          <span className="font-mono font-bold text-theme-text text-sm truncate">{img}</span>
                          {res && (
                            <span className={`px-2 py-0.5 rounded-full text-[10px] font-mono border ${
                              res.available
                                ? 'bg-emerald-500/10 text-emerald-400 border-emerald-500/30'
                                : 'bg-blue-500/10 text-blue-400 border-blue-500/30'
                            }`}>
                              {res.scanner.toUpperCase()}
                            </span>
                          )}
                        </div>

                        <div className="flex items-center space-x-2">
                          {res && (
                            <div className="flex items-center space-x-1.5 text-[10px] font-mono">
                              <span className="px-1.5 py-0.5 rounded bg-red-500/15 text-red-400">CRIT: {res.summary?.CRITICAL ?? 0}</span>
                              <span className="px-1.5 py-0.5 rounded bg-amber-500/15 text-amber-400">HIGH: {res.summary?.HIGH ?? 0}</span>
                              <span className="px-1.5 py-0.5 rounded bg-blue-500/15 text-blue-400">MED: {res.summary?.MEDIUM ?? 0}</span>
                            </div>
                          )}
                          <button
                            onClick={() => handleScanImage(img)}
                            disabled={isScanning}
                            className="px-3 py-1.5 rounded-lg bg-theme-hover hover:bg-theme-card border border-theme-border text-theme-text font-semibold flex items-center space-x-1.5"
                          >
                            {isScanning ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <ScanSearch className="w-3.5 h-3.5 text-cyan-400" />}
                            <span>{isScanning ? 'Scanning...' : 'Scan'}</span>
                          </button>
                        </div>
                      </div>

                      {res && res.warnings?.length > 0 && (
                        <div className="space-y-1 pl-6">
                          {res.warnings.map((w, i) => (
                            <div key={i} className="text-[11px] text-amber-400 flex items-start space-x-1.5">
                              <AlertTriangle className="w-3.5 h-3.5 shrink-0 mt-0.5" />
                              <span>{w}</span>
                            </div>
                          ))}
                        </div>
                      )}

                      {res && res.recommendation && (
                        <div className="pl-6 text-[11px] text-theme-muted font-mono">
                          {res.recommendation}
                        </div>
                      )}

                      {res && isExpanded && res.vulnerabilities && res.vulnerabilities.length > 0 && (
                        <div className="mt-2 ml-6 border border-theme-border rounded-lg overflow-hidden">
                          <table className="w-full text-left font-mono text-[11px]">
                            <thead className="bg-theme-header text-theme-muted">
                              <tr>
                                <th className="p-2">CVE</th>
                                <th className="p-2">Package</th>
                                <th className="p-2">Installed</th>
                                <th className="p-2">Fixed</th>
                                <th className="p-2">Severity</th>
                              </tr>
                            </thead>
                            <tbody className="divide-y divide-theme-border/50">
                              {res.vulnerabilities.map((v, idx) => (
                                <tr key={`${v.id}_${idx}`} className="hover:bg-theme-hover/40">
                                  <td className="p-2 font-bold text-theme-text">{v.id}</td>
                                  <td className="p-2 text-theme-muted">{v.package}</td>
                                  <td className="p-2 text-theme-muted">{v.installedVersion}</td>
                                  <td className="p-2 text-emerald-400">{v.fixedVersion || '-'}</td>
                                  <td className="p-2">{v.severity}</td>
                                </tr>
                              ))}
                            </tbody>
                          </table>
                        </div>
                      )}
                    </div>
                  );
                })
              )}
            </div>
          </div>
        )}

        {/* Tab 3: Host Port Availability, Docker Contexts & Disk Usage */}
        {activeTab === 'devops' && (
          <div className="flex-1 overflow-y-auto p-6 space-y-6 custom-scrollbar text-xs">
            {/* Local Host Ports */}
            <section className="space-y-3">
              <div className="flex items-center justify-between">
                <div className="flex items-center space-x-2">
                  <Network className="w-4 h-4 text-cyan-400" />
                  <h3 className="font-bold text-theme-text text-sm">Local Host Port Availability ({stackPorts.length})</h3>
                </div>
                <div className="flex items-center space-x-2">
                  <button
                    onClick={handleCheckPorts}
                    disabled={isCheckingPorts}
                    className="px-3 py-1.5 rounded-lg bg-theme-accent text-white font-semibold flex items-center space-x-1.5"
                  >
                    {isCheckingPorts ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <RefreshCw className="w-3.5 h-3.5" />}
                    <span>Check Local Ports</span>
                  </button>
                </div>
              </div>

              {stackPorts.length === 0 ? (
                <div className="p-4 rounded-xl border border-theme-border bg-theme-bg/50 text-theme-muted">
                  No host ports published in the current stack.
                </div>
              ) : (
                <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
                  {(portResults.length > 0 ? portResults : stackPorts.map((p): PortCheckResult => ({ port: p, inUse: false, status: 'unchecked' }))).map((item) => (
                    <div
                      key={item.port}
                      className={`p-3 rounded-xl border flex items-center justify-between font-mono ${
                        item.inUse
                          ? 'border-red-500/40 bg-red-500/10'
                          : item.status === 'available'
                            ? 'border-emerald-500/40 bg-emerald-500/10'
                            : 'border-theme-border bg-theme-bg/60'
                      }`}
                    >
                      <div>
                        <div className="font-bold text-theme-text">Port {item.port}</div>
                        <div className="text-[10px] text-theme-muted">
                          {item.inUse ? 'In Use on Host' : item.status === 'available' ? 'Available' : 'Click Check'}
                        </div>
                      </div>
                      {item.inUse && item.suggestedPort && item.suggestedPort > 0 && (
                        <button
                          onClick={() => handleApplySuggestedPort(item.port, item.suggestedPort!)}
                          className="px-2 py-1 rounded bg-theme-accent text-white text-[10px] font-bold"
                        >
                          Use {item.suggestedPort}
                        </button>
                      )}
                    </div>
                  ))}
                </div>
              )}
            </section>

            {/* Docker Contexts & Disk Usage */}
            <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
              <section className="p-4 rounded-xl border border-theme-border bg-theme-bg/60 space-y-3">
                <div className="flex items-center justify-between">
                  <div className="flex items-center space-x-2">
                    <Server className="w-4 h-4 text-purple-400" />
                    <h3 className="font-bold text-theme-text">Docker Contexts</h3>
                  </div>
                  <button
                    onClick={loadDevOpsState}
                    disabled={isLoadingOps}
                    className="p-1 text-theme-muted hover:text-theme-text rounded"
                  >
                    <RefreshCw className={`w-3.5 h-3.5 ${isLoadingOps ? 'animate-spin' : ''}`} />
                  </button>
                </div>
                {contexts.length === 0 ? (
                  <p className="text-theme-muted">No Docker contexts reported (daemon offline or unavailable).</p>
                ) : (
                  <div className="space-y-2 font-mono">
                    {contexts.map((ctx) => (
                      <div key={ctx.name} className="p-2.5 rounded-lg border border-theme-border/60 bg-theme-card flex items-center justify-between">
                        <div className="min-w-0">
                          <div className="font-bold text-theme-text truncate">{ctx.name}</div>
                          <div className="text-[10px] text-theme-muted truncate">{ctx.dockerEndpoint}</div>
                        </div>
                        {ctx.current && (
                          <span className="px-2 py-0.5 rounded-full bg-emerald-500/15 text-emerald-400 text-[10px]">Active</span>
                        )}
                      </div>
                    ))}
                  </div>
                )}
              </section>

              <section className="p-4 rounded-xl border border-theme-border bg-theme-bg/60 space-y-3">
                <div className="flex items-center space-x-2">
                  <HardDrive className="w-4 h-4 text-emerald-400" />
                  <h3 className="font-bold text-theme-text">Docker Disk Usage</h3>
                </div>
                {diskUsage.length === 0 ? (
                  <p className="text-theme-muted">No disk metrics reported (Docker daemon offline).</p>
                ) : (
                  <div className="space-y-2 font-mono">
                    {diskUsage.map((item) => (
                      <div key={item.type} className="p-2.5 rounded-lg border border-theme-border/60 bg-theme-card flex items-center justify-between">
                        <div>
                          <div className="font-bold text-theme-text">{item.type}</div>
                          <div className="text-[10px] text-theme-muted">Count: {item.totalCount} (Active: {item.active})</div>
                        </div>
                        <div className="text-right">
                          <div className="font-bold text-theme-text">{item.size}</div>
                          <div className="text-[10px] text-amber-400">Reclaimable: {item.reclaimable}</div>
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </section>
            </div>
          </div>
        )}

      </div>
    </div>
  );
};
