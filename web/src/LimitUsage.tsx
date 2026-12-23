import { useEffect, useId, useState } from "react";
import { number, panelSessionKey, syncQuota } from "./api";
import { formatCost, formatPercent } from "./format";
import { displayDay, locale, t } from "./i18n";
import { SectionMessage, useSection } from "./UsageInsights";

type Consumption = {
  day: string;
  id: string;
  name: string;
  cost_usd: number;
  unknown_cost_calls: number;
  calls: number;
  total: number;
  rate_limited: number;
};
type LimitWindow = {
  account: string;
  window_minutes: number;
  used_percent: number;
  reset_at: string;
  observed_at: string;
  exhausted_at?: string;
  cost_usd: number;
  clients: { name: string; cost_usd: number }[];
};
type Limits = {
  clients: Consumption[];
  models: Consumption[];
  accounts: Consumption[];
  windows: LimitWindow[];
};
type Dimension = "clients" | "models" | "accounts";

const maxSeries = 7;
const otherID = "\0other";

function ranking(rows: Consumption[]) {
  const totals = new Map<string, { id: string; name: string; cost: number }>();
  for (const row of rows) {
    const item = totals.get(row.id) ?? { id: row.id, name: row.name, cost: 0 };
    item.cost += row.cost_usd;
    totals.set(row.id, item);
  }
  return [...totals.values()]
    .filter((item) => item.cost > 0)
    .sort((a, b) => b.cost - a.cost || a.name.localeCompare(b.name));
}

function daysBetween(start: string, end: string) {
  const days: string[] = [];
  const day = new Date(start + "T12:00:00Z");
  for (; days.length < 366; day.setUTCDate(day.getUTCDate() + 1)) {
    const value = day.toISOString().slice(0, 10);
    if (value > end) break;
    days.push(value);
  }
  return days;
}

function axisStep(peak: number) {
  const raw = peak / 4;
  const magnitude = 10 ** Math.floor(Math.log10(Math.max(1, raw)));
  return (
    ([1, 2, 2.5, 5, 10].find((n) => n * magnitude >= raw) ?? 10) * magnitude
  );
}

const dollars = (value: number) =>
  "$" + value.toLocaleString(locale, { maximumFractionDigits: 0 });

