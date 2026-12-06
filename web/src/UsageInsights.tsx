import { useEffect, useState } from "react";
import { number, request } from "./api";
import { formatTokens, type TokenUnit } from "./format";

export const failureLabels = {
  "429": "HTTP 429",
  "5xx": "HTTP 5xx",
  other_4xx: "其他 4xx",
  other_http: "其他 HTTP 状态",
  unknown: "未报告状态",
} as const;

export type FailureBucket = keyof typeof failureLabels;
const failureBuckets: FailureBucket[] = [
  "429",
  "5xx",
  "other_4xx",
  "other_http",
  "unknown",
];

type Percentile = { samples: number; p95_ms: number | null };
type Quality = {
  latency: Percentile;
  ttft: Percentile;
  failures: { bucket: FailureBucket; calls: number }[];
};
export type ModelUsage = {
  provider: string;
  model: string;
  calls: number;
  total: number;
};

export function formatLatency(ms: number) {
  if (ms >= 1000) return (ms / 1000).toFixed(2) + " s";
  return ms > 0 && ms < 1 ? "<1 ms" : number(ms) + " ms";
}

function useSection<T>(key: string, path: string, refresh: number) {
  const [result, setResult] = useState<
    { key: string; path: string; data?: T; error?: string } | undefined
  >();
  const [retry, setRetry] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    request<T>(key, path, "GET", undefined, controller.signal).then(
      (data) => {
        if (!controller.signal.aborted) setResult({ key, path, data });
      },
      (error: unknown) => {
        if (!controller.signal.aborted) {
          setResult({
            key,
            path,
            error: error instanceof Error ? error.message : "读取失败",
          });
        }
      },
    );
    return () => controller.abort();
  }, [key, path, refresh, retry]);

  return {
    result: result?.key === key && result.path === path ? result : undefined,
    retry: () => {
      setResult(undefined);
      setRetry((value) => value + 1);
    },
  };
}

function SectionMessage({
  error,
  retry,
}: {
  error?: string;
  retry: () => void;
}) {
  return (
    <p className="section-message" role={error ? "alert" : "status"}>
      {error || "正在读取…"}
      {error && (
        <button type="button" onClick={retry}>
          重试
        </button>
      )}
    </p>
  );
}

function QualityDetail({
  managementKey,
  search,
  refresh,
  onFailure,
}: {
  managementKey: string;
  search: string;
  refresh: number;
  onFailure: (bucket: FailureBucket) => void;
}) {
  const { result, retry } = useSection<Quality>(
    managementKey,
    "report?" + search + "&section=quality",
    refresh,
  );
  const quality = result?.data;
  if (!quality) return <SectionMessage error={result?.error} retry={retry} />;

  const failed = new Map(
    quality.failures.map((entry) => [entry.bucket, entry.calls]),
  );
  const totalFailures = quality.failures.reduce(
    (total, group) => total + group.calls,
    0,
  );
  return (
    <div className="quality-content">
      <div>
        <h3>响应速度</h3>
        <dl className="quality-percentiles">
          {(
            [
              ["总耗时 P95", quality.latency],
              ["流式首字延迟 P95", quality.ttft],
            ] as const
          ).map(([label, entry]) => (
            <div key={label}>
              <dt>{label}</dt>
              <dd>
                {entry.p95_ms === null ? "—" : formatLatency(entry.p95_ms)}
              </dd>
              <small>{number(entry.samples)} 个样本</small>
            </div>
          ))}
        </dl>
        <p className="muted quality-note">
          按已上报耗时的用量记录统计；P95 表示约 95% 的样本在该时间内完成，或收到首字。
        </p>
      </div>
      <div>
        <h3>
          失败分布 <span>{number(totalFailures)} 条</span>
        </h3>
        {totalFailures ? (
          <div className="failure-distribution">
            {failureBuckets.map((bucket) => {
              const count = failed.get(bucket) ?? 0;
              return (
                <button
                  key={bucket}
                  type="button"
                  disabled={!count}
                  title={count ? "查看该类失败明细" : undefined}
                  onClick={() => onFailure(bucket)}
                >
                  <span>{failureLabels[bucket]}</span>
                  <span className="insight-meter" aria-hidden="true">
                    <i style={{ width: `${(count / totalFailures) * 100}%` }} />
                  </span>
                  <strong>{number(count)}</strong>
                </button>
              );
            })}
          </div>
        ) : (
          <p className="section-message">当前范围没有失败记录。</p>
        )}
      </div>
    </div>
  );
}

export function UsageQuality(props: {
  managementKey: string;
  search: string;
  refresh: number;
  validDates: boolean;
  onFailure: (bucket: FailureBucket) => void;
}) {
  const [open, setOpen] = useState(false);
  return (
    <details
      className="panel quality-panel"
      onToggle={(event) => setOpen(event.currentTarget.open)}
    >
      <summary>
        <h2>质量诊断</h2>
        <span>P95 耗时 · 失败分布</span>
      </summary>
      {open &&
        (props.validDates ? (
          <QualityDetail {...props} />
        ) : (
          <p className="section-message">请选择有效的日期范围。</p>
        ))}
    </details>
  );
}

export function ClientModels({
  managementKey,
  search,
  refresh,
  total,
  unit,
  onSelect,
}: {
  managementKey: string;
  search: string;
  refresh: number;
  total: number;
  unit: TokenUnit;
  onSelect: (model: ModelUsage) => void;
}) {
  const { result, retry } = useSection<ModelUsage[]>(
    managementKey,
    "report?" + search + "&section=client_models",
    refresh,
  );
  const models = result?.data;
  return (
    <section className="client-models" aria-label="此 Key 的模型用量">
      <h3>
        模型用量 <span>按 Token 排序 · 最多 5 项</span>
      </h3>
      {models ? (
        models.length ? (
          <div className="client-model-list">
            {models.map((model) => (
              <button
                key={JSON.stringify([model.provider, model.model])}
                type="button"
                onClick={() => onSelect(model)}
                title={`查看 ${model.model} 用量明细`}
              >
                <span className="client-model-name">
                  <strong>{model.model}</strong>
                  <small>{model.provider}</small>
                </span>
                <span className="insight-meter" aria-hidden="true">
                  <i
                    style={{
                      width: `${total ? Math.min((model.total / total) * 100, 100) : 0}%`,
                    }}
                  />
                </span>
                <span className="client-model-number">
                  <strong title={number(model.total) + " Token"}>
                    {formatTokens(model.total, unit)}
                  </strong>
                  <small>{number(model.calls)} 条</small>
                </span>
              </button>
            ))}
          </div>
        ) : (
          <p className="section-message">当前筛选下没有用量记录。</p>
        )
      ) : (
        <SectionMessage error={result?.error} retry={retry} />
      )}
    </section>
  );
}
