import { FormEvent, useEffect, useMemo, useRef, useState } from "react";
import { Lock, Pencil, Plus, UserMinus, X } from "lucide-react";
import { api, ApiError, FieldErrors, StaffMember, StaffRoleOption } from "../api";
import { useAuth } from "../auth/AuthContext";
import DataTable, { Column } from "../components/DataTable";

type BranchOpt = { kode: string; nama: string };

/** Staf: Owners and Admins manage the staff of their own branches. */
export default function StaffPage() {
  const { token, logout } = useAuth();
  const [staff, setStaff] = useState<StaffMember[] | null>(null);
  const [roles, setRoles] = useState<StaffRoleOption[]>([]);
  const [branches, setBranches] = useState<BranchOpt[]>([]);
  const [loadError, setLoadError] = useState("");
  const [editing, setEditing] = useState<StaffMember | "new" | null>(null);
  const [removing, setRemoving] = useState<StaffMember | null>(null);
  const [notice, setNotice] = useState("");

  const onUnauthorized = () => logout("Your session has expired. Please log in again.");

  useEffect(() => {
    if (!token) return;
    api
      .staff(token)
      .then((res) => {
        setStaff(res.staff);
        setRoles(res.roles);
        setBranches(res.branches);
      })
      .catch((err) => {
        if (err instanceof ApiError && err.status === 401) onUnauthorized();
        else setLoadError(err instanceof Error ? err.message : "Failed to load staff");
      });
  }, []); // eslint-disable-line react-hooks/exhaustive-deps

  const branchName = useMemo(() => new Map(branches.map((b) => [b.kode, b.nama])), [branches]);

  const onSaved = (m: StaffMember, isNew: boolean) => {
    setStaff((list) => (isNew ? [...(list ?? []), m] : (list ?? []).map((x) => (x.id === m.id ? m : x))));
    setNotice(`${m.email} ${isNew ? "added" : "updated"}.`);
    setEditing(null);
  };

  const onRemoved = (m: StaffMember) => {
    setStaff((list) => (list ?? []).filter((x) => x.id !== m.id));
    setNotice(`${m.email} removed from your branches.`);
    setRemoving(null);
  };

  const columns: Column<StaffMember>[] = [
    { key: "email", header: "Email", value: (m) => m.email },
    { key: "role", header: "Role", value: (m) => m.roleName ?? "No role" },
    {
      key: "branches",
      header: "Cabang",
      value: (m) => m.branches.join(", "),
      render: (m) => (
        <ul className="chips" aria-label={`Branches of ${m.email}`}>
          {m.branches.map((k) => (
            <li key={k} className="chip" title={`${branchName.get(k) ?? k}${k === m.defaultBranch ? " (klinik default)" : ""}`}>
              {k}
              {k === m.defaultBranch && m.branches.length > 1 && <span aria-label="klinik default"> ★</span>}
            </li>
          ))}
        </ul>
      ),
    },
    {
      key: "action",
      header: "Action",
      value: () => "",
      sortable: false,
      exportable: false,
      render: (m) =>
        m.editable ? (
          <div className="row-actions">
            <button type="button" className="row-action" aria-label={`Edit ${m.email}`} title="Edit" onClick={() => setEditing(m)}>
              <Pencil aria-hidden="true" />
            </button>
            <button
              type="button"
              className="row-action"
              aria-label={`Remove ${m.email} from your branches`}
              title="Remove from your branches"
              onClick={() => setRemoving(m)}
            >
              <UserMinus aria-hidden="true" />
            </button>
          </div>
        ) : (
          <span className="muted" title="You can only change staff ranked below you">
            <Lock aria-hidden="true" size={14} />
          </span>
        ),
    },
  ];

  if (loadError) {
    return (
      <section className="panel">
        <h1>Staf</h1>
        <p className="alert error" role="alert">
          {loadError}
        </p>
      </section>
    );
  }

  return (
    <section className="panel">
      <div className="page-head">
        <h1>Staf</h1>
        <button type="button" className="btn-add" onClick={() => setEditing("new")} disabled={!staff || branches.length === 0}>
          <Plus aria-hidden="true" /> Add
        </button>
      </div>
      <p className="muted">
        Staff of your branches. You can add staff, change their role and branches, reset their password, or remove them
        from your branches. Only roles below yours can be given, and only staff ranked below you can be changed.
      </p>
      {branches.length === 0 && staff && (
        <p className="alert error" role="alert">
          You are not mapped to any branch yet, so you cannot add staff.
        </p>
      )}
      {notice && (
        <p className="alert success" role="status">
          {notice}
        </p>
      )}
      {!staff ? (
        <p className="muted">Loading…</p>
      ) : (
        <DataTable title="Staf" columns={columns} rows={staff} rowKey={(m) => m.id} initialSort={{ key: "role", dir: "asc" }} />
      )}
      {editing && (
        <StaffForm
          member={editing === "new" ? null : editing}
          roles={roles}
          branches={branches}
          onClose={() => setEditing(null)}
          onSaved={onSaved}
          onUnauthorized={onUnauthorized}
        />
      )}
      {removing && (
        <RemoveDialog member={removing} onClose={() => setRemoving(null)} onRemoved={onRemoved} onUnauthorized={onUnauthorized} />
      )}
    </section>
  );
}

