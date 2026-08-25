# Tenant platform product

## Problem and target developer

Application teams need safe Kubernetes environments without becoming experts in
cluster-scoped namespace creation, quota syntax, RBAC subjects, or default-deny
network rules. The target user is a developer or team owner requesting a governed
place to run one or more workloads.

## Tenant concept

A Tenant represents an organizational isolation and policy boundary. The default
is a team/environment boundary such as `payments-production`; individual
workloads can request dedicated isolation later. It is not automatically one
namespace per source repository.

The developer supplies intent: team ownership, project/workload context,
environment, and named profiles. Central policy translates resource profiles
(`small`, `medium`, `large`), network profiles (`restricted`, `internal`,
`public-api`), and access profiles (`standard`, `read-only`,
`elevated-operations`) into Kubernetes details.

## Status and lifecycle

A Tenant moves through provisioning, ready, degraded, terminating, and failure
scenarios using conventional conditions. Creation is asynchronous. Lifecycle
includes drift correction and guarded deletion, not just initial provisioning.

## Eventual experience

The portal will provide Tenant list, creation, detail, conditions, events, quota,
networking, access information, and authorized lifecycle actions. The Platform
API will mediate authorization and Tenant lifecycle; GitOps will provide the
production write path. None of these user-facing components is implemented in
Stage 0.

