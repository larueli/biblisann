import "@testing-library/jest-dom/vitest";
import { configure } from "@testing-library/react";
import "../i18n";

// Screens that load data can take more than the default second on a busy machine or CI runner.
configure({ asyncUtilTimeout: 5000 });