function useModal() {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const d = ref.current;
    d?.showModal();
    return () => d?.close();
  }, []);
  return ref;
}

function StaffForm({
  member,
  roles,
  branches,
  onClose,
  onSaved,
  onUnauthorized,
}: {
  member: StaffMember | null;
  roles: StaffRoleOption[];
  branches: BranchOpt[];
  onClose: () => void;
  onSaved: (m: StaffMember, isNew: boolean) => void;
  onUnauthorized: () => void;
}) {
  const { token } = useAuth();
  const dialogRef = useModal();
  const isNew = !member;
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [roleId, setRoleId] = useState<string>(member?.roleId != null ? String(member.roleId) : "");
  // A single branch is picked by default for a new member.
  const [selected, setSelected] = useState<Set<string>>(
    () => new Set(member ? member.branches : branches.length === 1 ? [branches[0].kode] : []),
  );
  // Their default clinic, whose look the app uses. "" = the first branch.
  const [defaultBranch, setDefaultBranch] = useState(member?.defaultBranch ?? "");
  const [errors, setErrors] = useState<FieldErrors>({});
  const [formError, setFormError] = useState("");
  const [busy, setBusy] = useState(false);
  const chosen = branches.filter((b) => selected.has(b.kode));

  // The member's current role may be one the caller cannot give (no level).
  const roleKnown = roleId === "" || roles.some((r) => String(r.id) === roleId);

  const toggle = (kode: string) => {
    setSelected((s) => {
      const next = new Set(s);
      if (next.has(kode)) next.delete(kode);
      else next.add(kode);
      return next;
    });
    setErrors(({ branches: _, ...rest }) => rest);
  };

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (!token) return;
    const local: FieldErrors = {};
    if (isNew && !email.trim()) local.email = "Email is required";
    if (isNew && !password) local.password = "Password is required";
    else if (password && password.length < 8) local.password = "Password must be at least 8 characters";
    else if (password.length > 72) local.password = "Password must be at most 72 characters";
    if (!roleId || !roleKnown) local.roleId = "Pick a role";
    if (selected.size === 0) local.branches = "Pick at least one branch";
    setErrors(local);
    setFormError("");
    if (Object.keys(local).length) return;

    const body = {
      password,
      roleId: Number(roleId),
      branches: [...selected].sort(),
      defaultBranch: selected.has(defaultBranch) ? defaultBranch : "",
    };
    setBusy(true);
    try {
      const saved = member
        ? await api.updateStaff(token, member.id, body)
        : await api.createStaff(token, { ...body, email: email.trim() });
      onSaved(saved, isNew);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) onUnauthorized();
      else if (err instanceof ApiError && Object.keys(err.fieldErrors).length) setErrors(err.fieldErrors);
      else setFormError(err instanceof Error ? err.message : "Failed to save");
    } finally {
      setBusy(false);
    }
  }

  return (
    <dialog ref={dialogRef} className="modal" aria-labelledby="staff-form-title" onClose={onClose}>
      <form onSubmit={submit} noValidate>
        <header className="modal-head">
          <h2 id="staff-form-title">{member ? `Edit ${member.email}` : "Add Staf"}</h2>
          <button type="button" className="row-action" aria-label="Close" onClick={onClose}>
            <X aria-hidden="true" />
          </button>
        </header>

        <div className="modal-body">
          {isNew && (
            <div className="field">
              <label htmlFor="staff-email">
                Email<span aria-hidden="true"> *</span>
              </label>
              <input
                id="staff-email"
                type="email"
                value={email}
                autoComplete="off"
                maxLength={254}
                aria-invalid={errors.email ? "true" : undefined}
                aria-describedby={errors.email ? "staff-email-error" : undefined}
                onChange={(e) => setEmail(e.target.value)}
              />
              {errors.email && (
                <span id="staff-email-error" className="field-error">
                  {errors.email}
                </span>
              )}
            </div>
          )}

          <div className="field">
            <label htmlFor="staff-password">
              {isNew ? "Password" : "Reset password"}
              {isNew && <span aria-hidden="true"> *</span>}
            </label>
            <input
              id="staff-password"
              type="password"
              value={password}
              autoComplete="new-password"
              maxLength={72}
              aria-invalid={errors.password ? "true" : undefined}
              aria-describedby="staff-password-hint"
              onChange={(e) => setPassword(e.target.value)}
            />
            <span id="staff-password-hint" className={errors.password ? "field-error" : "field-hint"}>
              {errors.password ?? (isNew ? "8–72 characters. Give it to the staff member; they log in with it." : "Leave blank to keep the current password.")}
            </span>
          </div>

          <div className="field">
            <label htmlFor="staff-role">
              Role<span aria-hidden="true"> *</span>
            </label>
            <select
              id="staff-role"
              className="select"
              value={roleKnown ? roleId : ""}
              aria-invalid={errors.roleId ? "true" : undefined}
              aria-describedby={errors.roleId ? "staff-role-error" : undefined}
              onChange={(e) => {
                setRoleId(e.target.value);
                setErrors(({ roleId: _, ...rest }) => rest);
              }}
            >
              <option value="">{roleKnown ? "Pick a role" : `Pick a new role (now: ${member?.roleName ?? "none"})`}</option>
              {roles.map((r) => (
                <option key={r.id} value={r.id}>
                  {r.name}
                </option>
              ))}
            </select>
            {errors.roleId && (
              <span id="staff-role-error" className="field-error">
                {errors.roleId}
              </span>
            )}
          </div>

          <fieldset className="picker-list" aria-describedby={errors.branches ? "staff-branches-error" : undefined}>
            <legend>
              Cabang<span aria-hidden="true"> *</span>
            </legend>
            {branches.map((b) => (
              <label key={b.kode} className="picker-item">
                <input type="checkbox" checked={selected.has(b.kode)} onChange={() => toggle(b.kode)} />
                <span className="picker-kode">{b.kode}</span>
                <span className="picker-nama">{b.nama}</span>
              </label>
            ))}
          </fieldset>
          {errors.branches && (
            <span id="staff-branches-error" className="field-error">
              {errors.branches}
            </span>
          )}

          {chosen.length > 1 && (
            <div className="field">
              <label htmlFor="staff-default">Klinik default</label>
              <select
                id="staff-default"
                className="select"
                value={selected.has(defaultBranch) ? defaultBranch : ""}
                aria-invalid={errors.defaultBranch ? "true" : undefined}
                aria-describedby="staff-default-hint"
                onChange={(e) => {
                  setDefaultBranch(e.target.value);
                  setErrors(({ defaultBranch: _, ...rest }) => rest);
                }}
              >
                <option value="">{isNew ? `${chosen[0].kode} (cabang pertama)` : "Tidak diubah"}</option>
                {chosen.map((b) => (
                  <option key={b.kode} value={b.kode}>
                    {b.kode} – {b.nama}
                  </option>
                ))}
              </select>
              <span id="staff-default-hint" className={errors.defaultBranch ? "field-error" : "field-hint"}>
                {errors.defaultBranch ?? "Tampilan aplikasi staf mengikuti klinik ini. Staf bisa menggantinya di bilah atas."}
              </span>
            </div>
          )}
        </div>

        {formError && (
          <p className="alert error modal-alert" role="alert">
            {formError}
          </p>
        )}

        <footer className="modal-foot">
          <button type="button" className="btn-small" onClick={onClose}>
            Cancel
          </button>
          <button type="submit" className="btn-small btn-primary" disabled={busy}>
            {busy ? "Saving…" : "Save"}
          </button>
        </footer>
      </form>
    </dialog>
  );
}

