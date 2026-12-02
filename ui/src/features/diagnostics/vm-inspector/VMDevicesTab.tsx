import React from 'react';
import { CheckCircle2, AlertTriangle, ShieldCheck, ShieldAlert } from 'lucide-react';
import type { VMHostDeviceChain, VMDeviceChainNode } from '../../../api';
import { ResourceYamlLink, type ResourceYamlTarget } from '../../../components/ResourceYamlDrawer';

interface VMDevicesTabProps {
  hostDevices: VMHostDeviceChain[];
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

const renderDetailRows = (
  node: VMDeviceChainNode,
  roleLabel: string,
  roleBadgeClass: string,
  onViewResourceYaml?: (target: ResourceYamlTarget) => void
) => (
  <div className="rounded-lg border border-gray-200 bg-white overflow-hidden">
    <div className="px-3 py-2 bg-gray-50 border-b border-gray-200 flex flex-wrap items-center gap-2 text-xs">
      <span className={`px-2 py-0.5 rounded font-semibold text-[11px] ${roleBadgeClass}`}>{roleLabel}</span>
      <span className="font-mono font-semibold text-gray-900">{node.name}</span>
      <span className="px-1.5 py-0.5 rounded bg-gray-200/70 text-gray-700 font-mono text-[10px]">
        {node.kind}
      </span>
    </div>

    <div className="divide-y divide-gray-100 text-xs">
      {node.sriovGPU && (
        <div className="px-3 py-2 flex flex-wrap items-center justify-between gap-2">
          <div>
            <span className="text-[10px] uppercase font-semibold text-gray-400 mr-2">SRIOVGPUDevice</span>
            <ResourceYamlLink
              target={{ resourceType: 'sriovgpudevices.devices.harvesterhci.io', name: node.sriovGPU.name }}
              onOpen={!node.sriovGPU.missing ? onViewResourceYaml : undefined}
              className="font-mono font-medium text-gray-900"
            />
          </div>
          <div className="flex flex-wrap gap-2 text-[11px] text-gray-600 font-mono">
            {node.sriovGPU.missing ? (
              <span className="text-red-700 font-sans font-medium">Missing</span>
            ) : (
              <>
                {node.sriovGPU.nodeName && <span>node={node.sriovGPU.nodeName}</span>}
                {node.sriovGPU.address && <span>addr={node.sriovGPU.address}</span>}
                <span>enabled={String(node.sriovGPU.enabled)}</span>
                <span>vfs={node.sriovGPU.vfCount ?? 0}</span>
              </>
            )}
          </div>
        </div>
      )}

      {node.sriovNetwork && (
        <div className="px-3 py-2 flex flex-wrap items-center justify-between gap-2">
          <div>
            <span className="text-[10px] uppercase font-semibold text-gray-400 mr-2">SRIOVNetworkDevice</span>
            <ResourceYamlLink
              target={{ resourceType: 'sriovnetworkdevices.devices.harvesterhci.io', name: node.sriovNetwork.name }}
              onOpen={!node.sriovNetwork.missing ? onViewResourceYaml : undefined}
              className="font-mono font-medium text-gray-900"
            />
          </div>
          <div className="flex flex-wrap gap-2 text-[11px] text-gray-600 font-mono">
            {node.sriovNetwork.missing ? (
              <span className="text-red-700 font-sans font-medium">Missing</span>
            ) : (
              <>
                {node.sriovNetwork.interfaceName && <span>iface={node.sriovNetwork.interfaceName}</span>}
                {node.sriovNetwork.nodeName && <span>node={node.sriovNetwork.nodeName}</span>}
                {node.sriovNetwork.address && <span>addr={node.sriovNetwork.address}</span>}
                <span>numVFs={node.sriovNetwork.numVFs}</span>
                {node.sriovNetwork.status && <span>status={node.sriovNetwork.status}</span>}
              </>
            )}
          </div>
        </div>
      )}

      {node.vgpu && (
        <div className="px-3 py-2 flex flex-wrap items-center justify-between gap-2">
          <div>
            <span className="text-[10px] uppercase font-semibold text-gray-400 mr-2">VGPUDevice</span>
            <ResourceYamlLink
              target={{ resourceType: 'vgpudevices.devices.harvesterhci.io', name: node.vgpu.name }}
              onOpen={!node.vgpu.missing ? onViewResourceYaml : undefined}
              className="font-mono font-medium text-gray-900"
            />
          </div>
          <div className="flex flex-wrap gap-2 text-[11px] text-gray-600 font-mono">
            {node.vgpu.missing ? (
              <span className="text-red-700 font-sans font-medium">Missing</span>
            ) : (
              <>
                {(node.vgpu.configuredVGPUTypeName || node.vgpu.vgpuTypeName) && (
                  <span>type={node.vgpu.configuredVGPUTypeName || node.vgpu.vgpuTypeName}</span>
                )}
                {node.vgpu.vgpuStatus && <span>status={node.vgpu.vgpuStatus}</span>}
                {node.vgpu.uuid && <span>uuid={node.vgpu.uuid}</span>}
                {node.vgpu.address && <span>addr={node.vgpu.address}</span>}
              </>
            )}
          </div>
        </div>
      )}

      {node.pciDevice && (
        <div className="px-3 py-2 flex flex-wrap items-center justify-between gap-2">
          <div>
            <span className="text-[10px] uppercase font-semibold text-gray-400 mr-2">PCIDevice</span>
            <ResourceYamlLink
              target={{ resourceType: 'pcidevices.devices.harvesterhci.io', name: node.pciDevice.name }}
              onOpen={!node.pciDevice.missing ? onViewResourceYaml : undefined}
              className="font-mono font-medium text-gray-900"
            />
            {node.pciDevice.description && (
              <div className="text-[11px] text-gray-500 mt-0.5">{node.pciDevice.description}</div>
            )}
          </div>
          <div className="flex flex-wrap gap-2 text-[11px] text-gray-600 font-mono">
            {node.pciDevice.missing ? (
              <span className="text-red-700 font-sans font-medium">Missing</span>
            ) : (
              <>
                {node.pciDevice.address && <span>addr={node.pciDevice.address}</span>}
                {node.pciDevice.vendorID && node.pciDevice.deviceID && (
                  <span>id={node.pciDevice.vendorID}:{node.pciDevice.deviceID}</span>
                )}
                {node.pciDevice.iommuGroup && <span>iommu={node.pciDevice.iommuGroup}</span>}
                {node.pciDevice.kernelDriverInUse && <span>driver={node.pciDevice.kernelDriverInUse}</span>}
                {node.pciDevice.overrideResourceName && (
                  <span>override={node.pciDevice.overrideResourceName}</span>
                )}
              </>
            )}
          </div>
        </div>
      )}

      {node.pciDeviceClaim && (
        <div className="px-3 py-2 flex flex-wrap items-center justify-between gap-2">
          <div>
            <span className="text-[10px] uppercase font-semibold text-gray-400 mr-2">PCIDeviceClaim</span>
            <ResourceYamlLink
              target={{ resourceType: 'pcideviceclaims.devices.harvesterhci.io', name: node.pciDeviceClaim.name }}
              onOpen={!node.pciDeviceClaim.missing ? onViewResourceYaml : undefined}
              className="font-mono font-medium text-gray-900"
            />
          </div>
          <div className="flex flex-wrap gap-2 text-[11px] text-gray-600 font-mono">
            {node.pciDeviceClaim.missing ? (
              <span className="text-red-700 font-sans font-medium">Missing</span>
            ) : (
              <>
                <span className={node.pciDeviceClaim.passthroughEnabled ? 'text-green-700' : 'text-red-700'}>
                  passthrough={String(node.pciDeviceClaim.passthroughEnabled)}
                </span>
                {node.pciDeviceClaim.userName && <span>user={node.pciDeviceClaim.userName}</span>}
                {node.pciDeviceClaim.skipVFIOBinding && <span>skipVFIO=true</span>}
                {node.pciDeviceClaim.disableResourcePooling && <span>disablePooling=true</span>}
                {node.pciDeviceClaim.ownerKinds && node.pciDeviceClaim.ownerKinds.length > 0 && (
                  <span>owners=[{node.pciDeviceClaim.ownerKinds.join(',')}]</span>
                )}
              </>
            )}
          </div>
        </div>
      )}

      {node.usbDevice && (
        <div className="px-3 py-2 flex flex-wrap items-center justify-between gap-2">
          <div>
            <span className="text-[10px] uppercase font-semibold text-gray-400 mr-2">USBDevice</span>
            <ResourceYamlLink
              target={{ resourceType: 'usbdevices.devices.harvesterhci.io', name: node.usbDevice.name }}
              onOpen={!node.usbDevice.missing ? onViewResourceYaml : undefined}
              className="font-mono font-medium text-gray-900"
            />
            {node.usbDevice.description && (
              <div className="text-[11px] text-gray-500 mt-0.5">{node.usbDevice.description}</div>
            )}
          </div>
          <div className="flex flex-wrap gap-2 text-[11px] text-gray-600 font-mono">
            {node.usbDevice.missing ? (
              <span className="text-red-700 font-sans font-medium">Missing</span>
            ) : (
              <>
                {node.usbDevice.vendorID && node.usbDevice.productID && (
                  <span>id={node.usbDevice.vendorID}:{node.usbDevice.productID}</span>
                )}
                {node.usbDevice.devicePath && <span>path={node.usbDevice.devicePath}</span>}
                <span>enabled={String(node.usbDevice.enabled)}</span>
                {node.usbDevice.status && (
                  <span className={node.usbDevice.status === 'orphaned' ? 'text-red-700' : ''}>
                    status={node.usbDevice.status}
                  </span>
                )}
              </>
            )}
          </div>
        </div>
      )}

      {node.usbDeviceClaim && (
        <div className="px-3 py-2 flex flex-wrap items-center justify-between gap-2">
          <div>
            <span className="text-[10px] uppercase font-semibold text-gray-400 mr-2">USBDeviceClaim</span>
            <ResourceYamlLink
              target={{ resourceType: 'usbdeviceclaims.devices.harvesterhci.io', name: node.usbDeviceClaim.name }}
              onOpen={!node.usbDeviceClaim.missing ? onViewResourceYaml : undefined}
              className="font-mono font-medium text-gray-900"
            />
          </div>
          <div className="flex flex-wrap gap-2 text-[11px] text-gray-600 font-mono">
            {node.usbDeviceClaim.missing ? (
              <span className="text-red-700 font-sans font-medium">Missing</span>
            ) : (
              <>
                {node.usbDeviceClaim.userName && <span>user={node.usbDeviceClaim.userName}</span>}
                {node.usbDeviceClaim.nodeName && <span>node={node.usbDeviceClaim.nodeName}</span>}
                {node.usbDeviceClaim.pciAddress && <span>pci={node.usbDeviceClaim.pciAddress}</span>}
              </>
            )}
          </div>
        </div>
      )}

      {!node.sriovGPU &&
        !node.sriovNetwork &&
        !node.vgpu &&
        !node.pciDevice &&
        !node.pciDeviceClaim &&
        !node.usbDevice &&
        !node.usbDeviceClaim && (
          <div className="px-3 py-2 text-gray-500 italic">No matching device CRDs found.</div>
        )}
    </div>
  </div>
);

export const VMDevicesTab: React.FC<VMDevicesTabProps> = ({ hostDevices, onViewResourceYaml }) => {
  if (hostDevices.length === 0) {
    return (
      <div className="p-8 text-center text-sm text-gray-500">
        No hostDevices or GPUs configured on this VM.
      </div>
    );
  }

  return (
    <div className="p-4 space-y-4 bg-slate-50/50">
      {hostDevices.map((d, idx) => {
        const allocatedDiffers =
          d.allocationMatchesSpec === false && (d.allocatedChains?.length ?? 0) > 0;
        const matchesSpec = d.allocationMatchesSpec === true;

        return (
          <div key={`${d.specType}-${d.specName}-${idx}`} className="space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
              <div className="flex flex-wrap items-center gap-2">
                <span className="px-2 py-0.5 rounded bg-indigo-100 text-indigo-800 font-semibold uppercase text-[10px]">
                  {d.specType}
                </span>
                <span className="font-mono font-semibold text-gray-900">{d.deviceName || '-'}</span>
                <span className="text-gray-500 font-mono">spec={d.specName}</span>
                {d.allocatedDevices && d.allocatedDevices.length > 0 && (
                  <span className="text-emerald-800 font-mono">
                    allocated={d.allocatedDevices.join(', ')}
                  </span>
                )}
              </div>

              <div className="flex flex-wrap items-center gap-1.5 text-[11px]">
                {matchesSpec && (
                  <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded bg-green-100 text-green-800 font-medium">
                    <CheckCircle2 className="h-3 w-3" /> Spec = Allocated
                  </span>
                )}
                {allocatedDiffers && (
                  <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded bg-blue-100 text-blue-800 font-medium">
                    <AlertTriangle className="h-3 w-3" /> Pooled (Spec ≠ Allocated)
                  </span>
                )}
                {typeof d.permittedInKubeVirt === 'boolean' && (
                  <ResourceYamlLink
                    target={{
                      resourceType: 'kubevirts.kubevirt.io',
                      namespace: 'harvester-system',
                      name: 'kubevirt',
                    }}
                    onOpen={onViewResourceYaml}
                    className={`inline-flex items-center gap-1 px-2 py-0.5 rounded font-medium ${
                      d.permittedInKubeVirt
                        ? 'bg-emerald-50 text-emerald-800 border border-emerald-200'
                        : 'bg-red-100 text-red-800 border border-red-200'
                    }`}
                  >
                    {d.permittedInKubeVirt ? (
                      <ShieldCheck className="h-3 w-3" />
                    ) : (
                      <ShieldAlert className="h-3 w-3" />
                    )}
                    {d.permittedInKubeVirt ? 'KubeVirt Permitted' : 'Not Permitted in KubeVirt'}
                  </ResourceYamlLink>
                )}
              </div>
            </div>

            {d.specChain &&
              renderDetailRows(
                d.specChain,
                matchesSpec ? 'Spec & Allocated' : 'Spec Requested',
                matchesSpec ? 'bg-emerald-100 text-emerald-800' : 'bg-indigo-100 text-indigo-800',
                onViewResourceYaml
              )}

            {allocatedDiffers &&
              d.allocatedChains?.map((ac) => (
                <React.Fragment key={`alloc-detail-${ac.name}`}>
                  {renderDetailRows(
                    ac,
                    'Actual Allocated',
                    'bg-emerald-100 text-emerald-800',
                    onViewResourceYaml
                  )}
                </React.Fragment>
              ))}
          </div>
        );
      })}
    </div>
  );
};
