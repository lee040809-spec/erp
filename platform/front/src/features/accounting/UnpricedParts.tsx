import { useCallback, useState } from "react";
import { flowRequest } from "../../services/productionFlow";
import { useAsyncResource } from "../../hooks/useAsyncResource";
import PartPricingPanel from "./PartPricingPanel";

type Page = {
  items: {
    id: number;
    order_number: string;
    customer: string;
    part_name: string;
    part_number: string;
    quantity: number;
  }[];
  has_more: boolean;
  can_price: boolean;
};

export default function UnpricedParts({
  month,
  count,
  busy,
  onBusy,
  onSaved,
}: {
  month: string;
  count: number;
  busy: boolean;
  onBusy: (busy: boolean) => void;
  onSaved: () => Promise<void>;
}) {
  const [show, setShow] = useState(false);
  const [page, setPage] = useState(1);
  const [editing, setEditing] = useState<number>();
  const request = useCallback(
    () =>
      flowRequest<Page>(`/finance/unpriced-items?month=${month}&page=${page}`),
    [month, page],
  );
  const { data, error, loading, reload } = useAsyncResource(
    request,
    {
      items: [],
      has_more: false,
      can_price: false,
    } as Page,
    show,
  );
  return (
    <div className="mt-3 text-sm">
      <button
        type="button"
        className="erp-btn text-amber-800"
        disabled={busy}
        onClick={() => setShow(!show)}
      >
        {month} 订单金额仅含已定价部分，另有 {count} 项未定价 ·{" "}
        {show ? "收起" : "查看清单"}
      </button>
      {show &&
        (loading ? (
          <p>读取中…</p>
        ) : error ? (
          <p role="alert">
            {error} <button onClick={reload}>重试</button>
          </p>
        ) : (
          <div className="divide-y">
            {data.items.map((i) => (
              <div className="py-2" key={i.id}>
                <div className="flex flex-wrap gap-3 items-center">
                  <strong>
                    {i.part_name} {i.part_number}
                  </strong>
                  <span>{i.quantity} 件</span>
                  <span>
                    {i.order_number} · {i.customer}
                  </span>
                  {data.can_price && (
                    <button
                      type="button"
                      className="erp-btn ml-auto"
                      disabled={busy}
                      onClick={() =>
                        setEditing(editing === i.id ? undefined : i.id)
                      }
                    >
                      {editing === i.id ? "取消" : "补单价"}
                    </button>
                  )}
                </div>
                {editing === i.id && (
                  <PartPricingPanel
                    itemId={i.id}
                    canPrice={data.can_price}
                    onBusyChange={onBusy}
                    onChanged={async () => {
                      setEditing(undefined);
                      await onSaved();
                    }}
                  />
                )}
              </div>
            ))}
            {!data.items.length && <p>本页没有未定价零件，请刷新报表核对。</p>}
            {(data.has_more || page > 1) && (
              <div className="flex gap-2 items-center pt-2">
                <button
                  className="erp-btn"
                  disabled={busy || page === 1}
                  onClick={() => setPage(page - 1)}
                >
                  上一页
                </button>
                第 {page} 页
                <button
                  className="erp-btn"
                  disabled={busy || !data.has_more}
                  onClick={() => setPage(page + 1)}
                >
                  下一页
                </button>
              </div>
            )}
          </div>
        ))}
    </div>
  );
}
