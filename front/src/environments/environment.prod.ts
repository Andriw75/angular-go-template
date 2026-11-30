import type { DashboardConfig } from '../app/models/dashboard';

// Configuración para el build de producción servido bajo /template/.
// Usa rutas relativas para que funcione detrás de nginx sin recompilar por
// cada dominio. Si la API vive en otro origen, cambia API_URL/MEDIA_URL aquí.
export const environment = {
  APP_NAME: 'Template',
  API_URL: '/template/api',
  MEDIA_URL: '/template/public',
  MODAL: {
    // Si es false, hacer clic fuera del diálogo NO lo cierra.
    closeOnBackdrop: false,
  },
  TOAST: {
    DURATION_MS: 4000,
  },
  SESSION: {
    COUNTDOWN_ENABLED: true,
    WARN_SECONDS: 60,
  },
  DASHBOARD: {
    VARIANT: 'sidebar',
    HORIZONTAL: {
      overflow: 'menu-scroll',
      sticky: true,
    },
    GRID: {
      columns: 5,
      showSearch: true,
    },
  } satisfies DashboardConfig,
  MAPS: {
    initialLat: -12.005424268674062,
    initialLng: -77.06810865375328,
    initialZoom: 15.5,
    tileUrl: 'https://tile.openstreetmap.org/{z}/{x}/{y}.png',
  },
};
