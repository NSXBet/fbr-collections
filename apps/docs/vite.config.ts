import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import mdx from "@mdx-js/rollup";

export default defineConfig({
  base: "./",
  plugins: [{ enforce: "pre", ...mdx({ providerImportSource: undefined }) }, react({ include: /\.(mdx|tsx?)$/ })],
  // The figures read the trie dumps that pkg/*/testdata keeps in step with the code.
  server: { fs: { allow: ["../.."] } },
});
