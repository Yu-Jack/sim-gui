import { useCallback, useEffect, useRef, useState } from 'react';
import { httpClient } from '../../api/http';

interface AdminVersion {
  id: string;
  running: boolean | null;
  cpuMillicores?: number;
  memoryBytes?: number;
}

interface AdminWorkspace {
  name: string;
  runningCount: number | null;
  versions: AdminVersion[];
}

interface AdminUser {
  user: string;
  login?: string;
  workspaces: AdminWorkspace[];
  error?: boolean;
}

const INTERVALS = [5, 10, 15] as const;
const INTERVAL_KEY = 'sim-gui:admin-poll-seconds';

function readInterval(): number {
  try {
    const stored = Number(localStorage.getItem(INTERVAL_KEY));
    return INTERVALS.some((value) => value === stored) ? stored : 10;
  } catch {
    return 10;
  }
}

function formatCPU(millicores?: number) {
  return millicores === undefined ? 'unknown' : `${millicores}m`;
}

function formatMemory(bytes?: number) {
  if (bytes === undefined) return 'unknown';
  const mib = bytes / (1024 * 1024);
  return mib >= 1024 ? `${(mib / 1024).toFixed(1)} GiB` : `${Math.round(mib)} MiB`;
}

function branch(isLast: boolean) {
  return isLast ? '└── ' : '├── ';
}

function Row({ prefix, label, right, bold }: { prefix: string; label: React.ReactNode; right?: React.ReactNode; bold?: boolean }) {
  return (
    <div className="flex items-baseline justify-between gap-4 leading-7">
      <div className="min-w-0 whitespace-pre text-gray-400">
        {prefix}
        <span className={bold ? 'font-semibold text-gray-900' : 'text-gray-800'}>{label}</span>
      </div>
      {right && <div className="whitespace-nowrap">{right}</div>}
    </div>
  );
}

function VersionRow({ version, prefix }: { version: AdminVersion; prefix: string }) {
  let status: React.ReactNode;
  if (version.running === null) {
    status = <span className="text-amber-700">unknown</span>;
  } else if (version.running) {
    status = (
      <span className="inline-flex items-center gap-1.5 font-medium text-green-700">
        <span className="h-2 w-2 rounded-full bg-green-500" />
        running
      </span>
    );
  } else {
    status = <span className="text-gray-500">stopped</span>;
  }
  return (
    <Row
      prefix={prefix}
      label={version.id}
      right={
        <span className="flex items-baseline gap-5 text-sm">
          {version.running && (
            <span className="text-gray-600">
              CPU {formatCPU(version.cpuMillicores)} · Mem {formatMemory(version.memoryBytes)}
            </span>
          )}
          {status}
        </span>
      }
    />
  );
}

export default function Admin() {
  const [users, setUsers] = useState<AdminUser[] | null>(null);
  const [error, setError] = useState('');
  const [updatedAt, setUpdatedAt] = useState<Date | null>(null);
  const [seconds, setSeconds] = useState(readInterval);
  const loading = useRef(false);

  const load = useCallback(async () => {
    if (loading.current) return;
    loading.current = true;
    try {
      const response = await httpClient.get<AdminUser[]>('/admin/workspaces');
      setUsers(response.data);
      setUpdatedAt(new Date());
      setError('');
    } catch (err) {
      console.error('Failed to load administration data', err);
      setError('Unable to refresh administration data. Administrator authorization is required.');
    } finally {
      loading.current = false;
    }
  }, []);

  useEffect(() => {
    const run = async () => { await load(); };
    void run();
    const timer = setInterval(() => {
      if (!document.hidden) void load();
    }, seconds * 1000);
    return () => clearInterval(timer);
  }, [load, seconds]);

  const changeInterval = (value: number) => {
    setSeconds(value);
    try {
      localStorage.setItem(INTERVAL_KEY, String(value));
    } catch {
      // Ignore storage errors (e.g. private browsing)
    }
  };

  return (
    <section className="w-full max-w-4xl mx-auto p-6 space-y-5">
      <header className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold text-gray-900">Administration</h1>
          <p className="text-sm text-gray-500">Support-bundle simulators by user and workspace</p>
        </div>
        <div className="flex items-center gap-3 text-sm">
          <label className="flex items-center gap-2 text-gray-600">
            Auto refresh
            <select
              value={seconds}
              onChange={(event) => changeInterval(Number(event.target.value))}
              className="rounded-md border border-gray-300 px-2 py-1.5"
            >
              {INTERVALS.map((value) => (
                <option key={value} value={value}>{value}s</option>
              ))}
            </select>
          </label>
          <button onClick={() => void load()} className="px-3 py-1.5 border rounded hover:bg-gray-100">Refresh</button>
        </div>
      </header>

      {error && (
        <p role="alert" className="text-red-700">
          {error}{users && updatedAt ? ` Showing data from ${updatedAt.toLocaleTimeString()}.` : ''}
        </p>
      )}
      {!users && !error && <p role="status">Loading...</p>}
      {users && (
        <div className="bg-white shadow rounded-md p-5 font-mono text-sm overflow-x-auto">
          {users.length === 0 && <p className="text-gray-500">No users found.</p>}
          {users.map((user) => (
            <div key={user.user} className="mb-4 last:mb-0">
              <Row
                prefix=""
                label={user.login ? (
                  <>
                    {user.login} <span className="font-normal text-gray-400">({user.user})</span>
                  </>
                ) : user.user}
                bold
              />
              {user.error && <Row prefix="└── " label={<span className="text-amber-700">workspace data unavailable</span>} />}
              {!user.error && user.workspaces.length === 0 && <Row prefix="└── " label={<span className="text-gray-500">no workspaces</span>} />}
              {!user.error && user.workspaces.map((workspace, wi) => {
                const lastWorkspace = wi === user.workspaces.length - 1;
                const count = workspace.runningCount;
                return (
                  <div key={workspace.name}>
                    <Row
                      prefix={branch(lastWorkspace)}
                      label={workspace.name}
                      right={
                        <span className="text-sm text-gray-600">
                          {count === null ? 'running: unknown' : `${count} running`}
                        </span>
                      }
                    />
                    {workspace.versions.map((version, vi) => (
                      <VersionRow
                        key={version.id}
                        version={version}
                        prefix={(lastWorkspace ? '    ' : '│   ') + branch(vi === workspace.versions.length - 1)}
                      />
                    ))}
                  </div>
                );
              })}
            </div>
          ))}
          {updatedAt && <p className="mt-4 text-xs text-gray-400">Updated {updatedAt.toLocaleTimeString()}</p>}
        </div>
      )}
    </section>
  );
}
