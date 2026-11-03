"use client";

import { FormEvent, useState } from "react";
import { KeyRound, LogIn } from "lucide-react";
import Link from "next/link";
import { Brand } from "@/components/brand";
import { Notice, Spinner } from "@/components/ui";
import { api } from "@/lib/api";
import { User } from "@/lib/types";

export function LoginPanel({ onLogin }: { onLogin: (user: User) => void }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [needsCode, setNeedsCode] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setBusy(true); setError("");
    const form = new FormData(event.currentTarget);
    try {
      const result = await api<{ user: User }>("/admin/login", { method: "POST", body: JSON.stringify({ email: form.get("email"), password: form.get("password"), totp_code: form.get("totp_code") || undefined }) });
      onLogin(result.user);
    } catch (cause) {
      const message = cause instanceof Error ? cause.message : "Não foi possível entrar.";
      setError(message);
      if (message.toLowerCase().includes("autenticador")) setNeedsCode(true);
    } finally { setBusy(false); }
  }

  return <main className="login-page">
    <section className="login-context"><Brand /><div><p className="eyebrow">Área interna</p><h1>Atendimento mais simples para quem resolve.</h1><p>Chamados, conversas e histórico no mesmo lugar.</p></div></section>
    <form className="login-form" onSubmit={submit}>
      <span className="login-icon"><KeyRound /></span><h2>Entrar na equipe</h2><p>Use seu acesso de atendimento.</p>
      {error && <Notice>{error}</Notice>}
      <label>E-mail<input name="email" required type="email" autoComplete="username" /></label>
      <label>Senha<input name="password" required type="password" autoComplete="current-password" /></label>
      {needsCode && <label>Código do autenticador<input name="totp_code" required inputMode="numeric" autoComplete="one-time-code" maxLength={6} /></label>}
      <button className="button button--primary button--wide" disabled={busy}>{busy ? <Spinner label="Entrando" /> : <><LogIn /> Entrar</>}</button>
      <Link className="login-back" href="/">Voltar ao atendimento público</Link>
    </form>
  </main>;
}
