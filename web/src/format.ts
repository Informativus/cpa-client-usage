import { t, locale } from "./i18n";
export type TokenUnit = "auto" | "million" | "yi" | "full";

export function formatTokens(n: number, unit: TokenUnit = "auto"): string {
  if (!Number.isFinite(n) || n < 0) return "—";
  if (unit === "full")
    return new Intl.NumberFormat(locale, { maximumFractionDigits: 0 }).format(
      n,
    );
  let scale = 1,
    suffix = "";
  if (locale === "zh-CN" && (unit === "yi" || (unit === "auto" && n >= 1e8))) {
    scale = 1e8;
    suffix = " 亿";
  } else if (unit === "million" || unit === "yi" || n >= 1e6) {
    scale = 1e6;
    suffix = t(" M");
  } else if (n >= 1e3) {
    scale = 1e3;
    suffix = t(" K");
  }
  const value = n / scale;
  // Explicit units must not round a small nonzero usage to zero.
  const options: Intl.NumberFormatOptions =
    value > 0 && value < 0.01
      ? { maximumSignificantDigits: 3 }
      : { maximumFractionDigits: 2 };
  return new Intl.NumberFormat(locale, options).format(value) + suffix;
}

const usd = new Intl.NumberFormat(locale, {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
});

export function formatCost(cost: number | null | undefined): string {
  if (cost == null || !Number.isFinite(cost)) return "—";
  if (cost > 0 && cost < 0.01) return "<$0.01";
  return "$" + usd.format(cost).replace(/[\u00a0\u202f]/g, " ");
}

export function costCoverage(unknown: number, calls: number): string {
  return unknown > 0
    ? t("部分模型缺少价格或用量数据，未计入：{0} 条记录（{1}）", unknown.toLocaleString(locale), formatPercent(unknown, calls))
    : "";
}

export function formatPercent(part: number, total: number): string {
  if (total === 0) return "—";
  const percent = (part / total) * 100;
  const fmt = new Intl.NumberFormat(locale, {
    style: "percent",
    minimumFractionDigits: 1,
    maximumFractionDigits: 1,
  });
  if (part > 0 && percent < 0.1) return "<" + fmt.format(0.001);
  if (part < total && percent > 99.9) return ">" + fmt.format(0.999);
  return fmt.format(part / total);
}

// CPA uses zero for a missing total. An empty group still has a known sum of zero.
export function allTotalsMissing(calls: number, total: number): boolean {
  return calls > 0 && total === 0;
}
