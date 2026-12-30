use wasm_bindgen::prelude::*;

#[wasm_bindgen]
pub fn typdiff_source(old_source: &str, new_source: &str) -> String {
    // Parbreak blocks are kept: they carry the source's inter-block spacing
    // through the diff and render as the blank lines (mirrors typdiff's CLI
    // pipeline; filtering them strips all blank lines from the output).
    typdiff::render::render(&typdiff::diff::diff(&typdiff::parse::parse(old_source), &typdiff::parse::parse(new_source)))
}
