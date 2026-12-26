# Sprites 2 mode

Fly's Sprites 2 drops some calls of the earlier API. A client names the version
it speaks in a header. In Sprites 2 mode spritzer answers those calls as Sprites
2 does, so you can test a client against both.

The mode is off by default. Turn it on with a flag or an environment variable:

```sh
spritzer -sprites-2
# or
SPRITZER_SPRITES_2=true spritzer
# or
docker run --rm -p 4290:4290 -e SPRITZER_SPRITES_2=true ghcr.io/intentius/spritzer:latest
```

It works in both the interpreter and
[container exec mode](container-mode.md). `GET /_spritzer/health` reports
`"sprites_api": "2026-12-01"` when it is on.

## Naming a version

A request is versioned when it sends either header:

```
Sprites-Api-Version: 2026-12-01
Sprites-Api-Beta: 2026-12-01
```

`Sprites-Api-Beta` is the older spelling. A request with neither header, or with
another value, is unversioned.

## What the mode covers

| Call | Unversioned | Versioned |
| --- | --- | --- |
| `GET /v1/sprites/{id}/fs/read` | `409` | `404` |
| `GET /v1/sprites/{id}/fs/list` | `409` | `404` |
| `DELETE /v1/sprites/{id}/fs/delete` | `409` | `404` |
| `POST /v1/sprites/{id}/fs/rename`, `copy`, `chmod`, `chown` | `409` | `404` |
| `GET`, `POST`, `DELETE /v1/sprites/{id}/policy/privileges` | `409` | `404` |
| `GET`, `POST`, `DELETE /v1/sprites/{id}/policy/resources` | `409` | `404` |
| `POST /v1/sprites/{id}/services/{svc}/signal` | `409` | `409` |
| `POST /v1/sprites/{id}/policy/network` | `204`, as without the mode | `200` with `{"rules": [...]}` |

The `409` body names the call:

```json
{"error":"GET /fs/read is not supported on Sprites 2","code":"unsupported_on_sprites_2"}
```

Every other call is answered the same way as without the mode, with or without a
version header. That includes `fs/write`, which both versions have.

## Trying it

```sh
BASE=http://localhost:4290
curl -s -X POST "$BASE/v1/sprites" -d '{"name":"demo"}'
curl -s -X PUT "$BASE/v1/sprites/demo/fs/write?path=/work/x" --data-binary hello

# Unversioned: 409.
curl -i "$BASE/v1/sprites/demo/fs/read?path=/work/x"

# Versioned: the policy update answers 200 with the rules.
curl -i -X POST "$BASE/v1/sprites/demo/policy/network" \
  -H "Sprites-Api-Version: 2026-12-01" \
  -d '{"rules":[{"domain":"example.com","action":"allow"}]}'
```

Sprites 2 has no file read or list call. A client reads and lists with `exec`.
The default [exec interpreter](api-coverage.md#the-exec-interpreter) reads a file
with `cat` and has no listing command. Container exec mode runs real `ls` and
`find`.

## Where each answer comes from

The sources are Fly's
[Sprites 2 overview](https://docs.fly.io/sprites/sprites-2/overview),
[SDK page](https://docs.fly.io/sprites/sprites-2/sdks),
[troubleshooting page](https://docs.fly.io/sprites/sprites-2/troubleshooting),
the guide at `ssh docs@sprites.dev`, the
[Sprites 2 OpenAPI description](https://api.sprites.dev/openapi.json?version=2026-12-01)
and the [unversioned one](https://api.sprites.dev/openapi.json). They were read
on 2026-12-25. Nothing was run against the real service.

- The `409` for reading, listing, moving, copying and deleting files, changing
  modes and owners, signalling a service, and the privileges and resources
  policies is on the SDK page.
- The `404` for a versioned `fs/read` and `fs/list`, and the `409` for a
  versioned `services/signal`, are on the overview.
- The `200` for a versioned policy update is in the OpenAPI description.
- The `409` body for the file calls is the one Fly's
  [Python SDK](https://github.com/superfly/sprites-py) tests use.

These are not confirmed by those sources. spritzer's choice is given for each:

- The exact `409` message for `services/signal` and the two policies. spritzer
  follows the pattern of the file calls.
- The `404` for a versioned call to the other removed endpoints. The guide says
  they do not exist in Sprites 2; spritzer answers as for `fs/read`.
- The `409` for `DELETE` on the two policies. The SDK page names reading and
  setting them.
- The body of those `404`s. spritzer sends its usual error body.
- The answer for a Sprite that does not exist. spritzer refuses the call before
  it looks the Sprite up.
- The answer to a version value other than `2026-12-01`.

## What the mode does not cover

These also differ in Sprites 2. spritzer answers them the same way in both modes:

- Sprite create, get and update: the request and record have Sprites 2 fields,
  such as `config` and `services`, that spritzer does not model.
- Checkpoint create takes an `id` in Sprites 2. spritzer assigns it.
- Services: Sprites 2 defines a service with `process` and `endpoint`, and its
  start, stop and restart events have other shapes.
- `POST /v1/sprites/{id}/exec`, which takes JSON and streams events in Sprites 2.
- Calls new in Sprites 2: fork, restore by body, start, stop, suspend,
  keep-awake, automations, tokens, service grants, and removing or auditing the
  network policy.
- The public `/v1/sprites/{id}/tasks` endpoints. Fly's docs say Sprites 2 has no
  Tasks API inside a Sprite. What these paths answer is not confirmed.
- The `/proxy` WebSocket, file and port watches, `check` and `upgrade`, which
  spritzer does not implement.
