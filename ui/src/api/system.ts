import type { UpdateStatus } from '../types';
import { httpClient } from './http';

export interface ServerCapabilities {
  authMode: 'local' | 'oauth';
  runtime: 'docker' | 'kubernetes';
  copyKubeconfigCommands: boolean;
  simulatorTLSInsecure: boolean;
  aiChat: boolean;
}

export const getServerCapabilities = async () => {
  const response = await httpClient.get<ServerCapabilities>('/capabilities');
  return response.data;
};

export const getUpdateStatus = async () => {
  const response = await httpClient.get<UpdateStatus>('/update-status');
  return response.data;
};
