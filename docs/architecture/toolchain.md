# Toolchain decision

Recorded on 2026-08-25.

| Tool | Selected/observed version |
| --- | --- |
| Go | 1.25.5 (`/usr/local/go/bin/go`) |
| Git | 2.43.0 |
| Docker | 29.1.3 |
| Make | 4.3 |
| Kubebuilder | 4.13.1 (pinned local bootstrap binary) |
| controller-runtime | 0.23.3 |
| Kubernetes Go dependencies | 0.35.0 |
| Kubebuilder reported Kubernetes | 1.35.0 |

Kubebuilder 4.15.0 requires Go 1.26 and controller-runtime 0.24.1. Kubebuilder
4.14.0 was also unsuitable for this host because its generated module requires
Go 1.25.7 while the host provides Go 1.25.5 with `GOTOOLCHAIN=local`.
Kubebuilder 4.13.1 is the newest verified compatible release: its scaffold
requires Go 1.25.3; the generated module pins controller-runtime 0.23.3 and
Kubernetes libraries 0.35.0. The host Go installation was not changed.

The installed kubectl binary is at `/usr/local/bin/kubectl`, but
`kubectl version --client` did not return during bounded Stage 0 inspection. This
is an unresolved local-tool issue, not a reason to alter the host installation.
