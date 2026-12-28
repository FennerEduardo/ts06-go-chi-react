# Pedidos con saga idempotente

> Como cliente de la tienda
> Quiero confirmar mi pedido una sola vez, aunque repita la solicitud
> Para no pagar dos veces ni quedarme con un pedido a medias

## Goal

Make the scenarios of `features/go_chi_saga.feature` pass in this go/chi project. The feature file is the contract: reviewers and `ghk converge` measure the code against it, so behaviour it does not describe is out of scope, and a scenario that only passes with a placeholder does not count.

## Scenarios

1. Confirmar un pedido
2. Repetir la solicitud con la misma clave de idempotencia
3. Rechazar la misma clave con otros datos
4. Rechazar un pedido con un importe negativo
5. Cancelar el pedido cuando el pago no responde en 5 segundos
6. Ocultar el pedido a otro cliente

## Done when

- `ghk verify --strict` passes: every scenario runs (the generated step definitions start pending, and pending or skipped scenarios fail the strict run).
- `ghk converge -f features/go_chi_saga.feature` reports the feature CONVERGED.
- `ghk validate` reports no contract drift: the HTTP routes, payloads and events stay those of the generated contract, which clients and other services already use.
If one of them fails, its output names the scenario, file or route; fix that and run it again.

## What is already there

- The contract: `contracts/go-chi-saga/` (OpenAPI, AsyncAPI) and the merged `openapi.json` / `asyncapi.json`.
- The runtime kernel: command dispatch, validation of the field rules, roles, idempotency, outbox, reads. It already passes its own tests; build on it rather than around it.
- `ghk graph --scope features/go_chi_saga.feature` lists the generated files and tests that belong to this feature; `ghk lint --explain-ir -f features/go_chi_saga.feature` shows where each generated name comes from.
- The generated code shows the conventions of this stack in this project (naming, layout, error handling, test style): new code that matches it is easier to review than code in another idiom.

## Stack and architecture

- go/chi: persistence go-orm on postgresql, validation go-validator, auth jwt-bcrypt, tests testing.
- Monolith Architecture (MVC / Monolithic): Unified application architecture with Model-View-Controller (MVC) layers and decoupled domain logic.
- The domain code does not import `direct SQL string interpolation`, `global state mutation`: it stays testable without the framework or the database, and `ghk validate` checks the layer boundaries.

## Rules that apply

- Queries are parameterized and secrets come from the environment (`.env.example` lists them): SQL built from strings and committed secrets are what the security gates reject first.
- Paths that need human approval are listed by `ghk firewall policy -f features/go_chi_saga.feature`; leave those for the developer.

## Deployment readiness

The service ships as one image (port 8080, probes /health / /health) configured only by environment variables: `DATABASE_URL`, `JWT_SECRET`, `AMQP_URL`, `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_SERVICE_NAME`.
The deployment pipeline, its probes and rolling updates rely on these:
- Read configuration only from environment variables (the list above); never hardcode hosts, URLs, credentials, tokens or keys, and never commit .env files.
- A new setting is a new environment variable: add it to .env.example and to the deployment code (Terraform variables / Helm values), which a human approves.
- Keep the probes working: liveness /health must not depend on external systems; readiness /health answers 200 only when the service can serve traffic.
- Publish domain events only through the transactional outbox (runtime CommandService); never call the broker from domain or HTTP code. The broker is chosen at start-up (GHK_BROKER).
- Log to stdout/stderr (structured, no secrets or personal data) and keep no state on the container filesystem: instances are replaced at any time.
- Handle SIGTERM: stop taking work, finish in-flight requests, then exit (rolling deployments and scale-in send it).
- Database changes must be backward compatible with the previous release (expand, then contract): both versions run side by side during a deployment.
- Do not change Dockerfile, .dockerignore or deploy/** without human approval (agent firewall); the image must stay multi-stage and non-root.

Full context and checklist: .ghk/state/deployment-context.md

## Planning the work

Plan the order yourself. One feature usually fits in one agent: its domain, adapters and tests share most of their context. Hand work to sub-agents when parts need different context or can run at the same time, such as several features or services, or a long exploration whose details the main task does not need.
