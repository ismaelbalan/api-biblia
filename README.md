# API Bíblica — Innovasis Challenge

API REST en **Go + Gin** que consulta versículos bíblicos en español por tema (vía [`bibleverse-api.com`](https://bibleverse-api.com)) y permite guardar, listar y eliminar temas y versículos favoritos en un archivo JSON local.

Desarrollada bajo **Organic Driven Development (ODD)**, **Vertical Slices Development** y un flujo trazable de **3 agentes (Planner → Worker → Reviewer)** con evidencia en Git.

---

## Arquitectura y metodología

- **ODD (Organic Driven Development):** el servicio crece estrictamente a partir de las necesidades del reto, sin sobreingeniería (sin base de datos ni autenticación; persistencia atómica local en JSON).
- **Vertical Slices:** el código se organiza por funcionalidades completas en lugar de capas horizontales desconectadas. Cada slice incluye su modelo/catálogo, acceso a datos o cliente externo, handler HTTP y tests.
- **Flujo de 3 agentes:**
  1. **Planner:** define el contrato HTTP, esquemas JSON, códigos de error y pruebas esperadas **antes** del código (`docs/<slice>/plan.md`).
  2. **Worker:** implementa el slice y sus pruebas automatizadas siguiendo el plan.
  3. **Reviewer:** audita el plan contra el reto y el código contra el plan, ejecutando verificaciones propias (`docs/<slice>/review.md`). Si detecta un bloqueante, el Worker lo corrige y el Reviewer re-verifica.

### Estructura del repositorio

```text
api-biblia/
├── cmd/api/
│   ├── main.go                 # Router Gin, middlewares globales y wiring
│   └── main_test.go            # Tests de router, errores globales e independencia de Bible API
├── internal/apierror/
│   └── apierror.go             # Formato común JSON de errores HTTP
├── slices/
│   ├── verses/                 # Slice 1: catálogo de 5 temas y cliente bibleverse-api.com
│   │   ├── catalog.go
│   │   ├── client.go
│   │   ├── handler.go
│   │   └── verses_test.go
│   └── favorites/              # Slice 2: CRUD local con persistencia atómica en JSON
│       ├── model.go
│       ├── store.go
│       ├── handler.go
│       └── favorites_test.go
├── docs/
│   ├── verses/
│   │   ├── plan.md             # Contrato y pruebas esperadas del slice verses
│   │   └── review.md           # Revisión, hallazgo bloqueante H1 y re-verificación
│   └── favorites/
│       ├── plan.md             # Contrato, esquemas y persistencia atómica de favorites
│       └── review.md           # Revisión independiente y pruebas E2E
├── .env.example                # Variables de entorno documentadas (sin secretos)
├── .dockerignore
├── Dockerfile                  # Build multi-stage en Alpine
├── docker-compose.yml          # Servicio con volumen persistente ./data:/app/data
├── go.mod
└── go.sum
```

---

## Evidencias del flujo de 3 agentes en Git

El historial en `main` conserva cada etapa en commits atómicos, incluyendo un ciclo real de **hallazgo bloqueante → corrección → re-verificación** en `verses`:

| Slice | Fase / Rol | Commit | Evidencia |
| :--- | :--- | :--- | :--- |
| Base | Bootstrap | `50c2897`, `e24e195` | `.gitignore`, `.env.example`, `go.mod`, `go.sum`, arranque mínimo Gin |
| `verses` | 1. Planner (`Gemini Neon`) | `57543f3` | [`docs/verses/plan.md`](docs/verses/plan.md) (antes del código) |
| `verses` | 2. Worker (`Claude Sonnet`) | `a0e2064` | `slices/verses/*` y wiring en `cmd/api/main.go` |
| `verses` | 3. Reviewer (`Claude Opus`) | `34ad7f7` | [`docs/verses/review.md`](docs/verses/review.md) — hallazgo bloqueante **H1** (errores fuera del formato común JSON) |
| `verses` | 4. Worker (`Gemini Helium`*) | `1aaac8b` | Corrección **H1**: `internal/apierror`, `NoRoute`, `CustomRecovery` y `cmd/api/main_test.go` |
| `verses` | 5. Reviewer (`Claude Opus`) | `82d70c0` | Re-verificación de **H1** → **APROBADO** |
| `favorites` | 1. Planner (`Gemini Neon`) | `cfc30a2` | [`docs/favorites/plan.md`](docs/favorites/plan.md) (y enmienda `O1`/`O5` en `verses/plan.md`) |
| `favorites` | 2. Worker (`Claude Sonnet`) | `c65d9fd` | `slices/favorites/*` y wiring en `cmd/api/main.go` |
| `favorites` | 3. Reviewer (`Gemini Carbon`*) | `27bf683` | [`docs/favorites/review.md`](docs/favorites/review.md) — pruebas E2E reales → **APROBADO** |

> *Los cambios de modelo por límite de cuota quedaron registrados explícitamente en el encabezado de cada `review.md` sin atribuirlos a otro modelo.

Puedes inspeccionar la secuencia completa tras clonar:

```bash
git log --reverse --stat --oneline
```

---

## Configuración

Copia la plantilla y coloca tu API key de [`bibleverse-api.com`](https://bibleverse-api.com) (el archivo `.env` está ignorado por Git y **nunca** debe subirse):

```bash
cp .env.example .env
```

Variables de entorno:

| Variable | Obligatoria | Default | Descripción |
| :--- | :---: | :--- | :--- |
| `PORT` | No | `8080` | Puerto HTTP del servidor. |
| `BIBLEVERSE_API_KEY` | Para `/verses` | — | API key de `bibleverse-api.com`. Si falta, `/topics/:id/verses` responde `502` y `/favorites` sigue funcionando. |
| `BIBLE_API_TIMEOUT_SECONDS` | No | `10` | Timeout por petición al proveedor externo (en segundos). |
| `BIBLEVERSE_API_BASE_URL` | No | `https://api.bibleverse-api.com` | Sobrescribe la URL base del proveedor (útil en tests/mocks). |
| `FAVORITES_FILE` | No | `data/favorites.json` | Ruta del archivo JSON local de favoritos. En Docker usa `/app/data/favorites.json`. |

---

## Cómo ejecutar desde un clon limpio

### Opción 1 — Docker Compose (recomendada)

Requiere Docker Engine y Docker Compose v2.

```bash
git clone <URL_DEL_REPO>
cd api-biblia
cp .env.example .env
# Edita .env y agrega tu BIBLEVERSE_API_KEY

docker compose up --build -d
docker compose ps
curl -s http://localhost:8080/health | jq
```

Los favoritos se persisten en `./data/favorites.json` mediante el volumen `./data:/app/data`, por lo que sobreviven a `docker compose restart` y `docker compose down && docker compose up -d`.

Para ver logs o detener el servicio:

```bash
docker compose logs -f
docker compose down
```

### Opción 2 — Ejecución local con Go

Requiere Go instalado (el proyecto usa Go `1.27.5` en `go.mod`).

```bash
cp .env.example .env
# Edita .env y agrega tu BIBLEVERSE_API_KEY

set -a; source .env; set +a
go run ./cmd/api
```

*(Si el puerto `8080` está ocupado, ejecuta con `PORT=8081 go run ./cmd/api`.)*

---

## Contrato HTTP

### Endpoints

| Método | Ruta | Descripción | Respuesta esperada |
| :---: | :--- | :--- | :--- |
| `GET` | `/health` | Estado del servicio | `200 {"status":"ok"}` |
| `GET` | `/api/v1/topics` | Lista los 5 temas del catálogo (sin API externa) | `200 {"topics":[...]}` |
| `GET` | `/api/v1/topics/:topicId/verses` | Versículos del tema (`version=rv1960` por defecto, o `version=nvi`) | `200 {"topic":...,"version":...,"verses":[...],"attribution":...}` |
| `GET` | `/api/v1/favorites` | Lista favoritos locales (sin API externa) | `200 {"favorites":[...]}` |
| `POST` | `/api/v1/favorites` | Guarda un tema o versículo (idempotente) | `201` (nuevo) / `200` (duplicado) |
| `DELETE` | `/api/v1/favorites/:id` | Elimina un favorito por su `id` | `204` (sin cuerpo) / `404` |

### Catálogo de temas soportados

| Tema | Identificador (`topicId`) | Referencias |
| :--- | :--- | :--- |
| Alma | `soul` | Génesis 2:7, Salmos 42:1, Mateo 10:28 |
| Elección | `election` | Efesios 1:4, Romanos 8:29, 1 Pedro 2:9 |
| Bautismo | `baptism` | Mateo 28:19, Romanos 6:4, Hechos 2:38 |
| Santa Cena | `holy-supper` | Lucas 22:19, 1 Corintios 11:24, 1 Corintios 11:25 |
| Vestimenta | `clothing` | 1 Timoteo 2:9, Colosenses 3:12, 1 Pedro 3:3 |

Mapeo en `bibleverse-api.com`: `rv1960` → `spanishrvr1960`, `nvi` → `spanishnvi`.

### Esquemas JSON para crear favoritos (`POST /api/v1/favorites`)

**Tema** (unicidad por `(type, topic_id)`):

```json
{
  "type": "topic",
  "topic_id": "holy-supper"
}
```

**Versículo** (unicidad por `(type, book, chapter, verse, version)`; la misma cita en `rv1960` y `nvi` son 2 favoritos distintos):

```json
{
  "type": "verse",
  "book": "Lucas",
  "chapter": 22,
  "verse": 19,
  "text": "Y tomó el pan y dio gracias...",
  "version": "rv1960"
}
```

### Formato común de errores JSON

Todas las respuestas de error (incluyendo rutas inexistentes y recuperación de `panic`) comparten la misma envolvente:

```json
{
  "error": {
    "code": "TOPIC_NOT_FOUND",
    "message": "El tema solicitado no existe en el catálogo."
  }
}
```

| HTTP | `error.code` | Cuándo ocurre |
| :---: | :--- | :--- |
| `400` | `INVALID_INPUT` | JSON malformado, campos desconocidos, `type` inválido, campos requeridos ausentes o mezcla de campos `topic`/`verse`. |
| `400` | `INVALID_VERSION` | `version` distinta de `rv1960` y `nvi`. |
| `404` | `TOPIC_NOT_FOUND` | El tema solicitado no existe en el catálogo. |
| `404` | `FAVORITE_NOT_FOUND` | El favorito indicado en `DELETE` no existe. |
| `404` | `ROUTE_NOT_FOUND` | Ruta inexistente o método HTTP no registrado. |
| `500` | `STORAGE_ERROR` | Fallo de escritura local en disco (preserva los favoritos previos). |
| `507` | `STORAGE_FULL` | Sin espacio en disco (`ENOSPC`) al escribir favoritos (preserva los previos). |
| `500` | `INTERNAL_ERROR` | Error interno recuperado por middleware de `panic`. |
| `502` | `PROVIDER_ERROR` | Fallo de `bibleverse-api.com` o `BIBLEVERSE_API_KEY` ausente (nunca expone la API key). |
| `504` | `PROVIDER_TIMEOUT` | Timeout al consultar `bibleverse-api.com`. |

---

## Pruebas automatizadas

No requieren red ni API key real (usan `httptest.NewServer` y mocks):

```bash
go vet ./...
go test -count=1 -v ./...
```

Cobertura principal:
- **`slices/verses`:** listado de 5 temas, `rv1960` por defecto y `nvi` con las mismas referencias, `400` versión inválida, `404` tema inexistente, `502` fallos del proveedor sin filtrar API key, `504` timeout y contrato HTTP del cliente.
- **`slices/favorites`:** arranque vacío sin archivo, CRUD de temas y versículos, misma cita en dos versiones, idempotencia sin reescribir en disco, persistencia tras reinicio, validaciones estrictas, archivo corrupto y fallos de escritura (`500`/`507`) conservando favoritos previos.
- **`cmd/api`:** `/health`, errores globales `NoRoute` y `CustomRecovery`, y operación completa de favoritos con Bible API caída.

---

## Pruebas manuales (`curl` + `jq`)

Con el servidor corriendo en `http://localhost:8080`:

```bash
# 1. Salud y catálogo de temas
curl -s http://localhost:8080/health | jq
curl -s http://localhost:8080/api/v1/topics | jq

# 2. Versículos por tema (rv1960 por defecto y nvi)
curl -s http://localhost:8080/api/v1/topics/holy-supper/verses | jq
curl -s "http://localhost:8080/api/v1/topics/soul/verses?version=nvi" | jq

# 3. Errores documentados
curl -i "http://localhost:8080/api/v1/topics/soul/verses?version=kjv"
curl -i "http://localhost:8080/api/v1/topics/inexistente/verses"
curl -i "http://localhost:8080/api/v1/ruta-inexistente"

# 4. Favoritos: listar vacío, crear tema y versículo (desde la propia API)
curl -s http://localhost:8080/api/v1/favorites | jq

curl -s -X POST http://localhost:8080/api/v1/favorites \
  -H "Content-Type: application/json" \
  -d '{"type":"topic","topic_id":"holy-supper"}' | jq

VERSE_JSON=$(curl -s http://localhost:8080/api/v1/topics/baptism/verses | jq -c '.verses[0] + {type:"verse"}')
curl -s -X POST http://localhost:8080/api/v1/favorites \
  -H "Content-Type: application/json" \
  -d "$VERSE_JSON" | jq

# 5. Reenviar el mismo tema debe responder 200 OK (idempotente, mismo id)
curl -i -X POST http://localhost:8080/api/v1/favorites \
  -H "Content-Type: application/json" \
  -d '{"type":"topic","topic_id":"holy-supper"}'

# 6. Eliminar un favorito por ID (reemplaza <ID>)
curl -i -X DELETE http://localhost:8080/api/v1/favorites/<ID>
```

---

## Notas operativas

- Cada consulta a `/api/v1/topics/:topicId/verses` invoca a `bibleverse-api.com` sin caché (~1.6–2.9 s medidos en pruebas reales).
- Las traducciones `spanishrvr1960` y `spanishnvi` están sujetas a la cuota del plan de tu API key en `bibleverse-api.com`. Si el proveedor responde `429`, la API devuelve `502 PROVIDER_ERROR`.
- En `spanishnvi`, el proveedor devuelve el encabezado del salmo incluido en el texto de `Salmos 42:1` (observación no bloqueante `H2` documentada en [`docs/verses/review.md`](docs/verses/review.md)).
