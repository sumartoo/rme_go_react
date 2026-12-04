import { api, PageLog } from "../api";
import AuditLog from "../components/AuditLog";
import type { Column } from "../components/DataTable";
import { fmtDate } from "../components/dates";

const link = (r: PageLog) => window.location.origin + r.path;

const columns: Column<PageLog>[] = [
  { key: "id", header: "ID", value: (r) => String(r.id), sortable: false },
  { key: "openedAt", header: "Waktu Buka", value: (r) => `${fmtDate(r.openedAt)} ${r.openedAt.slice(11)}` },
  { key: "userId", header: "User ID", value: (r) => r.userId, sortable: false, hidden: true },
  { key: "email", header: "Email", value: (r) => r.email || "(akun sudah dihapus)" },
  { key: "menu", header: "Menu", value: (r) => r.menu },
  { key: "subMenu", header: "SubMenu", value: (r) => r.subMenu || "-" },
  {
    key: "path",
    header: "Link",
    value: link,
    render: (r) => (
      <a href={link(r)} target="_blank" rel="noreferrer">
        {link(r)}
      </a>
    ),
  },
];

/** Audit Trail > Riwayat Open Page: who opened which page, newest first. */
export default function RiwayatOpenPagePage() {
  return <AuditLog title="Riwayat Open Page" columns={columns} timeKey="openedAt" load={api.pageLogs} />;
}
