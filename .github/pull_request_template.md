## Qué cambia / What changes
<!-- 1–3 líneas / lines -->

## Por qué / Why

## Cómo se probó / How it was tested
- [ ] `make lint`
- [ ] `make test`
- [ ] `make smoke` (si toca API, base o infra / if it touches API, DB or infra)
- [ ] `make test-integration` (si toca consultas o migraciones / if it touches queries or migrations)
- [ ] Probado en el navegador, con capturas (si toca UI) / Tested in the browser, with screenshots (if UI)

## Checklist
- [ ] Sin secretos, `.env` ni datos reales / No secrets, `.env` or real data
- [ ] Contrato (`packages/api_contracts`) actualizado si cambió un endpoint / Contract updated if an endpoint changed
- [ ] Sin dependencias nuevas innecesarias / No unnecessary new dependencies
- [ ] Commits firmados con `git commit -s` (DCO) / Commits signed off (DCO)
