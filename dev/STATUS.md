# STATUS — Tablero de coordinación

> Única fuente de estado. Cada agente actualiza **solo su fila** y añade notas en su sección.
> No borres entradas de otros. El master lee esto antes de revisar.

## 1. Tablero

| Agente | Ola | Estado | Entregado | Bloqueos / notas |
|---|---|---|---|---|
| `backend-core` | 0 | `pending` | — | — |
| `database` | 0 | `pending` | — | — |
| `api` (OpenAPI) | 0 | `pending` | — | — |
| `devops` | 0 | `pending` | — | — |
| `auth` | 1 | `pending` | — | — |
| `checkers` | 1 | `pending` | — | — |
| `scheduler-status` | 1 | `pending` | — | — |
| `frontend` | 1 | `pending` | — | — |
| `statuspage` | 1 | `pending` | — | — |
| `qa` | 1 | `pending` | — | — |
| `api` (handlers) | 2 | `pending` | — | — |
| `backend-core` (wiring) | 2 | `pending` | — | — |
| `frontend` (datos reales) | 2 | `pending` | — | — |
| `statuspage` (datos reales) | 2 | `pending` | — | — |
| `master` | 3 | `pending` | — | — |

Estados válidos: `pending`, `in_progress`, `done`, `partial`, `blocked`.

## 2. Propuestas de contrato

Formato:

```
### [fecha] [agente] — <título>
- Qué:
- Por qué:
- Impacto:
- Alternativa:
- Decisión del master: pending | approved | rejected
```

_(vacío)_

## 3. Decisiones registradas

| Fecha | Decisión | Motivo |
|---|---|---|
| — | Single-org en MVP | Simplicidad; repositorios aislados para multi-org futuro |
| — | River sobre Postgres | Evitar Redis obligatorio en self-hosted |
| — | Status page SSR con Go | Sin Node en producción; SEO y binario único |
| — | Checkers autocontenidos en `pkg/checkers` | Reutilización por el agente Go |

## 4. Bloqueos activos

| Agente | Bloqueo | Necesita de | Acción |
|---|---|---|---|
| — | — | — | — |

## 5. Handoff log

Añade una entrada al terminar tu tarea:

```
### [fecha] [agente] — <estado>
- Entregado:
- Comandos ejecutados:
- Decisiones dentro del scope:
- Handoff:
- Riesgos / deuda:
```

_(vacío)_

## 6. Notas del orquestador

- Olas y dependencias: ver `README.md` §5.
- Durante olas paralelas, **solo el orquestador/master ejecuta git**.
- Antes de arrancar una ola, verifica que las dependencias estén `done`.
- Si un agente queda `blocked`, no lances la siguiente ola que dependa de él.
