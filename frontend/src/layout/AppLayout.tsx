import { useCallback, useEffect, useRef, useState } from "react";
import { Outlet, useLocation, useOutletContext } from "react-router-dom";
import { ChevronLeft, ChevronRight, LogOut, Menu } from "lucide-react";
import { api, ApiError, MenuItem, MeResponse, MyTheme } from "../api";
import { useAuth } from "../auth/AuthContext";
import { applyTheme } from "../theme";
import { findPageTrail } from "./menuUtils";
import Sidebar from "./Sidebar";

export interface LayoutContext {
  me: MeResponse | null;
  /** null while loading */
  menus: MenuItem[] | null;
  /** Reloads the sidebar in the background, e.g. after a role's menus change. */
  refreshMenus: () => Promise<void>;
  /** Reloads the look of the user's default clinic, e.g. after Setting > Tampilan. */
  refreshTheme: () => Promise<void>;
}

const COLLAPSED_KEY = "sidebarCollapsed";

function readCollapsed(): boolean {
  try {
    return localStorage.getItem(COLLAPSED_KEY) === "1";
  } catch {
    return false;
  }
}

export function useLayout(): LayoutContext {
  return useOutletContext<LayoutContext>();
}

/** Shell for every page after login: sidebar menu from the API, top bar, page content. */
export default function AppLayout() {
  const { token, logout } = useAuth();
  const { pathname } = useLocation();
  const [me, setMe] = useState<MeResponse | null>(null);
  const [menus, setMenus] = useState<MenuItem[] | null>(null);
  const [role, setRole] = useState<string | null>(null);
  const [error, setError] = useState("");
  const [attempt, setAttempt] = useState(0);
  const [navOpen, setNavOpen] = useState(false);
  // Desktop only: hide the sidebar to give the page the full width. Remembered per browser.
  const [collapsed, setCollapsed] = useState(readCollapsed);
  const collapseBtn = useRef<HTMLButtonElement>(null);
  const expandBtn = useRef<HTMLButtonElement>(null);
  const toggledByUser = useRef(false);

  const toggleCollapsed = (value: boolean) => {
    toggledByUser.current = true;
    setCollapsed(value);
    try {
      localStorage.setItem(COLLAPSED_KEY, value ? "1" : "0");
    } catch {
      // Storage unavailable (private mode): the choice just is not remembered.
    }
  };

  // The clicked button disappears, so move focus to the one that replaces it.
  useEffect(() => {
    if (!toggledByUser.current) return;
    (collapsed ? expandBtn : collapseBtn).current?.focus();
  }, [collapsed]);

  useEffect(() => {
    if (!token) return;
    let cancelled = false;
    setError("");
    setMenus(null);
    Promise.all([api.me(token), api.menus(token)])
      .then(([meRes, menuRes]) => {
        if (cancelled) return;
        setMe(meRes);
        setMenus(menuRes.menus);
        setRole(menuRes.role);
      })
      .catch((err) => {
        if (cancelled) return;
        if (err instanceof ApiError && err.status === 401) logout("Your session has expired. Please log in again.");
        else setError(err instanceof Error ? err.message : "Failed to load the menu");
      });
    return () => {
      cancelled = true;
    };
    // Load once per mount (and on retry); sliding token refreshes should not refetch.
  }, [attempt]); // eslint-disable-line react-hooks/exhaustive-deps

  // The user's default clinic gives the app its look and the sidebar title
  // "RME <clinic>". Users with several branches switch it in the top bar.
  const [myTheme, setMyTheme] = useState<MyTheme | null>(null);
  const [switching, setSwitching] = useState(false);
  const showTheme = useCallback((res: MyTheme) => {
    setMyTheme(res);
    applyTheme(res.theme);
  }, []);
  const refreshTheme = useCallback(async () => {
    if (!token) return;
    try {
      showTheme(await api.myTheme(token));
    } catch {
      // Not critical: the current look stays.
    }
  }, [token, showTheme]);
  useEffect(() => {
    void refreshTheme();
  }, [attempt]); // eslint-disable-line react-hooks/exhaustive-deps
  // Back to the default look after logging out.
  useEffect(() => () => applyTheme(null), []);

  const switchBranch = async (kode: string) => {
    if (!token) return;
    setSwitching(true);
    try {
      showTheme(await api.setDefaultBranch(token, kode));
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) logout("Your session has expired. Please log in again.");
    } finally {
      setSwitching(false);
    }
  };

  const defaultBranch = myTheme?.branches.find((b) => b.kode === myTheme.defaultBranch);
  const brandBranch = myTheme?.theme?.displayName || defaultBranch?.nama || defaultBranch?.kode || "";
  const logo = myTheme?.theme?.logo ?? "";
  const brand = brandBranch ? `RME ${brandBranch}` : "RME";

  const refreshMenus = useCallback(async () => {
    if (!token) return;
    try {
      const res = await api.menus(token);
      setMenus(res.menus);
      setRole(res.role);
    } catch {
      // Keep the current sidebar; the next page load retries.
    }
  }, [token]);

  // Close the mobile drawer after navigating.
  useEffect(() => setNavOpen(false), [pathname]);

  useEffect(() => {
    if (!navOpen) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setNavOpen(false);
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [navOpen]);

  const trail = menus ? findPageTrail(menus, pathname) : { items: [] };

  // Audit Trail > Riwayat Open Page: record each page once when it opens, not
  // again when the menu or the token is refreshed.
  const recorded = useRef("");
  const canOpen = trail.items.length > 0;
  useEffect(() => {
    if (!token || !canOpen || recorded.current === pathname) return;
    recorded.current = pathname;
    // A failing log must not disturb the user.
    api.recordPageView(token, pathname).catch(() => {});
  }, [token, canOpen, pathname]);

  return (
    <div className={["app", navOpen && "nav-open", collapsed && "sidebar-collapsed"].filter(Boolean).join(" ")}>
      <aside className="sidebar" id="sidebar">
        <div className="sidebar-brand">
          <span className="sidebar-brand-name" title={brand}>
            {logo && <img className="sidebar-brand-logo" src={logo} alt="" />}
            <span className="sidebar-brand-text">
              RME
              {brandBranch && <small className="sidebar-brand-branch">{brandBranch}</small>}
            </span>
          </span>
          <button
            ref={collapseBtn}
            type="button"
            className="icon-btn sidebar-collapse"
            aria-label="Hide menu"
            title="Hide menu"
            aria-controls="sidebar"
            aria-expanded={true}
            onClick={() => toggleCollapsed(true)}
          >
            <ChevronLeft aria-hidden="true" />
          </button>
        </div>
        <Sidebar menus={menus} error={error} onRetry={() => setAttempt((n) => n + 1)} />
        <p className="sidebar-version" title="Waktu build aplikasi. Kalau berbeda dari versi terbaru, tekan Ctrl+F5.">
          Versi {__BUILD_TIME__}
        </p>
      </aside>
      <div className="backdrop" onClick={() => setNavOpen(false)} aria-hidden="true" />

      <div className="main">
        <header className="topbar">
          {collapsed && (
            <button
              ref={expandBtn}
              type="button"
              className="icon-btn sidebar-expand"
              aria-label="Show menu"
              title="Show menu"
              aria-controls="sidebar"
              aria-expanded={false}
              onClick={() => toggleCollapsed(false)}
            >
              <ChevronRight aria-hidden="true" />
            </button>
          )}
          <button
            type="button"
            className="icon-btn nav-toggle"
            aria-label="Open menu"
            aria-controls="sidebar"
            aria-expanded={navOpen}
            onClick={() => setNavOpen((o) => !o)}
          >
            <Menu aria-hidden="true" />
          </button>
          <nav aria-label="Breadcrumb" className="breadcrumb">
            <ol>
              {trail.items.map((item) => (
                <li key={item.id}>{item.title}</li>
              ))}
              {trail.sub && <li>{trail.sub}</li>}
            </ol>
          </nav>
          {myTheme && myTheme.branches.length > 1 && (
            <label className="topbar-branch" title="Klinik default: tampilan aplikasi mengikuti klinik ini">
              <span>Klinik</span>
              <select value={myTheme.defaultBranch ?? ""} disabled={switching} onChange={(e) => void switchBranch(e.target.value)}>
                {myTheme.branches.map((b) => (
                  <option key={b.kode} value={b.kode}>
                    {b.nama || b.kode}
                  </option>
                ))}
              </select>
            </label>
          )}
          {me && (
            <span className="topbar-user">
              {me.email}
              <span className="role-badge">{role ?? "No role"}</span>
            </span>
          )}
          <button type="button" className="icon-btn" onClick={() => logout()}>
            <LogOut aria-hidden="true" />
            <span>Log out</span>
          </button>
        </header>

        <main className="content">
          <Outlet context={{ me, menus, refreshMenus, refreshTheme } satisfies LayoutContext} />
        </main>
      </div>
    </div>
  );
}
