import { useEffect, useState } from "react";
import { request, type ModelPrice } from "./api";
import { locale, t } from "./i18n";

const rateLabels = {
  input: t("输入"), cached: t("缓存读取"),
  cache_write: t("缓存创建"), output: t("输出"),
};
const fields = Object.keys(rateLabels) as (keyof typeof rateLabels)[];
const formatRate = (n: number | null) => n == null ? "" :
  (locale === "ru" ? String(n).replace(".", ",") : String(n));
function parseRate(raw: string) {
  const text = raw.trim();
  if (!text) return null;
  const value = locale === "ru" ? text.replace(",", ".") : text;
  return /^(?:\d+(?:\.\d*)?|\.\d+)(?:e[+-]?\d+)?$/i.test(value) ? Number(value) : NaN;
}

type EditorProps = { managementKey: string; onSaved: () => void };
function PriceRow({ price, managementKey, onSaved }: EditorProps & { price: ModelPrice }) {
  const [values, setValues] = useState(() => fields.map(f => formatRate(price[f])));
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  async function save(clear: boolean) {
    const next = { ...price };
    for (const [i, field] of fields.entries()) {
      const n = clear ? null : parseRate(values[i]);
      if (n != null && !Number.isFinite(n)) {
        setMessage(t("请输入非负价格"));
        return;
      }
      next[field] = n;
    }
    setBusy(true);
    setMessage("");
    try {
      await request(managementKey, "prices", "POST", next);
      setValues(fields.map(f => formatRate(next[f])));
      setMessage(t("价格已保存"));
      onSaved();
    } catch (error) {
      setMessage(error instanceof Error ? error.message : t("保存价格失败"));
    } finally {
      setBusy(false);
    }
  }
  return <tr>
    <td><strong>{price.model}</strong><small>{price.provider}</small></td>
    {fields.map((field, i) => <td key={field}>
      <input inputMode="decimal" disabled={busy} value={values[i]}
        aria-label={`${price.provider} / ${price.model} · ${rateLabels[field]}`}
        onChange={e => {
          const text = e.target.value;
          setValues(old => old.map((v, j) => i === j ? text : v));
          setMessage("");
        }} />
    </td>)}
    <td><div className="price-actions">
      <button disabled={busy} onClick={() => void save(false)}>{t("保存价格")}</button>
      <button disabled={busy} onClick={() => void save(true)}>{t("清除价格")}</button>
    </div><small role="status">{message}</small></td>
  </tr>;
}

export function PriceEditor({ managementKey, onSaved }: EditorProps) {
  const [open, setOpen] = useState(false);
  const [retry, setRetry] = useState(0);
  const [rows, setRows] = useState<ModelPrice[] | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    if (!open) return;
    const controller = new AbortController();
    setRows(null);
    setError("");
    request<ModelPrice[]>(managementKey, "prices", "GET", undefined, controller.signal)
      .then(data => { if (!controller.signal.aborted) setRows(data); })
      .catch(e => { if (!controller.signal.aborted) setError(e instanceof Error ? e.message : t("读取失败")); });
    return () => controller.abort();
  }, [managementKey, open, retry]);
  return <details className="panel price-editor" onToggle={e => setOpen(e.currentTarget.open)}>
    <summary>{t("模型价格")}</summary>
    <p>{t("每百万 Token 的美元价格。留空表示未知，0 表示免费。")}</p>
    {error ? <p role="alert">{error} <button onClick={() => setRetry(n => n + 1)}>{t("重试")}</button></p>
      : rows == null ? <p>{t("正在读取…")}</p>
      : !rows.length ? <p>{t("尚无模型用量")}</p>
      : <div className="price-scroll"><table><thead><tr>
        <th>{t("提供商 / 模型")}</th>
        {fields.map(f => <th key={f}>{rateLabels[f]}</th>)}<th aria-label={t("统计操作")} />
      </tr></thead><tbody>
        {rows.map(price => <PriceRow key={JSON.stringify([price.provider, price.model])}
          price={price} managementKey={managementKey} onSaved={onSaved} />)}
      </tbody></table></div>}
  </details>;
}
