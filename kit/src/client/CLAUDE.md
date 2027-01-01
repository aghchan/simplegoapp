# kit/src/client/ — requests, sign-in and the phone's saved copy

It draws nothing. `createClient` joins the parts; `auth.web.ts` and `auth.native.ts` are the two sign-ins behind one `Auth`.

## Every request leaves through `send`

`send` gives a request its credential, its limit and its place in the current `Session`, and rejects with an `ApiError`
when no usable answer comes. A `401` ends the session the request was sent in, never a later one. A new call of the kit's own
goes through it too: with `own401` when it reads its `401` itself, and with `token` when it belongs to no session.

The credential goes to the app's own origin alone: `serverUrl` on the phone, the page's on the web. A request to another
host, such as a call that overrides `baseUrl`, carries no credential, the phone's token and a `token` option included, and
is sent signed out too. Its `401` is an answer like any other and ends nothing. It still ends with the session it was
sent in. The same holds for a `401` from another host that the app's own server redirected the request to: `send` reads
the address that answered (`response.url`), and the one it asked where the platform gives none.

## The phone's code is sent twice at most

`POST /auth/app/token` is the one request the kit repeats (pkg/auth/CLAUDE.md, "Rules for the phone app"). After a `503`,
a `504` or a connection that dropped, the same code goes once more, after 1 s or the answer's `Retry-After`, and only while
the code's 60 s (`codeLife`) last. A `400` to the second one means the first spent the code: `expired`, start again.
Anything else that fails is `unavailable`. Both requests end within one `requestLimit` of the first, so one that got no
answer at all is not repeated.

## A write on a phone that is signed out

A phone that shows saved data, signed out, holds no token, so `send` refuses a request of the session before sending it,
as `ended`. `useFailure` tells that refusal from a session that ended under a request (`wasNeverSent`): it shows the
`failed` toast "Sign in to do this." in place of the screen's sentence and action, where any other `ended` shows nothing.
So a screen passes every error of an action to `fail`, also when it closes its `ConfirmDialog` on `ended`. The toast
leaves when the person signs in. It is shown only while the state is `signedOut`: see the wait below.

## How a session ends

Each time the session's token goes, what it has in flight rejects with `ended`, and its toast leaves. Then:

- **Web.** For a sign-out, home; the query cache is emptied; the other tabs are told; the state is `signedOut`.
- **Phone, a sign-out.** Storage, the query cache, the keychain item, then home and `signedOut` in one step. When storage
  refuses, or has not answered within `openLimit`, the cache stays, the item is written again without its token, and
  `signedOut` says `saved`.
- **Phone, a `401`.** Saving stops, the item loses its token, and the saved copy and the cache stay, to be read signed out.
- **Another person signs in.** The screens are covered before any of this. The web empties the cache and loads a fresh page
  at `/`. The phone empties it, removes the first person's items, opens the second's, and goes home.

**The wait for the phone's clearing.** After a sign-out the token is gone at once, and the state stays `signedIn`, with
every screen mounted, until storage has answered, which can take `openLimit`. The person sees the busy sign-out through
it. Nothing of theirs may show a failure for it, so, while the state is `signedIn`: `useFailure` shows nothing for a
request that was never sent, `DataView` with no data goes on as loading over an `ended` error, and `LoadMore` stays busy
over one. A new place that draws a query's or an action's error does the same. A write pressed then is refused unsent.
The web has no such wait: its state changes, and its gate closes, in the step that ends the session.

Only a sign-out, "Remove saved data" and another person's sign-in clear the phone. A `401` or an error never does.

## When saving is on

On the phone alone, while someone is signed in, from when their saved copy is open until their session ends. What a query
loads is then written as one item under that person's subject, at most once in `saveEvery`. A query the app removes
(`removeQueries`), or resets to no data (`resetQueries`), loses its item in the same way, so it is not back at the next
start; that is how a screen drops a record the person deleted. Signed out, nothing is saved and nothing is removed.
A clearing that storage refuses leaves the copy in place, so it first gets what was still scheduled, removals included.

## Extending it

- `internals.ts` is what the kit's own screens use of a client. It is never exported, and never an app's to use.
- A `.web.ts` or `.native.ts` file is imported without the ending. Limits are in `limits.ts`. A reason the server adds to
  a failed sign-in goes in `reasons.ts`, with its sentence in `src/screens/SignIn.tsx`.

Helpers, in `kit/test/`:

- `server`: `fakeServer()` takes `fetch`, and a request the test gave no answer for fails it.
- `browser`: the other tabs' channel, leaving a page and coming Back, and the two live regions.
- `phone`: the keychain, storage, network and sign-in sheet, and `restart()` for the app's next run.
- `person`: people, their answers and `open()`, a phone run with no screens. `client` draws a whole app, and `clock` holds
  time.
