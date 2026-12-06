// Stands in for the claude binary: reads the prompt from stdin, replays stream.jsonl, writes a verdict,
// exits.
// FAKE_VERDICT_DIR + FAKE_VERDICT (valid | hazards | extra | long | otherprefix | badid | nullhazard | none | broken) control the verdict file; FAKE_EXIT the exit code.
// FAKE_SPLIT writes every line in two chunks, FAKE_STDERR adds a stderr line, FAKE_LEAK echoes the
// secrets a real agent could echo, FAKE_ARGS_FILE records argv, cwd and the stdin it was given.
// FAKE_HANG keeps running after the verdict until killed, FAKE_IGNORE_TERM ignores SIGTERM,
// FAKE_PID_FILE records the pid.
import { readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";

const env = process.env;
if (env.FAKE_IGNORE_TERM) process.on("SIGTERM", () => {});
if (env.FAKE_PID_FILE) writeFileSync(env.FAKE_PID_FILE, String(process.pid));

const chunks = [];
for await (const chunk of process.stdin) chunks.push(chunk);
const stdin = Buffer.concat(chunks).toString("utf8");

if (env.FAKE_ARGS_FILE) {
  writeFileSync(
    env.FAKE_ARGS_FILE,
    JSON.stringify({ argv: process.argv.slice(2), cwd: process.cwd(), stdin }),
  );
}

const lines = readFileSync(new URL("./stream.jsonl", import.meta.url), "utf8")
  .split("\n")
  .filter(Boolean);
if (env.FAKE_LEAK) {
  const text = `env ${env.NONCE} ${env.ACTIONS_ID_TOKEN_REQUEST_TOKEN} ${env.CLAUDE_CODE_OAUTH_TOKEN}`;
  lines.splice(
    2,
    0,
    JSON.stringify({ type: "assistant", message: { content: [{ type: "text", text }] } }),
  );
}

for (const line of lines) {
  if (env.FAKE_SPLIT) {
    const middle = Math.floor(line.length / 2);
    process.stdout.write(line.slice(0, middle));
    await sleep(30);
    process.stdout.write(`${line.slice(middle)}\n`);
    await sleep(30);
  } else {
    process.stdout.write(`${line}\n`);
  }
}
if (env.FAKE_STDERR) process.stderr.write(`${env.FAKE_STDERR}\n`);

// The role, head sha and hazard-id prefix come from the prompt's last line, as a real agent reads them.
const asked = /Role: (\S+)\. Head SHA: (\S+)\. Hazard ids: ([A-Z]+)-N\./.exec(
  stdin.trimEnd().split("\n").pop() ?? "",
);
const [role, headSha, prefix] = asked ? asked.slice(1) : ["mainline", "head58", "FUN"];

const verdicts = {
  valid: JSON.stringify({
    role,
    headSha,
    status: "clear",
    hazards: [],
    summary: "Works.",
  }),
  hazards: JSON.stringify({
    role,
    headSha,
    status: "hazards",
    hazards: [{ id: `${prefix}-1`, title: "README omits the database the app needs", detail: "go run . exits" }],
    summary: "Breaks without Postgres credentials.",
  }),
  extra: JSON.stringify({ role, headSha, status: "clear", hazards: [], summary: "Works.", note: "kept" }),
  long: JSON.stringify({ role, headSha, status: "clear", hazards: [], summary: "s".repeat(1500) }),
  otherprefix: JSON.stringify({
    role,
    headSha,
    status: "hazards",
    hazards: [{ id: "OTHER-1", title: "Another prefix", detail: "Not this agent's prefix" }],
    summary: "Works.",
  }),
  badid: JSON.stringify({
    role,
    headSha,
    status: "hazards",
    hazards: [{ id: `${prefix}-x`, title: "Bad id", detail: "The id has no number" }],
    summary: "Works.",
  }),
  nullhazard: JSON.stringify({ role, headSha, status: "hazards", hazards: [null], summary: "Works." }),
  broken: "{not json",
};
const verdict = verdicts[env.FAKE_VERDICT ?? "none"];
if (verdict !== undefined) writeFileSync(join(env.FAKE_VERDICT_DIR, "verdict.json"), verdict);

if (env.FAKE_HANG) setInterval(() => {}, 1000);
process.exitCode = Number(env.FAKE_EXIT ?? 0);
