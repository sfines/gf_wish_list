
  import { createRoot } from "react-dom/client";
  import App from "./App.tsx";
  import { VersionInfo } from "./components/VersionInfo";
  import "./index.css";

  createRoot(document.getElementById("root")!).render(
    <>
      <App />
      <VersionInfo />
    </>
  );
  