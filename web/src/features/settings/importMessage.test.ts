import type { TFunction } from "i18next";
import { expect, test } from "vitest";
import { importMessage } from "./importMessage";

const t = ((key: string, values?: { count?: number }) =>
  values?.count === undefined ? key : `${key}:${values.count}`) as unknown as TFunction;

test("says nothing about files when the archive had none", () => {
  expect(importMessage(t, { libraries: 1, instances: 2, files: 0, files_skipped: 0 })).toBe(
    "account.imported",
  );
});

test("says how many files were restored and how many were left out", () => {
  expect(importMessage(t, { libraries: 1, instances: 2, files: 3, files_skipped: 1 })).toBe(
    "account.imported account.importedFiles:3 account.skippedFiles:1",
  );
});
