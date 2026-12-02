import { httpClient } from './http';

export interface OpenCodeServerFileResponse {
  opened: boolean;
  containerPath: string;
  line?: number;
}

export const startCodeServer = async (workspaceName: string, versionID: string) => {
  const response = await httpClient.post<{ url: string }>(
    `/workspaces/${workspaceName}/versions/${versionID}/code-server`
  );
  return response.data;
};

export const openCodeServerFile = async (
  workspaceName: string,
  versionID: string,
  path: string,
  line?: number
) => {
  const response = await httpClient.post<OpenCodeServerFileResponse>(
    `/workspaces/${workspaceName}/versions/${versionID}/code-server/open`,
    { path, line: line || 0 }
  );
  return response.data;
};
