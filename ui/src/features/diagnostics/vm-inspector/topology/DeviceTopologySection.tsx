import React from 'react';
import {
  Cpu,
  ArrowRight,
  CheckCircle2,
  AlertTriangle,
  ShieldCheck,
  ShieldAlert,
  Usb,
  Network,
  Layers,
} from 'lucide-react';
import type { VMHostDeviceChain, VMDeviceChainNode, VMDeviceChainKind } from '../../../../api';
import { ResourceYamlLink, type ResourceYamlTarget } from '../../../../components/ResourceYamlDrawer';

interface DeviceTopologySectionProps {
  hostDevices: VMHostDeviceChain[];
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

const KIND_LABELS: Record<VMDeviceChainKind, string> = {
  'sriov-vgpu': 'SR-IOV vGPU',
  'sriov-network': 'SR-IOV Network',
  pci: 'PCI Passthrough',
  usb: 'USB Passthrough',
  'legacy-vgpu': 'Legacy vGPU (mdev)',
  unknown: 'Unmanaged / Unknown',
};

const renderChainRow = (
  node: VMDeviceChainNode,
  roleLabel: string,
  roleBadgeClass: string,
  onViewResourceYaml?: (target: ResourceYamlTarget) => void
) => {
  const steps: React.ReactNode[] = [];

  if (node.sriovGPU) {
    const sg = node.sriovGPU;
    steps.push(
      <div
        key={`sriovgpu-${sg.name}`}
        className={`min-w-[185px] bg-white rounded-lg border p-2.5 text-xs space-y-1 ${
          sg.missing || !sg.enabled ? 'border-amber-300 bg-amber-50/40' : 'border-gray-200'
        }`}
      >
        <div className="flex items-center justify-between gap-2">
          <span className="text-[10px] uppercase text-gray-400 font-semibold inline-flex items-center gap-1">
            <Layers className="h-3 w-3" /> SRIOVGPUDevice
          </span>
          <span
            className={`px-1.5 py-0.5 rounded text-[10px] font-medium ${
              sg.missing
                ? 'bg-red-100 text-red-800'
                : sg.enabled
                ? 'bg-green-100 text-green-800'
                : 'bg-amber-100 text-amber-800'
            }`}
          >
            {sg.missing ? 'Missing' : sg.enabled ? 'Enabled' : 'Disabled'}
          </span>
        </div>
        <div className="font-mono font-medium text-gray-900 break-all">
          <ResourceYamlLink
            target={{ resourceType: 'sriovgpudevices.devices.harvesterhci.io', name: sg.name }}
            onOpen={!sg.missing ? onViewResourceYaml : undefined}
            className="font-medium text-gray-900 break-all"
          />
        </div>
        {!sg.missing && (
          <div className="text-[11px] text-gray-600 flex flex-wrap gap-1.5">
            {sg.address && <span className="font-mono bg-gray-100 px-1.5 py-0.5 rounded">{sg.address}</span>}
            {typeof sg.vfCount === 'number' && sg.vfCount > 0 && (
              <span className="font-mono bg-indigo-50 text-indigo-700 px-1.5 py-0.5 rounded">
                {sg.vfCount} VFs
              </span>
            )}
          </div>
        )}
      </div>
    );
  }

  if (node.sriovNetwork) {
    const sn = node.sriovNetwork;
    const isHealthy = !sn.missing && sn.numVFs > 0 && (!sn.status || sn.status === 'sriovNetworkDeviceEnabled');
    steps.push(
      <div
        key={`sriovnet-${sn.name}`}
        className={`min-w-[185px] bg-white rounded-lg border p-2.5 text-xs space-y-1 ${
          isHealthy ? 'border-gray-200' : 'border-amber-300 bg-amber-50/40'
        }`}
      >
        <div className="flex items-center justify-between gap-2">
          <span className="text-[10px] uppercase text-gray-400 font-semibold inline-flex items-center gap-1">
            <Network className="h-3 w-3" /> SRIOVNetworkDevice
          </span>
          <span
            className={`px-1.5 py-0.5 rounded text-[10px] font-medium ${
              sn.missing
                ? 'bg-red-100 text-red-800'
                : isHealthy
                ? 'bg-green-100 text-green-800'
                : 'bg-amber-100 text-amber-800'
            }`}
          >
            {sn.missing ? 'Missing' : isHealthy ? 'Enabled' : sn.status || 'Disabled'}
          </span>
        </div>
        <div className="font-mono font-medium text-gray-900 break-all">
          <ResourceYamlLink
            target={{ resourceType: 'sriovnetworkdevices.devices.harvesterhci.io', name: sn.name }}
            onOpen={!sn.missing ? onViewResourceYaml : undefined}
            className="font-medium text-gray-900 break-all"
          />
        </div>
        {!sn.missing && (
          <div className="text-[11px] text-gray-600 flex flex-wrap gap-1.5">
            {sn.interfaceName && (
              <span className="font-mono bg-sky-50 text-sky-800 px-1.5 py-0.5 rounded">{sn.interfaceName}</span>
            )}
            {sn.address && <span className="font-mono bg-gray-100 px-1.5 py-0.5 rounded">{sn.address}</span>}
            <span className="font-mono bg-indigo-50 text-indigo-700 px-1.5 py-0.5 rounded">
              numVFs: {sn.numVFs}
            </span>
          </div>
        )}
      </div>
    );
  }

  if (node.vgpu) {
    const vg = node.vgpu;
    const configured = !vg.missing && vg.enabled && vg.vgpuStatus === 'vGPUConfigured';
    steps.push(
      <div
        key={`vgpu-${vg.name}`}
        className={`min-w-[185px] bg-white rounded-lg border p-2.5 text-xs space-y-1 ${
          configured ? 'border-gray-200' : 'border-amber-300 bg-amber-50/40'
        }`}
      >
        <div className="flex items-center justify-between gap-2">
          <span className="text-[10px] uppercase text-gray-400 font-semibold">VGPUDevice</span>
          <span
            className={`px-1.5 py-0.5 rounded text-[10px] font-medium ${
              vg.missing
                ? 'bg-red-100 text-red-800'
                : configured
                ? 'bg-green-100 text-green-800'
                : 'bg-amber-100 text-amber-800'
            }`}
          >
            {vg.missing ? 'Missing' : vg.vgpuStatus || (vg.enabled ? 'Enabled' : 'Disabled')}
          </span>
        </div>
        <div className="font-mono font-medium text-gray-900 break-all">
          <ResourceYamlLink
            target={{ resourceType: 'vgpudevices.devices.harvesterhci.io', name: vg.name }}
            onOpen={!vg.missing ? onViewResourceYaml : undefined}
            className="font-medium text-gray-900 break-all"
          />
        </div>
        {!vg.missing && (
          <div className="text-[11px] text-gray-600 flex flex-wrap gap-1.5">
            {(vg.configuredVGPUTypeName || vg.vgpuTypeName) && (
              <span className="font-mono bg-purple-50 text-purple-800 px-1.5 py-0.5 rounded">
                {vg.configuredVGPUTypeName || vg.vgpuTypeName}
              </span>
            )}
            {vg.uuid && <span className="font-mono bg-gray-100 px-1.5 py-0.5 rounded">uuid: {vg.uuid}</span>}
          </div>
        )}
      </div>
    );
  }

  if (node.pciDevice) {
    const pci = node.pciDevice;
    steps.push(
      <div
        key={`pci-${pci.name}`}
        className={`min-w-[190px] bg-white rounded-lg border p-2.5 text-xs space-y-1 ${
          pci.missing ? 'border-amber-300 bg-amber-50/40' : 'border-gray-200'
        }`}
      >
        <div className="flex items-center justify-between gap-2">
          <span className="text-[10px] uppercase text-gray-400 font-semibold">PCIDevice</span>
          {pci.missing ? (
            <span className="px-1.5 py-0.5 rounded text-[10px] font-medium bg-red-100 text-red-800">Missing</span>
          ) : (
            pci.iommuGroup && (
              <span className="px-1.5 py-0.5 rounded text-[10px] font-mono bg-gray-100 text-gray-700">
                IOMMU {pci.iommuGroup}
              </span>
            )
          )}
        </div>
        <div className="font-mono font-medium text-gray-900 break-all">
          <ResourceYamlLink
            target={{ resourceType: 'pcidevices.devices.harvesterhci.io', name: pci.name }}
            onOpen={!pci.missing ? onViewResourceYaml : undefined}
            className="font-medium text-gray-900 break-all"
          />
        </div>
        {!pci.missing && (
          <div className="text-[11px] text-gray-600 flex flex-wrap gap-1.5">
            {pci.address && <span className="font-mono bg-gray-100 px-1.5 py-0.5 rounded">{pci.address}</span>}
            {pci.kernelDriverInUse && (
              <span className="font-mono bg-slate-100 text-slate-700 px-1.5 py-0.5 rounded">
                drv: {pci.kernelDriverInUse}
              </span>
            )}
            {pci.vendorID && pci.deviceID && (
              <span className="font-mono bg-gray-100 px-1.5 py-0.5 rounded">
                {pci.vendorID}:{pci.deviceID}
              </span>
            )}
          </div>
        )}
      </div>
    );
  }

  if (node.pciDeviceClaim) {
    const claim = node.pciDeviceClaim;
    const healthy = !claim.missing && claim.passthroughEnabled;
    steps.push(
      <div
        key={`pciclaim-${claim.name}`}
        className={`min-w-[190px] bg-white rounded-lg border p-2.5 text-xs space-y-1 ${
          healthy ? 'border-gray-200' : 'border-red-300 bg-red-50/40'
        }`}
      >
        <div className="flex items-center justify-between gap-2">
          <span className="text-[10px] uppercase text-gray-400 font-semibold">PCIDeviceClaim</span>
          <span
            className={`px-1.5 py-0.5 rounded text-[10px] font-medium ${
              claim.missing
                ? 'bg-red-100 text-red-800'
                : claim.passthroughEnabled
                ? 'bg-green-100 text-green-800'
                : 'bg-red-100 text-red-800'
            }`}
          >
            {claim.missing ? 'Missing' : claim.passthroughEnabled ? 'Passthrough On' : 'Passthrough Off'}
          </span>
        </div>
        <div className="font-mono font-medium text-gray-900 break-all">
          <ResourceYamlLink
            target={{ resourceType: 'pcideviceclaims.devices.harvesterhci.io', name: claim.name }}
            onOpen={!claim.missing ? onViewResourceYaml : undefined}
            className="font-medium text-gray-900 break-all"
          />
        </div>
        {!claim.missing && (
          <div className="text-[11px] text-gray-600 flex flex-wrap gap-1.5">
            {claim.userName && <span className="bg-gray-100 px-1.5 py-0.5 rounded">user: {claim.userName}</span>}
            {claim.skipVFIOBinding && (
              <span className="bg-sky-50 text-sky-800 px-1.5 py-0.5 rounded">skip-vfio</span>
            )}
            {claim.disableResourcePooling && (
              <span className="bg-purple-50 text-purple-800 px-1.5 py-0.5 rounded">no-pooling</span>
            )}
          </div>
        )}
      </div>
    );
  }

  if (node.usbDevice) {
    const usb = node.usbDevice;
    const isOrphaned = usb.status === 'orphaned';
    const healthy = !usb.missing && usb.enabled && !isOrphaned;
    steps.push(
      <div
        key={`usb-${usb.name}`}
        className={`min-w-[190px] bg-white rounded-lg border p-2.5 text-xs space-y-1 ${
          healthy ? 'border-gray-200' : isOrphaned ? 'border-red-300 bg-red-50/40' : 'border-amber-300 bg-amber-50/40'
        }`}
      >
        <div className="flex items-center justify-between gap-2">
          <span className="text-[10px] uppercase text-gray-400 font-semibold inline-flex items-center gap-1">
            <Usb className="h-3 w-3" /> USBDevice
          </span>
          <span
            className={`px-1.5 py-0.5 rounded text-[10px] font-medium ${
              usb.missing || isOrphaned
                ? 'bg-red-100 text-red-800'
                : usb.enabled
                ? 'bg-green-100 text-green-800'
                : 'bg-amber-100 text-amber-800'
            }`}
          >
            {usb.missing ? 'Missing' : isOrphaned ? 'Orphaned' : usb.enabled ? 'Enabled' : 'Disabled'}
          </span>
        </div>
        <div className="font-mono font-medium text-gray-900 break-all">
          <ResourceYamlLink
            target={{ resourceType: 'usbdevices.devices.harvesterhci.io', name: usb.name }}
            onOpen={!usb.missing ? onViewResourceYaml : undefined}
            className="font-medium text-gray-900 break-all"
          />
        </div>
        {!usb.missing && (
          <div className="text-[11px] text-gray-600 flex flex-wrap gap-1.5">
            {usb.vendorID && usb.productID && (
              <span className="font-mono bg-gray-100 px-1.5 py-0.5 rounded">
                {usb.vendorID}:{usb.productID}
              </span>
            )}
            {usb.devicePath && <span className="font-mono bg-gray-100 px-1.5 py-0.5 rounded">{usb.devicePath}</span>}
          </div>
        )}
      </div>
    );
  }

  if (node.usbDeviceClaim) {
    const claim = node.usbDeviceClaim;
    steps.push(
      <div
        key={`usbclaim-${claim.name}`}
        className={`min-w-[180px] bg-white rounded-lg border p-2.5 text-xs space-y-1 ${
          claim.missing ? 'border-amber-300 bg-amber-50/40' : 'border-gray-200'
        }`}
      >
        <div className="flex items-center justify-between gap-2">
          <span className="text-[10px] uppercase text-gray-400 font-semibold">USBDeviceClaim</span>
          {claim.missing && (
            <span className="px-1.5 py-0.5 rounded text-[10px] font-medium bg-red-100 text-red-800">Missing</span>
          )}
        </div>
        <div className="font-mono font-medium text-gray-900 break-all">
          <ResourceYamlLink
            target={{ resourceType: 'usbdeviceclaims.devices.harvesterhci.io', name: claim.name }}
            onOpen={!claim.missing ? onViewResourceYaml : undefined}
            className="font-medium text-gray-900 break-all"
          />
        </div>
        {!claim.missing && claim.userName && (
          <div className="text-[11px] text-gray-600">
            <span className="bg-gray-100 px-1.5 py-0.5 rounded">user: {claim.userName}</span>
          </div>
        )}
      </div>
    );
  }

  return (
    <div className="space-y-1.5">
      <div className="flex items-center gap-2 text-[11px]">
        <span className={`px-2 py-0.5 rounded font-semibold ${roleBadgeClass}`}>{roleLabel}</span>
        <span className="font-mono text-gray-700">{node.name}</span>
        <span className="px-1.5 py-0.5 rounded bg-gray-100 text-gray-600 text-[10px] font-medium">
          {KIND_LABELS[node.kind] || node.kind}
        </span>
      </div>

      {steps.length === 0 ? (
        <div className="text-xs text-gray-500 italic pl-1">
          No matching device CRDs found for <span className="font-mono">{node.name}</span>.
        </div>
      ) : (
        <div className="flex flex-wrap items-stretch gap-2">
          {steps.map((step, i) => (
            <React.Fragment key={i}>
              {i > 0 && (
                <div className="flex items-center text-gray-400">
                  <ArrowRight className="h-4 w-4" />
                </div>
              )}
              {step}
            </React.Fragment>
          ))}
        </div>
      )}
    </div>
  );
};

export const DeviceTopologySection: React.FC<DeviceTopologySectionProps> = ({
  hostDevices,
  onViewResourceYaml,
}) => {
  if (hostDevices.length === 0) {
    return null;
  }

  return (
    <div className="bg-white rounded-xl border border-gray-200 shadow-sm p-4 space-y-3">
      <div className="flex items-center gap-2 text-xs font-semibold text-gray-700 uppercase">
        <Cpu className="h-4 w-4 text-indigo-600" />
        Host Devices &amp; Passthrough Topology (SR-IOV / vGPU / PCI / USB → Claim → KubeVirt → VM)
      </div>

      <div className="space-y-3">
        {hostDevices.map((d, idx) => {
          const allocatedDiffers =
            d.allocationMatchesSpec === false && (d.allocatedChains?.length ?? 0) > 0;
          const matchesSpec = d.allocationMatchesSpec === true;

          return (
            <div
              key={`${d.specType}-${d.specName}-${idx}`}
              className="p-3 rounded-lg bg-slate-50 border border-slate-200 space-y-3"
            >
              {/* Device Entry Summary Header */}
              <div className="flex flex-wrap items-center justify-between gap-2 pb-2 border-b border-slate-200/80">
                <div className="flex flex-wrap items-center gap-2 text-xs">
                  <span className="px-2 py-0.5 rounded bg-indigo-100 text-indigo-800 font-semibold uppercase text-[10px]">
                    {d.specType}
                  </span>
                  <span className="font-mono font-semibold text-gray-900">{d.deviceName || '-'}</span>
                  <span className="text-gray-400">•</span>
                  <span className="text-gray-600">
                    spec: <span className="font-mono text-gray-900">{d.specName}</span>
                  </span>
                  {d.allocatedDevices && d.allocatedDevices.length > 0 && (
                    <>
                      <span className="text-gray-400">→</span>
                      <span className="text-gray-600">
                        allocated:{' '}
                        <span className="font-mono font-medium text-emerald-800">
                          {d.allocatedDevices.join(', ')}
                        </span>
                      </span>
                    </>
                  )}
                </div>

                <div className="flex flex-wrap items-center gap-1.5 text-[11px]">
                  {matchesSpec && (
                    <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded bg-green-100 text-green-800 font-medium">
                      <CheckCircle2 className="h-3 w-3" />
                      Spec = Allocated
                    </span>
                  )}
                  {allocatedDiffers && (
                    <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded bg-blue-100 text-blue-800 font-medium">
                      <AlertTriangle className="h-3 w-3" />
                      Pooled (Spec ≠ Allocated)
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
                      {d.permittedInKubeVirt
                        ? `KubeVirt Permitted${d.permittedVendorSelector ? ` (${d.permittedVendorSelector})` : ''}`
                        : 'Not in KubeVirt permittedHostDevices'}
                    </ResourceYamlLink>
                  )}
                </div>
              </div>

              {/* Spec Requested Chain */}
              {d.specChain &&
                renderChainRow(
                  d.specChain,
                  matchesSpec ? 'Spec & Allocated' : 'Spec Requested',
                  matchesSpec ? 'bg-emerald-100 text-emerald-800' : 'bg-indigo-100 text-indigo-800',
                  onViewResourceYaml
                )}

              {/* Actual Allocated Chain(s) when different from Spec */}
              {allocatedDiffers &&
                d.allocatedChains?.map((ac) => (
                  <div key={`alloc-${ac.name}`} className="pt-2 border-t border-dashed border-slate-300">
                    {renderChainRow(
                      ac,
                      'Actual Allocated',
                      'bg-emerald-100 text-emerald-800',
                      onViewResourceYaml
                    )}
                  </div>
                ))}
            </div>
          );
        })}
      </div>
    </div>
  );
};
