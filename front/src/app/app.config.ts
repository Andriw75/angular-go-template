import { ApplicationConfig, provideBrowserGlobalErrorListeners } from '@angular/core';
import { provideRouter } from '@angular/router';
import { provideHttpClient, withFetch, withInterceptors } from '@angular/common/http';

import { routes } from './app.routes';
import { provideTrimInputs } from './common/trim/trim-inputs';
import { credentialsInterceptor } from './interceptors/credentials.interceptor';
import { csrfInterceptor } from './interceptors/csrf.interceptor';
import { errorInterceptor } from './interceptors/error.interceptor';
import { sessionInterceptor } from './interceptors/session.interceptor';
import { trimBodyInterceptor } from './interceptors/trim-body.interceptor';

export const appConfig: ApplicationConfig = {
  providers: [
    provideBrowserGlobalErrorListeners(),
    provideRouter(routes),
    provideTrimInputs(),
    provideHttpClient(
      withFetch(),
      withInterceptors([
        credentialsInterceptor,
        csrfInterceptor,
        trimBodyInterceptor,
        sessionInterceptor,
        errorInterceptor,
      ]),
    ),
  ],
};
