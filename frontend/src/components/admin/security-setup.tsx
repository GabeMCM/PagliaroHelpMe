"use client";

import { FormEvent, useState } from "react";
import { LockKeyhole, ShieldCheck } from "lucide-react";
import { Notice, Spinner } from "@/components/ui";
import { api } from "@/lib/api";
import { User } from "@/lib/types";

export function SecuritySetup({ user, onDone }: { user: User; onDone: (user: User) => void }) {
  const [setup, setSetup] = useState<{ secret: string; account: string; otpauth_url: string }>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const needsMFA = user.role !== "atendente" && !user.mfa_enabled;

  async function password(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setBusy(true); setError(""); const form = new FormData(event.currentTarget);
    try { const result = await api<{ user: User }>("/admin/me/password", { method: "POST", body: JSON.stringify({ current_password: form.get("current_password"), new_password: form.get("new_password") }) }); onDone(result.user); }
    catch (cause) { setError(cause instanceof Error ? cause.message : "Não foi possível alterar a senha."); }
    finally { setBusy(false); }
  }

  async function beginMFA() { setBusy(true); setError(""); try { setSetup(await api("/admin/mfa/setup", { method: "POST" })); } catch (cause) { setError(cause instanceof Error ? cause.message : "Erro ao iniciar autenticação."); } finally { setBusy(false); } }
  async function confirm(event: FormEvent<HTMLFormElement>) { event.preventDefault(); setBusy(true); setError(""); const form = new FormData(event.currentTarget); try { const result = await api<{ user: User }>("/admin/mfa/confirm", { method: "POST", body: JSON.stringify({ code: form.get("code") }) }); onDone(result.user); } catch (cause) { setError(cause instanceof Error ? cause.message : "Código inválido."); } finally { setBusy(false); } }

  return <main className="security-page"><section className="security-panel"><span className="security-icon">{user.must_change_password ? <LockKeyhole /> : <ShieldCheck />}</span><h1>Proteja seu acesso</h1>
    {error && <Notice>{error}</Notice>}
    {user.must_change_password ? <form className="stack-form" onSubmit={password}><p>Antes de continuar, crie uma senha exclusiva para esta conta.</p><label>Senha atual<input required name="current_password" type="password" autoComplete="current-password" /></label><label>Nova senha<input required name="new_password" type="password" autoComplete="new-password" minLength={12} /></label><button className="button button--primary" disabled={busy}>{busy ? <Spinner /> : "Alterar senha"}</button></form>
    : needsMFA ? <div className="stack-form"><p>Gerentes e desenvolvedores usam uma segunda etapa de segurança.</p>{!setup ? <button className="button button--primary" onClick={beginMFA} disabled={busy}>{busy ? <Spinner /> : "Configurar autenticador"}</button> : <form className="stack-form" onSubmit={confirm}><div className="secret-box"><span>Chave para cadastro manual</span><strong>{setup.secret}</strong><small>Conta: {setup.account}</small></div><label>Código de 6 dígitos<input required name="code" inputMode="numeric" autoComplete="one-time-code" maxLength={6} /></label><button className="button button--primary" disabled={busy}>Confirmar e continuar</button></form>}</div>
    : <button className="button button--primary" onClick={() => onDone(user)}>Continuar</button>}
  </section></main>;
}
