import axios from 'axios';

export const API_BASE = '/api';

export const httpClient = axios.create({
  baseURL: API_BASE,
});

export const workspaceApiPath = (path: string) => {
  if (typeof window === 'undefined') return path;
  if (path !== '/workspaces' && !path.startsWith('/workspaces/')) return path;
  const adminMatch = window.location.pathname.match(/^\/admin\/users\/([^/]+)\/workspaces\/[^/]+(?:\/|$)/);
  if (adminMatch) return `/admin/users/${adminMatch[1]}${path}`;
  const sharedMatch = window.location.pathname.match(/^\/shared\/([^/]+)\/workspaces\/[^/]+(?:\/|$)/);
  return sharedMatch ? `/shared/users/${sharedMatch[1]}${path}` : path;
};

httpClient.interceptors.request.use((config) => {
  if (config.url) {
    config.url = workspaceApiPath(config.url);
  }
  return config;
});

export const getApiOrigin = () => {
  if (typeof window !== 'undefined' && window.location?.origin) {
    // When running Vite dev server on 5173, copied cURL commands should still target the Go backend
    if (window.location.port === '5173') {
      return 'http://127.0.0.1:8080';
    }
    return window.location.origin;
  }
  return 'http://127.0.0.1:8080';
};
