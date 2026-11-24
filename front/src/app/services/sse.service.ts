import { effect, inject, Injectable } from '@angular/core';
import { Router } from '@angular/router';
import { Subject, type Observable } from 'rxjs';
import { environment } from '../../environments/environment';
import { AuthService } from './auth.service';
import { SessionService } from './session.service';

export interface SSEEvent<T = any> {
  module: string;
  name: string;
  type: string;
  data: T;
}

@Injectable({ providedIn: 'root' })
export class SSEService {
  private readonly auth = inject(AuthService);
  private readonly session = inject(SessionService);
  private readonly router = inject(Router);

  private source: EventSource | null = null;
  private subject = new Subject<SSEEvent>();
  private enabled = false;
  private retryTimer: ReturnType<typeof setTimeout> | null = null;
  private retryDelay = 3000;
  private checkingSession = false;
  private expiredHandled = false;

  readonly events$: Observable<SSEEvent> = this.subject.asObservable();

  constructor() {
    // El stream no debe sobrevivir a un logout, un 401 o un cambio de
    // contrasena, aunque el layout ya no este montado.
    effect(() => {
      if (!this.auth.user()) {
        this.close();
      }
    });
  }

  // Abre o cierra la conexion global segun los permisos/canales disponibles.
  setEnabled(enabled: boolean): void {
    this.enabled = enabled;
    if (enabled) {
      this.expiredHandled = false;
      this.open();
    } else {
      this.close();
    }
  }

  disconnect(): void {
    this.enabled = false;
    this.close();
  }

  private open(): void {
    if (this.source || !this.enabled) return;
    this.clearRetry();

    const source = new EventSource(`${environment.API_URL}/sse/events`, { withCredentials: true });
    this.source = source;

    source.onmessage = (event) => {
      try {
        const parsed: SSEEvent = JSON.parse(event.data);
        if (parsed.module === 'auth' && parsed.type === 'session_expired') {
          this.handleSessionExpired();
          return;
        }
        this.retryDelay = 3000;
        this.subject.next(parsed);
      } catch {
        // ignore parse errors
      }
    };

    source.onerror = () => {
      this.checkSessionAndReconnect();
    };
  }

  private checkSessionAndReconnect(): void {
    if (!this.enabled || this.checkingSession) return;

    this.checkingSession = true;
    this.auth.me().subscribe({
      next: () => {
        this.checkingSession = false;
        this.scheduleReconnect();
      },
      error: (err: { status?: number }) => {
        this.checkingSession = false;
        if (err?.status === 401 || err?.status === 403) {
          this.handleSessionExpired();
          return;
        }
        this.scheduleReconnect();
      },
    });
  }

  private handleSessionExpired(): void {
    if (this.expiredHandled) return;
    this.expiredHandled = true;

    this.disconnect();
    this.session.clear();
    this.auth.user.set(null);
    if (!this.router.url.startsWith('/login')) {
      this.router.navigate(['/login'], { queryParams: { expired: '1' } });
    }
  }

  private scheduleReconnect(): void {
    this.closeSource();
    if (!this.enabled) return;

    this.clearRetry();
    const delay = this.retryDelay;
    this.retryDelay = Math.min(this.retryDelay * 2, 30000);
    this.retryTimer = setTimeout(() => {
      this.retryTimer = null;
      this.open();
    }, delay);
  }

  private close(): void {
    this.enabled = false;
    this.clearRetry();
    this.closeSource();
    this.retryDelay = 3000;
  }

  private closeSource(): void {
    if (this.source) {
      this.source.close();
      this.source = null;
    }
  }

  private clearRetry(): void {
    if (this.retryTimer) {
      clearTimeout(this.retryTimer);
      this.retryTimer = null;
    }
  }
}