function Chart({
  rows,
  start,
  end,
}: {
  rows: Consumption[];
  start: string;
  end: string;
}) {
  const [active, setActive] = useState<string | null>(null);
  const [focused, setFocused] = useState<string | null>(null);
  const ranked = ranking(rows);
  const total = ranked.reduce((sum, item) => sum + item.cost, 0);
  // Fold only when at least two entries would share the "other" segment.
  const shown =
    ranked.length > maxSeries + 1 ? ranked.slice(0, maxSeries) : ranked;
  const slots = new Map(shown.map((item, i) => [item.id, i]));
  const rest = ranked.slice(shown.length);
  const series = rest.length
    ? [
        ...shown,
        {
          id: otherID,
          name: t("其他 {0} 个", number(rest.length)),
          cost: rest.reduce((sum, item) => sum + item.cost, 0),
        },
      ]
    : shown;
  const color = (id: string) => {
    const slot = slots.get(id);
    return slot == null || slot >= maxSeries
      ? "var(--series-other)"
      : `var(--series-${slot + 1})`;
  };
  const days = daysBetween(start, end);
  const byDay = new Map(
    days.map((day) => [day, { total: 0, parts: new Map<string, number>() }]),
  );
  for (const row of rows) {
    const bucket = byDay.get(row.day);
    if (!bucket || row.cost_usd <= 0) continue;
    const id = slots.has(row.id) ? row.id : otherID;
    bucket.total += row.cost_usd;
    bucket.parts.set(id, (bucket.parts.get(id) ?? 0) + row.cost_usd);
  }
  const peak = Math.max(0, ...[...byDay.values()].map((day) => day.total));
  const step = axisStep(peak);
  const max = step * Math.max(1, Math.ceil(peak / step));
  const ticks = Array.from({ length: max / step + 1 }, (_, i) => max - i * step);
  const labelEvery = Math.ceil(days.length / 8);
  const bucket = active ? byDay.get(active) : undefined;

  if (!total)
    return <p className="section-message">{t("当前范围没有可计价的用量。")}</p>;
  return (
    <div className="limit-chart">
      <div className="limit-plot-area">
        <div className="limit-readout" role="status">
          <strong>{formatCost(bucket ? bucket.total : total)}</strong>{" "}
          {active ? displayDay(active) : t("所选期间合计")}
        </div>
        <div className="limit-plot" onMouseLeave={() => setActive(null)}>
          <div className="limit-axis" aria-hidden="true">
            {ticks.map((tick) => (
              <span key={tick}>{dollars(tick)}</span>
            ))}
          </div>
          <div className="limit-columns">
            {days.map((day) => {
              const value = byDay.get(day)!;
              return (
                <button
                  type="button"
                  key={day}
                  className="limit-column"
                  aria-pressed={active === day}
                  aria-label={
                    displayDay(day) +
                    ": " +
                    formatCost(value.total) +
                    ". " +
                    series
                      .filter((item) => value.parts.get(item.id))
                      .map(
                        (item) =>
                          item.name + " " + formatCost(value.parts.get(item.id)),
                      )
                      .join(", ")
                  }
                  onMouseEnter={() => setActive(day)}
                  onFocus={() => setActive(day)}
                  onBlur={() => setActive(null)}
                  onClick={() => setActive(day)}
                >
                  <span
                    className="limit-stack"
                    style={{ height: `${(value.total / max) * 100}%` }}
                  >
                    {series.map((item) => {
                      const part = value.parts.get(item.id);
                      return part ? (
                        <i
                          key={item.id}
                          data-dim={focused != null && focused !== item.id}
                          style={{
                            flexGrow: part / value.total,
                            background: color(item.id),
                          }}
                        />
                      ) : null;
                    })}
                  </span>
                </button>
              );
            })}
          </div>
          <div className="limit-days" aria-hidden="true">
            {days.map((day, i) => (
              <span key={day}>
                {i % labelEvery === 0 ? displayDay(day, true) : ""}
              </span>
            ))}
          </div>
        </div>
      </div>
      <table className="limit-legend" onMouseLeave={() => setFocused(null)}>
        <caption>
          {active ? displayDay(active) : t("所选期间合计")}
        </caption>
        <tbody>
          {series.map((item) => {
            const value = bucket ? (bucket.parts.get(item.id) ?? 0) : item.cost;
            return (
              <tr key={item.id} onMouseEnter={() => setFocused(item.id)}>
                <th scope="row">
                  <i style={{ background: color(item.id) }} aria-hidden="true" />
                  <span title={item.name}>{item.name}</span>
                </th>
                <td>{formatCost(value)}</td>
                <td>{formatPercent(value, bucket ? bucket.total : total)}</td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

function Windows({
  windows,
  timezone,
}: {
  windows: LimitWindow[];
  timezone: string;
}) {
  const time = new Intl.DateTimeFormat(locale, {
    timeZone: timezone,
    day: "2-digit",
    month: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  });
  const at = (value: string) => time.format(new Date(value));
  return (
    <div className="limit-windows">
      <h3>{t("账号当前额度")}</h3>
      {windows.length ? (
        <div className="limit-table-scroll">
          <table>
            <thead>
              <tr>
                <th scope="col">{t("账号")}</th>
                <th scope="col">{t("已用额度")}</th>
                <th scope="col">{t("重置时间")}</th>
                <th scope="col">{t("此周期的主要使用者")}</th>
              </tr>
            </thead>
            <tbody>
              {windows.map((w) => {
                const state =
                  w.used_percent >= 100
                    ? "full"
                    : w.used_percent >= 80
                      ? "high"
                      : "ok";
                return (
                  <tr key={w.account + w.window_minutes}>
                    <th scope="row">
                      {w.account}
                      <small>
                        {w.window_minutes >= 1440
                          ? t("{0} 天额度", number(Math.round(w.window_minutes / 1440)))
                          : t("{0} 小时额度", number(Math.round(w.window_minutes / 60)))}
                      </small>
                    </th>
                    <td>
                      <span className="limit-meter" data-state={state} aria-hidden="true">
                        <i style={{ width: `${w.used_percent}%` }} />
                      </span>
                      <strong>{number(Math.round(w.used_percent))}%</strong>
                      <small>
                        {state === "full"
                          ? w.exhausted_at
                            ? t("已用尽，发现于 {0}", at(w.exhausted_at))
                            : t("已用尽")
                          : t("更新于 {0}", at(w.observed_at))}
                      </small>
                    </td>
                    <td>{at(w.reset_at)}</td>
                    <td>
                      {w.clients.length
                        ? w.clients.map((client) => (
                            <span className="limit-client" key={client.name}>
                              {client.name}{" "}
                              <b>{formatPercent(client.cost_usd, w.cost_usd)}</b>
                            </span>
                          ))
                        : "—"}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      ) : (
        <p className="section-message">
          {t("额度数据会在账号收到下一次响应后出现。")}
        </p>
      )}
    </div>
  );
}

export function LimitUsage({
  managementKey,
  search,
  refresh,
  start,
  end,
  timezone,
}: {
  managementKey: string;
  search: string;
  refresh: number;
  start: string;
  end: string;
  timezone: string;
}) {
  const heading = useId();
  const [dimension, setDimension] = useState<Dimension>("clients");
  const [synced, setSynced] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    syncQuota(managementKey || (panelSessionKey() ?? ""), controller.signal).then(
      (changed) => {
        if (changed && !controller.signal.aborted) setSynced((n) => n + 1);
      },
      () => {
        // Optional: stored snapshots carry their own observation time.
      },
    );
    return () => controller.abort();
  }, [managementKey, refresh]);
  const { data, stale, pending, error, retry } = useSection<Limits>(
    managementKey,
    "report?" + search + "&section=limits",
    refresh * 1000 + synced,
  );
  const clients = data ? ranking(data.clients) : [];
  const models = data ? ranking(data.models) : [];
  const total = clients.reduce((sum, item) => sum + item.cost, 0);
  const unpriced = new Map<string, number>();
  for (const row of data?.models ?? [])
    if (row.unknown_cost_calls)
      unpriced.set(
        row.name,
        (unpriced.get(row.name) ?? 0) + row.unknown_cost_calls,
      );
  const share = (item: { name: string; cost: number }) =>
    `${item.name} (${formatPercent(item.cost, total)})`;

  return (
    <section className="panel limit-panel" aria-labelledby={heading} aria-busy={pending}>
      <div className="panel-heading">
        <h2 id={heading}>{t("谁在消耗额度")}</h2>
        <div className="periods chart-mode" role="group" aria-label={t("分组方式")}>
          {(
            [
              ["clients", t("用户")],
              ["models", t("模型")],
              ["accounts", t("账号")],
            ] as const
          ).map(([id, label]) => (
            <button
              key={id}
              type="button"
              aria-pressed={dimension === id}
              onClick={() => setDimension(id)}
            >
              {label}
            </button>
          ))}
        </div>
      </div>
      {!data || stale ? (
        <SectionMessage error={error} retry={retry} />
      ) : (
        <>
          {total > 0 && (
            <p className="limit-answer">
              {t("消耗最多的用户：{0}。", clients.slice(0, 3).map(share).join(", "))}{" "}
              {t("消耗最多的模型：{0}。", models.slice(0, 2).map(share).join(", "))}
            </p>
          )}
          <Chart key={dimension} rows={data[dimension]} start={start} end={end} />
          <p className="limit-note">
            {t("额度消耗按 API 价格估算：昂贵模型和长回复消耗更多。")}
            {unpriced.size > 0 &&
              " " +
                t(
                  "未计价：{0}。",
                  [...unpriced]
                    .map(([name, count]) => `${name} (${number(count)})`)
                    .join(", "),
                )}
          </p>
          <Windows windows={data.windows} timezone={timezone} />
        </>
      )}
      {data && error && <SectionMessage error={error} retry={retry} />}
    </section>
  );
}
