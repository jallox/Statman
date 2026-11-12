# 10 — Frontend / Dashboard (agente `frontend`)

## 1. Misión

Construir el dashboard React que consume la API: login, overview, CRUD de monitores con formularios
dinámicos, detalle con resultados/uptime, grupos, usuarios, auditoría y ajustes. Debe ser usable,
accesible y sin lógica de negocio duplicada.

## 2. Depende de / bloquea

- **Depende de:** `api` (OpenAPI), `auth` (login/me), `checkers` (schemas vía API).
- **Bloquea a:** `qa` (e2e).

## 3. Propiedad (write scope)

```
apps/web/**
```

El build escribe en `apps/server/web/dist/**` (artefacto generado, no editar a mano).

## 4. Entregables

```
apps/web/package.json
apps/web/vite.config.ts          # build.outDir = ../server/web/dist, proxy /api → :8080
apps/web/tsconfig.json           # strict
apps/web/tailwind.config.ts
apps/web/index.html
apps/web/src/main.tsx
apps/web/src/App.tsx
apps/web/src/lib/api.ts          # cliente fetch + CSRF + RFC 7807
apps/web/src/lib/auth.tsx        # contexto de sesión/permisos
apps/web/src/lib/i18n.ts
apps/web/src/components/**       # shadcn/ui + layout
apps/web/src/features/auth/**
apps/web/src/features/monitors/**
apps/web/src/features/groups/**
apps/web/src/features/status-pages/**
apps/web/src/features/users/**
apps/web/src/features/audit/**
apps/web/src/features/settings/**
apps/web/src/api/schema.d.ts     # generado con openapi-typescript
apps/web/src/**/*.test.tsx
```

## 5. Stack y reglas

- React 18 + TypeScript `strict` + Vite + Tailwind + shadcn/ui.
- TanStack Query para datos; React Hook Form + Zod para formularios.
- React Router con layout protegido; redirección a `/login` en 401.
- `openapi-typescript` genera `src/api/schema.d.ts`; no escribir tipos de API a mano.
- i18n `en`/`es` con claves planas; sin strings concatenados.
- Sin Redux. Sin lógica de negocio en componentes.
- Accesibilidad: labels, foco visible, navegación por teclado, contraste AA, `aria-live` en estados.

## 6. Rutas

| Ruta | Vista |
|---|---|
| `/login` | Login |
| `/` | Overview (estado global, monitores caídos, últimos cambios) |
| `/monitors` | Tabla con filtros (grupo, tipo, estado, tags) |
| `/monitors/new` | Crear monitor (formulario dinámico) |
| `/monitors/:id` | Detalle: estado, resultados recientes, uptime 90d, acciones |
| `/groups` | CRUD de grupos |
| `/status-pages` | Lista de status pages |
| `/status-pages/:id` | Editor de componentes y branding |
| `/users` | Usuarios y roles (solo con permiso) |
| `/audit` | Audit log |
| `/settings` | Workspace, retención, branding |

## 7. Cliente API (`lib/api.ts`)

- Base `/api/v1`, `credentials: "include"`.
- Añade `X-CSRF-Token` en mutaciones (token guardado en contexto desde `/auth/me`).
- Parsea RFC 7807 → `ApiError { status, title, detail, type }`.
- En 401: limpia sesión y redirige a `/login` (excepto en `/auth/me` inicial).
- Paginación por cursor con helpers `usePaginatedQuery`.
- Nunca hardcodea URLs absolutas; usa `window.location.origin`/rutas relativas.

## 8. Formulario dinámico de monitores

- Lee `GET /monitor-types` → `Descriptor[]` con `schema`.
- Renderiza el subconjunto de JSON Schema de `03-contracts.md` §5.4:
  - `string` (+ `format`, `pattern`, `enum`), `integer`/`number` (+ min/max), `boolean`,
    `array` de strings/integers, `headers` como editor clave/valor.
- Muestra `title`/`description`, defaults y errores por campo.
- Si el schema excede el subconjunto, ofrece pestaña “JSON avanzado” con validación local.
- Campos comunes del monitor (nombre, grupo, intervalo, timeout, umbrales, tags, enabled) son fijos,
  no vienen del schema del checker.
- Preview del payload antes de guardar (opcional).

## 9. Vistas clave

- **Overview:** cards (up/down/degraded/unknown), lista de monitores con estado y latencia, últimos
  cambios de estado. Polling cada 30s o SSE si está disponible.
- **Monitores:** tabla con filtros, búsqueda, paginación, acciones (editar, deshabilitar, check manual,
  borrar con confirmación).
- **Detalle:** estado actual, latencia, última comprobación, gráfico simple de latencia (sin librería
  pesada; SVG o recharts aprobado si se añade como dependencia), barras de uptime 90 días, tabla de
  resultados con error y metadata.
- **Usuarios:** invitar/crear, asignar rol, activar/desactivar, borrar; no permitir eliminar el último
  owner (la API lo valida; muestra el error).
- **Auditoría:** tabla paginada con actor, acción, recurso, IP y fecha.

## 10. Estados de UI

- Loading: skeletons. Empty: mensaje + CTA. Error: alerta con reintento.
- Mutaciones: optimistic update solo si es seguro; si no, invalidar queries.
- Confirmaciones destructivas con diálogo.
- Toasts para éxito/error.

## 11. Tests y Done

- [ ] `pnpm build` verde y `dist` generado en `apps/server/web/dist`.
- [ ] `pnpm lint` y `pnpm test` verdes.
- [ ] Tests de: login, formulario dinámico (HTTP/TCP/ICMP), tabla de monitores, detalle, error 422.
- [ ] Ruta protegida redirige a login sin sesión.
- [ ] Accesibilidad básica (labels, foco, teclado) revisada.
- [ ] No hay tipos de API escritos a mano ni URLs hardcodeadas.
- [ ] Fila actualizada en `STATUS.md` con handoff para `qa`.
