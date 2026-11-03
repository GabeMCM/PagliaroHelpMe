"use client";

import { useEffect, useState } from "react";
import { BarChart3, Headset, LogOut, Menu, Settings, Users, X } from "lucide-react";
import { Brand } from "@/components/brand";
import { Spinner } from "@/components/ui";
import { ApiError, api } from "@/lib/api";
import { User } from "@/lib/types";
import { LoginPanel } from "./login-panel";
import { SecuritySetup } from "./security-setup";
import { CallsView } from "./calls-view";
import { DashboardView } from "./dashboard-view";
import { UsersView } from "./users-view";
import { ProfileView } from "./profile-view";

type View = "calls" | "dashboard" | "users" | "profile";

export function AdminApp() {
  const [user, setUser] = useState<User>();
  const [loading, setLoading] = useState(true);
  const [view, setView] = useState<View>("calls");
  const [menu, setMenu] = useState(false);

  useEffect(() => { api<{ user: User }>("/admin/me").then((result) => setUser(result.user)).catch((error) => { if (!(error instanceof ApiError) || error.status !== 401) console.error(error); }).finally(() => setLoading(false)); }, []);
  async function logout() { await api("/admin/logout", { method: "POST" }).catch(() => undefined); setUser(undefined); setView("calls"); }
  function navigate(next: View) { setView(next); setMenu(false); }

  if (loading) return <main className="app-loading"><Brand /><Spinner label="Carregando área interna" /></main>;
  if (!user) return <LoginPanel onLogin={setUser} />;
  if (user.must_change_password || (user.role !== "atendente" && !user.mfa_enabled)) return <SecuritySetup user={user} onDone={setUser} />;

  return <main className="admin-shell">
    <header className="admin-topbar"><button className="icon-button nav-toggle" onClick={() => setMenu(!menu)} aria-label={menu ? "Fechar menu" : "Abrir menu"}>{menu ? <X /> : <Menu />}</button><Brand compact /><div className="admin-identity"><span>{user.name}</span><small>{user.role}</small></div></header>
    <nav className={`admin-nav ${menu ? "admin-nav--open" : ""}`} aria-label="Navegação principal">
      <Brand compact />
      <div className="nav-items"><button className={view === "calls" ? "active" : ""} onClick={() => navigate("calls")}><Headset /> Chamados</button><button className={view === "dashboard" ? "active" : ""} onClick={() => navigate("dashboard")}><BarChart3 /> Indicadores</button>{user.role !== "atendente" && <button className={view === "users" ? "active" : ""} onClick={() => navigate("users")}><Users /> Usuários</button>}<button className={view === "profile" ? "active" : ""} onClick={() => navigate("profile")}><Settings /> Minha conta</button></div>
      <button className="nav-logout" onClick={logout}><LogOut /> Sair</button>
    </nav>
    <section className="admin-content">{view === "calls" && <CallsView user={user} />}{view === "dashboard" && <DashboardView />}{view === "users" && user.role !== "atendente" && <UsersView actor={user} />}{view === "profile" && <ProfileView user={user} onUser={setUser} onLogout={() => setUser(undefined)} />}</section>
    {menu && <button className="nav-scrim" aria-label="Fechar menu" onClick={() => setMenu(false)} />}
  </main>;
}