function RemoveDialog({
  member,
  onClose,
  onRemoved,
  onUnauthorized,
}: {
  member: StaffMember;
  onClose: () => void;
  onRemoved: (m: StaffMember) => void;
  onUnauthorized: () => void;
}) {
  const { token } = useAuth();
  const dialogRef = useModal();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function remove() {
    if (!token) return;
    setBusy(true);
    setError("");
    try {
      await api.removeStaff(token, member.id);
      onRemoved(member);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) onUnauthorized();
      else setError(err instanceof Error ? err.message : "Failed to remove");
    } finally {
      setBusy(false);
    }
  }

  return (
    <dialog ref={dialogRef} className="modal" aria-labelledby="staff-remove-title" onClose={onClose}>
      <header className="modal-head">
        <h2 id="staff-remove-title">Remove staff</h2>
        <button type="button" className="row-action" aria-label="Close" onClick={onClose}>
          <X aria-hidden="true" />
        </button>
      </header>
      <div className="modal-body">
        <p>
          Remove <strong>{member.email}</strong> from {member.branches.join(", ")}? They will no longer see the data of
          these branches. The account itself is kept.
        </p>
      </div>
      {error && (
        <p className="alert error modal-alert" role="alert">
          {error}
        </p>
      )}
      <footer className="modal-foot">
        <button type="button" className="btn-small" onClick={onClose}>
          Cancel
        </button>
        <button type="button" className="btn-small btn-danger" onClick={remove} disabled={busy}>
          {busy ? "Removing…" : "Remove"}
        </button>
      </footer>
    </dialog>
  );
}
