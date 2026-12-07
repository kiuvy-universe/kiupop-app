# KiuPop

**Español** · [English](#english)

**Tu tienda en línea en minutos, conversando con Kiu.** KiuPop es un producto de [Kiuvy](https://kiuvy.com) para que cualquier pequeño comercio cree su tienda en línea, cargue productos y reciba pedidos por WhatsApp sin saber de tecnología. Le cuentas a Kiu qué vendes, respondes unas pocas preguntas y ves tu tienda armarse en vivo hasta el **¡POP!** final.

- **Demo en vivo:** https://pop.kiuvy.com (toca «Ver una tienda de ejemplo» para verla sin registrarte).
- **Licencia:** Apache-2.0 (ver [LICENSE](LICENSE)). Las marcas Kiuvy, KiuPop y el personaje Kiu no se licencian con el código (ver [TRADEMARKS.md](TRADEMARKS.md)).

## Qué hace

1. Entras con correo o Google y le escribes a Kiu, por ejemplo: *«Soy Florería Bella, vendo ramos y arreglos. Quiero algo elegante con tonos rosados. Entrego en Naranjo y San Ramón.»*
2. Kiu entiende el negocio y pregunta solo lo que falta (precios, WhatsApp), explicando por qué. Puedes adjuntar fotos, un Excel/CSV o un PDF con tu catálogo, o dictar por voz.
3. Mientras conversas, la tienda se construye en el servidor: productos, estilo (Bubblegum Pink, Mint Fresh, Peach Pop), descripciones y vista previa. La burbuja crece con el avance real y hace **POP** cuando la tienda está lista.
4. Publicas (con confirmación) y compartes el enlace `/p/<slug>`, con vista previa para WhatsApp y Facebook.
5. Tus clientes arman el carrito y envían el pedido por WhatsApp. Hay un **checkout de prueba** que nunca cobra dinero real.

Kiu nunca inventa precios ni datos: lo que no entiende, lo pregunta.

## Arquitectura

Monolito modular: **una** API en Go, **una** app Flutter (web y Android) y **una** base PostgreSQL.

```
Flutter Web (host, :3000) ──HTTP/JSON + SSE──▶ Go API (Docker, 127.0.0.1:8080) ──pgx──▶ PostgreSQL (Docker, 127.0.0.1:5433)
        └── Firebase Auth SDK ──▶ emulador de Auth (Docker, 127.0.0.1:9199) ◀── verificación de tokens ──┘
                     contrato: packages/api_contracts/openapi.yaml
```

| Capa | Tecnología |
|---|---|
| App | Flutter 3.47 (stable) · Dart 3.13 · Material 3 · gen-l10n |
| API | Go 1.26 · `net/http` (sin framework) · `log/slog` · pgx v5 · cola de trabajos en PostgreSQL · SSE |
| Datos | PostgreSQL 18 con migraciones SQL embebidas en el binario |
| Identidad | Firebase Auth (emulador en local, sin cuenta real) |
| IA (opcional) | Claude mediante la API de Anthropic (también Vertex AI o Amazon Bedrock) |
| Local | Docker Compose · Make |

Más detalle: [docs/architecture/OVERVIEW.md](docs/architecture/OVERVIEW.md) · [AGENTIC_STORE_BUILDER.md](docs/architecture/AGENTIC_STORE_BUILDER.md) · [KIU_DISCOVERY.md](docs/architecture/KIU_DISCOVERY.md) · decisiones en [docs/decisions](docs/decisions).

```
apps/web/                  app Flutter (web + Android)
backend/cmd/server/        entrypoint de la API (server | server migrate | server healthcheck)
backend/cmd/agentbench/    mide latencias del flujo de Kiu contra el stack local
backend/internal/modules/  agent (Kiu), stores, products, orders, storefront, speech, funnel, demo, ai
backend/internal/platform/ config, database, httpserver, identity, auth, storage, observability
backend/migrations/        SQL embebido
packages/api_contracts/    OpenAPI 3.1 + ejemplos compartidos por las pruebas de Go y Dart
infra/                     Docker Compose (PostgreSQL, API, emulador de Firebase Auth)
scripts/                   setup, dev, lint, smoke
```

## Inicio rápido

Requisitos: Git, Go ≥ 1.26, Flutter stable con Chrome, Docker con Compose v2, Make y curl. Linux y macOS funcionan de forma nativa; en Windows usa WSL2.

```bash
git clone https://github.com/kiuvy-universe/kiupop-app.git
cd kiupop-app
make setup   # verifica herramientas, crea .env desde .env.example (nunca lo sobrescribe), dependencias e imágenes
make dev     # PostgreSQL + API + emulador de Auth en Docker, y la app en Chrome con hot reload
```

Abre http://localhost:3000. Las cuentas son del emulador local (no uses contraseñas reales). La tienda de ejemplo está en http://localhost:3000/#/s/tienda-demo.

Otros comandos (`make help` los lista todos):

| Comando | Qué hace |
|---|---|
| `make up` / `make down` | levanta o detiene los servicios de Docker (los datos se conservan) |
| `make web` | solo la app Flutter en Chrome (puerto 3000) |
| `make api-host` | corre la API en tu máquina contra el PostgreSQL de Compose |
| `make logs` | sigue los logs de la API y PostgreSQL |
| `make android` | corre la app nativa en un teléfono Android conectado por USB |
| `make reset-db` | borra la base local y empieza de cero (pide confirmación) |

Si un puerto está ocupado, cámbialo en `.env` (`POSTGRES_HOST_PORT`, `API_HOST_PORT`, `AUTH_EMULATOR_HOST_PORT`, `WEB_PORT`) y ajusta `API_BASE_URL`.

## IA: con tu propia clave o sin clave

- **Sin clave (por defecto):** todo funciona. Kiu usa un **modo local** basado en reglas en español: entiende «Soy X, vendo A y B a tal precio, entrego en Y», listas de precios, catálogos CSV/Excel y números de WhatsApp. Las descripciones de producto con IA quedan marcadas como «requiere IA».
- **Con tu clave de Anthropic:** en tu `.env` local (está en `.gitignore`; nunca en Git ni en la app Flutter):

  ```bash
  AI_ENABLED=true
  ANTHROPIC_API_KEY=<tu-clave>
  ```

  Luego `make up && make ai-smoke` para comprobar una llamada real. Kiu enruta cada paso al modelo adecuado (`AI_MODEL_FAST`, `AI_MODEL_SMART`, `AI_MODEL_PREMIUM`), usa salidas estructuradas y herramientas validadas, y registra tokens y costo por sesión. Los topes de gasto se configuran con `AI_SESSION_BUDGET_MICROS`, `AI_USER_DAILY_BUDGET_MICROS` y `AI_GLOBAL_DAILY_BUDGET_MICROS`; al agotarse, o si el proveedor falla, Kiu sigue en modo local.
- **Otros proveedores:** `AI_PROVIDER=vertex` (Claude en Vertex AI) o `AI_PROVIDER=bedrock` (Claude en Amazon Bedrock) usan las credenciales del entorno donde corre la API. Ver `backend/internal/platform/config/config.go`.

## Pruebas

```bash
make lint              # gofmt, go vet, dart format, flutter analyze, compose config, gitleaks (si está instalado)
make test              # Go (unidad + contrato) y Flutter (widgets + contrato)
make smoke             # con el stack arriba: salud, lectura real de PostgreSQL, CORS y el flujo completo
make test-integration  # Go contra una base kiupop_test separada (después de make up)
make ci                # lint + test + build: el chequeo completo, en local
```

## Desplegar tu propia instancia

KiuPop corre en cualquier lugar que ejecute un contenedor y una base PostgreSQL. La API valida su configuración al arrancar y **falla cerrada**: por ejemplo, fuera de `local`/`development` rechaza el emulador de Auth, el checkout de prueba, `MOCK_MODE` y CORS con `*`. Lo mínimo:

- `APP_ENV=production`, `DATABASE_URL`, `PUBLIC_API_BASE`, `PUBLIC_WEB_BASE`, `CORS_ALLOWED_ORIGINS` (lista exacta).
- Identidad: `AUTH_PROVIDER=firebase` y `FIREBASE_PROJECT_ID` de **tu** proyecto de Firebase; la app se compila con `--dart-define` de `FIREBASE_PROJECT_ID`, `FIREBASE_API_KEY`, `FIREBASE_APP_ID` y `API_BASE_URL`.
- Archivos: `STORAGE_BACKEND=local` con un volumen persistente, o `gcs` con `GCS_BUCKET`.
- Usa tu propio nombre, ícono e identificador de app (ver [TRADEMARKS.md](TRADEMARKS.md)) y reemplaza los textos legales de `apps/web/web/legal/` por los tuyos: los incluidos son los de Kiuvy para pop.kiuvy.com.

## Contribuir

¡Bienvenidas las contribuciones! Lee [CONTRIBUTING.md](CONTRIBUTING.md) y el [código de conducta](CODE_OF_CONDUCT.md). Para reportar una vulnerabilidad, **no abras un issue**: sigue [SECURITY.md](SECURITY.md).

## Historia

KiuPop nació en el Dojo AI Hackathon 2026 (categoría *Build for Business*) y hoy corre en producción en https://pop.kiuvy.com. Este repositorio es la versión de código abierto, publicada por Kiuvy.

---

<a id="english"></a>

# KiuPop (English)

[Español](#kiupop) · **English**

**Your online store in minutes, just by chatting with Kiu.** KiuPop is a [Kiuvy](https://kiuvy.com) product that lets any small business create an online store, add products and take orders over WhatsApp with no technical knowledge. You tell Kiu what you sell, answer a few questions and watch your store being built live until the final **POP!**. The interface is primarily in Spanish (Costa Rica).

- **Live demo:** https://pop.kiuvy.com (tap «Ver una tienda de ejemplo» to open the sample store without signing up).
- **License:** Apache-2.0 (see [LICENSE](LICENSE)). The Kiuvy, KiuPop and Kiu character trademarks are not licensed with the code (see [TRADEMARKS.md](TRADEMARKS.md)).

## What it does

1. Sign in with email or Google and tell Kiu about your business.
2. Kiu understands it and asks only for what is missing (prices, WhatsApp number), explaining why. You can attach photos, an Excel/CSV or PDF catalog, or dictate by voice.
3. While you chat, the server builds the store: products, style (Bubblegum Pink, Mint Fresh, Peach Pop), descriptions and preview. The bubble grows with real progress and goes **POP** when the store is ready.
4. Publish (with confirmation) and share the `/p/<slug>` link, with link previews for WhatsApp and Facebook.
5. Customers fill a cart and send the order over WhatsApp. A **test checkout** is included that never charges real money.

Kiu never makes up prices or data: whatever it does not understand, it asks.

## Architecture

Modular monolith: **one** Go API, **one** Flutter app (web and Android) and **one** PostgreSQL database. See the diagram and table above; details in [docs/architecture](docs/architecture) (Spanish).

- **App:** Flutter 3.47 · Dart 3.13 · Material 3.
- **API:** Go 1.26 · `net/http` · `log/slog` · pgx v5 · PostgreSQL-backed job queue · server-sent events.
- **Data:** PostgreSQL 18 with SQL migrations embedded in the binary.
- **Identity:** Firebase Auth (a local emulator in development, no real account needed).
- **AI (optional):** Claude through the Anthropic API (Vertex AI and Amazon Bedrock are also supported).

## Quick start

Requirements: Git, Go ≥ 1.26, Flutter stable with Chrome, Docker with Compose v2, Make and curl. Linux and macOS work natively; on Windows use WSL2.

```bash
git clone https://github.com/kiuvy-universe/kiupop-app.git
cd kiupop-app
make setup   # checks tools, creates .env from .env.example (never overwrites), fetches deps, builds images
make dev     # PostgreSQL + API + Auth emulator in Docker, and the app in Chrome with hot reload
```

Open http://localhost:3000. Accounts live in the local emulator (do not use real passwords). The sample store is at http://localhost:3000/#/s/tienda-demo. `make help` lists every command (`up`, `down`, `web`, `api-host`, `logs`, `android`, `reset-db`).

## AI: bring your own key, or none

- **No key (default):** everything works. Kiu runs in a rule-based **local mode** for Spanish that understands business descriptions, price lists, CSV/Excel catalogs and WhatsApp numbers. AI-written product descriptions are marked as "requires AI".
- **Your Anthropic key:** in your local `.env` (git-ignored; never in Git or in the Flutter app) set `AI_ENABLED=true` and `ANTHROPIC_API_KEY=<your-key>`, then `make up && make ai-smoke` to prove a real call. Kiu routes each step to a model tier (`AI_MODEL_FAST`, `AI_MODEL_SMART`, `AI_MODEL_PREMIUM`), uses structured outputs and validated tools, and records tokens and cost per session. Spend caps: `AI_SESSION_BUDGET_MICROS`, `AI_USER_DAILY_BUDGET_MICROS`, `AI_GLOBAL_DAILY_BUDGET_MICROS`; when a cap is hit or the provider fails, Kiu falls back to local mode.
- **Other providers:** `AI_PROVIDER=vertex` (Claude on Vertex AI) or `AI_PROVIDER=bedrock` (Claude on Amazon Bedrock) use the credentials of the environment running the API.

## Tests

`make lint`, `make test`, `make smoke` (stack running), `make test-integration` (after `make up`) and `make ci` (lint + test + build, the full local check).

## Deploying your own instance

Any host that runs a container plus PostgreSQL works. The API validates its configuration at startup and **fails closed** (outside `local`/`development` it rejects the Auth emulator, the test checkout, `MOCK_MODE` and wildcard CORS). You need at least `APP_ENV=production`, `DATABASE_URL`, `PUBLIC_API_BASE`, `PUBLIC_WEB_BASE`, `CORS_ALLOWED_ORIGINS`, `AUTH_PROVIDER=firebase` with **your own** `FIREBASE_PROJECT_ID`, and a storage backend (`local` with a persistent volume, or `gcs` with `GCS_BUCKET`). Use your own name, icon and app id (see [TRADEMARKS.md](TRADEMARKS.md)) and replace the legal pages in `apps/web/web/legal/`: the bundled ones are Kiuvy's terms for pop.kiuvy.com.

## Contributing

Contributions are welcome! Read [CONTRIBUTING.md](CONTRIBUTING.md) and the [Code of Conduct](CODE_OF_CONDUCT.md). To report a vulnerability, **do not open an issue**: follow [SECURITY.md](SECURITY.md).

## History

KiuPop was born at the Dojo AI Hackathon 2026 (*Build for Business* track) and now runs in production at https://pop.kiuvy.com. This repository is its open-source release, published by Kiuvy.

---
© 2026 Kiuvy. Code licensed under Apache-2.0.
