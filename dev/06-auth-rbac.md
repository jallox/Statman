# 06 — Auth y RBAC (agente `auth`)

## 1. Misión

Implementar autenticación, sesiones, API tokens, CSRF y autorización por permisos. Eres la única
puerta de entrada al sistema: cualquier fallo aquí es crítico.

## 2. Depende de / bloquea

- **Depende de:** `backend-core` (dominio/puertos), `database` (store), `api` (OpenAPI de auth).
- **Bloquea a:** `api` (handlers protegidos), `frontend` (login/sesión), `qa`.

## 3. Propiedad (write scope)

```
apps/server/internal/auth/**
```

No edites `internal/api/**` (el router monta tu `Handler`), ni `internal/store/**`, ni migraciones.

## 4. Entregables

```
apps/server/internal/auth/password.go
apps/server/internal/auth/session.go
apps/server/internal/auth/token.go
apps/server/internal/auth/csrf.go
apps/server/internal/auth/rbac.go
apps/server/internal/auth/service.go
apps/server/internal/auth/middleware.go
apps/server/internal/auth/http.go
apps/server/internal/auth/bootstrap.go
apps/server/internal/auth/*_test.go
```

## 5. Contrato público que expones

```go
type Service struct { /* deps: UserRepository, SessionRepository, APITokenRepository, RoleRepository, AuditRepository, Clock, Config */ }

func NewService(deps Deps) *Service

func (s *Service) Login(ctx context.Context, email, password, ip, userAgent string) (LoginResult, error)
func (s *Service) Logout(ctx context.Context, sessionID uuid.UUID) error
func (s *Service) AuthenticateSession(ctx context.Context, rawToken string) (*domain.User, *domain.Session, error)
func (s *Service) AuthenticateAPIToken(ctx context.Context, rawToken string) (*domain.User, *domain.APIToken, error)
func (s *Service) ChangePassword(ctx context.Context, userID uuid.UUID, current, next string) error
func (s *Service) BootstrapAdmin(ctx context.Context, email, password string) error
func (s *Service) CreateAPIToken(ctx context.Context, userID uuid.UUID, name string, scopes []string, expiresAt *time.Time) (raw string, token *domain.APIToken, err error)
func (s *Service) RevokeAPIToken(ctx context.Context, userID, tokenID uuid.UUID) error

type LoginResult struct {
    User      *domain.User
    SessionID uuid.UUID
    RawToken  string
    CSRFToken string
    ExpiresAt time.Time
}

// Handler monta /api/v1/auth/*
func NewHandler(svc *Service, cfg *config.Config) http.Handler

// Middleware
func Middleware(svc *Service, cfg *config.Config) func(http.Handler) http.Handler
func RequirePermission(perms ...string) func(http.Handler) http.Handler
```

El `Middleware` debe:

1. Intentar sesión por cookie `statman_session`; si no, `Authorization: Bearer`.
2. Cargar usuario y rol; rechazar usuario inactivo.
3. Inyectar `User`, `Session`, `APIToken` y permisos en el contexto con claves tipadas.
4. Aplicar CSRF en mutaciones autenticadas por cookie.
5. Añadir `WWW-Authenticate` en 401.

## 6. Contraseñas

- Argon2id con parámetros de `03-contracts.md` §9.
- Formato codificado: `$argon2id$v=19$m=65536,t=3,p=2$<salt_b64>$<hash_b64>`.
- Comparación en tiempo constante (`subtle.ConstantTimeCompare`).
- `hashPassword`/`verifyPassword` con tests de vector conocido, salt distinto por hash y rechazo de
  formato corrupto.
- Longitud mínima 8; máximo 128 (evita DoS de hashing).

## 7. Sesiones

- Token 32 bytes `crypto/rand` → base64url. Guardar **SHA-256** en `sessions.token_hash`.
- Cookie `statman_session`: `HttpOnly`, `Secure` según config, `SameSite=Lax`, `Path=/`, `MaxAge=7d`.
- Rotación de sesión en login (crear nueva, borrar la anterior si aplica).
- `expires_at` validado en cada request; sesiones expiradas se borran por job de retención.
- No revelar si el email existe: mismo error `ErrUnauthorized` para usuario inexistente o password
  incorrecta.

