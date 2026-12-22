# Plan del Slice `favorites`

- **Agente / Rol:** `Planner`
- **Slice:** `favorites`
- **Modelo utilizado:** `Gemini Neon (Medium)`
- **Fecha:** `2026-12-22`
- **Estado:** `Especificación lista para implementación (Worker)`

---

## 1. Objetivo del slice y enfoque ODD vertical

El slice `favorites` es la segunda rebanada vertical completa de la API Bíblica. Su responsabilidad autocontenida es:

1. Permitir guardar en **una sola lista local** tanto **temas del catálogo** (`type: "topic"`) como **versículos devueltos por la API** (`type: "verse"`).
2. Listar todos los favoritos guardados (`GET /api/v1/favorites`) y eliminar cualquiera por su `id` (`DELETE /api/v1/favorites/:id`).
3. Persistir los favoritos localmente en un archivo JSON (`FAVORITES_FILE`, por defecto `data/favorites.json`) mediante **escritura atómica** (archivo temporal + `Sync` + `Close` + `os.Rename`), iniciando vacío si el archivo aún no existe y conservando los datos previos si falla una escritura.
4. Funcionar de forma **100 % independiente de `bibleverse-api.com`**: listar, crear y eliminar favoritos no realiza ninguna llamada a la API externa y sigue funcionando aunque el proveedor esté caído o `BIBLEVERSE_API_KEY` no esté configurada.

Siguiendo ODD, el slice vive autocontenido en `slices/favorites/` y reutiliza únicamente dos piezas mínimas ya existentes: `internal/apierror.Write` (formato común de errores) y `verses.LookupTopic` (catálogo oficial de los 5 temas, evitando duplicarlo).

---

## 2. Modelo de datos y esquemas JSON

### 2.1. Representación de un favorito (`Favorite`)

Un favorito almacenado en disco y devuelto por la API tiene los siguientes campos:

- **Campos comunes:**
  - `id` (`string`): identificador único generado localmente con `crypto/rand` en formato `fav_<16 hex>` (sin dependencias externas).
  - `type` (`string`): `"topic"` o `"verse"`.
  - `created_at` (`string`): marca de tiempo en UTC formato `RFC3339`.
- **Campos cuando `type == "topic"`:**
  - `topic_id` (`string`): identificador del catálogo (`soul`, `election`, `baptism`, `holy-supper`, `clothing`).
  - `topic_name` (`string`): nombre en español obtenido del catálogo oficial (`verses.LookupTopic`).
- **Campos cuando `type == "verse"`:**
  - `book` (`string`): nombre del libro.
  - `chapter` (`int`): número de capítulo (`>= 1`).
  - `verse` (`int`): número de versículo (`>= 1`).
  - `text` (`string`): texto del versículo conservado tal como fue enviado.
  - `version` (`string`): `"rv1960"` o `"nvi"`.

Los campos propios del otro tipo se omiten en JSON (`omitempty`).

### 2.2. Esquemas JSON de creación (`POST /api/v1/favorites`)

#### Crear favorito de tema (`type: "topic"`)

```json
{
  "type": "topic",
  "topic_id": "holy-supper"
}
```

#### Crear favorito de versículo (`type: "verse"`)

```json
{
  "type": "verse",
  "book": "Lucas",
  "chapter": 22,
  "verse": 19,
  "text": "Y tomó el pan y dio gracias, y lo partió y les dio, diciendo: Esto es mi cuerpo, que por vosotros es dado; haced esto en memoria de mí.",
  "version": "rv1960"
}
```

### 2.3. Reglas estrictas de validación de entrada

