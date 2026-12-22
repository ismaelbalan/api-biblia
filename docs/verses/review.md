# Revisión del Slice `verses`

- **Agente / Rol:** `Reviewer`
- **Slice:** `verses`
- **Modelo utilizado:** `Claude Opus` (familia distinta al Planner `Gemini Neon` y al Worker `Claude Sonnet`)
- **Fecha:** `2026-12-21`
- **Commits revisados:** `57543f3` (plan) y `a0e2064` (implementación)
- **Veredicto:** ❌ **CAMBIOS REQUERIDOS** — 1 hallazgo bloqueante abierto (`H1`).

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
| H1 | 🔴 Abierto | — | — |
| H2 | 🟡 Pendiente de decisión | — | — |
