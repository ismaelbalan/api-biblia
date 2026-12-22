# Plan del Slice `verses`

- **Agente / Rol:** `Planner`
- **Slice:** `verses`
- **Modelo utilizado:** `Gemini Neon (High)`
- **Fecha:** `2026-12-21`
- **Estado:** `Especificación lista para implementación (Worker)`

---

## 1. Objetivo del slice y enfoque ODD vertical

El slice `verses` es la primera rebanada vertical completa de la API Bíblica. Su responsabilidad autocontenida es:

1. Exponer el catálogo local de los **5 temas** requeridos por el reto (`soul`, `election`, `baptism`, `holy-supper`, `clothing`).
2. Consultar el texto bíblico en español de las referencias asociadas a cada tema desde `bibleverse-api.com`.
3. Soportar la versión por defecto **`rv1960`** (Reina Valera 1960) cuando se omite `version`, y **`nvi`** (Nueva Versión Internacional) cuando se envía `version=nvi`.
4. Devolver siempre un contrato JSON uniforme y códigos de error estándar (`400`, `404`, `502`, `504`), sin base de datos ni autenticación propia.

Todo lo que pertenece a este slice (catálogo, cliente HTTP, handler Gin y tests) vivirá dentro de `slices/verses/`.

---

## 2. Catálogo de temas y referencias bíblicas

Cada tema tiene **3 referencias** curadas en el repositorio (permitiendo encontrar pasajes relevantes aunque el texto no contenga literalmente el nombre del tema, p. ej., `holy-supper`).

| `topic_id` | Nombre en español | `book` (canónico) | `chapter` | `verse` | `book_code` (USFM) | `query_ref` (proveedor) |
| :--- | :--- | :--- | :---: | :---: | :---: | :--- |
| `soul` | Alma | `Génesis` | `2` | `7` | `GEN` | `Genesis 2:7` |
| `soul` | Alma | `Salmos` | `42` | `1` | `PSA` | `Psalm 42:1` |
| `soul` | Alma | `Mateo` | `10` | `28` | `MAT` | `Matthew 10:28` |
| `election` | Elección | `Efesios` | `1` | `4` | `EPH` | `Ephesians 1:4` |
| `election` | Elección | `Romanos` | `8` | `29` | `ROM` | `Romans 8:29` |
| `election` | Elección | `1 Pedro` | `2` | `9` | `1PE` | `1 Peter 2:9` |
| `baptism` | Bautismo | `Mateo` | `28` | `19` | `MAT` | `Matthew 28:19` |
| `baptism` | Bautismo | `Romanos` | `6` | `4` | `ROM` | `Romans 6:4` |
| `baptism` | Bautismo | `Hechos` | `2` | `38` | `ACT` | `Acts 2:38` |
| `holy-supper` | Santa Cena | `Lucas` | `22` | `19` | `LUK` | `Luke 22:19` |
| `holy-supper` | Santa Cena | `1 Corintios` | `11` | `24` | `1CO` | `1 Corinthians 11:24` |
| `holy-supper` | Santa Cena | `1 Corintios` | `11` | `25` | `1CO` | `1 Corinthians 11:25` |
| `clothing` | Vestimenta | `1 Timoteo` | `2` | `9` | `1TI` | `1 Timothy 2:9` |
| `clothing` | Vestimenta | `Colosenses` | `3` | `12` | `COL` | `Colossians 3:12` |
| `clothing` | Vestimenta | `1 Pedro` | `3` | `3` | `1PE` | `1 Peter 3:3` |

### Regla de consistencia de referencias

El campo `book` de cada versículo devuelto por la API **siempre usa el nombre canónico en español del catálogo**, empatando la respuesta del proveedor mediante la tupla `(book_code, chapter, verse)` (comparando `book_code` sin distinguir mayúsculas/minúsculas).

Esto garantiza que:
- `rv1960` y `nvi` devuelvan exactamente las mismas referencias `(book, chapter, verse)` y en el mismo orden.
- La regla de duplicados del futuro slice `favorites` `(type, book, chapter, verse, version)` funcione de forma determinista.

---

## 3. Contrato HTTP del slice `verses`

### 3.1. `GET /api/v1/topics`

Lista los 5 temas disponibles en el catálogo local **sin llamar al proveedor externo**.

- **Respuesta `200 OK`:**

```json
{
  "topics": [
    { "id": "soul", "name": "Alma" },
    { "id": "election", "name": "Elección" },
    { "id": "baptism", "name": "Bautismo" },
    { "id": "holy-supper", "name": "Santa Cena" },
    { "id": "clothing", "name": "Vestimenta" }
  ]
}
```

### 3.2. `GET /api/v1/topics/:topicId/verses`

Devuelve los versículos del tema solicitado consultando `bibleverse-api.com`.