1. El cuerpo se decodifica con `json.NewDecoder` y `DisallowUnknownFields()` (rechazando JSON malformado, cuerpo vacío, campos desconocidos o trailing tokens → `400 INVALID_INPUT`).
2. Se aplica `strings.TrimSpace` a `type`, `topic_id`, `book`, `text` y `version`.
3. `type` debe ser exactamente `"topic"` o `"verse"`; cualquier otro valor → `400 INVALID_INPUT`.
4. Si `type == "topic"`:
   - `topic_id` es obligatorio (`400 INVALID_INPUT` si está vacío).
   - No debe incluir campos propios de `verse` (`book != ""`, `chapter != 0`, `verse != 0`, `text != ""`, `version != ""`) → si incluye alguno: `400 INVALID_INPUT`.
   - `topic_id` debe existir en `verses.LookupTopic(topicID)` → si no existe: `404 TOPIC_NOT_FOUND`.
5. Si `type == "verse"`:
   - No debe incluir `topic_id != ""` → si lo incluye: `400 INVALID_INPUT`.
   - `book` obligatorio (no vacío), `chapter >= 1`, `verse >= 1`, `text` obligatorio (no vacío) → si falta o es inválido: `400 INVALID_INPUT`.
   - `version` obligatoria: si está vacía → `400 INVALID_INPUT`; si no es `"rv1960"` ni `"nvi"` → `400 INVALID_VERSION`.

---

## 3. Regla de duplicados e idempotencia

- **Versículo:** clave única `(type, book, chapter, verse, version)`.
  - La misma referencia en `rv1960` y `nvi` produce **2 favoritos distintos** (`201 Created` cada uno).
- **Tema:** clave única `(type, topic_id)`.
- **Comportamiento ante duplicado:**
  - Si ya existe un favorito con la misma clave única, **no se crea un segundo registro** y **no se escribe en disco**.
  - La API responde **`200 OK`** devolviendo `{"favorite": <favorito_existente>}` (idempotente).
  - Si es un favorito nuevo, se persiste atómicamente y la API responde **`201 Created`** con `{"favorite": <favorito_creado>}`.

---

## 4. Contrato HTTP del slice `favorites`

### 4.1. `GET /api/v1/favorites`

Lista todos los favoritos guardados en orden de creación. Nunca llama a `bibleverse-api.com`.

- **Respuesta `200 OK` (con elementos):**

```json
{
  "favorites": [
    {
      "id": "fav_a1b2c3d4e5f60718",
      "type": "topic",
      "topic_id": "holy-supper",
      "topic_name": "Santa Cena",
      "created_at": "2026-12-22T14:00:00Z"
    },
    {
      "id": "fav_9988776655443322",
      "type": "verse",
      "book": "Lucas",
      "chapter": 22,
      "verse": 19,
      "text": "Y tomó el pan y dio gracias...",
      "version": "rv1960",
      "created_at": "2026-12-22T14:01:00Z"
    }
  ]
}
```

- **Respuesta `200 OK` (lista vacía o archivo inexistente):**

```json
{
  "favorites": []
}
```

*(Siempre array vacío `[]`, nunca `null`.)*

### 4.2. `POST /api/v1/favorites`

Crea un favorito de tema o versículo (o devuelve el existente si ya está guardado).

- **Respuesta `201 Created` (nuevo favorito):**

```json
{
  "favorite": {
    "id": "fav_a1b2c3d4e5f60718",
    "type": "topic",
    "topic_id": "holy-supper",
    "topic_name": "Santa Cena",
    "created_at": "2026-12-22T14:00:00Z"
  }
}
```

- **Respuesta `200 OK` (duplicado idempotente):** mismo formato `{"favorite": {...}}` con el registro ya guardado.

### 4.3. `DELETE /api/v1/favorites/:id`

Elimina un favorito existente por su `id`.

- **Respuesta `204 No Content`:** cuerpo vacío; el favorito queda eliminado de memoria y del archivo JSON.
- **Respuesta `404 Not Found` (`FAVORITE_NOT_FOUND`):** no existe ningún favorito con ese `id`.

---

## 5. Formato común de errores HTTP (consolidado para toda la API)

Toda la API usa el mismo esquema JSON de error (`internal/apierror`):

```json
{
  "error": {
    "code": "FAVORITE_NOT_FOUND",
    "message": "El favorito solicitado no existe."
  }
}
```

