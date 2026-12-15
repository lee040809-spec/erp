import assert from "node:assert/strict";
import {
  buildOrderSubmission,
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
