import { HttpClient, HttpParams } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable } from 'rxjs';
import { environment } from '../../environments/environment';
import type { AuditoriaFilters, RequestLogPage, RequestLogSummary } from '../models/auditoria';

@Injectable({ providedIn: 'root' })
export class AuditoriaService {
  private readonly api = environment.API_URL;
  private http = inject(HttpClient);

  private params(filters: AuditoriaFilters): HttpParams {
    let params = new HttpParams();
    for (const [key, value] of Object.entries(filters)) {
      if (value !== undefined && value !== null && value !== '') {
        params = params.set(key, String(value));
      }
    }
    return params;
  }

  list(filters: AuditoriaFilters): Observable<RequestLogPage> {
    return this.http.get<RequestLogPage>(`${this.api}/auditoria`, {
      params: this.params(filters),
    });
  }

  summary(filters: AuditoriaFilters): Observable<RequestLogSummary> {
    return this.http.get<RequestLogSummary>(`${this.api}/auditoria/resumen`, {
      params: this.params(filters),
    });
  }
}
