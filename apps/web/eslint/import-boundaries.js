import { dirname, relative, resolve, sep } from "node:path";
import { fileURLToPath } from "node:url";

const webRoot = fileURLToPath(new URL("../", import.meta.url));
const sourceRoot = resolve(webRoot, "src");
const testFile = /\.(test|spec)(?:\.[jt]sx?)?$/;
const featureIndex = /^index(?:\.[jt]sx?)?$/;

export default {
  meta: {
    type: "problem",
    schema: [],
    messages: {
      testSupport: "Application code must not import test support.",
      shared: "Shared code may only import other shared application code.",
      feature: "A feature may only import its own files and shared code.",
      entry: "Import a feature through its index entry point.",
    },
  },
  create(context) {
    const filename = context.physicalFilename;
    const [area, owner] = relative(sourceRoot, filename).split(sep);

    function check(node) {
      if (typeof node?.value !== "string") return;
      const [specifier] = node.value.split("?", 1);

      let target;
      if (specifier.startsWith("@/")) {
        target = resolve(sourceRoot, specifier.slice(2));
      } else if (specifier.startsWith("./") || specifier.startsWith("../")) {
        target = resolve(dirname(filename), specifier);
      } else {
        return;
      }

      const [rootArea] = relative(webRoot, target).split(sep);
      const [targetArea, targetOwner, ...featurePath] = relative(
        sourceRoot,
        target,
      ).split(sep);
      const importsOwnFeature =
        targetArea === "features" && targetOwner === owner;
      const importsFeatureEntry =
        targetOwner &&
        (featurePath.length === 0 ||
          (featurePath.length === 1 && featureIndex.test(featurePath[0])));

      if (
        !testFile.test(filename) &&
        (rootArea === "tests" || testFile.test(target))
      ) {
        context.report({ node, messageId: "testSupport" });
      } else if (rootArea !== "src") {
        return;
      } else if (area === "shared" && targetArea !== "shared") {
        context.report({ node, messageId: "shared" });
      } else if (
        area === "features" &&
        targetArea !== "shared" &&
        !importsOwnFeature
      ) {
        context.report({ node, messageId: "feature" });
      } else if (
        area === "app" &&
        targetArea === "features" &&
        !importsFeatureEntry
      ) {
        context.report({ node, messageId: "entry" });
      }
    }

    return {
      ImportDeclaration: (node) => check(node.source),
      ExportNamedDeclaration: (node) => check(node.source),
      ExportAllDeclaration: (node) => check(node.source),
      ImportExpression: (node) => check(node.source),
    };
  },
};
