import assert from "node:assert/strict";
import test from "node:test";
import { checkGoFormat } from "./check-go-format.mjs";

test("Go format checks exactly the supplied paths with both tools", () => {
  const files = ["data/file with spaces.go", "apps/backend/main.go"];
  const calls = [];
  const run = (tool, args) => {
    calls.push(tool);
    assert.deepEqual(args, ["-l", "--", ...files]);
    return "";
  };
  assert.equal(
    checkGoFormat(files, run, () => assert.fail("unexpected warning")),
    0,
  );
  assert.deepEqual(calls, ["gofmt", "goimports"]);
  assert.equal(
    checkGoFormat([], () => assert.fail("unexpected formatter")),
    0,
  );
});

test("Go format reports either tool's findings and propagates tool failure", () => {
  const file = "data/planning.go";
  for (const formatter of ["gofmt", "goimports"]) {
    const messages = [];
    assert.equal(
      checkGoFormat(
        [file],
        (tool) => (tool === formatter ? `${file}\r\n` : ""),
        (message) => messages.push(message),
      ),
      1,
    );
    assert.deepEqual(messages, [`${formatter} needs to format:\n${file}`]);
  }
  assert.throws(
    () =>
      checkGoFormat([file], () => {
        throw new Error("formatter unavailable");
      }),
    /formatter unavailable/,
  );
});
