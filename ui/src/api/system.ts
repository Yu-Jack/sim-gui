import type { UpdateStatus } from '../types';
import { httpClient } from './http';

export const getUpdateStatus = async () => {
  const response = await httpClient.get<UpdateStatus>('/update-status');
  return response.data;
};
