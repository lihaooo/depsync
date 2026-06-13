import React from "react";
import ReactDOM from "react-dom/client";
import { Toaster } from "sonner";
import App from "./App";
import "./index.css";

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <App />
    <Toaster theme="dark" position="bottom-right" toastOptions={{ style: { background: "hsl(222 44% 9%)", border: "1px solid hsl(215 28% 20%)", color: "hsl(214 34% 92%)" } }} />
  </React.StrictMode>,
);
