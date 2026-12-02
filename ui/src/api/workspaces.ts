import type { Workspace } from '../types';
import { httpClient } from './http';

export const getWorkspaces = async () => {
  const response = await httpClient.get<Workspace[]>('/workspaces');
  return response.data;
};

export const createWorkspace = async (name: string) => {
  const response = await httpClient.post<Workspace>('/workspaces', { name });
  return response.data;
};

export const renameWorkspace = async (oldName: string, newName: string) => {
  await httpClient.put(`/workspaces/${oldName}`, { name: newName });
};

export const deleteWorkspace = async (name: string) => {
  await httpClient.delete(`/workspaces/${name}`);
};

export const getWorkspace = async (name: string) => {
  const response = await httpClient.get<Workspace>(`/workspaces/${name}`);
  return response.data;
};

export const uploadVersion = async (workspaceName: string, files: File | File[]) => {
  const formData = new FormData();
  const fileList = Array.isArray(files) ? files : [files];

  fileList.forEach((file) => {
    formData.append('file', file);
  });

  await httpClient.post(`/workspaces/${workspaceName}/versions`, formData, {
    headers: {
      'Content-Type': 'multipart/form-data',
    },
  });
};

export const startSimulator = async (workspaceName: string, versionID: string) => {
  await httpClient.post(`/workspaces/${workspaceName}/versions/${versionID}/start`);
};

export const stopSimulator = async (workspaceName: string, versionID: string) => {
  await httpClient.post(`/workspaces/${workspaceName}/versions/${versionID}/stop`);
};

export const getSimulatorStatus = async (workspaceName: string, versionID: string) => {
  const response = await httpClient.get<{ running: boolean; ready: boolean }>(
    `/workspaces/${workspaceName}/versions/${versionID}/status`
  );
  return response.data;
};

export const getKubeconfigUrl = (workspaceName: string, versionID: string) =>
  `/api/workspaces/${workspaceName}/versions/${versionID}/kubeconfig`;

export const getWorkspaceKubeconfigUrl = (workspaceName: string) =>
  `/api/workspaces/${workspaceName}/kubeconfig`;

export const deleteVersion = async (workspaceName: string, versionID: string) => {
  await httpClient.delete(`/workspaces/${workspaceName}/versions/${versionID}`);
};

export const cleanVersionImage = async (workspaceName: string, versionID: string) => {
  await httpClient.post(`/workspaces/${workspaceName}/versions/${versionID}/clean-image`);
};

export const cleanAllWorkspaceImages = async (workspaceName: string) => {
  await httpClient.post(`/workspaces/${workspaceName}/clean-all`);
};

export const cleanAllImages = async () => {
  await httpClient.post('/clean-all');
};
