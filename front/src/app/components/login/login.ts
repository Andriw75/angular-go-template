import { Component, OnInit, inject, signal } from '@angular/core';
import { ActivatedRoute, Router } from '@angular/router';
import { AuthService } from '../../services/auth.service';
import { CaptchaService } from '../../services/captcha.service';
import { SpinnerIcon } from '../../common/icons/spinner.icon';

@Component({
  selector: 'app-login',
  templateUrl: './login.html',
  styleUrl: './login.css',
  imports: [SpinnerIcon],
})
export class LoginComponent implements OnInit {
  private auth = inject(AuthService);
  readonly captcha = inject(CaptchaService);
  private router = inject(Router);
  private route = inject(ActivatedRoute);

  username = signal('');
  password = signal('');
  honeypot = signal('');
  error = signal('');
  isLoading = signal(false);

  captchaEnabled = signal<boolean | null>(null);
  captchaAnswer = signal('');
  captchaLoading = signal(false);
  captchaError = signal('');

  ngOnInit(): void {
    if (this.route.snapshot.queryParamMap.get('expired') === '1') {
      this.error.set('La sesión ha caducado. Vuelve a iniciar sesión.');
    }
    if (this.route.snapshot.queryParamMap.get('changed') === '1') {
      this.error.set('Contraseña actualizada. Inicia sesión con la nueva.');
    }
    void this.loadCaptcha();
  }

  private async loadCaptcha(): Promise<void> {
    this.captchaLoading.set(true);
    try {
      const enabled = await this.captcha.checkEnabled();
      this.captchaEnabled.set(enabled);
      if (enabled) {
        const loaded = await this.captcha.loadChallenge();
        if (!loaded) {
          this.captchaEnabled.set(false);
        }
      }
    } catch {
      this.captchaError.set('No se pudo cargar el reto visual. Intenta de nuevo.');
    } finally {
      this.captchaLoading.set(false);
    }
  }

  async refreshCaptcha(): Promise<void> {
    this.captcha.invalidate();
    this.captchaAnswer.set('');
    this.captchaError.set('');
    await this.loadCaptcha();
  }

  private async reloadCaptchaAfterFailure(message: string): Promise<void> {
    this.captcha.invalidate();
    this.captchaAnswer.set('');
    this.captchaError.set(message);
    await this.loadCaptcha();
  }

  async handleSubmit(e: Event): Promise<void> {
    e.preventDefault();
    if (this.isLoading()) {
      return;
    }

    const user = this.username().trim();
    const pass = this.password().trim();

    if (!user || !pass) {
      const missing: string[] = [];
      if (!user) missing.push('Usuario');
      if (!pass) missing.push('Contraseña');
      this.error.set(`Complete los campos: ${missing.join(', ')}`);
      return;
    }

    this.isLoading.set(true);
    this.error.set('');
    this.captchaError.set('');

    try {
      const enabled = this.captchaEnabled() ?? (await this.captcha.checkEnabled());
      this.captchaEnabled.set(enabled);

      let captcha = null;
      if (enabled) {
        if (!this.captcha.visual() || this.captcha.isExpired()) {
          await this.reloadCaptchaAfterFailure(
            'El reto visual expiró. Escribe el código de la nueva imagen.',
          );
          this.isLoading.set(false);
          return;
        }
        if (!this.captchaAnswer().trim()) {
          this.captchaError.set('Escribe el código que aparece en la imagen.');
          this.isLoading.set(false);
          return;
        }
        captcha = await this.captcha.solve(this.captchaAnswer().trim());
      }

      this.auth.login(user, pass, { captcha, honeypot: this.honeypot() }).subscribe({
        next: (u) => {
          this.captcha.invalidate();
          this.auth.user.set(u);
          this.router.navigate([u.must_change_password ? '/change-password' : '/dashboard']);
        },
        error: (err) => {
          this.isLoading.set(false);
          const code = err?.error?.code;
          if (
            code === 'captcha_required' ||
            code === 'captcha_invalid' ||
            code === 'captcha_failed' ||
            code === 'captcha_reused'
          ) {
            void this.reloadCaptchaAfterFailure('El código de la imagen no es válido o expiró.');
            return;
          }
          if (code === 'too_many_attempts') {
            this.error.set('Demasiados intentos. Espera unos minutos antes de reintentar.');
            return;
          }
          if (this.captchaEnabled() !== false) {
            this.captcha.invalidate();
            this.captchaAnswer.set('');
            void this.loadCaptcha();
          }
          this.error.set('Usuario o contraseña incorrectos');
        },
      });
    } catch (err) {
      this.isLoading.set(false);
      if (err instanceof Error && err.message === 'captcha challenge expired') {
        await this.reloadCaptchaAfterFailure(
          'El reto visual expiró. Escribe el código de la nueva imagen.',
        );
        return;
      }
      void this.reloadCaptchaAfterFailure('No se pudo verificar el reto visual. Intenta de nuevo.');
    }
  }
}
