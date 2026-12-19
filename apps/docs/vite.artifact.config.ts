// Build for a claude.ai artifact: React loads from jsDelivr through an
// import map, so the published bundle holds only this site's own code.
import { defineConfig, mergeConfig } from "vite";
import base from "./vite.config.ts";
import pkg from "./package.json" with { type: "json" };

const cdn = "https://cdn.jsdelivr.net/npm";
const v = pkg.dependencies.react; // exact, as bunfig.toml pins it
const imports: Record<string, string> = {
  react: `${cdn}/react@${v}/+esm`,
  "react/jsx-runtime": `${cdn}/react@${v}/jsx-runtime/+esm`,
  "react-dom/client": `${cdn}/react-dom@${v}/client/+esm`,
};

export default mergeConfig(
  base,
  defineConfig({
    build: {
      outDir: "dist-artifact",
      minify: false,
      rollupOptions: { external: Object.keys(imports) },
    },
    plugins: [
      {
        name: "import-map",
        transformIndexHtml: (html: string) =>
          html.replace("<head>", `<head>\n    <script type="importmap">${JSON.stringify({ imports })}</script>`),
      },
    ],
  }),
);