## 8. CSRF

- Token 32 bytes por sesión; guardar SHA-256 en `sessions.csrf_hash`.
- Se devuelve en el body de login y en `GET /auth/me`.
- Obligatorio `X-CSRF-Token` en `POST/PUT/PATCH/DELETE` autenticados por cookie.
- Comparación en tiempo constante. Los API tokens (Bearer) no requieren CSRF.

## 9. API tokens

- Formato: `stm_<prefix8>_<secret43>` (base64url de 32 bytes).
- Guardar `prefix`, `sha256(secret completo)` y `scopes`.
- Validar `expires_at` y `revoked_at`.
- `Touch` de `last_used_at` como máximo una vez por minuto (evita writes por request).
- Scopes: subconjunto de permisos del usuario; al autenticar, los permisos efectivos son
  `intersección(rol, scopes)`.

## 10. RBAC

- Constantes de permisos de `03-contracts.md` §7.
- `HasPermission(user, role, perm)`: `owner` (`*`) concede todo; `admin` concede todos los permisos
  listados; resto por intersección.
- `RequirePermission(perms...)` exige **todos** los permisos indicados.
- Tests de matriz: owner, admin, editor, viewer × todos los permisos.
- Regla: no se puede eliminar/desactivar al último `owner` activo (valida en servicio de usuarios de
  `api`; expón un helper `CanRemoveOwner(ctx, targetID) error`).

## 11. Bootstrap

- Si `UserRepository.Count() == 0` y hay `STATMAN_SEED_ADMIN_EMAIL` + `STATMAN_SEED_ADMIN_PASSWORD`,
  crear usuario `owner` con email normalizado a minúsculas.
- Idempotente. Nunca loguear la contraseña.
- Si no hay usuarios ni seed, el sistema arranca pero el login no tiene cuentas; documenta cómo crear
  el primer admin (`statman create-admin` puede añadirse en `cmd` por `backend-core`; si no existe,
  usa el seed).

## 12. Handlers HTTP (`NewHandler`)

- `POST /api/v1/auth/login` → set cookie + `{ user, csrf_token, expires_at }`.
- `POST /api/v1/auth/logout` → borra sesión y cookie.
- `GET /api/v1/auth/me` → `{ user, role, permissions, csrf_token }`.
- `POST /api/v1/auth/change-password` → valida actual y aplica política.
- `GET/POST/DELETE /api/v1/api-tokens` → tokens propios (el POST devuelve el token en claro **una vez**).
- Rate limit de login: 5/15min por IP+email, en memoria, con limpieza periódica.
- Respuestas de error en RFC 7807 (helper compartido; si `api` lo provee, úsalo; si no, define uno
  local y avisa en `STATUS.md`).

## 13. Auditoría

Registra con `AuditRepository`: `auth.login.success`, `auth.login.failure`, `auth.logout`,
`auth.password.changed`, `token.created`, `token.revoked`, `user.created`, `user.updated`,
`user.deleted`. Metadatos sin secretos.

## 14. Tests y Done

- [ ] `password_test.go`: hash/verify, salt único, formato inválido, longitud.
- [ ] `session_test.go`: crear, autenticar, expirar, borrar, token inválido.
- [ ] `csrf_test.go`: acepta token correcto, rechaza ausente/incorrecto en mutaciones.
- [ ] `token_test.go`: crear/validar/revocar, scopes y expiración.
- [ ] `rbac_test.go`: matriz completa de roles y permisos.
- [ ] `http_test.go`: login ok/ko, me, logout, change-password, rate limit.
- [ ] `bootstrap_test.go`: idempotente, no en producción sin seed.
- [ ] `go test ./...` y `go vet ./...` verdes.
- [ ] Fila actualizada en `STATUS.md` con handoff para `api` y `frontend`.
