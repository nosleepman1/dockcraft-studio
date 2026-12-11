import React, { useState, useEffect } from 'react';
import {
  Activity,
  RotateCw,
  Square,
  Play,
  Terminal,
  Cpu,
  HardDrive,
  Loader2,
  RefreshCw,
  X
} from 'lucide-react';
import { api, ContainerStat, ContainerSummary } from '../../api/client';
import { toast } from '../ui/Toast';

export const ContainerMetricsView: React.FC = () => {
  const [stats, setStats] = useState<ContainerStat[]>([]);
  const [containers, setContainers] = useState<ContainerSummary[]>([]);
  const [isLoading, setIsLoading] = useState(false);
  const [busyAction, setBusyAction] = useState<string | null>(null);
  const [selectedLogContainer, setSelectedLogContainer] = useState<string | null>(null);
  const [containerLogs, setContainerLogs] = useState<string>('');
  const [isLoadingLogs, setIsLoadingLogs] = useState(false);

  const fetchMetrics = async () => {
    try {
      const [statsData, allContainers] = await Promise.all([
        api.getContainerStats(),
        api.listAllContainers()
      ]);
      setStats(statsData);
      setContainers(allContainers);
    } catch (_) {}
  };

  useEffect(() => {
    fetchMetrics();
    const interval = setInterval(fetchMetrics, 3000);
    return () => clearInterval(interval);
  }, []);

  const handleAction = async (name: string, action: 'restart' | 'stop' | 'start') => {
    setBusyAction(`${action}:${name}`);
    try {
      if (action === 'restart') {
        await api.restartContainer(name);
        toast.success('Container Restarted', name);
      } else if (action === 'stop') {
        await api.stopContainer(name);
        toast.info('Container Stopped', name);
      } else {
        await api.startContainer(name);
        toast.success('Container Started', name);
      }
      await fetchMetrics();
    } catch (err: any) {
      toast.error(`Container ${action} Failed`, err.message || String(err));
    } finally {
      setBusyAction(null);
    }
  };

  const handleOpenLogs = async (name: string) => {
    setSelectedLogContainer(name);
    setIsLoadingLogs(true);
    try {
      const res = await api.getContainerLogs(name);
      setContainerLogs(res.logs || '(no logs available)');
    } catch (err: any) {
      setContainerLogs(`Error loading logs: ${err.message || String(err)}`);
    } finally {
      setIsLoadingLogs(false);
    }
  };

  const stoppedContainers = containers.filter(
    (c) => c.state !== 'running' && !stats.some((s) => s.name === c.name)
  );

  return (
    <div className="space-y-4 text-xs font-mono select-none">

      {/* Metrics Bar Header */}
      <div className="flex items-center justify-between pb-2 border-b border-theme-border/60">
        <div className="flex items-center space-x-2">
          <Activity className="w-4 h-4 text-emerald-400 animate-pulse" />
          <span className="font-bold text-theme-text text-xs">
            Active Containers ({stats.length}) {stoppedContainers.length > 0 ? `• Stopped (${stoppedContainers.length})` : ''}
          </span>
        </div>

        <button
          onClick={() => {
            setIsLoading(true);
            fetchMetrics().finally(() => setIsLoading(false));
          }}
          className="p-1 text-theme-muted hover:text-theme-text hover:bg-theme-hover rounded transition-colors"
          title="Refresh metrics"
        >
          <RefreshCw className={`w-3.5 h-3.5 ${isLoading ? 'animate-spin' : ''}`} />
        </button>
      </div>

      {/* Focused Container Logs Drawer */}
      {selectedLogContainer && (
        <div className="rounded-xl border border-theme-border bg-theme-bg overflow-hidden">
          <div className="px-3 py-2 bg-theme-header border-b border-theme-border flex items-center justify-between">
            <div className="flex items-center space-x-2">
              <Terminal className="w-3.5 h-3.5 text-cyan-400" />
              <span className="font-bold text-theme-text">Logs: {selectedLogContainer}</span>
            </div>
            <div className="flex items-center space-x-1">
              <button
                onClick={() => handleOpenLogs(selectedLogContainer)}
                className="p-1 text-theme-muted hover:text-theme-text rounded"
                title="Refresh container logs"
              >
                <RefreshCw className={`w-3 h-3 ${isLoadingLogs ? 'animate-spin' : ''}`} />
              </button>
              <button
                onClick={() => setSelectedLogContainer(null)}
                className="p-1 text-theme-muted hover:text-theme-text rounded"
                title="Close logs"
              >
                <X className="w-3.5 h-3.5" />
              </button>
            </div>
          </div>
          <pre className="p-3 max-h-40 overflow-y-auto text-[11px] text-theme-text/90 whitespace-pre-wrap select-text custom-scrollbar">
            {isLoadingLogs ? 'Loading logs...' : containerLogs}
          </pre>
        </div>
      )}

      {/* Grid of Active & Stopped Containers */}
      {stats.length === 0 && stoppedContainers.length === 0 ? (
        <div className="py-8 text-center text-theme-muted text-xs">
          No live container stats detected. Deploy your stack to see real-time CPU &amp; RAM metrics.
        </div>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-3">
          {stats.map((c) => {
            const cpuVal = parseFloat(c.cpuPerc.replace('%', '')) || 0;
            const memVal = parseFloat(c.memPerc.replace('%', '')) || 0;
            const isRestarting = busyAction === `restart:${c.name}`;
            const isStopping = busyAction === `stop:${c.name}`;

            return (
              <div
                key={c.id || c.name}
                className="p-3.5 rounded-xl bg-theme-bg/90 border border-theme-border shadow-sm space-y-3"
              >
                <div className="flex items-center justify-between gap-2">
                  <div className="flex items-center space-x-2 min-w-0">
                    <span className="w-2 h-2 rounded-full bg-emerald-400 shrink-0 shadow-sm shadow-emerald-500/50" />
                    <span className="font-bold text-theme-text text-xs truncate">{c.name}</span>
                  </div>

                  <div className="flex items-center space-x-1 shrink-0">
                    <button
                      onClick={() => handleOpenLogs(c.name)}
                      title="Inspect container logs"
                      className="p-1 rounded text-theme-muted hover:text-cyan-400 hover:bg-theme-hover transition-colors"
                    >
                      <Terminal className="w-3 h-3" />
                    </button>
                    <button
                      onClick={() => handleAction(c.name, 'restart')}
                      disabled={!!busyAction}
                      title="Restart container"
                      className="p-1 rounded text-theme-muted hover:text-theme-text hover:bg-theme-hover transition-colors"
                    >
                      {isRestarting ? (
                        <Loader2 className="w-3 h-3 animate-spin text-theme-accent" />
                      ) : (
                        <RotateCw className="w-3 h-3" />
                      )}
                    </button>
                    <button
                      onClick={() => handleAction(c.name, 'stop')}
                      disabled={!!busyAction}
                      title="Stop container"
                      className="p-1 rounded text-theme-muted hover:text-red-400 hover:bg-red-500/10 transition-colors"
                    >
                      {isStopping ? (
                        <Loader2 className="w-3 h-3 animate-spin text-red-400" />
                      ) : (
                        <Square className="w-3 h-3" />
                      )}
                    </button>
                  </div>
                </div>

                {/* CPU Progress Bar */}
                <div className="space-y-1">
                  <div className="flex items-center justify-between text-[10px] text-theme-muted">
                    <span className="flex items-center gap-1">
                      <Cpu className="w-3 h-3 text-cyan-400" /> CPU Usage
                    </span>
                    <strong className="text-theme-text">{c.cpuPerc || '0%'}</strong>
                  </div>
                  <div className="w-full h-1.5 bg-theme-hover rounded-full overflow-hidden">
                    <div
                      className={`h-full rounded-full transition-all duration-500 ${
                        cpuVal > 80 ? 'bg-red-500' : cpuVal > 40 ? 'bg-amber-400' : 'bg-cyan-400'
                      }`}
                      style={{ width: `${Math.min(100, Math.max(5, cpuVal))}%` }}
                    />
                  </div>
                </div>

                {/* Memory Progress Bar */}
                <div className="space-y-1">
                  <div className="flex items-center justify-between text-[10px] text-theme-muted">
                    <span className="flex items-center gap-1">
                      <HardDrive className="w-3 h-3 text-purple-400" /> Memory
                    </span>
                    <strong className="text-theme-text">{c.memUsage || '0B'} ({c.memPerc || '0%'})</strong>
                  </div>
                  <div className="w-full h-1.5 bg-theme-hover rounded-full overflow-hidden">
                    <div
                      className={`h-full rounded-full transition-all duration-500 ${
                        memVal > 85 ? 'bg-red-500' : memVal > 60 ? 'bg-amber-400' : 'bg-purple-400'
                      }`}
                      style={{ width: `${Math.min(100, Math.max(5, memVal))}%` }}
                    />
                  </div>
                </div>

                {/* Network & I/O Footer */}
                <div className="pt-2 border-t border-theme-border/40 flex items-center justify-between text-[9px] text-theme-muted">
                  <span>Net I/O: <strong className="text-theme-text">{c.netIO || '0B / 0B'}</strong></span>
                  <span>PIDs: <strong className="text-theme-text">{c.pids || '1'}</strong></span>
                </div>
              </div>
            );
          })}

          {/* Stopped Containers */}
          {stoppedContainers.map((c) => {
            const isStarting = busyAction === `start:${c.name}`;
            return (
              <div
                key={c.id || c.name}
                className="p-3.5 rounded-xl bg-theme-bg/50 border border-theme-border/70 opacity-85 space-y-2"
              >
                <div className="flex items-center justify-between gap-2">
                  <div className="flex items-center space-x-2 min-w-0">
                    <span className="w-2 h-2 rounded-full bg-slate-500 shrink-0" />
                    <span className="font-bold text-theme-text text-xs truncate">{c.name}</span>
                  </div>
                  <div className="flex items-center space-x-1 shrink-0">
                    <button
                      onClick={() => handleOpenLogs(c.name)}
                      title="Inspect container logs"
                      className="p-1 rounded text-theme-muted hover:text-cyan-400 hover:bg-theme-hover transition-colors"
                    >
                      <Terminal className="w-3 h-3" />
                    </button>
                    <button
                      onClick={() => handleAction(c.name, 'start')}
                      disabled={!!busyAction}
                      title="Start container"
                      className="p-1 rounded text-emerald-400 hover:bg-emerald-500/10 transition-colors"
                    >
                      {isStarting ? <Loader2 className="w-3 h-3 animate-spin" /> : <Play className="w-3 h-3" />}
                    </button>
                  </div>
                </div>
                <div className="text-[10px] text-theme-muted truncate">{c.image}</div>
                <div className="text-[10px] text-amber-400">{c.status || c.state}</div>
              </div>
            );
          })}
        </div>
      )}

    </div>
  );
};
