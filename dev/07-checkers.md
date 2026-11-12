# 07 — Checkers (agente `checkers`)

## 1. Misión

Construir el motor de comprobaciones: interfaz de plugin, registry y los checkers HTTP, TCP e ICMP.
El paquete `pkg/checkers` debe ser reutilizable por el futuro agente Go, por lo que es autocontenido.

## 2. Depende de / bloquea

- **Depende de:** `backend-core` (solo `go.mod`).
- **Bloquea a:** `scheduler-status`, `api` (`/monitor-types`), `frontend` (formularios dinámicos).

## 3. Propiedad (write scope)

```
pkg/checkers/**
```

No importes `apps/server/internal/**`. No edites `go.mod`.

## 4. Entregables

```
pkg/checkers/checker.go        # Status, Result, Checker, Descriptor, Registry
pkg/checkers/registry.go
pkg/checkers/http.go
pkg/checkers/tcp.go
pkg/checkers/icmp.go
pkg/checkers/guard.go          # SSRF guard
pkg/checkers/schema.go         # schemas embebidos o construidos
pkg/checkers/*_test.go
```

## 5. Contrato exacto

Implementa literalmente `03-contracts.md` §5. Recuerda:

- `Check` devuelve `error` **solo** por config inválida o fallo interno.
- Un check fallido es `Result{Status: StatusDown, Err: "..."}` con `error == nil`.
- Timeout del contexto → `Result{Status: StatusDown, Err: "timeout"}`.
- `Result.Latency` mide solo la operación de red.
- `Metadata` JSON-serializable, sin secretos.

`NewRegistry()` registra los tres checkers por defecto. `Register` rechaza duplicados y tipos vacíos.
`Descriptors()` devuelve orden estable (`http`, `tcp`, `icmp`) para tests deterministas.

## 6. HTTP checker

Config y reglas de `03-contracts.md` §5.1. Requisitos:

- Cliente `http.Client` con `Timeout` derivado del contexto y transporte con `DialContext` controlado.
- No seguir redirects si `follow_redirects=false` (`CheckRedirect: http.ErrUseLastResponse`).
- `skip_tls_verify` solo afecta al transporte de ese check (no global).
- Leer como máximo 1 MiB del body para evaluar `body_contains`/`body_regex`.
- `expected_status` vacío → `[200]`.
- Metadata: `status_code`, `final_url`, `redirects`, `tls_expiry_days` (si HTTPS y handshake disponible).
- Errores de red → `StatusDown` con mensaje estable (`connection_refused`, `dns_error`, `tls_error`,
  `timeout`) para que el status engine no dependa del texto libre.
- Tests: 200 ok, 500 down, body mismatch, regex, timeout, redirect follow/no-follow, TLS con
  `httptest.NewTLSServer` + `skip_tls_verify`, header requerido, método POST con body.

## 7. TCP checker

Config y reglas de `03-contracts.md` §5.2. Requisitos:

- `net.Dialer` con timeout del contexto.
- `send`/`expect` opcionales; `expect` sin `send` es válido (se lee lo que envíe el servidor).
- Leer con deadline y límite de 64 KiB.
- Metadata: `remote_addr`.
- Tests con `net.Listen` local: connect ok, refused, send/expect ok, expect mismatch, timeout.

## 8. ICMP checker

Config y reglas de `03-contracts.md` §5.3. Requisitos:

- Usa `golang.org/x/net/icmp` + `ipv4`/`ipv6`.
- `privileged=false`: `icmp.ListenPacket("udp4", "0.0.0.0")` y `"udp6", "::"` con fallback.
- `privileged=true`: `"ip4:icmp"` / `"ip6:ipv6-icmp"` (documenta que requiere `CAP_NET_RAW`).
- Resolver host con `net.DefaultResolver`, elegir IPv4/IPv6.
- `count` paquetes, calcular pérdida y latencia media; si pérdida > 0 → `StatusDown`.
- Si el entorno no permite ICMP, devuelve `error` de ejecución (no `down`), para no generar falsos
  positivos; el scheduler lo tratará como `unknown`.
- Metadata: `packets_sent`, `packets_recv`, `packet_loss_pct`, `avg_rtt_ms`.
- Tests: al menos resolución inválida y `Validate`; los tests de red real se marcan con
  `testing.Short()` o se omiten si no hay permisos.

## 9. SSRF guard (`guard.go`)

- `Guard` con opción `AllowPrivate bool`.
- Resuelve el host y rechaza IPs loopback, privadas (RFC1918), link-local, multicast, unspecified y
  `169.254.169.254` cuando `AllowPrivate=false`.
- Se aplica en HTTP (antes de cada request y en cada redirect) y TCP.
- Exporta `CheckHost(ctx, host string) error` y `CheckIP(ip net.IP) error`.
- Tests con IPs representativas y hosts resueltos con un resolver fake.

## 10. Schemas

- Cada checker expone `Schema()` como `json.RawMessage` válido y conforme al subconjunto de
  `03-contracts.md` §5.4.
- Incluye `title`, `description`, `default` y validaciones (`format`, `minimum`, `maximum`, `enum`).
- `Validate` compila el schema con `santhosh-tekuri/jsonschema/v5` y además valida reglas semánticas
  (p. ej. `port` rango, `url` http/https, `count` 1–10).
- Test que recorre `Registry.Descriptors()` y compila cada schema.

## 11. Tests y Done

- [ ] `go test ./pkg/checkers/...` verde.
- [ ] `go vet ./...` limpio.
- [ ] Cobertura de los tres checkers y del guard.
- [ ] `Descriptors()` estable y con schemas válidos.
- [ ] Ningún import de `apps/server/internal/**`.
- [ ] Fila actualizada en `STATUS.md` con handoff para `scheduler-status`, `api` y `frontend`.
