# 11 — Status page pública (agente `statuspage`)

## 1. Misión

Servir la página pública de estado en HTML (SSR con Go) y su versión JSON, con branding, componentes,
estado actual, uptime de 90 días e incidencias/mantenimientos cuando existan. Sin React ni Node en
producción.

## 2. Depende de / bloquea

- **Depende de:** `backend-core` (dominio), `database` (store), `api` (router monta tus rutas).
- **Bloquea a:** `qa` (e2e público).

## 3. Propiedad (write scope)

```
apps/server/internal/statuspage/**
```

No edites `internal/api/**` (el router monta tu `Handler`), ni `internal/store/**`.

## 4. Entregables

```
apps/server/internal/statuspage/handler.go
apps/server/internal/statuspage/view.go        # modelos de vista
apps/server/internal/statuspage/render.go      # html/template
apps/server/internal/statuspage/templates/layout.html
apps/server/internal/statuspage/templates/status.html
apps/server/internal/statuspage/templates/error.html
apps/server/internal/statuspage/static/style.css   # embebido con go:embed
apps/server/internal/statuspage/handler_test.go
apps/server/internal/statuspage/testdata/*.golden.html
```

## 5. Rutas

| Método | Ruta | Salida |
|---|---|---|
| GET | `/status/{slug}` | HTML SSR |
| GET | `/status/{slug}.json` | JSON |
| GET | `/api/public/status-pages/{slug}` | JSON (mismo payload) |

- Si la página no existe o `is_public=false` → 404 HTML/JSON según `Accept`.
- Cabeceras: `Cache-Control: public, max-age=30, stale-while-revalidate=30`; CSP estricta; sin
  `X-Frame-Options` bloqueante para permitir embed controlado (configurable).

## 6. Datos de la vista

- `StatusPage` + `Config` (branding).
- `StatusPageComponent[]` ordenados.
- Para cada componente con `monitor_id`: `MonitorState` + `Monitor` + uptime de `Config.UptimeDays`.
- Para componente con `monitor_group_id`: agregado de estados de los monitores del grupo (peor estado:
  `down` > `degraded` > `unknown` > `up`) y uptime medio ponderado por checks.
- Incidencias activas (`status != resolved`) y mantenimientos `scheduled`/`in_progress` que afecten a
  los componentes; en MVP pueden estar vacíos (schema listo).
- Estado global: peor estado de todos los componentes.

Reglas:

- No hacer N+1 descontrolado: agrupa consultas por monitor y reutiliza resultados.
- Si un monitor no tiene estado, `unknown`.
- Uptime: usa `status.DailyUptime`; días sin datos se muestran como “sin datos”, no como caída.
- Zona horaria: muestra fechas en la timezone del workspace (`WorkspaceSettings.Timezone`).

## 7. Render

- `html/template` con autoescape. Nunca `template.HTML` con datos de usuario.
- Layout responsive, mobile-first, sin JS obligatorio. Auto-refresh opcional con `<meta http-equiv="refresh" content="60">`
  o fetch ligero; si se usa JS, debe degradar sin él.
- Branding: `title`, `description`, `logo_url`, `primary_color` como CSS custom properties.
- Accesibilidad: contraste AA, `lang`, landmarks, `aria-live` para el estado global, tablas con
  `<caption>`, no depender solo del color (texto de estado).
- Barras de uptime: 90 bloques con `title`/`aria-label` por día; tooltip nativo.
- Estado: badge con texto (`Operational`, `Degraded`, `Outage`, `Unknown`) + color.
- Pie: “Powered by Statmon” configurable (branding), última actualización en timezone del workspace.

## 8. JSON público

```json
{
  "name": "Acme Status",
  "slug": "acme",
  "updated_at": "2026-01-01T00:00:00Z",
  "status": "degraded",
  "components": [
    {
      "name": "API",
      "description": "",
      "status": "up",
      "uptime_pct": 99.98,
      "uptime_days": [
        { "day": "2026-01-01", "uptime_pct": 100, "total_checks": 1440 }
      ]
    }
  ],
  "incidents": [],
  "maintenances": []
}
```

Contrato exacto en `api/openapi.yaml` (coordina con `api`; si falta, propón el schema en `STATUS.md`).

## 9. Caché e invalidación

- Cache en memoria por `slug` con TTL 30s (evita golpear DB en cada request).
- Invalidación por cambio de estado: si `scheduler-status` expone un bus, suscríbete; si no, TTL es
  suficiente en MVP. Documenta la decisión.
- Nunca cachear datos privados; solo páginas `is_public=true`.

## 10. Tests y Done

- [ ] Golden files para: página up, página degraded, página sin datos, 404.
- [ ] JSON válido y estable (orden de componentes, fechas RFC3339).
- [ ] Agregación de grupos correcta (peor estado y uptime ponderado).
- [ ] Branding aplicado (title/color/logo) y sin XSS con datos maliciosos.
- [ ] `go test ./...` y `go vet ./...` verdes.
- [ ] Fila actualizada en `STATUS.md` con handoff para `api` y `qa`.
