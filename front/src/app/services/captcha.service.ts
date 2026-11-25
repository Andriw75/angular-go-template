import { HttpClient } from '@angular/common/http';
import { Injectable, inject, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { environment } from '../../environments/environment';
import { solveCaptchaPoW } from './captcha.solver';

export interface CaptchaVisualChallenge {
  image: string;
  width: number;
  height: number;
}

interface CaptchaChallenge {
  enabled: boolean;
  token?: string;
  challenge?: string;
  difficulty?: number;
  expires_in?: number;
  visual?: CaptchaVisualChallenge;
}

interface ActiveChallenge {
  token: string;
  challenge: string;
  difficulty: number;
  expiresAt: number;
}

export interface CaptchaSolution {
  token: string;
  nonce: string;
  answer: string;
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

  readonly enabled = signal<boolean | null>(null);
  readonly visual = signal<CaptchaVisualChallenge | null>(null);

  private current: ActiveChallenge | null = null;
  private statusRequest: Promise<boolean> | null = null;
  private challengeRequest: Promise<boolean> | null = null;

  /** Consulta si USE_CAPTCHA esta activo sin emitir un desafio. */
  checkEnabled(): Promise<boolean> {
    if (this.enabled() !== null) {
      return Promise.resolve(this.enabled()!);
    }
    if (this.statusRequest) {
      return this.statusRequest;
    }

    this.statusRequest = this.fetchStatus().finally(() => {
      this.statusRequest = null;
    });
    return this.statusRequest;
  }

  private async fetchStatus(): Promise<boolean> {
    const response = await firstValueFrom(
      this.http.get<{ enabled: boolean }>(`${this.api}/auth/captcha/status`),
    );
    this.enabled.set(response.enabled);
    return response.enabled;
  }

  /** Carga (o reutiliza) un reto visual vigente. */
  loadChallenge(): Promise<boolean> {
    if (this.enabled() === false) {
      return Promise.resolve(false);
    }
    if (this.current && Date.now() < this.current.expiresAt) {
      return Promise.resolve(true);
    }
    if (this.challengeRequest) {
      return this.challengeRequest;
    }

    this.challengeRequest = this.fetchChallenge().finally(() => {
      this.challengeRequest = null;
    });
    return this.challengeRequest;
  }

  private async fetchChallenge(): Promise<boolean> {
    const challenge = await firstValueFrom(
      this.http.get<CaptchaChallenge>(`${this.api}/auth/captcha`),
    );
    this.enabled.set(challenge.enabled);

    if (!challenge.enabled) {
      this.current = null;
      this.visual.set(null);
      return false;
    }
    if (
      !challenge.token ||
      !challenge.challenge ||
      !challenge.difficulty ||
      !challenge.expires_in ||
      !challenge.visual?.image
    ) {
      throw new Error('desafio de captcha invalido');
    }

    const ttl = Math.max(5, challenge.expires_in - 5) * 1000;
    this.current = {
      token: challenge.token,
      challenge: challenge.challenge,
      difficulty: challenge.difficulty,
      expiresAt: Date.now() + ttl,
    };
    this.visual.set(challenge.visual);
    return true;
  }

  /** Invalida el reto actual; el siguiente submit pedira otro. */
  invalidate(): void {
    this.current = null;
    this.visual.set(null);
  }

  isExpired(): boolean {
    return !this.current || Date.now() >= this.current.expiresAt;
  }

  /**
   * Resuelve el PoW y devuelve token + nonce + respuesta visual. El backend
   * comprueba ambas cosas. Si el reto expiro, lanza para que el login pida uno
   * nuevo sin enviar una respuesta vieja.
   */
  async solve(answer: string): Promise<CaptchaSolution | null> {
    if (this.enabled() === false) {
      return null;
    }
    if (!this.current) {
      const loaded = await this.loadChallenge();
      if (!loaded || !this.current) {
        return null;
      }
    }
    if (Date.now() >= this.current.expiresAt) {
      throw new Error('captcha challenge expired');
    }

    const nonce = await this.solveWithWorker(this.current.challenge, this.current.difficulty);
    return { token: this.current.token, nonce, answer };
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
