import { DatePipe, DecimalPipe } from '@angular/common';
import { Component, computed, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { forkJoin } from 'rxjs';
import { PaginationComponent } from '../../../common/pagination/pagination';
import { apiErrorMessage } from '../../../common/api-error';
import { AuditoriaService } from '../../../services/auditoria.service';
import { ToastService } from '../../../services/toast.service';
import type {
  AuditoriaFilters,
  RequestLogEntry,
  RequestLogSummary,
} from '../../../models/auditoria';

@Component({
  selector: 'app-auditoria',
  templateUrl: './auditoria.html',
  styleUrl: './auditoria.css',
  imports: [FormsModule, PaginationComponent, DatePipe, DecimalPipe],
})
export class AuditoriaComponent {
  private readonly service = inject(AuditoriaService);
  private readonly toast = inject(ToastService);

  readonly desde = signal('');
  readonly hasta = signal('');
  readonly method = signal('');
  readonly route = signal('');
  readonly status = signal('');

  readonly page = signal(1);
  readonly limit = 20;
  readonly total = signal(0);
  readonly rows = signal<RequestLogEntry[]>([]);
  readonly summary = signal<RequestLogSummary | null>(null);
  readonly loading = signal(false);

  readonly totalPages = computed(() => Math.max(1, Math.ceil(this.total() / this.limit)));
  readonly errorCount = computed(() =>
    (this.summary()?.errors ?? []).reduce((sum, item) => sum + item.count, 0),
  );
  readonly methods = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE'];

  constructor() {
    this.loadAll();
  }

  private filters(): AuditoriaFilters {
    const status = Number(this.status());
    return {
      desde: this.desde() || undefined,
      hasta: this.hasta() || undefined,
      method: this.method() || undefined,
      route: this.route().trim() || undefined,
      status: status > 0 ? status : undefined,
      offset: (this.page() - 1) * this.limit,
      limit: this.limit,
    };
  }

  loadAll(): void {
    this.loading.set(true);
    const filters = this.filters();
    forkJoin({
      page: this.service.list(filters),
      summary: this.service.summary(filters),
    }).subscribe({
      next: ({ page, summary }) => {
        this.rows.set(page.data);
        this.total.set(page.total);
        this.summary.set(summary);
        this.loading.set(false);
      },
      error: (err) => {
        this.loading.set(false);
        this.toast.error(apiErrorMessage(err, 'Error al cargar la auditoría'));
      },
    });
  }

  loadPage(): void {
    this.loading.set(true);
    this.service.list(this.filters()).subscribe({
      next: (page) => {
        this.rows.set(page.data);
        this.total.set(page.total);
        this.loading.set(false);
      },
      error: (err) => {
        this.loading.set(false);
        this.toast.error(apiErrorMessage(err, 'Error al cargar la auditoría'));
      },
    });
  }

  search(): void {
    this.page.set(1);
    this.loadAll();
  }

  resetFilters(): void {
    this.desde.set('');
    this.hasta.set('');
    this.method.set('');
    this.route.set('');
    this.status.set('');
    this.page.set(1);
    this.loadAll();
  }

  onPageChange(page: number): void {
    this.page.set(page);
    this.loadPage();
  }

  statusClass(status: number): string {
    if (status >= 500) return 'status status--danger';
    if (status >= 400) return 'status status--warning';
    return 'status status--ok';
  }
}
