# Revisión del Slice `favorites`

- **Agente / Rol:** `Reviewer`
- **Slice:** `favorites`
- **Modelo utilizado:** `Gemini Carbon (Medium)` *(Nota de trazabilidad: la compilación y corrida inicial de `go vet`/`go test` comenzó en `Claude Opus`; por límite de cuota de Opus el usuario cambió el selector a `Gemini Carbon` para completar la auditoría y las pruebas E2E, manteniendo separación de familia respecto al Worker en `Claude Sonnet`.)*
- **Fecha:** `2026-12-22`
- **Commits revisados:** `cfc30a2` (plan) y `c65d9fd` (implementación)
- **Veredicto:** ✅ **APROBADO** — 0 hallazgos bloqueantes; 2 hallazgos menores no bloqueantes (`H1`, `H2`).

---

## 1. Revisión del plan contra el reto

| Requisito del reto (`Innovasis Challenge.pdf`) | ¿Lo cubre `plan.md`? | Evidencia |
| :--- | :---: | :--- |
| Guardar un tema del catálogo o un versículo devuelto por la API | ✅ | §2.1 y §2.2 (`type: "topic"` y `type: "verse"`) |
| Listar todos los favoritos y eliminar cualquiera por su ID | ✅ | §4.1 (`GET /api/v1/favorites`) y §4.3 (`DELETE /api/v1/favorites/:id`) |
| Un versículo guardado conserva referencia, texto y versión | ✅ | §2.1 (`book`, `chapter`, `verse`, `text`, `version`) |
| Misma referencia en dos versiones = dos favoritos distintos | ✅ | §3 clave `(type, book, chapter, verse, version)` |
| Duplicado no crea un segundo registro | ✅ | §3 respuesta idempotente `200 OK` sin reescritura |
| Una sola lista local persistida en archivo JSON | ✅ | §1 y §6 (`FAVORITES_FILE`, default `data/favorites.json`) |
| Inicia vacía si el archivo no existe y sobrevive a reinicio | ✅ | §6 (`os.ErrNotExist` → `[]`, escritura atómica + recarga) |
| Funciona aunque Bible API esté temporalmente indisponible | ✅ | §1 y §8 caso #7 (cero llamadas al proveedor externo) |
| Sin base de datos ni autenticación | ✅ | §1 (`FileStore` con biblioteca estándar de Go) |
| Documenta esquema JSON de cada tipo de favorito y formato común de errores | ✅ | §2.2 y §5 (tabla consolidada de toda la API) |
| Error de escritura local se informa al cliente y conserva favoritos previos | ✅ | §5 (`500 STORAGE_ERROR`, `507 STORAGE_FULL`) y §6 (`CreateTemp` + `Sync` + `Rename`) |

**Conclusión del plan:** cumple íntegramente las especificaciones y criterios de aceptación del reto.

---

## 2. Verificaciones propias del Reviewer

Además de auditar línea por línea `model.go`, `store.go`, `handler.go`, `favorites_test.go`, `cmd/api/main.go` y `cmd/api/main_test.go`, ejecuté verificaciones independientes contra el binario compilado real:

