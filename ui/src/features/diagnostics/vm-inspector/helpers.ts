import type { VMNetworkInfo } from '../../../api';

export function getRobustnessBadgeClass(robustness?: string, withBorder = false): string {
  const value = (robustness || '').toLowerCase();
  if (value === 'healthy') {
    return withBorder
      ? 'bg-green-100 text-green-800 border-green-200'
      : 'bg-green-100 text-green-800';
  }
  if (value === 'faulted') {
    return withBorder ? 'bg-red-100 text-red-800 border-red-200' : 'bg-red-100 text-red-800';
  }
  if (value === 'degraded') {
    return withBorder
      ? 'bg-yellow-100 text-yellow-800 border-yellow-200'
      : 'bg-yellow-100 text-yellow-800';
  }
  return withBorder ? 'bg-gray-100 text-gray-700 border-gray-200' : 'bg-gray-100 text-gray-700';
}

export interface ParsedMultusNad {
  namespace: string;
  name: string;
  canViewYaml: boolean;
}

export function parseMultusNad(
  network: VMNetworkInfo,
  defaultNamespace: string
): ParsedMultusNad | null {
  if (!network.multusNetworkName) return null;
  const slashIdx = network.multusNetworkName.indexOf('/');
  const namespace =
    slashIdx > 0 ? network.multusNetworkName.slice(0, slashIdx) : defaultNamespace;
  const name =
    slashIdx > 0 ? network.multusNetworkName.slice(slashIdx + 1) : network.multusNetworkName;
  const canViewYaml =
    network.nadStatus !== 'not_collected' &&
    network.nadStatus !== 'missing' &&
    network.nadExists !== false;
  return { namespace, name, canViewYaml };
}