- **Path parameter:**
  - `topicId` (requerido): uno de `soul`, `election`, `baptism`, `holy-supper`, `clothing`.
- **Query parameter:**
  - `version` (opcional):
    - Si el parámetro `version` **no está presente** → usar `"rv1960"` por defecto.
    - Si el parámetro `version` **está presente** y está vacío (`?version=`) o no es exactamente `"rv1960"` ni `"nvi"` → responder `400 Bad Request` (`INVALID_VERSION`).
- **Respuesta `200 OK`:**

```json
{
  "topic": {
    "id": "holy-supper",
    "name": "Santa Cena"
  },
  "version": "rv1960",
  "verses": [
    {
      "book": "Lucas",
      "chapter": 22,
      "verse": 19,
      "text": "Y tomó el pan y dio gracias...",
      "version": "rv1960"
    },
    {
      "book": "1 Corintios",
      "chapter": 11,
      "verse": 24,
      "text": "y habiendo dado gracias, lo partió...",
      "version": "rv1960"
    },
    {
      "book": "1 Corintios",
      "chapter": 11,
      "verse": 25,
      "text": "Asimismo tomó también la copa...",
      "version": "rv1960"
    }
  ],
  "attribution": "Spanish RVR 1960 Bible"
}
```

- **Campos obligatorios en cada elemento de `verses`:**
  - `book` (`string`): nombre canónico en español.
  - `chapter` (`int`): número de capítulo.
  - `verse` (`int`): número de versículo.
  - `text` (`string`): texto bíblico recuperado en la versión solicitada.
  - `version` (`string`): `"rv1960"` o `"nvi"`.
- **Nota sobre `attribution`:** se reenvía el campo `attribution` devuelto por `bibleverse-api.com` (puede omitirse si viene vacío o enviarse como string).

---

## 4. Formato común de errores HTTP

Toda la API (incluyendo el futuro slice `favorites`) comparte este esquema JSON de error:

```json
{
  "error": {
    "code": "TOPIC_NOT_FOUND",
    "message": "El tema solicitado no existe en el catálogo."
  }
}
```

### Tabla de errores del slice `verses`

| HTTP Status | `error.code` | Cuándo ocurre |
| :---: | :--- | :--- |
| `400` | `INVALID_VERSION` | `version` está presente pero vacío (`?version=`) o no es `rv1960` ni `nvi`. |
| `404` | `TOPIC_NOT_FOUND` | `topicId` no existe en el catálogo de los 5 temas. |
| `502` | `PROVIDER_ERROR` | Falta `BIBLEVERSE_API_KEY`, error de red/DNS, HTTP distinto de `200` del proveedor (`401`, `403`, `404`, `429`, `5xx`), JSON inválido, texto vacío o versículos esperados faltantes. **Nunca exponer la API key ni trazas internas.** |
| `504` | `PROVIDER_TIMEOUT` | La llamada al proveedor excede el timeout configurado (`BIBLE_API_TIMEOUT_SECONDS`, por defecto `10` s). |

### Errores transversales del router y precedencia *(enmienda O1/O5)*

- **Precedencia de validación (`O1`):** se valida `topicId` antes que `version`; si el tema no existe y además `version` es inválida, la API responde `404 TOPIC_NOT_FOUND`.
- **Errores globales del router (`O5`):** toda ruta inexistente o método no soportado responde `404` con `ROUTE_NOT_FOUND`, y cualquier `panic` recuperado por el servidor responde `500` con `INTERNAL_ERROR`, siempre bajo el mismo esquema JSON `{"error":{"code","message"}}`.

---

## 5. Integración con el proveedor externo (`bibleverse-api.com`)

Datos verificados contra el catálogo y la especificación OpenAPI en vivo de `https://api.bibleverse-api.com`:

- **Base URL:** `https://api.bibleverse-api.com` (configurable vía variable opcional `BIBLEVERSE_API_BASE_URL` o constructor en tests).
- **Endpoint:** `GET /v1/bibles/{bibleId}/passages?ref={refs}`
  - Las referencias del tema se envían en **una sola petición HTTP**, unidas con `;` (por ejemplo: `Genesis 2:7; Psalm 42:1; Matthew 10:28`).
- **Autenticación:** header `Authorization: Bearer <BIBLEVERSE_API_KEY>`, leída exclusivamente de la variable de entorno `BIBLEVERSE_API_KEY`.
- **Mapeo real de versiones → `bibleId`:**
  - `rv1960` → `spanishrvr1960` (*Spanish RVR 1960 Bible*)
  - `nvi` → `spanishnvi` (*Spanish NVI Bible*)
