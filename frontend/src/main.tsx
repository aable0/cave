import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
// Bundled (not fetched from a CDN): the app has to work on a private network
// with no internet access. The wdth build carries the width axis used for titles.
import "@fontsource-variable/instrument-sans/wdth.css";
import "./index.css";
import { App } from "./App";

const root = document.getElementById("root");
if (!root) throw new Error("index.html has no #root element");

createRoot(root).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
