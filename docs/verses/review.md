# Revisión del Slice `verses`

- **Agente / Rol:** `Reviewer`
- **Slice:** `verses`
- **Modelo utilizado:** `Claude Opus` (familia distinta al Planner `Gemini Neon` y al Worker `Claude Sonnet`)
- **Fecha:** `2026-12-21`
- **Commits revisados:** `57543f3` (plan), `a0e2064` (implementación) y `1aaac8b` (corrección de `H1`)
- **Veredicto inicial (`34ad7f7`):** ❌ **CAMBIOS REQUERIDOS** — 1 hallazgo bloqueante abierto (`H1`).
- **Veredicto tras re-verificación:** ✅ **APROBADO** — `H1` cerrado; sin hallazgos bloqueantes abiertos (`H2` no bloqueante, pendiente de decisión).
- **Nota de modelos:** la corrección de `H1` (`1aaac8b`) la hizo el Worker con `Gemini Helium`, no con `Claude Sonnet`, porque Sonnet alcanzó su límite de cuota. La re-verificación la hizo el Reviewer con `Claude Opus`.

---

## 1. Revisión del plan contra el reto

| Requisito del reto | ¿Lo cubre `plan.md`? | Evidencia |
| :--- | :---: | :--- |
| 5 temas con los identificadores exactos | ✅ | §2 tabla del catálogo (`soul`, `election`, `baptism`, `holy-supper`, `clothing`) |
| Catálogo de referencias en el repo; texto desde `bibleverse-api.com` | ✅ | §2 y §5 (`/v1/bibles/{bibleId}/passages`) |
| Pasaje relacionado aunque no contenga la frase del tema | ✅ | §2 (`holy-supper` usa Lucas 22:19, 1 Co 11:24-25) |
| Resultado con libro, capítulo, versículo, texto y versión | ✅ | §3.2 campos obligatorios |
| `rv1960` por defecto; `version=nvi` con mismas referencias | ✅ | §3.2 regla de `version` y §2 regla de consistencia |
| Formato común de errores documentado | ✅ | §4 — declara que **toda la API** comparte el esquema |
| Códigos ante entrada inválida, tema inexistente, fallo y timeout del proveedor | ✅ | §4 tabla `400`/`404`/`502`/`504` |
| Pruebas de la funcionalidad | ✅ | §7, 8 casos |

**Conclusión del plan:** cumple el reto para este slice. Observación menor: no define la **precedencia** cuando el tema no existe *y* la versión es inválida (ver `O1`).

---

## 2. Verificaciones propias del Reviewer

| # | Verificación | Resultado |
| :---: | :--- | :--- |
| V1 | `go vet ./...` | ✅ sin hallazgos |
| V2 | `go test -count=1 ./...` (8 casos del plan + extra) | ✅ PASS |
| V3 | `go build ./cmd/api` | ✅ |
| V4 | **Proveedor real**: 5 temas × `rv1960`/`nvi` (servidor en `:8082` con `.env` local, clave nunca impresa) | ✅ 10/10 `200`; 3 versículos por tema |
| V5 | **Proveedor real**: misma tupla `(book, chapter, verse)` en `rv1960` y `nvi`, texto distinto | ✅ `same_refs=true`, `texts_differ=true` (`soul`, `holy-supper`) |
| V6 | Timeout durante la **lectura del cuerpo** (cabeceras enviadas, cuerpo detenido) — prueba temporal no commiteada | ✅ `504 PROVIDER_TIMEOUT` |
| V7 | API key ausente del cuerpo de error (`502`) | ✅ cubierto por tests |
| V8 | Rutas fuera del contrato y método no soportado | ❌ ver `H1` |
| V9 | Calidad del texto devuelto en `nvi` | ⚠️ ver `H2` |

---

## 3. Hallazgos

### H1 — 🔴 BLOQUEANTE: respuestas de error fuera del formato común

- **Criterio afectado:**
  - `plan.md` §4: *"Toda la API comparte este esquema JSON de error"* `{"error":{"code","message"}}`.
  - Reto: *"La API responde con los códigos documentados ante entradas inválidas"* y *"El contrato, la implementación y la revisión coinciden"*.
- **Cómo reproducir:**
  ```bash
  PORT=8082 go run ./cmd/api
  curl -i http://localhost:8082/api/v1/nope
  curl -i http://localhost:8082/api/v1/topics/soul
  curl -i -X POST http://localhost:8082/api/v1/topics
  ```
- **Resultado obtenido:** `404` con `Content-Type: text/plain` y cuerpo `404 page not found` (respuesta por defecto de Gin). Además, un `panic` recuperado por `gin.Recovery()` responde `500` **con cuerpo vacío** (comprobado con prueba temporal).
- **Resultado esperado:** toda respuesta de error usa `application/json` con el esquema común, p. ej.:
  ```json
  { "error": { "code": "ROUTE_NOT_FOUND", "message": "La ruta solicitada no existe." } }
  ```
  y un `panic` responde `500` con `{"error":{"code":"INTERNAL_ERROR", ...}}`.
