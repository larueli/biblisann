import { describe, expect, it } from "vitest";
import { releaseDate } from "./date";

describe("releaseDate", () => {
  it("shows only what is known", () => {
    expect(releaseDate("en", undefined, 5, 12)).toBeUndefined();
    expect(releaseDate("en", 2004)).toBe("2004");
    expect(releaseDate("en", 2004, 5)).toBe("May 2004");
    expect(releaseDate("en", 2004, 5, 12)).toBe("May 12, 2004");
    expect(releaseDate("fr", 2004, 5, 12)).toBe("12 mai 2004");
  });
});
