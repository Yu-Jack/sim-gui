import axios from 'axios';

export const API_BASE = '/api';

export const httpClient = axios.create({
  baseURL: API_BASE,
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
