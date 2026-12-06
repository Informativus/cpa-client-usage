import assert from "node:assert/strict";
import test from "node:test";
import {
  addDays,
  addMonths,
  calendarDays,
  clampDate,
  isDateAvailable,
  orderedRange,
  rangeDays,
} from "../src/components/ui/calendar.ts";
import { resolveDropdownStyle } from "../src/components/ui/selectPosition.ts";

test("range endpoints normalize reverse selection and permit a single day", () => {
  assert.deepEqual(orderedRange("2026-12-06", "2026-11-30"), {
    start: "2026-11-30",
    end: "2026-12-06",
  });
  assert.deepEqual(orderedRange("2026-12-06", "2026-12-06"), {
    start: "2026-12-06",
    end: "2026-12-06",
  });
  assert.equal(rangeDays("2026-12-06", "2026-12-06"), 1);
  assert.equal(rangeDays("2026-11-30", "2026-12-06"), 7);
});

test("inclusive range length handles leap years, year boundaries and the host limit", () => {
  assert.equal(rangeDays("2024-02-28", "2024-03-01"), 3);
  assert.equal(rangeDays("2026-12-31", "2027-01-01"), 2);
  const start = "2024-01-01";
  assert.equal(rangeDays(start, addDays(start, 365)), 366);
  assert.equal(rangeDays(start, addDays(start, 366)), 367);
});

test("month navigation preserves day where possible and clamps leap days", () => {
  assert.equal(addMonths("2024-01-31", 1), "2024-02-29");
  assert.equal(addMonths("2024-02-29", 12), "2025-02-28");
  assert.equal(addMonths("2026-12-31", 1), "2027-01-31");
  assert.equal(addMonths("2026-03-31", -1), "2026-02-28");
});

test("calendar grid covers six Sunday-first weeks across month/year boundaries", () => {
  const days = calendarDays("2026-12");
  assert.equal(days.length, 42);
  assert.equal(days[0], "2026-11-29");
  assert.equal(days.at(-1), "2027-01-09");
  assert.equal(new Set(days).size, 42);
  assert.ok(calendarDays("2024-02").includes("2024-02-29"));
});

test("date arithmetic is independent of browser timezone and daylight saving", () => {
  const original = process.env.TZ;
  try {
    for (const timezone of [
      "Asia/Shanghai",
      "America/Los_Angeles",
      "Pacific/Kiritimati",
    ]) {
      process.env.TZ = timezone;
      assert.equal(addDays("2026-03-08", 1), "2026-03-09");
      assert.equal(addDays("2026-11-01", -1), "2026-10-31");
      assert.equal(addDays("2024-02-28", 1), "2024-02-29");
    }
  } finally {
    if (original === undefined) delete process.env.TZ;
    else process.env.TZ = original;
  }
});

test("range limits include endpoints and clamp keyboard navigation", () => {
  const min = "2026-11-30",
    max = "2026-12-06";
  assert.equal(isDateAvailable(min, min, max), true);
  assert.equal(isDateAvailable(max, min, max), true);
  assert.equal(isDateAvailable("2026-11-29", min, max), false);
  assert.equal(isDateAvailable("2026-12-07", min, max), false);
  assert.equal(clampDate("2026-11-01", min, max), min);
  assert.equal(clampDate("2026-12-31", min, max), max);
});

test("calendar popover fits narrow viewports and opens upwards near the bottom", () => {
  const rect = { left: 250, right: 375, top: 520, bottom: 552, width: 125 };
  const style = resolveDropdownStyle(rect, 375, 600, 280, 352);
  assert.equal(style.width, 280);
  assert.equal(style.left, 87);
  assert.equal(style.bottom, 86);
  assert.equal(style.maxHeight, 352);
  const short = resolveDropdownStyle(rect, 260, 570, 280, 352);
  assert.equal(short.width, 244);
  assert.equal(short.left, 8);
  const select = resolveDropdownStyle(
    { left: 10, right: 110, top: 20, bottom: 50, width: 100 },
    800,
    600,
  );
  assert.equal(select.maxHeight, 240, "existing Select height stays unchanged");
});
