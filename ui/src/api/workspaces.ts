import type { SimulatorStatus, Workspace } from '../types';
import { httpClient, workspaceApiPath } from './http';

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

export interface ShareRecipient {
  user: string;
  login?: string;
  createdAt: string;
}

export interface SharedWorkspace {
  owner: string;
  ownerLogin?: string;
  workspace: Workspace;
  sharedAt: string;
}

const sharesUrl = (workspace: string) => `/workspaces/${encodeURIComponent(workspace)}/shares`;

export const getWorkspaceShares = async (workspace: string) =>
  (await httpClient.get<ShareRecipient[]>(sharesUrl(workspace))).data;

export const shareWorkspace = async (workspace: string, recipientLogin: string) =>
  (await httpClient.post<ShareRecipient>(sharesUrl(workspace), { recipientLogin })).data;

export const revokeWorkspaceShare = async (workspace: string, recipient: string) => {
  await httpClient.delete(`${sharesUrl(workspace)}/${encodeURIComponent(recipient)}`);
};

export const getSharedWorkspaces = async () =>
  (await httpClient.get<SharedWorkspace[]>('/shared/workspaces')).data;

export interface UploadFile {
  name: string;
  size: number;
  sha256: string;
}

export interface UploadSession {
  id: string;
  files: UploadFile[];
  chunks: Record<string, string>;
  state: 'uploading' | 'processing' | 'complete' | 'failed';
  error?: string;
  savedBytes: number;
  totalBytes: number;
  chunkSize: number;
  expiresAt: string;
}

const uploadsUrl = (workspace: string) => `/workspaces/${encodeURIComponent(workspace)}/uploads`;

export const listUploads = async (workspace: string) =>
  (await httpClient.get<UploadSession[]>(uploadsUrl(workspace))).data;

export const createUpload = async (workspace: string, files: UploadFile[]) =>
  (await httpClient.post<UploadSession>(uploadsUrl(workspace), { files })).data;

export const getUpload = async (workspace: string, id: string) =>
  (await httpClient.get<UploadSession>(`${uploadsUrl(workspace)}/${id}`)).data;

export const putUploadChunk = async (workspace: string, id: string, file: number, chunk: number, data: Blob, digest: string) =>
  (await httpClient.put<UploadSession>(`${uploadsUrl(workspace)}/${id}/files/${file}/chunks/${chunk}`, data, {
    headers: { 'Content-Type': 'application/octet-stream', 'X-Chunk-SHA256': digest },
  })).data;

export const completeUpload = async (workspace: string, id: string) =>
  (await httpClient.post<UploadSession>(`${uploadsUrl(workspace)}/${id}/complete`)).data;

export const cancelUpload = async (workspace: string, id: string) => {
  await httpClient.delete(`${uploadsUrl(workspace)}/${id}`);
};

export const startSimulator = async (workspaceName: string, versionID: string) => {
  await httpClient.post(`/workspaces/${workspaceName}/versions/${versionID}/start`);
};

export const stopSimulator = async (workspaceName: string, versionID: string) => {
  await httpClient.post(`/workspaces/${workspaceName}/versions/${versionID}/stop`);
};

export const getSimulatorStatus = async (workspaceName: string, versionID: string) => {
  const response = await httpClient.get<SimulatorStatus>(
    `/workspaces/${workspaceName}/versions/${versionID}/status`
  );
  return response.data;
};

export const getKubeconfigUrl = (workspaceName: string, versionID: string) =>
  `/api${workspaceApiPath(`/workspaces/${workspaceName}/versions/${versionID}/kubeconfig`)}`;

export const getWorkspaceKubeconfigUrl = (workspaceName: string) =>
  `/api${workspaceApiPath(`/workspaces/${workspaceName}/kubeconfig`)}`;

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
