import assert from "node:assert/strict";
import {
  buildOrderSubmission,
  markModeOnly,
  submissionID,
  trackEdits,
  withDelivery,
} from "../src/features/orders/orderSubmission";
import {
  monthRange,
  rememberMonth,
  reportMonth,
} from "../src/features/accounting/reportMonth";
import type { OrderItem, OrderProcess, Order } from "../src/types";

const cut: OrderProcess = {
  name: "下料",
  is_outsourced: false,
  outsourcing_fee: 0,
  status: "pending",
  cutting_spec: "Φ20×80",
};
const shipment: OrderProcess = {
  ...cut,
  id: 33,
  name: "送货",
  cutting_spec: null,
};
const part: OrderItem = {
  id: 7,
  part_name: "A",
  quantity: 10,
  status: "pending",
  unit_price: 1.2,
  total_price: 12,
  processes: [shipment, cut],
};
import {
  isWhole,
  lockReason,
  matchPart,
  progress,
  setWhole,
} from "../src/features/orders/partProgress";
const unsavedWhole = setWhole(part, true);
const reverted = setWhole({ ...unsavedWhole, quantity: 17 }, false);
assert.deepEqual(reverted.processes, part.processes);
assert.equal(reverted.quantity, 17);
const savedWhole = JSON.parse(JSON.stringify(unsavedWhole));
assert.deepEqual(setWhole(savedWhole, false).processes, [shipment]);
const other = { ...part, id: 8 };
const before: Partial<Order> = {
  id: 2,
  edit_token: "old",
  items: [part, other],
  unchanged_item_ids: [7, 8],
};
const header = buildOrderSubmission({ ...before, notes: "新备注" });
assert.deepEqual(header.items, []);
assert.deepEqual(header.unchanged_item_ids, [7, 8]);
const changed = trackEdits(before, {
  ...before,
  items: [{ ...part, quantity: 12 }, other],
});
const payload = buildOrderSubmission(changed);
assert.deepEqual(payload.unchanged_item_ids, [8]);
assert.equal(payload.items.length, 1);
assert.equal(payload.items[0].processes[0].cutting_spec, "Φ20×80");
assert.equal(payload.items[0].processes[1].id, 33);
const removed = buildOrderSubmission(
  trackEdits(changed, { ...changed, items: [other], removed_item_ids: [7] }),
);
assert.deepEqual(removed.removed_item_ids, [7]);
assert.deepEqual(removed.unchanged_item_ids, [8]);
assert.equal(removed.edit_token, "old");
assert.throws(
  () => buildOrderSubmission({ ...before, edit_token: undefined }),
  /版本/,
);
assert.deepEqual(
  withDelivery([cut]).map((s) => s.name),
  ["下料", "送货"],
);
assert.throws(() => withDelivery([shipment, shipment]), /重复/);
const draft = {
  request_id: submissionID(),
  items: [{ ...part, id: undefined, processes: [] }],
};
assert.notEqual(draft.request_id, submissionID());
assert.equal(buildOrderSubmission(draft).order_number, "");
assert.equal(
  JSON.stringify(buildOrderSubmission(draft)),
  JSON.stringify(buildOrderSubmission(JSON.parse(JSON.stringify(draft)))),
);
assert.equal(buildOrderSubmission(draft).items[0].processes.length, 1);
assert.deepEqual(monthRange("2024-02"), {
  start: "2024-02-01",
  end: "2024-02-29",
});
const values = new Map<string, string>();
let user = { id: 1, corp_id: 0 };
Object.assign(globalThis, {
  localStorage: { getItem: () => JSON.stringify(user) },
  sessionStorage: {
    getItem: (k: string) => values.get(k),
    setItem: (k: string, v: string) => values.set(k, v),
  },
});
rememberMonth("2026-11");
assert.equal(reportMonth(), "2026-11");
user.corp_id = 1;
assert.equal(reportMonth(), "");
user = { id: 2, corp_id: 0 };
assert.equal(reportMonth(), "");
console.log(
  "PASS: revision, explicit deletes, partial edits, cutting dimensions, delivery, retry ID, company/user month isolation.",
);

const hundred = Array.from({ length: 124 }, (_, n) => ({
  ...part,
  id: n + 1,
  part_name: "模拟 " + (n + 1),
  part_number: "XM-" + n,
}));
const large = {
  id: 1,
  edit_token: "original",
  items: hundred,
  unchanged_item_ids: hundred.map((i) => i.id),
};
const picked = hundred.map((p, n) => {
  if (n % 3 === 1) return p;
  const next = setWhole(p, true);
  markModeOnly(next);
  return next;
});
const batch = trackEdits(large, { ...large, items: picked });
const result = buildOrderSubmission(batch);
assert.equal(result.whole_part_ids.length, 83);
assert.equal(result.unchanged_item_ids?.length, 41);
assert.equal(result.items.length, 0);
const mixed = trackEdits(batch, {
  ...batch,
  items: picked.map((p, n) => (n === 0 ? { ...p, quantity: 42 } : p)),
});
const result2 = buildOrderSubmission(mixed);
assert.equal(result2.whole_part_ids.length, 82);
assert.equal(result2.items[0].quantity, 42);
assert.equal(result2.items[0].processes[1].id, shipment.id);
assert.ok(isWhole(result2.items[0].processes));
assert.equal(
  buildOrderSubmission(JSON.parse(JSON.stringify(batch))).items.length,
  83,
);
assert.equal(progress(picked[0]).label, "待下单");
assert.ok(matchPart(picked[40], "XM-40"));
assert.equal(isWhole([{ ...cut, is_outsourced: true }]), false);
for (const lock of [
  { qualified_quantity: 2 },
  { delivered_quantity: 1 },
  { flow_tracking: true },
  { processes: [{ ...cut, outsourcing_fee: 23 }] },
]) {
  const old = { ...part, ...lock };
  assert.ok(lockReason(old));
  assert.equal(setWhole(old, true), old);
}
const ext = {
  supplier: "测试厂",
  stage: "pending",
  qty: 0,
  waiting: 10,
  accepted: 0,
  expected: "2026-12-20",
};
const outside = (changes: Partial<typeof ext>, q = 0) =>
  progress({
    ...picked[0],
    outside: [{ ...ext, ...changes }],
    qualified_quantity: q,
  });
assert.equal(outside({}).label, "待发出");
assert.equal(
  outside({ stage: "dispatched", qty: 10, waiting: 0 }).label,
  "待回厂",
);
assert.equal(outside({ stage: "returned", waiting: 2 }).label, "不合格待处理");
assert.equal(
  outside({ stage: "returned", accepted: 10, waiting: 0 }).step,
  "completion",
);
assert.equal(
  outside({ stage: "returned", accepted: 10, waiting: 0 }, 10).step,
  "delivery",
);
console.log(
  "PASS: 124 parts, 83 whole-part orders, mixed edits, history locks and supplier progress.",
);
