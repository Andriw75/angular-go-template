export interface RequestLogEntry {
  id: number;
  request_id: string;
  method: string;
  route: string;
  path: string;
  status: number;
  duration_ms: number;
  bytes: number;
  ip: string;
  user_id: number;
  user_agent: string;
  creado_en: string;
}

export interface RequestLogPage {
  data: RequestLogEntry[];
  total: number;
  offset: number;
  limit: number;
  has_more: boolean;
}

export interface RequestLogRouteStat {
  route: string;
  method: string;
  count: number;
  avg_duration_ms: number;
  max_duration_ms: number;
}

export interface RequestLogErrorStat {
  route: string;
  status: number;
  count: number;
}

export interface RequestLogSummary {
  total: number;
  avg_duration_ms: number;
  max_duration_ms: number;
  top_routes: RequestLogRouteStat[];
  slow_routes: RequestLogRouteStat[];
  errors: RequestLogErrorStat[];
}

export interface AuditoriaFilters {
  desde?: string;
  hasta?: string;
  method?: string;
  route?: string;
  status?: number;
  user_id?: number;
  offset?: number;
  limit?: number;
}
