import assert from "node:assert/strict";
import fs from "node:fs";
import test from "node:test";
import {
  collectEligibilityAnswers,
  isValidEligibilityDate,
} from "../src/lib/eligibility-answers.ts";

const inputs = [
  { id: "resident", type: "bool" },
  { id: "household_size", type: "int" },
  { id: "annual_income", type: "money", currency: "INR" },
  { id: "date_of_birth", type: "date" },
];

const from = (values) => (id) => values[id] ?? null;

test("collects typed bool, int, money and date answers", () => {
  const answers = collectEligibilityAnswers(
    inputs,
    from({
      resident: "yes",
      household_size: "4",
      annual_income: "250000",
      date_of_birth: "2001-02-28",
    }),
  );
  assert.deepEqual(answers, {
    resident: true,
    household_size: 4,
    annual_income: 250000,
    date_of_birth: "2001-02-28",
  });
});

test("blank and not-sure answers are omitted, not guessed", () => {
  const answers = collectEligibilityAnswers(
    inputs,
    from({ resident: "", household_size: "  ", annual_income: null }),
  );
  assert.deepEqual(answers, {});
});

test("date answers must be real calendar dates", () => {
  assert.equal(isValidEligibilityDate("2024-02-29"), true);
  assert.equal(isValidEligibilityDate("2026-02-29"), false);
  assert.equal(isValidEligibilityDate("2026-02-31"), false);
  assert.equal(isValidEligibilityDate("2026-13-01"), false);
  assert.equal(isValidEligibilityDate("28/02/2001"), false);
  assert.throws(
    () =>
      collectEligibilityAnswers(
        inputs,
        from({ date_of_birth: "2026-02-31" }),
      ),
    /valid date/,
  );
});

test("money and int answers are whole numbers, never truncated", () => {
  assert.throws(
    () => collectEligibilityAnswers(inputs, from({ annual_income: "10.50" })),
    /whole amount/,
  );
  assert.throws(
    () => collectEligibilityAnswers(inputs, from({ household_size: "2.5" })),
    /whole number/,
  );
  assert.throws(
    () =>
      collectEligibilityAnswers(
        inputs,
        from({ annual_income: "99999999999999999999" }),
      ),
    /whole amount/,
  );
});

test("question min/max bounds are enforced", () => {
  const questions = { household_size: { min: 1, max: 20 } };
  assert.throws(
    () =>
      collectEligibilityAnswers(
        inputs,
        from({ household_size: "0" }),
        questions,
      ),
    /below the permitted range/,
  );
  assert.throws(
    () =>
      collectEligibilityAnswers(
        inputs,
        from({ household_size: "21" }),
        questions,
      ),
    /above the permitted range/,
  );
});

test("detail checker renders date and money controls and stays local", () => {
  const page = fs.readFileSync(
    "apps/web/src/app/programs/detail/eligibility-check.tsx",
    "utf8",
  );
  assert.match(page, /type="date"/);
  assert.match(page, /collectEligibilityAnswers/);
  assert.doesNotMatch(page, /localStorage|sessionStorage|sendBeacon/);

  const helper = fs.readFileSync(
    "apps/web/src/lib/eligibility-answers.ts",
    "utf8",
  );
  assert.doesNotMatch(
    helper,
    /\bfetch\b|XMLHttpRequest|localStorage|sessionStorage|sendBeacon/,
  );
});
