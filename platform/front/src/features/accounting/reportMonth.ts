import { scopedKey } from "../../utils/scopedStorage";

export function reportMonth() {
  try {
    const key = scopedKey("report-month");
    const value = key && sessionStorage.getItem(key);
    if (value && /^\d{4}-(0[1-9]|1[0-2])$/.test(value)) return value;
  } catch {
    /* Browser storage may be unavailable. */
  }
  return "";
}

export function rememberMonth(value: string) {
  try {
    const key = scopedKey("report-month");
    if (key && value) sessionStorage.setItem(key, value);
  } catch {
    /* Reports can still be used without persistence. */
  }
}

export function monthRange(month: string) {
  const [y, m] = month.split("-").map(Number);
  return {
    start: month + "-01",
    end: new Date(Date.UTC(y, m, 0)).toISOString().slice(0, 10),
  };
}
