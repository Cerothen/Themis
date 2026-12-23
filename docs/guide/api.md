# API and access tokens

The web app uses one documented API, and so can your scripts. The reference is on your own server at `/api/docs`, with the machine-readable description at `/api/openapi.yaml`.

Make a token under [Personal settings › Access tokens](personal-settings.md#access-tokens) and send it with each request:

```sh
curl -H "Authorization: Bearer thm_…" https://themis.example.com/api/v1/children
```

Give 15 minutes now:

```sh
curl -X POST https://themis.example.com/api/v1/children/<id>/time \
  -H "Authorization: Bearer thm_…" -H "Content-Type: application/json" \
  -d '{"target":"now","seconds":900}'
```

- A token can do what its owner may do, or less if you chose permissions for it.
- Lists take `q` for a search. Times are in UTC, durations in seconds unless the name says otherwise.
- An error has a code and, for a wrong field, its place.
- Changing an item that somebody has open for editing is refused until they are done.
- To follow what happens, use a [notification target](notifications.md#targets) of the service *Webhook* rather than asking again and again.

For contributors: the design is in [the API spec](../spec/api.md).
