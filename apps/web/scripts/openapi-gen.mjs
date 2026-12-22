import { writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";
import openapiTS, { astToString } from "openapi-typescript";

const [input, output] = process.argv.slice(2);

if (!input || !output) {
  console.error("usage: openapi-gen.mjs <schema> <output>");
  process.exit(2);
}

const ast = await openapiTS(pathToFileURL(resolve(input)));
writeFileSync(resolve(output), astToString(ast, { formatOptions: { removeComments: true } }));
