# The Jev tutorial fixtures

Source: OpenRouter's Jev tutorial,
https://openrouter.ai/docs/guides/community/jev-tutorial.md, read 2026-12-25.

Both files are copied from that page without change but for indentation.

- `tutorial-request.json` is the JSON body of the curl call under
  "Step 2: Make your first decision call".
- `tutorial-response.json` is the response under "Step 3: Read the answers",
  which the page says was captured from the live API for that request.

`TestJ1TutorialRequest` reads the request and `TestJ2TutorialResponse` reads
the response. The two are one request and its answer, so a new copy of the
tutorial replaces both files together, and the date above with them.

The request names the tutorial's model, `typesafe/jev-1.13`. `Decide` sends
the app's `decide_model` in its place, and adds a `provider` field the
tutorial's body does not have.
