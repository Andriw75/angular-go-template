import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { environment } from '../../environments/environment';
import { solveCaptchaPoW } from './captcha.solver';

interface CaptchaChallenge {
  enabled: boolean;
  token?: string;
  challenge?: string;
  difficulty?: number;
  expires_in?: number;
}

export interface CaptchaSolution {
  token: string;
  nonce: string;
}

interface WorkerFound {
  type: 'found';
  nonce: string;
}

interface WorkerError {
  type: 'error';
  error: string;
}

type WorkerResult = WorkerFound | WorkerError;

@Injectable({ providedIn: 'root' })
export class CaptchaService {
  private readonly api = environment.API_URL;
  private readonly http = inject(HttpClient);

  private cached: { solution: CaptchaSolution; expiresAt: number } | null = null;
  private inFlight: Promise<CaptchaSolution | null> | null = null;

  /**
   * Devuelve un token resuelto y reutilizable durante su TTL. Si el CAPTCHA
   * esta deshabilitado en el backend, devuelve null y el login sigue normal.
   */
  solve(): Promise<CaptchaSolution | null> {
    if (this.cached && Date.now() < this.cached.expiresAt) {
      return Promise.resolve(this.cached.solution);
    }
    if (this.inFlight) {
      return this.inFlight;
    }

    this.inFlight = this.requestSolution().finally(() => {
      this.inFlight = null;
    });
    return this.inFlight;
  }

  invalidate(): void {
    this.cached = null;
  }

  private async requestSolution(): Promise<CaptchaSolution | null> {
    const challenge = await firstValueFrom(
      this.http.get<CaptchaChallenge>(`${this.api}/auth/captcha`),
    );

    if (!challenge.enabled) {
      return null;
    }
    if (
      !challenge.token ||
      !challenge.challenge ||
      !challenge.difficulty ||
      !challenge.expires_in
    ) {
      throw new Error('desafio de captcha invalido');
    }

    const nonce = await this.solveWithWorker(challenge.challenge, challenge.difficulty);
    const solution: CaptchaSolution = { token: challenge.token, nonce };
    const ttl = Math.max(5, challenge.expires_in - 5) * 1000;
    this.cached = { solution, expiresAt: Date.now() + ttl };
    return solution;
  }

  private solveWithWorker(challenge: string, difficulty: number): Promise<string> {
    if (typeof Worker === 'undefined') {
      const nonce = solveCaptchaPoW(challenge, difficulty);
      if (nonce) {
        return Promise.resolve(nonce);
      }
      return Promise.reject(new Error('captcha timeout'));
    }

    return new Promise<string>((resolve, reject) => {
      const worker = new Worker(new URL('./captcha.worker', import.meta.url), {
        type: 'module',
      });
      const timer = setTimeout(() => {
        worker.terminate();
        reject(new Error('captcha timeout'));
      }, 25_000);

      worker.onmessage = (event: MessageEvent<WorkerResult>) => {
        clearTimeout(timer);
        worker.terminate();
        if (event.data.type === 'found') {
          resolve(event.data.nonce);
          return;
        }
        reject(new Error(event.data.error));
      };

      worker.onerror = () => {
        clearTimeout(timer);
        worker.terminate();
        reject(new Error('captcha worker error'));
      };

      worker.postMessage({ challenge, difficulty });
    });
  }
}