| # | Verificación | Resultado |
| :---: | :--- | :--- |
| V1 | `go vet ./...` | ✅ sin advertencias |
| V2 | `go test -count=1 ./...` (`cmd/api`, `slices/favorites`, `slices/verses`) | ✅ PASS (todos los paquetes en verde) |
| V3 | **Arranque limpio con Bible API caída** (`BIBLEVERSE_API_KEY=""` y `BIBLEVERSE_API_BASE_URL="http://127.0.0.1:1"`): `GET /topics/soul/verses` da `502`, mientras `GET /api/v1/favorites` responde `200 {"favorites":[]}` sin crear el archivo aún | ✅ |
| V4 | **CRUD completo sin Bible API**: `POST` tema (`holy-supper` → `201`) + `POST` versículo `rv1960` (`201`) + mismo versículo en `nvi` (`201`) = 3 registros distintos | ✅ |
| V5 | **Idempotencia en binario real**: reenviar tema y versículo existentes responde `200 OK` con el mismo `id` y mantiene el conteo en 3 | ✅ |
| V6 | **Reinicio real del proceso SO**: terminar el proceso (`kill`) y levantar un nuevo proceso sobre el mismo `FAVORITES_FILE` conserva los 3 favoritos intactos | ✅ |
| V7 | **Fallo real de escritura en caliente (`chmod 500` al directorio de datos)**: tanto `POST` como `DELETE` responden `500 STORAGE_ERROR` en JSON común; el hash SHA-256 del archivo en disco no cambia (`disk_unchanged=true`) y `GET /api/v1/favorites` mantiene los 3 favoritos | ✅ |
| V8 | **Eliminación y casos borde HTTP**: `DELETE /api/v1/favorites/:id` → `204` (0 bytes); segundo `DELETE` al mismo ID → `404 FAVORITE_NOT_FOUND`; `DELETE /api/v1/favorites/` → `404 ROUTE_NOT_FOUND` JSON; `POST` con `null` → `400 INVALID_INPUT` JSON | ✅ |
| V9 | **Integración entre slices (`verses` → `favorites`)**: consultar `GET /api/v1/topics/baptism/verses` contra el proveedor real y enviar `.verses[0] + {"type":"verse"}` directo a `POST /api/v1/favorites` | ✅ `201 Created` sin fricción de esquema |

---

## 3. Hallazgos (no bloqueantes)

### H1 — 🟡 NO BLOQUEANTE: `POST /api/v1/favorites` sin límite de tamaño de cuerpo (`MaxBytesReader`)

- **Criterio afectado:** Validación defensiva de entradas en `POST /api/v1/favorites` (`plan.md` §2.3).
- **Cómo reproducir:**
  ```bash
  python3 -c 'import json; print(json.dumps({"type":"verse","book":"Lucas","chapter":22,"verse":19,"text":"A"*1000000,"version":"rv1960"}))' \
    | curl -s -o /dev/null -w "%{http_code}\n" -X POST http://localhost:8080/api/v1/favorites \
      -H "Content-Type: application/json" --data-binary @-
  ```
- **Resultado obtenido:** `201 Created` (el servidor decodifica y persiste el cuerpo completo sin cota superior de bytes).
- **Resultado esperado:** En un entorno expuesto a Internet sería deseable acotar el cuerpo con `http.MaxBytesReader` (p. ej. 64 KB) y responder `400 INVALID_INPUT` o `413`.
- **Por qué no es bloqueante:** El alcance ODD del reto es un servicio sin exposición multiusuario ni requisito de cuota de payload; agregar límites no solicitados no afecta ningún criterio de aceptación.

### H2 — 🟡 NO BLOQUEANTE: comparación exacta de `book` al detectar duplicados de versículo enviados manualmente

- **Criterio afectado:** Regla de duplicados de versículos `(type, book, chapter, verse, version)` (`plan.md` §3).
- **Cómo reproducir:**
  ```bash
  curl -s -X POST http://localhost:8080/api/v1/favorites -H 'Content-Type: application/json' \
    -d '{"type":"verse","book":"Génesis","chapter":2,"verse":7,"text":"Texto...","version":"rv1960"}'
  curl -s -X POST http://localhost:8080/api/v1/favorites -H 'Content-Type: application/json' \
    -d '{"type":"verse","book":"genesis","chapter":2,"verse":7,"text":"Texto...","version":"rv1960"}'
  ```
- **Resultado obtenido:** Ambos responden `201 Created` porque `Favorite.key()` compara `Book` de manera exacta tras `strings.TrimSpace`.
- **Resultado esperado:** Si un cliente construyera payloads a mano con distinta capitalización o sin tilde, podría esperar que se trataran como la misma cita.
- **Por qué no es bloqueante:** El reto define guardar *"un versículo devuelto por la API"*, y el slice `verses` devuelve siempre el `book` canónico del catálogo (`"Génesis"`), como se comprobó en `V9`. Además, la implementación coincide exactamente con lo especificado en `plan.md` §2.3 y §3.

---

## 4. Conclusión

El contrato ([docs/favorites/plan.md](plan.md)), la implementación (`slices/favorites/*` y `cmd/api/*`) y esta revisión coinciden. No se requieren cambios correctivos antes de pasar a la dockerización y documentación final.