- **Por qué es bloqueante:** rompe el contrato común documentado, y el slice `favorites` heredaría la misma inconsistencia. El helper de error vive hoy privado dentro de `slices/verses`, por lo que el router no puede reutilizarlo.
- **Corrección sugerida al Worker:** extraer el helper a un paquete compartido mínimo (`internal/apierror`), usarlo en `slices/verses`, y registrar `NoRoute` + `CustomRecovery` en el router con el formato común; añadir test del router.

### H2 — 🟡 NO BLOQUEANTE: encabezado del salmo mezclado en el texto NVI

- **Criterio afectado:** reto — *"Cada resultado debe incluir ... el texto"* (calidad del texto del versículo).
- **Cómo reproducir:** `curl -s "http://localhost:8082/api/v1/topics/soul/verses?version=nvi" | jq -r '.verses[1].text'`
- **Resultado obtenido:** `Salmo 42 Al director musical. Masquil de los hijos de Coré. Cual ciervo jadeante en busca del agua, así te busca, oh Dios, todo mi ser` (el proveedor incluye el título del salmo dentro del versículo 1 en `spanishnvi`; en `rv1960` no ocurre).
- **Resultado esperado:** solo el texto del versículo.
- **Por qué no es bloqueante:** es un dato del proveedor, el tema sigue devolviendo versículos válidos y la referencia es correcta. Alternativa verificada en el proveedor real: `Mateo 16:26` (`MAT`) devuelve texto limpio en ambas versiones. Cambiarla requiere enmendar el catálogo de `plan.md` (decisión del Planner/usuario).

### Observaciones (no bloqueantes)

- **O1 — Precedencia de validación:** `GET /topics/inexistente/verses?version=kjv` responde `404` (se valida el tema antes que la versión). Es razonable; se recomienda documentarlo en el plan.
- **O2 — Latencia y cuota:** cada consulta llama al proveedor (~1.6–2.9 s medidos) sin caché. Las versiones `spanishrvr1960`/`spanishnvi` son *licensed*; con clave gratuita el proveedor limita (p. ej. 300 versículos/día); al agotarse responde `429` → nuestra API `502 PROVIDER_ERROR`, conforme al plan. Documentarlo en el README.
- **O3 — Barra final:** `/api/v1/topics/soul/verses/` responde `301` (redirección de Gin a la ruta canónica). Aceptable.
- **O4 — Cuerpo sin límite:** `io.ReadAll` sin `io.LimitReader`. Riesgo bajo con un proveedor confiable; mejora opcional.

---

## 4. Estado de re-verificación

| Hallazgo | Estado | Commit de corrección | Re-verificación |
| :--- | :--- | :--- | :--- |
| H1 | ✅ Cerrado | `1aaac8b` | Ver §5 |
| H2 | 🟡 Pendiente de decisión | — | — |

---

## 5. Re-verificación de `H1` (Reviewer, `Claude Opus`)

**Revisión del cambio (`git show 1aaac8b`):**
- `internal/apierror/apierror.go`: helper compartido `Write` con el esquema `{"error":{"code","message"}}`.
- `slices/verses/handler.go`: usa `apierror.Write`; se eliminó el helper privado duplicado.
- `cmd/api/main.go`: `gin.New()` + `gin.Logger()` + `gin.CustomRecovery` (`500 INTERNAL_ERROR`) + `NoRoute` (`404 ROUTE_NOT_FOUND`).
- `cmd/api/main_test.go`: tests de router para `NoRoute` (3 casos) y `panic`, que validan `Content-Type` JSON y el esquema común.

**Verificaciones propias:**

| # | Verificación | Resultado |
| :---: | :--- | :--- |
| R1 | `go vet ./...` | ✅ |
| R2 | `go test -count=1 ./...` (`cmd/api` + `slices/verses`) | ✅ PASS |
| R3 | Pasos de reproducción de `H1` con binario real (`:8082`): `GET /api/v1/nope`, `GET /api/v1/topics/soul`, `POST /api/v1/topics` y, adicional, `DELETE /api/v1/topics/soul/verses` | ✅ los 4 responden `404 application/json` con `{"error":{"code":"ROUTE_NOT_FOUND","message":"La ruta solicitada no existe."}}` |
| R4 | `panic` → `500` JSON `INTERNAL_ERROR` | ✅ cubierto por `TestRouterPanicRecoveryUsesCommonErrorFormat` |
| R5 | Sin regresiones: `/health` `200`, `TOPIC_NOT_FOUND` `404`, `INVALID_VERSION` `400` | ✅ |
| R6 | Sin regresiones con proveedor real: 5 temas × `rv1960`/`nvi` | ✅ 10/10, 3 versículos cada uno |

**Resultado:** el criterio afectado (*formato común de errores en toda la API*) **se cumple**. `H1` queda **cerrado**.

### Observación nueva (no bloqueante)

- **O5 — Contrato por actualizar:** la corrección introduce dos códigos (`ROUTE_NOT_FOUND` `404` e `INTERNAL_ERROR` `500`) que todavía no aparecen en la tabla §4 de `plan.md`. Se recomienda que el Planner los agregue para que el contrato, la implementación y la revisión coincidan (criterio del reto). Puede hacerse en el plan del slice `favorites`, que comparte el formato común, o con una enmienda breve a `docs/verses/plan.md`.
