import { execFileSync } from "node:child_process";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";

export function checkGoFormat(
  files,
  run = execFileSync,
  report = console.error,
) {
  if (files.length === 0) return 0;
  let status = 0;
  for (const formatter of ["gofmt", "goimports"]) {
    const unformatted = run(formatter, ["-l", "--", ...files], {
      encoding: "utf8",
      stdio: ["ignore", "pipe", "inherit"],
    }).trimEnd();
    if (unformatted) {
      report(`${formatter} needs to format:\n${unformatted}`);
      status = 1;
    }
  }
  return status;
}

if (
  process.argv[1] &&
  fileURLToPath(import.meta.url) === resolve(process.argv[1])
) {
  process.exitCode = checkGoFormat(process.argv.slice(2));
}
