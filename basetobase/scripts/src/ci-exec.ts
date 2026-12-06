// Child processes for the CI scripts: ci-deploy.ts and cache-purge-io.ts.
import { spawn } from "node:child_process";

export interface RunOptions {
  env?: NodeJS.ProcessEnv;
  cwd?: string;
}

// git's answers go to the caller, not the log; wrangler's progress goes to the log.
export function run(
  cmd: string,
  args: string[],
  quiet: boolean,
  o: RunOptions = {},
): Promise<{ status: number; out: string }> {
  return new Promise((resolve) => {
    const child = spawn(cmd, args, {
      stdio: ["ignore", quiet ? "pipe" : "inherit", quiet ? "pipe" : "inherit"],
      ...(o.env && { env: o.env }),
      ...(o.cwd && { cwd: o.cwd }),
    });
    let out = "";
    child.stdout?.on("data", (chunk: Buffer) => {
      out += chunk.toString();
    });
    child.on("error", () => resolve({ status: -1, out }));
    child.on("close", (status) => resolve({ status: status ?? -1, out }));
  });
}

// False for a commit the repository does not have, and for any failure of git itself.
export async function isAncestor(ancestor: string, descendant: string, o?: RunOptions): Promise<boolean> {
  return (await run("git", ["merge-base", "--is-ancestor", ancestor, descendant], true, o)).status === 0;
}
