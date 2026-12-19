# Changelog

## 0.3.3

An apply that rewrites an API, or flips `deploy`, no longer fails on
`synchronized`.

`synchronized` copied its value from state whenever the API had no deploy
pending. That is a promise about the result of the apply, and an update that
writes with `deploy = false` breaks it:

    Error: Provider produced inconsistent result after apply
    .synchronized: was cty.True, but now cty.False

The API was one the gateway already served (`synchronized = true`), rewritten
with `deploy = false`: the definition is written, nothing is deployed, and the
gateway is now behind. The write had happened and the state
recorded it, but the job was red.

Now the plan leaves `synchronized` unknown whenever the update writes a new
definition (compared as JSON, like `definition` itself) or changes `deploy`.
Plans with no change still keep the value from state, so there is no noise.

## 0.3.2

An apply that adds a plan to an existing API no longer fails the run.

`plan_ids` is computed, and it carried a `UseStateForUnknown` plan modifier:
whenever the planned value was unknown, Terraform took the map from state. That
modifier exists for a good reason -- without it every update leaves `plan_ids`
unknown, which propagates to `gravitee_subscription.plan_id`, and because that
attribute forces replacement a cosmetic update would take a partner's
subscription down with it.

But copying the whole map is a promise about its keys. On an apply that adds a
plan, the plan promised `{Default}` and the server came back with
`{Default, OAuth2}`, and Terraform rejects the difference:

    Error: Provider produced inconsistent result after apply
    .plan_ids: new element "OAuth2" has appeared

The write and the deploy had already happened, so the API was correct and the
job was red. The failure is in the consistency check the core runs after apply,
not in anything the provider sent. Terraform still records the object the
provider returned, so the state ends up holding the new set of names and a
re-run of that same apply usually goes through -- but the run itself fails,
anything downstream of the resource in that apply does not run, and the next
API to gain a plan hits it again.

`plan_ids` is now planned name by name, from the `plans` the definition
declares: a name already in state keeps its id, so existing subscriptions stay
put, and a name the definition has just added goes in unknown, so Terraform
accepts whatever id the server assigns. A definition that does not declare
`plans` at all keeps the value from state, because the top-level merge fills
that key from the server and the plans do not change.

The acceptance suite grew the case that was missing: it created APIs with both
plans from the start, so the "add a plan to an API that already exists" path was
never exercised. It now is, and it also asserts that the existing plan's id does
not move across that step.

## 0.3.1

A gateway left out of sync now shows up as a change in the plan.

The deploy only happens inside Create and Update. When the definition already
matches the server, Terraform does not call Update -- so an API whose gateway
fell behind appears nowhere in the plan.

That is not hypothetical. On a fleet of 237 APIs, an apply wrote every one of
them and then failed on the read-back check, before the deploy step. The
Management API held the new definition, the gateways served the old one, 236 of
237 were out of sync, and every later plan said `0 to change` -- because the
definition, that part, was correct. They would have stayed that way.

The resource now exposes `synchronized`, read from `GET /apis/{id}/state`, with
a plan modifier that marks the attribute unknown while the state says out of
sync and `deploy` is on. That produces a diff, Update runs, and it takes the
path that already existed: definition unchanged, nothing written, deploy only.

When the API is in sync the modifier keeps the value from state, so the
attribute does not turn into "known after apply" on every plan and bury the
case that matters.

### Added

* `synchronized` (Boolean, computed) on `gravitee_api`.

## 0.3.0

`resources` moves out of `definition` into its own attribute, marked
sensitive.

An `oauth2-keycloak-resource` carries its client secret in clear text, and
Terraform can only hide a whole attribute. Inside `definition` that left two
bad options: mark the definition sensitive and lose the ability to review any
diff, or leave it readable and have the plan print the secret -- which it
did, into the CI job log, where adopting a fleet of APIs would have exposed
it once per API.

Split apart, `definition` stays readable and only `resources` is masked.

**Breaking:** a definition carrying `resources` no longer sends them. Move
them to the `resources` attribute.

## 0.2.2

`gravitee_api` now manages the API's `state`, defaulting to `STARTED`.

An API created through the import endpoint comes up **stopped** -- the server
does this on purpose, the same as the console, where you create an API and
then start it. The provider did not expose it, so it created APIs that the
gateway answered `No context-path matches the request URI` for, as if they
did not exist, while the apply reported success. Nothing in the plan or the
output hinted at it.

## 0.2.1

Computed attributes now hold their value across an update instead of going
unknown at plan time: `groups`, `status`, `type` and `client_id` on an
application, and `api_id`, `status` and `client_id` on a subscription.

Found while adopting real applications. With `groups` undeclared, the plan
rendered it leaving and becoming `(known after apply)`, while the apply
actually preserved it -- the plan was describing something that would not
happen, on an attribute that controls who can see the application.

## 0.2.0

Adds `gravitee_platform_flows`, the organization's flows, which run for every
API on the gateway. They are fields on the organization rather than a flow
endpoint, written with a whole-entity `PUT`, so the resource preserves the
organization's other fields. Destroy leaves them in place unless
`clear_on_destroy` says otherwise.

## 0.1.1

First usable release. 0.1.0 was published with the registry manifest missing
from `SHA256SUMS`, which the registry refuses, and has been withdrawn.

## 0.1.0 (withdrawn)

Resources `gravitee_application`, `gravitee_subscription` and `gravitee_api`
(v2 definitions). Data sources `gravitee_api` and `gravitee_application`,
looking objects up by `id` or by name.

Calls are retried with backoff on `429`, `503` and, except for `POST`, `502`
and `504`; calls in flight are capped. Configured with `retries` and
`max_concurrent_requests`.

Fixed before any release: an application update used to clear fields the
configuration did not declare, which removed the group the server had assigned
at creation.

Validated against APIM 3.15.x, with an acceptance suite gated on `TF_ACC`.
