# Frontend (Angular)

SPA standalone de Angular 21. La guía general del proyecto está en
[../README.md](../README.md).

```bash
bun install
bun run start        # ng serve
bun run test         # vitest
bun run build    # build de producción
```

La configuración de desarrollo vive en
`src/environments/environment.ts`. El build de producción usa
`src/environments/environment.prod.ts` (rutas relativas bajo `/template/`).
