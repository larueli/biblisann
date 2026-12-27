import { registerSW } from "virtual:pwa-register";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider } from "@tanstack/react-router";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { createAppRouter } from "./app/router";
import { offerUpdate, UpdateNotice } from "./app/UpdateNotice";
import { StepUpDialog } from "./features/auth/StepUpDialog";
import "./i18n";
import "./index.css";

// "always": with the device offline, a query runs and fails (or answers from what is remembered)
// instead of waiting for ever.
const queryClient = new QueryClient({
  defaultOptions: { queries: { networkMode: "always", refetchOnReconnect: true } },
});
const router = createAppRouter(queryClient);

const root = document.getElementById("root");
if (!root) throw new Error("missing #root element");

createRoot(root).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
      <StepUpDialog />
      <UpdateNotice />
    </QueryClientProvider>
  </StrictMode>,
);

// "prompt" mode: the new service worker waits until the user asks for it (UpdateNotice).
const update = registerSW({
  immediate: true,
  onNeedRefresh: () => offerUpdate(() => void update(true)),
});