| HTTP Status | `error.code` | Alcance | Cuándo ocurre |
| :---: | :--- | :--- | :--- |
| `400` | `INVALID_INPUT` | `favorites` | JSON malformado, campos desconocidos, `type` inválido, campos obligatorios ausentes o mezcla de campos `topic`/`verse`. |
| `400` | `INVALID_VERSION` | `verses`, `favorites` | `version` distinta de `rv1960` y `nvi`. |
| `404` | `TOPIC_NOT_FOUND` | `verses`, `favorites` | `topicId` / `topic_id` no pertenece a los 5 temas del catálogo. |
| `404` | `FAVORITE_NOT_FOUND` | `favorites` | El `:id` indicado en `DELETE /api/v1/favorites/:id` no existe. |
| `404` | `ROUTE_NOT_FOUND` | Global (router) | Ruta inexistente o método HTTP no registrado. |
| `500` | `STORAGE_ERROR` | `favorites` | Fallo de escritura local (permisos, ruta inválida, I/O). Conserva intactos los favoritos previos. |
| `507` | `STORAGE_FULL` | `favorites` | Fallo de escritura local por falta de espacio en disco (`syscall.ENOSPC`). Conserva intactos los favoritos previos. |
| `500` | `INTERNAL_ERROR` | Global (router) | Recuperación de un `panic` inesperado. |
| `502` | `PROVIDER_ERROR` | `verses` | Error del proveedor `bibleverse-api.com` o `BIBLEVERSE_API_KEY` ausente. |
| `504` | `PROVIDER_TIMEOUT` | `verses` | Tiempo de espera agotado contra `bibleverse-api.com`. |

---

## 6. Persistencia atómica local en archivo JSON

- **Variable de entorno:** `FAVORITES_FILE` (default `data/favorites.json`, ya ignorado en `.gitignore`).
- **Formato en disco:**

```json
{
  "favorites": []
}
```

- **Arranque:**
  - Si el archivo **no existe** (`errors.Is(err, os.ErrNotExist)`): el `FileStore` arranca con lista vacía `[]` y **no** falla ni crea el archivo hasta la primera mutación exitosa.
  - Si el archivo **existe** pero no puede leerse o contiene JSON corrupto: `NewFileStore` devuelve un error descriptivo para no sobrescribir datos dañados silenciosamente.
- **Concurrencia y escritura atómica (`sync.Mutex`):**
  1. Adquirir `mu.Lock()`.
  2. Construir una copia del slice resultante (`next`) **sin modificar** `s.items` todavía.
  3. Serializar `{"favorites": next}` con `json.MarshalIndent`.
  4. Crear el directorio padre si no existe (`os.MkdirAll(filepath.Dir(path), 0o755)`).
  5. Crear un archivo temporal **en el mismo directorio** (`os.CreateTemp(dir, ".favorites-*.tmp")`) para garantizar que `os.Rename` sea atómico dentro del mismo filesystem.
  6. Escribir los bytes, llamar `tmp.Sync()` y `tmp.Close()`.
  7. Reemplazar el destino con `os.Rename(tmpPath, path)`.
  8. Si cualquier paso falla: eliminar `tmpPath` (`os.Remove(tmpPath)`), dejar `s.items` intacto y devolver `ErrStorageFull` si `errors.Is(err, syscall.ENOSPC)` o `ErrStorageWrite` en cualquier otro caso.
  9. Solo tras `os.Rename` exitoso asignar `s.items = next`.

Con esto se garantiza el criterio del reto: **ante cualquier fallo de escritura local, el cliente recibe `500`/`507` y los favoritos previos siguen intactos tanto en el archivo JSON como en memoria**.

---

## 7. Arquitectura interna del slice vertical (`slices/favorites`)

