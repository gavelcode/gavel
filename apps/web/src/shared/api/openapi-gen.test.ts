import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { describe, expect, it } from "vitest";

const script = resolve(__dirname, "../../../scripts/openapi-gen.mjs");

const schema = `openapi: "3.1.0"
info:
  title: Sample
  version: "1.0"
paths:
  /things:
    get:
      summary: List things
      description: Returns every thing.
      operationId: listThings
      responses:
        "200":
          description: The things
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/Thing"
components:
  schemas:
    Thing:
      type: object
      description: A thing
      properties:
        url:
          type: string
          description: Where to find it
          example: https://example.com/a
`;

function generate(): string {
  const dir = mkdtempSync(join(tmpdir(), "openapi-gen-"));
  const input = join(dir, "schema.yaml");
  const output = join(dir, "out.gen.ts");
  writeFileSync(input, schema);
  execFileSync(process.execPath, [script, input, output]);
  return readFileSync(output, "utf8");
}

describe("openapi-gen", () => {
  it("emits the types without any comment", () => {
    const out = generate();
    expect(out).toContain("listThings");
    expect(out).toContain("url?: string");
    expect(out).not.toMatch(/^\s*\/\*/m);
    expect(out).not.toMatch(/^\s*\/\//m);
    expect(out).not.toContain("auto-generated");
  });

  it("is deterministic", () => {
    expect(generate()).toBe(generate());
  });
});
