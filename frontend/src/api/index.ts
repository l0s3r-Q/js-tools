import axios from 'axios';

const API_BASE = import.meta.env.VITE_API_BASE || '/api';

const api = axios.create({
  baseURL: API_BASE,
  timeout: 30000,
  headers: { 'Content-Type': 'application/json' },
});

export interface ScanRequest {
  url?: string;
  urls?: string[];
  mode?: number;
  status?: string;
  crawl_depth?: number;
  deep_crawl?: boolean;
  ch?: number;
  timeout?: number;
  fuzz_mode?: number;
  cookie?: string;
  proxy?: string;
  user_agent?: string;
  same_domain?: boolean;
  exclude_external?: boolean;
  js_mode?: boolean;
}

export interface TaskResponse {
  task_id: string;
  status: string;
  message: string;
}

export interface JSFile { url: string; status: number; size: number; content?: string; }
export interface URLResult { url: string; status: number; size: number; title: string; redirect: string; source: string; }
export interface InfoItem { type: string; value: string; source: string; match: string; }
export interface FuzzResult { type: string; url: string; status: number; size: number; }
export interface ScanStats {
  total_js_files: number; total_urls: number; total_subdomains: number;
  total_infos: number; total_fuzz: number; duration: string;
  progress?: number;
  url_categories?: Record<string, number>;
}

export interface ScanResult {
  task_id: string;
  url: string;
  batch_urls?: string[];
  status: string;
  start_time: string;
  end_time: string;
  js_files: JSFile[];
  urls: URLResult[];
  subdomains: string[];
  infos: InfoItem[];
  fuzz_results: FuzzResult[];
  stats: ScanStats;
}

export interface ConfigType {
  mode: number; ch: number; timeout: number; proxy: string; cookie: string;
  user_agent: string; deep_crawl: boolean; js_mode: boolean; fuzz_mode: number;
  js_find: string[]; url_find: string[];
  info_find: Record<string, string[]>;
  domain_blacklist: string[]; js_fuzz_dict: string[]; dangerous_routes: string[];
}

export const startScan = (req: ScanRequest): Promise<TaskResponse> => api.post('/scan', req).then(r => r.data);
export const getTaskResult = (taskId: string): Promise<ScanResult> => api.get(`/task/${taskId}`).then(r => r.data);
export const listTasks = (params?: {q?: string; status?: string}): Promise<ScanResult[]> => 
  api.get('/tasks', { params }).then(r => r.data);
export const deleteTask = (taskId: string): Promise<void> => api.delete(`/task/${taskId}`).then(r => r.data);
export const exportResult = (taskId: string, format: string): Promise<Blob> =>
  api.get(`/export/${taskId}`, { params: { format }, responseType: 'blob' }).then(r => r.data);
export const getConfig = (): Promise<ConfigType> => api.get('/config').then(r => r.data);
export const updateConfig = (cfg: Partial<ConfigType>): Promise<void> => api.put('/config', cfg).then(r => r.data);
export const healthCheck = (): Promise<{ status: string }> => api.get('/health').then(r => r.data);

export default api;