| Archivo | Responsabilidad |
| :--- | :--- |
| `slices/favorites/model.go` | Constantes `TypeTopic`/`TypeVerse`, tipos `Favorite`, `CreateRequest`, validación estricta del payload y comparación de claves de duplicado. |
| `slices/favorites/store.go` | Interfaz `Store`, implementación `FileStore` con `sync.Mutex`, carga inicial, generador de IDs con `crypto/rand`, persistencia atómica y errores centinela `ErrFavoriteNotFound`, `ErrStorageWrite`, `ErrStorageFull`. |
| `slices/favorites/handler.go` | `RegisterRoutes(rg *gin.RouterGroup, store Store)`, decodificación JSON estricta, validación, llamada a `verses.LookupTopic` y traducción de errores con `internal/apierror.Write`. |
| `slices/favorites/favorites_test.go` | Tests unitarios y de integración HTTP (arranque vacío, CRUD, duplicados, reinicio, independencia de Bible API, fallo de escritura `500` y `507` preservando datos). |
| `cmd/api/main.go` y `cmd/api/main_test.go` *(integración mínima)* | Leer `FAVORITES_FILE` (default `data/favorites.json`), inicializar `FileStore`, pasarlo a `newRouter(provider, favStore)` y registrar `favorites.RegisterRoutes` bajo `/api/v1`. |

---

## 8. Plan de pruebas y criterios de aceptación verificables

El Worker debe implementar pruebas automatizadas que cubran estos 10 casos, y el Reviewer los verificará:

1. **Arranque vacío sin archivo previo:** con una ruta inexistente en `t.TempDir()`, `GET /api/v1/favorites` devuelve `200` con `{"favorites":[]}` (nunca `null`).
2. **Guardar favorito de tema (`201`):** `POST /api/v1/favorites` con `{"type":"topic","topic_id":"holy-supper"}` devuelve `201` con `id`, `topic_id: "holy-supper"`, `topic_name: "Santa Cena"` y `created_at`.
3. **Guardar favorito de versículo (`201`):** `POST /api/v1/favorites` con `type: "verse"`, `book`, `chapter`, `verse`, `text`, `version: "rv1960"` devuelve `201` conservando todos los campos.
4. **Misma referencia en dos versiones:** guardar el mismo `(book, chapter, verse)` en `rv1960` y luego en `nvi` devuelve `201` en ambos casos y `GET /api/v1/favorites` lista 2 favoritos distintos.
5. **Idempotencia ante duplicados (`200`):** reenviar el mismo tema `(type, topic_id)` o el mismo versículo `(type, book, chapter, verse, version)` devuelve `200` con el mismo `id` existente y no crea un segundo registro en memoria ni en disco.
6. **Persistencia tras reinicio:** crear favoritos con un `FileStore`, abrir una nueva instancia de `FileStore` sobre el mismo archivo JSON y comprobar que `GET /api/v1/favorites` conserva los registros exactos.
7. **Independencia de Bible API:** listar, crear y eliminar favoritos funciona usando un router cuyo `verses.Provider` siempre falla (o sin `BIBLEVERSE_API_KEY`).
8. **Eliminar por ID (`204` y `404`):** `DELETE /api/v1/favorites/:id` sobre un ID existente devuelve `204` y desaparece del listado y del archivo; sobre un ID inexistente devuelve `404` con `error.code == "FAVORITE_NOT_FOUND"`.
9. **Validaciones de entrada (`400` y `404`):** JSON inválido, campos desconocidos, `type` inválido, `topic_id` vacío, `topic_id` inexistente (`404 TOPIC_NOT_FOUND`), campos de versículo faltantes o `chapter`/`verse <= 0`, `version` inválida (`400 INVALID_VERSION`), mezcla de campos `topic` y `verse`.
10. **Fallo de escritura local preservando favoritos previos (`500` y `507`):**
    - Guardar un favorito inicial válido.
    - Forzar error de escritura general (p. ej. directorio de solo lectura o falla inyectada de escritura) → responde `500 STORAGE_ERROR`, y tanto el archivo JSON en disco como el siguiente `GET /api/v1/favorites` conservan el favorito previo intacto.
    - Forzar error `syscall.ENOSPC` → responde `507 STORAGE_FULL`, y los favoritos previos siguen intactos en disco y en memoria.
