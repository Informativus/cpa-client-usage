import { useState } from "react";
import { locale, t } from "./i18n";

export function divisorText(value: number) {
  return locale === "ru" ? String(value).replace(".", ",") : String(value);
}

export function DivisorEditor({ value, busy, onSave }: {
  value: number | undefined;
  busy: boolean;
  onSave: (value: number | null) => void;
}) {
  const [text, setText] = useState(value == null ? "" : divisorText(value));
  const [invalid, setInvalid] = useState(false);
  return <form className="divisor-editor" onSubmit={event => {
    event.preventDefault();
    const normalized = text.trim().replace(",", ".");
    const parsed = Number(normalized);
    if (!/^(?:\d+(?:\.\d*)?|\.\d+)$/.test(normalized) || !(parsed > 0 && parsed <= 1000)) {
      setInvalid(true);
      return;
    }
    if (parsed <= 1) setText("");
    onSave(parsed <= 1 ? null : parsed);
  }}>
    <label>{t("用量除数")} <input inputMode="decimal" value={text} placeholder="1"
      disabled={busy} aria-invalid={invalid} onChange={event => {
        setText(event.target.value);
        setInvalid(false);
      }} /></label>
    <button disabled={busy} type="submit">{t("保存")}</button>
    <button disabled={busy || value == null} type="button" onClick={() => {
      setInvalid(false);
      onSave(null);
    }}>{t("重置")}</button>
    <span className="muted">{t("此密钥的 Token 和费用除以该系数")}</span>
    {invalid && <span role="alert">{t("请输入大于 0 且不超过 1000 的数值")}</span>}
  </form>;
}
