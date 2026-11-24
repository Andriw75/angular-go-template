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
  private captcha = inject(CaptchaService);
  private router = inject(Router);
  private route = inject(ActivatedRoute);

  username = signal('');
  password = signal('');
  honeypot = signal('');
  error = signal('');
  isLoading = signal(false);

  ngOnInit(): void {
    if (this.route.snapshot.queryParamMap.get('expired') === '1') {
      this.error.set('La sesión ha caducado. Vuelve a iniciar sesión.');
    }
    if (this.route.snapshot.queryParamMap.get('changed') === '1') {
      this.error.set('Contraseña actualizada. Inicia sesión con la nueva.');
    }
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

    try {
      const captcha = await this.captcha.solve();
      this.auth.login(user, pass, { captcha, honeypot: this.honeypot() }).subscribe({
        next: (u) => {
          this.captcha.invalidate();
          this.auth.user.set(u);
          this.router.navigate([u.must_change_password ? '/change-password' : '/dashboard']);
        },
        error: (err) => {
          this.isLoading.set(false);
          this.captcha.invalidate();

          const code = err?.error?.code;
          if (
            code === 'captcha_required' ||
            code === 'captcha_invalid' ||
            code === 'captcha_failed' ||
            code === 'captcha_reused'
          ) {
            this.error.set('No se pudo completar la verificación anti-bot. Intenta de nuevo.');
            return;
          }
          if (code === 'too_many_attempts') {
            this.error.set('Demasiados intentos. Espera unos minutos antes de reintentar.');
            return;
          }
          this.error.set('Usuario o contraseña incorrectos');
        },
      });
    } catch {
      this.isLoading.set(false);
      this.captcha.invalidate();
      this.error.set('No se pudo verificar el dispositivo. Revisa tu conexión e intenta de nuevo.');
    }
  }
}
