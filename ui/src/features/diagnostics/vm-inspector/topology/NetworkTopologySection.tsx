import React from 'react';
import { Network, ArrowRight } from 'lucide-react';
import type { VMNetworkInfo } from '../../../../api';
import { ResourceYamlLink, type ResourceYamlTarget } from '../../../../components/ResourceYamlDrawer';

interface NetworkTopologySectionProps {
  vmNamespace: string;
  networks: VMNetworkInfo[];
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

export const NetworkTopologySection: React.FC<NetworkTopologySectionProps> = ({
  vmNamespace,
  networks,
  onViewResourceYaml,
}) => (
  <div className="bg-white rounded-xl border border-gray-200 shadow-sm p-4 space-y-3">
    <div className="flex items-center gap-2 text-xs font-semibold text-gray-700 uppercase">
      <Network className="h-4 w-4 text-teal-600" />
      Network Topology (NIC → Multus NAD → Bridge / VLAN → Guest IP)
    </div>
    {networks.length === 0 ? (
      <div className="text-xs text-gray-400 italic">No networks configured</div>
    ) : (
      <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
        {networks.map((n) => (
          <div
            key={n.name}
            className="p-3 rounded-lg bg-slate-50 border border-slate-200 flex items-center gap-2 flex-wrap text-xs"
          >
            <div className="bg-white rounded border border-gray-200 px-2.5 py-1.5">
              <div className="text-[10px] text-gray-400 uppercase">{n.type}</div>
              <div className="font-mono font-semibold text-gray-900">{n.name}</div>
            </div>
            {n.multusNetworkName && (
              <>
                <ArrowRight className="h-3.5 w-3.5 text-gray-400 shrink-0" />
                <div className="bg-white rounded border border-gray-200 px-2.5 py-1.5">
                  <div className="text-[10px] text-gray-400 uppercase">Multus NAD</div>
                  {(() => {
                    const parts = n.multusNetworkName.split('/');
                    const nadNs = parts.length === 2 ? parts[0] : vmNamespace;
                    const nadName = parts.length === 2 ? parts[1] : n.multusNetworkName;
                    const canViewNad =
                      n.nadStatus !== 'missing' &&
                      n.nadStatus !== 'not_collected' &&
                      n.nadExists !== false;
                    return (
                      <div
                        className={`font-mono font-medium ${
                          n.nadStatus === 'not_collected'
                            ? 'text-blue-700'
                            : n.nadStatus === 'missing' || n.nadExists === false
                            ? 'text-red-700'
                            : 'text-gray-900'
                        }`}
                      >
                        <ResourceYamlLink
                          target={{
                            resourceType: 'network-attachment-definitions.k8s.cni.cncf.io',
                            namespace: nadNs,
                            name: nadName,
                          }}
                          onOpen={canViewNad ? onViewResourceYaml : undefined}
                          className="font-medium"
                        >
                          {n.multusNetworkName}
                        </ResourceYamlLink>
                        {n.nadStatus === 'not_collected' ? ' (not collected)' : ''}
                        {n.nadStatus === 'missing' ? ' (missing)' : ''}
                      </div>
                    );
                  })()}
                  {(n.bridge || n.vlanID !== undefined) && (
                    <div className="text-[11px] text-gray-500 font-mono">
                      {n.bridge || '-'}
                      {n.vlanID !== undefined && n.vlanID !== null ? ` · VLAN ${n.vlanID}` : ''}
                    </div>
                  )}
                </div>
              </>
            )}
            {(n.ipAddress || n.mac) && (
              <>
                <ArrowRight className="h-3.5 w-3.5 text-gray-400 shrink-0" />
                <div className="bg-white rounded border border-gray-200 px-2.5 py-1.5 font-mono">
                  <div className="text-gray-900 font-medium">{n.ipAddress || '-'}</div>
                  {n.mac && <div className="text-[10px] text-gray-500">{n.mac}</div>}
                </div>
              </>
            )}
          </div>
        ))}
      </div>
    )}
  </div>
);
