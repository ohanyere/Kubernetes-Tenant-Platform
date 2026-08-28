# Developer portal

The Stage 12.5 developer portal is a Next.js application that expresses Tenant
intent through a typed `PlatformClient`. It uses an in-memory mock adapter in
this stage; it does not call Kubernetes, Prometheus, or a cloud API.

```sh
npm ci
npm run validate
```

See `docs/architecture/developer-portal.md` and
`docs/architecture/platform-api-contract.md` for the product and API boundary.
