import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "./styles.css";
import Louds from "./chapters/louds.mdx";

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <header className="top">
      <span className="crumb">fbr-collections · pkg/marisa</span>
    </header>
    <main className="doc">
      <Louds />
    </main>
    <footer className="foot">
      Figures are drawn from <code>pkg/marisa/testdata/explain.json</code>, a dump of a
      real trie that <code>go test -run TestExplain</code> keeps in step with the code.
    </footer>
  </StrictMode>,
);
