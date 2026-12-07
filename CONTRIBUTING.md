# Contribuir a KiuPop / Contributing to KiuPop

**Español** · [English](#english)

¡Gracias por tu interés! Toda contribución, desde un reporte de error hasta un PR, es bienvenida. Al participar aceptas el [código de conducta](CODE_OF_CONDUCT.md).

## Issues

- **Errores:** usa la plantilla «Reporte de error». Incluye pasos para reproducir, qué esperabas, qué pasó, navegador o dispositivo y logs (`make logs`) **sin datos personales ni claves**.
- **Ideas:** usa la plantilla «Propuesta de funcionalidad» y cuenta el problema del comercio que resuelve.
- **Vulnerabilidades:** nunca en un issue público. Sigue [SECURITY.md](SECURITY.md).

## Pull requests

1. Haz un fork y crea una rama desde `main`: `feat/<tema>`, `fix/<tema>` o `docs/<tema>`.
2. Prepara el entorno con `make setup` (ver el [README](README.md#inicio-rápido)).
3. Haz cambios pequeños y enfocados. Usa [Conventional Commits](https://www.conventionalcommits.org/) en español o inglés: `feat(agent): ...`, `fix(web): ...`.
4. Firma tus commits con `git commit -s` ([DCO](https://developercertificate.org/)): certificas que tienes derecho a aportar ese código bajo Apache-2.0.
5. Antes de abrir el PR, corre en local:

   ```bash
   make lint
   make test
   make up && make smoke             # si tocaste la API, la base o infra
   make test-integration             # si tocaste consultas o migraciones
   ```

6. Abre el PR con la plantilla: qué cambia, por qué y cómo lo probaste (con capturas si tocaste la UI).

No hay CI en la nube: `make ci` (lint + test + build) es el chequeo de referencia y los mantenedores lo corren antes de integrar.

## Pautas

- Si cambias un endpoint, actualiza `packages/api_contracts/openapi.yaml` y sus ejemplos (las pruebas de Go y Dart los usan).
- Dinero en enteros de unidades menores (`*_minor`) con su moneda; nunca `float`.
- Nada de secretos, `.env` ni datos reales en el repo. Los datos de ejemplo son ficticios.
- Las migraciones nuevas llevan su archivo `.down.sql`.
- Justifica cada dependencia nueva.
- La UI necesita sus estados de carga, error y vacío, y funciona en móvil.
- La integración con servicios de Kiuvy (`backend/internal/integrations/kiuvy`) es un puerto deshabilitado; los cambios ahí los coordinan los mantenedores.

---

<a id="english"></a>

## English

Thanks for your interest! Every contribution, from a bug report to a PR, is welcome. By participating you agree to the [Code of Conduct](CODE_OF_CONDUCT.md).

### Issues

- **Bugs:** use the "Bug report" template. Include steps to reproduce, what you expected, what happened, browser or device, and logs (`make logs`) **without personal data or keys**.
- **Ideas:** use the "Feature request" template and describe the merchant problem it solves.
- **Vulnerabilities:** never in a public issue. Follow [SECURITY.md](SECURITY.md).

### Pull requests

1. Fork and branch from `main`: `feat/<topic>`, `fix/<topic>` or `docs/<topic>`.
2. Set up with `make setup` (see the [README](README.md#quick-start)).
3. Keep changes small and focused. Use [Conventional Commits](https://www.conventionalcommits.org/) in English or Spanish.
4. Sign off your commits with `git commit -s` ([DCO](https://developercertificate.org/)).
5. Before opening the PR run `make lint` and `make test`; also `make up && make smoke` if you touched the API, database or infra, and `make test-integration` if you touched queries or migrations.
6. Open the PR with the template: what changes, why, and how you tested it (screenshots for UI changes).

There is no hosted CI: `make ci` (lint + test + build) is the reference check, and maintainers run it before merging.

### Guidelines

- If you change an endpoint, update `packages/api_contracts/openapi.yaml` and its examples (Go and Dart tests use them).
- Money is an integer in minor units (`*_minor`) with its currency; never a float.
- No secrets, `.env` files or real data in the repo. Sample data is fictitious.
- New migrations ship with their `.down.sql`.
- Justify every new dependency.
- UI changes need loading, error and empty states, and must work on mobile.
- The Kiuvy services integration (`backend/internal/integrations/kiuvy`) is a disabled port; changes there are coordinated by the maintainers.