- **Timeout HTTP:** configurado desde `BIBLE_API_TIMEOUT_SECONDS` (entero positivo; default `10` segundos).
- **Detección de timeout:** si el error de `http.Client.Do` (o lectura del body) cumple `errors.Is(err, context.DeadlineExceeded)` o implementa `net.Error` con `Timeout() == true`, devolver `ErrProviderTimeout` → HTTP `504`.
- **Esquema esperado del proveedor (`PassagesResponse`):**

```json
{
  "bible": {
    "id": "spanishrvr1960",
    "name": "Spanish RVR 1960 Bible",
    "abbreviation": "SPANISHRVR1960",
    "language": "Spanish"
  },
  "reference": "...",
  "passages": [
    {
      "reference": "...",
      "book": "GEN",
      "bookName": "Genesis",
      "chapters": [
        {
          "chapter": 2,
          "verses": [
            { "verse": 7, "text": "..." }
          ]
        }
      ]
    }
  ],
  "attribution": "..."
}
```

- **Validación de completitud:** se construye un mapa por `(strings.ToUpper(book), chapter, verse)`. Después, se recorren las referencias del catálogo del tema en su orden original; si alguna falta o su `text` (tras `strings.TrimSpace`) está vacío, se devuelve `ErrProviderFailed` → HTTP `502`.

---

## 6. Arquitectura interna del slice vertical (`slices/verses`)

| Archivo | Responsabilidad |
| :--- | :--- |
| `slices/verses/catalog.go` | Tipos `Topic`, `TopicSummary`, `VerseRef`, `Verse`, `TopicVersesResponse`, catálogo de 5 temas, `ListTopics()`, `LookupTopic(id)`, `ResolveVersion(raw string, provided bool)` y mapeo a `bibleId`. |
| `slices/verses/client.go` | Interfaz `Provider`, implementación `BibleVerseClient`, errores centinela `ErrProviderTimeout` y `ErrProviderFailed`, parseo de `PassagesResponse` y mapeo determinista al orden/nombres del catálogo. |
| `slices/verses/handler.go` | `RegisterRoutes(rg *gin.RouterGroup, provider Provider)`, helper de error JSON común, validación de `topicId` y `version`, traducción de errores a `400`/`404`/`502`/`504`. |
| `slices/verses/verses_test.go` | Tests unitarios y de integración HTTP usando `httptest.NewServer` y mocks del proveedor (sin depender de red externa ni de una API key real). |
| `cmd/api/main.go` *(integración mínima)* | Leer `BIBLEVERSE_API_KEY`, `BIBLE_API_TIMEOUT_SECONDS` y opcionalmente `BIBLEVERSE_API_BASE_URL`, instanciar `BibleVerseClient` y registrar el slice bajo `/api/v1`. |

---

## 7. Plan de pruebas y criterios de aceptación verificables

El Worker debe implementar tests automatizados para los 8 casos siguientes, y el Reviewer verificará cada uno:

1. **Listado de temas (`200`):** `GET /api/v1/topics` devuelve `200` con exactamente los 5 temas (`soul`, `election`, `baptism`, `holy-supper`, `clothing`) y sus nombres en español, sin invocar al proveedor externo.
2. **Consulta por defecto (`rv1960`):** `GET /api/v1/topics/:topicId/verses` sin query param `version` para cada uno de los 5 temas devuelve `200`, `version: "rv1960"` y los 3 versículos del catálogo, cada uno con `book`, `chapter`, `verse`, `text` no vacío y `version: "rv1960"`.
3. **Consulta `version=nvi`:** `GET /api/v1/topics/:topicId/verses?version=nvi` consulta `spanishnvi` y devuelve **exactamente las mismas referencias** `(book, chapter, verse)` en el mismo orden, con el texto de NVI y `version: "nvi"`.
4. **Versión inválida (`400`):** `GET /api/v1/topics/soul/verses?version=kjv` y `GET /api/v1/topics/soul/verses?version=` devuelven `400` con `error.code == "INVALID_VERSION"`.
5. **Tema inexistente (`404`):** `GET /api/v1/topics/inexistente/verses` devuelve `404` con `error.code == "TOPIC_NOT_FOUND"`.
6. **Fallo del proveedor (`502`):** respuestas simuladas con status `500`, `401`, `429`, cuerpo JSON corrupto o respuesta con versículos faltantes/texto vacío devuelven `502` con `error.code == "PROVIDER_ERROR"`, sin filtrar la API key en el cuerpo de respuesta.
7. **Timeout del proveedor (`504`):** cuando el servidor mock tarda más que el timeout configurado, la API devuelve `504` con `error.code == "PROVIDER_TIMEOUT"`.
8. **Contrato del cliente HTTP y API key ausente:** el cliente envía `Authorization: Bearer <key>`, solicita `/v1/bibles/spanishrvr1960/passages` o `/v1/bibles/spanishnvi/passages` con el query param `ref`, y falla con `ErrProviderFailed` (HTTP `502`) si `BIBLEVERSE_API_KEY` está vacía.
