import { expect, test } from "vitest";
import { typst_lezer, typstTags } from "codemirror-lang-typst/lezer";
import { highlightTree, tagHighlighter, tags } from "@lezer/highlight";

const highlighter = tagHighlighter([
  { tag: tags.function(tags.variableName), class: "cm-fn" },
  { tag: tags.variableName, class: "cm-variable" },
  { tag: typstTags.parameterName, class: "cm-param" },
]);

// The editor's language, not the bare `typstParser` export: the highlight
// tag props are attached when `typst_lezer()` builds the language.
const parser = typst_lezer().language.parser;

/** Highlights `doc` and returns the classes of the styled range covering `[from, to)`. */
function classesAt(doc: string, from: number, to: number): string {
  const tree = parser.parse(doc);
  let found = "";
  highlightTree(tree, highlighter, (start, end, classes) => {
    if (start <= from && end >= to) found = classes;
  });
  return found;
}

test("named parameter keys and arguments get distinct tags", () => {
  const doc = `#let qux = true; #foo(bar: "baz", qux)`;
  // foo (function name) keeps the function tag, not the variable tag
  expect(classesAt(doc, 18, 21)).toContain("cm-fn");
  expect(classesAt(doc, 18, 21)).not.toContain("cm-variable");
  // bar (named parameter key)
  expect(classesAt(doc, 22, 25)).toBe("cm-param");
  // qux (positional argument / bare identifier)
  expect(classesAt(doc, 34, 37)).toBe("cm-variable");
  // let-bound name qux is also a bare identifier
  expect(classesAt(doc, 5, 8)).toBe("cm-variable");
});

test("edges: field access, dict keys, math idents", () => {
  // Upstream tags BOTH Idents of a FieldAccess as propertyName
  // (`FieldAccess/Ident` matches every child), which outranks the bare
  // `Ident` rule; our palette deliberately styles no propertyName.
  const field = `#qux.baz`;
  expect(classesAt(field, 1, 4)).toBe(""); // base ident also carries the property tag
  expect(classesAt(field, 5, 8)).toBe(""); // property after dot stays uncolored
  const dict = `#let d = (a: 1)`;
  expect(classesAt(dict, 10, 11)).toBe("cm-param"); // dict keys share the param tag
  const math = `$ alpha $`;
  expect(classesAt(math, 2, 7)).toBe(""); // MathIdent untouched
});
