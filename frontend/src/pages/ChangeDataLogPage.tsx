import { api, ChangeLog } from "../api";
import AuditLog from "../components/AuditLog";
import type { Column } from "../components/DataTable";
import { fmtDate } from "../components/dates";

const clipped = (text: string) => (
  <span className="dt-clip" title={text}>
    {text}
  </span>
);

const before = (r: ChangeLog) => r.oldValue || "-";
const after = (r: ChangeLog) => r.newValue || "-";

const columns: Column<ChangeLog>[] = [
  { key: "id", header: "ID", value: (r) => String(r.id), sortable: false, hidden: true },
  { key: "changedAt", header: "Waktu", value: (r) => `${fmtDate(r.changedAt)} ${r.changedAt.slice(11)}` },
  { key: "userId", header: "User ID", value: (r) => r.userId, render: (r) => clipped(r.userId), sortable: false },
  { key: "email", header: "Email", value: (r) => r.email || "(akun sudah dihapus)" },
  { key: "action", header: "Aksi", value: (r) => r.action },
  { key: "table", header: "Tabel", value: (r) => r.table },
  { key: "rowKey", header: "ID Data", value: (r) => r.rowKey || "-", render: (r) => clipped(r.rowKey || "-"), sortable: false },
  { key: "column", header: "Kolom", value: (r) => r.column || "(semua kolom)" },
  { key: "oldValue", header: "Sebelum", value: before, render: (r) => clipped(before(r)), sortable: false },
  { key: "newValue", header: "Sesudah", value: after, render: (r) => clipped(after(r)), sortable: false },
];

/** Audit Trail > Change Data Log: who changed which column, with the value before and after. */
export default function ChangeDataLogPage() {
  return <AuditLog title="Change Data Log" columns={columns} timeKey="changedAt" load={api.changeLogs} />;
}
