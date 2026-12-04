import { api, LoginLog } from "../api";
import AuditLog from "../components/AuditLog";
import type { Column } from "../components/DataTable";
import { fmtDate } from "../components/dates";

const columns: Column<LoginLog>[] = [
  { key: "id", header: "ID", value: (r) => String(r.id), sortable: false },
  { key: "loginAt", header: "Waktu Login", value: (r) => `${fmtDate(r.loginAt)} ${r.loginAt.slice(11)}` },
  { key: "userId", header: "User ID", value: (r) => r.userId, sortable: false },
  { key: "email", header: "Email", value: (r) => r.email || "(akun sudah dihapus)" },
  { key: "ipAddress", header: "IP Address", value: (r) => r.ipAddress || "-" },
  { key: "browser", header: "Browser", value: (r) => r.browser || "-" },
  {
    key: "userAgent",
    header: "User Agent",
    value: (r) => r.userAgent || "-",
    render: (r) => (
      <span className="dt-clip" title={r.userAgent || undefined}>
        {r.userAgent || "-"}
      </span>
    ),
    sortable: false,
  },
];

/** Audit Trail > Riwayat Login: the successful logins in the period, newest first. */
export default function RiwayatLoginPage() {
  return <AuditLog title="Riwayat Login" columns={columns} timeKey="loginAt" load={api.loginLogs} />;
}
