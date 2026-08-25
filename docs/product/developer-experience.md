# Future Create Tenant experience

```text
CREATE TENANT

GENERAL
Team                 [ Payments ]
Project              [ payment-api ]
Environment          [ Production ]

CAPACITY
Resource Profile     [ Medium ]

NETWORKING
Network Profile      [ Restricted ]

ACCESS
Access Profile       [ Standard Team Access ]

PLATFORM
Observability Profile [ Standard ]

                     [ Create Tenant ]
```

The future Next.js UI captures high-level platform intent. It validates choices
through the Go Platform API and does not generate CRDs or low-level Kubernetes
manifests. The Tenant CRD is installed centrally once; each approved request
eventually results in a Tenant CR through the GitOps write path.

The Tenant detail experience will show conditions, events, quota information,
network and access profiles, and authorized lifecycle actions. Readiness comes
from control-plane status, never merely from an HTTP 200 response.

